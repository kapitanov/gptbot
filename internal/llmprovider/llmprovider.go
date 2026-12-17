// Package llmprovider provides LLM clients with a provider-agnostic API.
//
// Two implementations are available, selected via Parameters.Provider
// (or the LLM_PROVIDER / GPTBOT_LLM_PROVIDER environment variable):
//
//   - "openai":    OpenAI API (Responses API)
//   - "openrouter": OpenRouter API (Chat Completions API)
package llmprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ProviderType is a LLM provider type name.
type ProviderType string

const (
	// ProviderOpenAI is the OpenAI provider name.
	ProviderOpenAI ProviderType = "openai"

	// ProviderOpenRouter is the OpenRouter provider name.
	ProviderOpenRouter ProviderType = "openrouter"
)

// DefaultProvider is the default LLM provider name.
const DefaultProvider = ProviderOpenAI

// ReasoningEffort is a reasoning effort level.
type ReasoningEffort string

// DefaultReasoningEffort is the default reasoning effort.
const DefaultReasoningEffort ReasoningEffort = "minimal"

// MaxConversationDepth limits conversation depth.
const MaxConversationDepth = 5

// DeltaHandler receives incremental text fragments of a streamed response.
// The handler is called synchronously as fragments arrive and must return
// quickly; a nil handler discards the fragments.
type DeltaHandler func(delta string)

// Provider is a provider-agnostic LLM client.
type Provider interface {
	// Models returns the list of configured models.
	Models() []Model

	// DefaultModel returns the model name used when the request does not specify one.
	DefaultModel() string

	// Generate generates a new message from the input request.
	// When streaming is enabled and onDelta is not nil, text fragments are
	// passed to it as they arrive; the returned Response always contains the
	// complete result.
	Generate(ctx context.Context, req Request, onDelta DeltaHandler) (Response, error)
}

// Model is a configured LLM model.
type Model struct {
	// Name is the primary model name passed to the provider.
	Name string `json:"model"`

	// Cleanup is the optional cleanup model name. When set, the generated
	// message is post-processed by this model before it is returned.
	Cleanup string `json:"cleanup,omitempty"`

	// Display is the optional display name used by model selectors.
	// When empty, DisplayName derives it from Name and Cleanup.
	Display string `json:"name,omitempty"`
}

// DisplayName returns the model display name.
func (m Model) DisplayName() string {
	if m.Display != "" {
		return m.Display
	}

	if m.Cleanup != "" {
		return m.Name + " + " + m.Cleanup
	}

	return m.Name
}

// ParseModels parses the model configuration.
// It accepts either a comma-separated list of model names or a JSON array of
// objects with "model", optional "cleanup" and optional "name" fields.
// Empty and duplicate entries are skipped.
func ParseModels(s string) ([]Model, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}

	switch s[0] {
	case '[':
		return parseModelsJSON(s)
	case '{':
		return nil, fmt.Errorf("invalid llm model JSON: expected an array of model definitions")
	default:
		return parseModelsList(s), nil
	}
}

func parseModelsJSON(s string) ([]Model, error) {
	var entries []Model
	if err := json.Unmarshal([]byte(s), &entries); err != nil {
		return nil, fmt.Errorf("invalid llm model JSON: %w", err)
	}

	models := make([]Model, 0, len(entries))
	seen := make(map[string]bool, len(entries))

	for i, model := range entries {
		model.Name = strings.TrimSpace(model.Name)
		model.Cleanup = strings.TrimSpace(model.Cleanup)
		model.Display = strings.TrimSpace(model.Display)

		if model.Name == "" {
			return nil, fmt.Errorf("invalid llm model JSON: item #%d: \"model\" is required", i+1)
		}
		if seen[model.Name] {
			continue
		}

		seen[model.Name] = true
		models = append(models, model)
	}

	return models, nil
}

func parseModelsList(s string) []Model {
	var models []Model
	seen := make(map[string]bool)

	for _, name := range strings.Split(s, ",") {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		models = append(models, Model{Name: name})
	}

	return models
}

// FindModel returns the model from the list matching the given name
// (case-insensitively) and true, or a zero Model and false.
// Both model names and display names are matched.
func FindModel(models []Model, name string) (Model, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Model{}, false
	}

	for _, model := range models {
		if strings.EqualFold(model.Name, name) {
			return model, true
		}
	}

	for _, model := range models {
		if strings.EqualFold(model.DisplayName(), name) {
			return model, true
		}
	}

	return Model{}, false
}

// modelFor returns the configured model selected by name.
// An empty name selects the default (first) model.
func modelFor(models []Model, name string) (Model, bool) {
	if strings.TrimSpace(name) == "" {
		if len(models) == 0 {
			return Model{}, false
		}
		return models[0], true
	}

	return FindModel(models, name)
}

// Parameters holds the configuration for the LLM client.
type Parameters struct {
	Provider        ProviderType    // Provider type ("openai" or "openrouter").
	URL             string          // Provider API URL.
	Token           string          // Provider API token.
	Model           string          // Comma-separated list of model names or JSON array of model definitions.
	PromptFilePath  string          // System prompt file path.
	History         History         // Conversation history storage.
	EnableTracing   bool            // Enable request/response tracing.
	EnableStreaming bool            // Enable streaming responses.
	ReasoningEffort ReasoningEffort // Reasoning effort.
}

// History represents the conversation history storage.
type History interface {
	// Retrieve fetches the conversation history for the given conversation ID.
	Retrieve(conversationID string) ([]Message, error)

	// Append adds messages to the conversation history for the given conversation ID.
	Append(conversationID string, messages ...Message) error
}

// Message is a message in a conversation.
type Message struct {
	Participant Participant // Conversation participant.
	Text        string      // Message text.
}

// Participant is the side of conversation.
type Participant string

const (
	ParticipantAssistant Participant = "assistant" // Bot.
	ParticipantUser      Participant = "user"      // User.
)

// Request is a GPT request.
type Request struct {
	Message        string // Request text.
	ConversationID string // Conversation ID.
	Model          string // Model name; when empty, the provider's default model is used.
}

// Usage is token usage of a request.
type Usage struct {
	PromptTokens     int64 // Number of tokens in the prompt.
	CompletionTokens int64 // Number of tokens in the completion.
	TotalTokens      int64 // Total number of tokens used.
}

// Response is a GPT response.
type Response struct {
	ID              string          // Response ID.
	Text            string          // Transformed text.
	Reasoning       string          // Reasoning output.
	Usage           Usage           // Token usage.
	TotalTokens     int64           // Total number of tokens used.
	Model           string          // Model name actually used for the response.
	ReasoningEffort ReasoningEffort // Reasoning effort used.
	TotalPrice      float64         // Total price in USD, when reported by the provider.
	Duration        time.Duration   // Duration of the response.

	// ServerToolUsage holds server side tool usage counters, when reported by the provider.
	ServerToolUsage ServerToolUsage

	// Citations holds web citations produced by server side web search/fetch tools,
	// when reported by the provider.
	Citations []Citation
}

// ServerToolUsage holds server side tool usage counters.
type ServerToolUsage struct {
	ToolCallsRequested int // Total server tool calls requested by the model.
	ToolCallsExecuted  int // Server tool calls executed.
	WebSearchRequests  int // Web search queries performed.
}

// Citation is a web citation produced by a server side web search/fetch tool.
type Citation struct {
	URL     string // Cited URL.
	Title   string // Title of the cited page.
	Content string // Content excerpt of the cited page.
}

// cleanupPrompt is the prompt used to clean up a generated message.
const cleanupPrompt = "Clean up the text: fix weird phrasing and tokenizer artifacts. " +
	"Keep the original meaning, lexic and markup. Output - only the cleaned message."

// cleanupFunc runs a cleanup request for the given model and text.
type cleanupFunc func(ctx context.Context, model, text string) (Response, error)

// applyCleanup runs the cleanup request configured for the selected model and
// replaces the response text with the cleaned message. Cleanup usage and
// duration are added to the response.
func applyCleanup(ctx context.Context, models []Model, requested string, response *Response, cleanup cleanupFunc) error {
	model, ok := modelFor(models, requested)
	if !ok || model.Cleanup == "" || response.Text == "" {
		return nil
	}

	cleaned, err := cleanup(ctx, model.Cleanup, response.Text)
	if err != nil {
		return fmt.Errorf("llm cleanup request failed: %w", err)
	}

	text := strings.TrimSpace(cleaned.Text)
	if text == "" {
		return fmt.Errorf("llm cleanup request returned an empty message")
	}

	response.Text = text
	response.Usage.PromptTokens += cleaned.Usage.PromptTokens
	response.Usage.CompletionTokens += cleaned.Usage.CompletionTokens
	response.Usage.TotalTokens += cleaned.Usage.TotalTokens
	response.TotalTokens += cleaned.TotalTokens
	response.TotalPrice += cleaned.TotalPrice
	response.Duration += cleaned.Duration

	return nil
}

// New creates a new LLM provider client.
func New(parameters Parameters) (Provider, error) {
	name := parameters.Provider
	if name == "" {
		name = DefaultProvider
	}

	models, err := ParseModels(parameters.Model)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("llm model is required")
	}

	switch name {
	case ProviderOpenAI:
		return newOpenAIProvider(parameters, models)
	case ProviderOpenRouter:
		return newOpenRouterProvider(parameters, models)
	default:
		return nil, fmt.Errorf("unknown llm provider %q (supported providers: %q, %q)",
			name, ProviderOpenAI, ProviderOpenRouter)
	}
}
