package llmprovider

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

const openAICleanupResponseJSON = `{"id":"resp_clean","object":"response","created_at":100,"completed_at":102,"model":"cleanup-model","output":[{"type":"message","id":"msg_2","role":"assistant","status":"completed","content":[{"type":"output_text","text":"  Clean hello  "}]}],"usage":{"input_tokens":7,"output_tokens":3,"total_tokens":10}}`

func TestOpenAIProviderCleansUpStreamedResponse(t *testing.T) {
	var requests int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++

		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("failed to decode request body: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		switch body["model"] {
		case "gpt-test":
			if body["stream"] != true {
				t.Errorf("generation stream = %v, want true", body["stream"])
			}

			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, sseResponse(
				`{"type":"response.output_text.delta","sequence_number":1,"item_id":"msg_1","output_index":0,"content_index":0,"delta":"Hel"}`,
				`{"type":"response.output_text.delta","sequence_number":2,"item_id":"msg_1","output_index":0,"content_index":0,"delta":"lo"}`,
				`{"type":"response.completed","sequence_number":3,"response":`+openAICompletedResponseJSON+`}`,
			))
		case "cleanup-model":
			if body["stream"] != nil {
				t.Errorf("cleanup stream = %v, want none", body["stream"])
			}

			input, _ := body["input"].([]any)
			if len(input) != 2 {
				t.Errorf("cleanup input messages = %d, want 2", len(input))
			} else {
				first, _ := input[0].(map[string]any)
				second, _ := input[1].(map[string]any)

				if first["role"] != "system" {
					t.Errorf("cleanup prompt role = %v, want system", first["role"])
				}
				if first["content"] != cleanupPrompt {
					t.Errorf("cleanup prompt = %v, want %q", first["content"], cleanupPrompt)
				}
				if second["role"] != "user" {
					t.Errorf("cleanup message role = %v, want user", second["role"])
				}
				if second["content"] != "Hello" {
					t.Errorf("cleanup message = %v, want %q", second["content"], "Hello")
				}
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, openAICleanupResponseJSON)
		default:
			t.Errorf("unexpected model %v", body["model"])
			http.Error(w, "unexpected model", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	history := &recordingHistory{}
	llm := &openAIProvider{
		client:          openai.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("test")),
		models:          []Model{{Name: "gpt-test", Cleanup: "cleanup-model"}},
		promptFilePath:  writePrompt(t),
		history:         history,
		enableStreaming: true,
		reasoningEffort: DefaultReasoningEffort,
	}

	var deltas []string
	response, err := llm.Generate(
		context.Background(),
		Request{Message: "hi", ConversationID: "conversation"},
		func(delta string) { deltas = append(deltas, delta) },
	)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	if requests != 2 {
		t.Fatalf("requests = %d, want 2", requests)
	}
	if want := []string{"Hel", "lo"}; !reflect.DeepEqual(deltas, want) {
		t.Fatalf("deltas = %#v, want %#v", deltas, want)
	}
	if response.Text != "Clean hello" {
		t.Fatalf("Text = %q, want %q", response.Text, "Clean hello")
	}
	if response.Model != "gpt-test" {
		t.Fatalf("Model = %q, want %q", response.Model, "gpt-test")
	}
	if want := (Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}); response.Usage != want {
		t.Fatalf("Usage = %#v, want %#v", response.Usage, want)
	}
	if response.TotalTokens != 15 {
		t.Fatalf("TotalTokens = %d, want 15", response.TotalTokens)
	}
	if response.Duration != 4*time.Second {
		t.Fatalf("Duration = %s, want 4s", response.Duration)
	}

	wantHistory := []Message{
		{Participant: ParticipantUser, Text: "hi"},
		{Participant: ParticipantAssistant, Text: "Clean hello"},
	}
	if !reflect.DeepEqual(history.messages, wantHistory) {
		t.Fatalf("history = %#v, want %#v", history.messages, wantHistory)
	}
}

func TestOpenRouterProviderCleansUpResponse(t *testing.T) {
	const generationResponse = `{"id":"gen-1","object":"chat.completion","created":100,"model":"test/model","choices":[{"index":0,"message":{"role":"assistant","content":"Hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14,"cost":0.0012}}`
	const cleanupResponse = `{"id":"gen-clean","object":"chat.completion","created":100,"model":"cleanup-model","choices":[{"index":0,"message":{"role":"assistant","content":" Clean hello "},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10,"cost":0.0002}}`

	var requests int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++

		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("failed to decode request body: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")

		switch body["model"] {
		case "test/model":
			if _, ok := body["tools"]; !ok {
				t.Error("generation request does not enable server side tools")
			}
			_, _ = io.WriteString(w, generationResponse)
		case "cleanup-model":
			if _, ok := body["tools"]; ok {
				t.Error("cleanup request must not enable server side tools")
			}

			messages, _ := body["messages"].([]any)
			if len(messages) != 2 {
				t.Errorf("cleanup messages = %d, want 2", len(messages))
			} else {
				first, _ := messages[0].(map[string]any)
				second, _ := messages[1].(map[string]any)

				if first["role"] != "system" {
					t.Errorf("cleanup prompt role = %v, want system", first["role"])
				}
				if first["content"] != cleanupPrompt {
					t.Errorf("cleanup prompt = %v, want %q", first["content"], cleanupPrompt)
				}
				if second["role"] != "user" {
					t.Errorf("cleanup message role = %v, want user", second["role"])
				}
				if second["content"] != "Hello" {
					t.Errorf("cleanup message = %v, want %q", second["content"], "Hello")
				}
			}

			_, _ = io.WriteString(w, cleanupResponse)
		default:
			t.Errorf("unexpected model %v", body["model"])
			http.Error(w, "unexpected model", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	history := &recordingHistory{}
	llm := &openRouterProvider{
		client:          openai.NewClient(option.WithBaseURL(server.URL)),
		models:          []Model{{Name: "test/model", Cleanup: "cleanup-model"}},
		promptFilePath:  writePrompt(t),
		history:         history,
		reasoningEffort: "low",
	}

	deltas := 0
	response, err := llm.Generate(
		context.Background(),
		Request{Message: "hi", ConversationID: "conversation"},
		func(string) { deltas++ },
	)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	if requests != 2 {
		t.Fatalf("requests = %d, want 2", requests)
	}
	if deltas != 0 {
		t.Fatalf("delta calls = %d, want 0 with streaming disabled", deltas)
	}
	if response.Text != "Clean hello" {
		t.Fatalf("Text = %q, want %q", response.Text, "Clean hello")
	}
	if response.Model != "test/model" {
		t.Fatalf("Model = %q, want %q", response.Model, "test/model")
	}
	if want := (Usage{PromptTokens: 17, CompletionTokens: 7, TotalTokens: 24}); response.Usage != want {
		t.Fatalf("Usage = %#v, want %#v", response.Usage, want)
	}
	if response.TotalTokens != 24 {
		t.Fatalf("TotalTokens = %d, want 24", response.TotalTokens)
	}
	if math.Abs(response.TotalPrice-0.0014) > 1e-12 {
		t.Fatalf("TotalPrice = %v, want 0.0014", response.TotalPrice)
	}
	if response.Duration <= 0 {
		t.Fatalf("Duration = %s, want > 0", response.Duration)
	}

	wantHistory := []Message{
		{Participant: ParticipantUser, Text: "hi"},
		{Participant: ParticipantAssistant, Text: "Clean hello"},
	}
	if !reflect.DeepEqual(history.messages, wantHistory) {
		t.Fatalf("history = %#v, want %#v", history.messages, wantHistory)
	}
}

func TestOpenRouterProviderSkipsCleanupWithoutCleanupModel(t *testing.T) {
	const generationResponse = `{"id":"gen-1","object":"chat.completion","created":100,"model":"test/model","choices":[{"index":0,"message":{"role":"assistant","content":"Hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14,"cost":0.0012}}`

	var requests int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, generationResponse)
	}))
	defer server.Close()

	llm := &openRouterProvider{
		client:          openai.NewClient(option.WithBaseURL(server.URL)),
		models:          []Model{{Name: "test/model"}},
		promptFilePath:  writePrompt(t),
		history:         &recordingHistory{},
		reasoningEffort: "low",
	}

	response, err := llm.Generate(context.Background(), Request{Message: "hi", ConversationID: "conversation"}, nil)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}
	if response.Text != "Hello" {
		t.Fatalf("Text = %q, want %q", response.Text, "Hello")
	}
}

func TestOpenRouterProviderFailsWhenCleanupFails(t *testing.T) {
	const generationResponse = `{"id":"gen-1","object":"chat.completion","created":100,"model":"test/model","choices":[{"index":0,"message":{"role":"assistant","content":"Hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14,"cost":0.0012}}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		if body["model"] == "cleanup-model" {
			http.Error(w, "cleanup exploded", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, generationResponse)
	}))
	defer server.Close()

	history := &recordingHistory{}
	llm := &openRouterProvider{
		client:          openai.NewClient(option.WithBaseURL(server.URL), option.WithMaxRetries(0)),
		models:          []Model{{Name: "test/model", Cleanup: "cleanup-model"}},
		promptFilePath:  writePrompt(t),
		history:         history,
		reasoningEffort: "low",
	}

	_, err := llm.Generate(context.Background(), Request{Message: "hi", ConversationID: "conversation"}, nil)
	if err == nil {
		t.Fatal("Generate() error = nil, want a cleanup error")
	}
	if !strings.Contains(err.Error(), "cleanup request failed") {
		t.Fatalf("Generate() error = %q, want a cleanup request error", err)
	}
	if len(history.messages) != 0 {
		t.Fatalf("history = %#v, want no messages on failure", history.messages)
	}
}

func TestApplyCleanupRejectsEmptyResult(t *testing.T) {
	response := Response{Text: "Hello"}

	err := applyCleanup(context.Background(), []Model{{Name: "primary", Cleanup: "cleanup"}}, "", &response, func(context.Context, string, string) (Response, error) {
		return Response{Text: "  "}, nil
	})
	if err == nil {
		t.Fatal("applyCleanup() error = nil, want an empty cleanup result error")
	}
	if !strings.Contains(err.Error(), "empty message") {
		t.Fatalf("applyCleanup() error = %q, want an empty message error", err)
	}
	if response.Text != "Hello" {
		t.Fatalf("Text = %q, want the original message", response.Text)
	}
}

func TestCleanupRequestUsesSelectedModel(t *testing.T) {
	var gotModel, gotText string

	models := []Model{
		{Name: "primary"},
		{Name: "other", Cleanup: "cleanup-other"},
	}

	response := Response{Text: "Hello"}
	err := applyCleanup(context.Background(), models, "other", &response, func(_ context.Context, model, text string) (Response, error) {
		gotModel = model
		gotText = text
		return Response{Text: "clean"}, nil
	})
	if err != nil {
		t.Fatalf("applyCleanup() error = %v", err)
	}
	if gotModel != "cleanup-other" {
		t.Fatalf("cleanup model = %q, want %q", gotModel, "cleanup-other")
	}
	if gotText != "Hello" {
		t.Fatalf("cleanup text = %q, want %q", gotText, "Hello")
	}
	if response.Text != "clean" {
		t.Fatalf("Text = %q, want %q", response.Text, "clean")
	}
}
