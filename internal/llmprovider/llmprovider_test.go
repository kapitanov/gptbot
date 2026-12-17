package llmprovider

import (
	"reflect"
	"testing"
)

func TestParseModels(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    []Model
		wantErr bool
	}{
		{name: "empty", in: "", want: nil},
		{name: "blank", in: " , ", want: nil},
		{name: "single", in: "z-ai/glm-5.3", want: []Model{{Name: "z-ai/glm-5.3"}}},
		{name: "list", in: "a, b,c", want: []Model{{Name: "a"}, {Name: "b"}, {Name: "c"}}},
		{name: "spaces and duplicates", in: " a ,, a , b ,", want: []Model{{Name: "a"}, {Name: "b"}}},
		{
			name: "json",
			in:   `[{"model":"a"},{"model":"b","cleanup":"c"},{"model":"d","cleanup":"e","name":"D + E"}]`,
			want: []Model{
				{Name: "a"},
				{Name: "b", Cleanup: "c"},
				{Name: "d", Cleanup: "e", Display: "D + E"},
			},
		},
		{
			name: "json whitespace",
			in:   ` [ { "model" : " a ", "cleanup" : " c ", "name" : " n " } ] `,
			want: []Model{{Name: "a", Cleanup: "c", Display: "n"}},
		},
		{name: "json empty", in: `[]`, want: []Model{}},
		{name: "json duplicate", in: `[{"model":"a"},{"model":"a","cleanup":"c"}]`, want: []Model{{Name: "a"}}},
		{name: "json missing model", in: `[{"cleanup":"c"}]`, wantErr: true},
		{name: "json empty model", in: `[{"model":"  "}]`, wantErr: true},
		{name: "json invalid", in: `[{"model":}]`, wantErr: true},
		{name: "json object", in: `{"model":"a"}`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseModels(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseModels(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseModels(%q) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}

func TestModelDisplayName(t *testing.T) {
	tests := []struct {
		name  string
		model Model
		want  string
	}{
		{name: "model", model: Model{Name: "a"}, want: "a"},
		{name: "with cleanup", model: Model{Name: "a", Cleanup: "b"}, want: "a + b"},
		{name: "custom", model: Model{Name: "a", Cleanup: "b", Display: "custom"}, want: "custom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.model.DisplayName(); got != tt.want {
				t.Fatalf("DisplayName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFindModel(t *testing.T) {
	models := []Model{
		{Name: "z-ai/glm-5.3"},
		{Name: "nousresearch/hermes-4-405b", Cleanup: "cleanup/model"},
		{Name: "display/model", Display: "My Model"},
	}

	tests := []struct {
		name  string
		input string
		want  Model
		ok    bool
	}{
		{name: "exact", input: "z-ai/glm-5.3", want: models[0], ok: true},
		{name: "case insensitive", input: "Z-AI/GLM-5.3", want: models[0], ok: true},
		{name: "surrounding spaces", input: "  nousresearch/hermes-4-405b ", want: models[1], ok: true},
		{name: "derived display name", input: "nousresearch/hermes-4-405b + cleanup/model", want: models[1], ok: true},
		{name: "custom display name", input: "my model", want: models[2], ok: true},
		{name: "unknown", input: "gpt-5", ok: false},
		{name: "empty", input: "", ok: false},
		{name: "spaces only", input: "   ", ok: false},
		{name: "empty list", input: "z-ai/glm-5.3", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := FindModel(models, tt.input)
			if tt.name == "empty list" {
				got, ok = FindModel(nil, tt.input)
			}
			if !reflect.DeepEqual(got, tt.want) || ok != tt.ok {
				t.Fatalf("FindModel(%q) = (%#v, %v), want (%#v, %v)", tt.input, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestNewRequiresModel(t *testing.T) {
	_, err := New(Parameters{Provider: ProviderOpenAI, Model: " , "})
	if err == nil {
		t.Fatal("expected an error for an empty model list")
	}
}

func TestNewRejectsInvalidModelJSON(t *testing.T) {
	_, err := New(Parameters{Provider: ProviderOpenAI, Model: `[{"cleanup":"c"}]`})
	if err == nil {
		t.Fatal("expected an error for a model without a name")
	}
}
