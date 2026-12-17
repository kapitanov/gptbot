package telegram

import (
	"context"
	"testing"

	"github.com/kapitanov/gptbot/internal/llmprovider"
)

type staticModelsProvider struct {
	models []llmprovider.Model
}

func (p *staticModelsProvider) Models() []llmprovider.Model {
	return p.models
}

func (p *staticModelsProvider) DefaultModel() string {
	return p.models[0].Name
}

func (p *staticModelsProvider) Generate(context.Context, llmprovider.Request, llmprovider.DeltaHandler) (llmprovider.Response, error) {
	return llmprovider.Response{}, nil
}

func TestModelKeyboardUsesDisplayNames(t *testing.T) {
	tg := &Telegram{llm: &staticModelsProvider{models: []llmprovider.Model{
		{Name: "primary"},
		{Name: "primary-2", Cleanup: "cleanup", Display: "Custom"},
		{Name: "primary-3", Cleanup: "cleanup-3"},
	}}}

	markup := tg.modelKeyboard("primary-2")
	if len(markup.InlineKeyboard) != 3 {
		t.Fatalf("keyboard rows = %d, want 3", len(markup.InlineKeyboard))
	}

	tests := []struct {
		row  int
		text string
		data string
	}{
		{row: 0, text: "primary", data: "primary"},
		{row: 1, text: "✅ Custom", data: "primary-2"},
		{row: 2, text: "primary-3 + cleanup-3", data: "primary-3"},
	}

	for _, tt := range tests {
		row := markup.InlineKeyboard[tt.row]
		if len(row) != 1 {
			t.Fatalf("row %d buttons = %d, want 1", tt.row, len(row))
		}
		if row[0].Text != tt.text {
			t.Fatalf("row %d text = %q, want %q", tt.row, row[0].Text, tt.text)
		}
		if row[0].Data != tt.data {
			t.Fatalf("row %d data = %q, want %q", tt.row, row[0].Data, tt.data)
		}
	}
}
