package helps

import (
	"testing"

	"github.com/MoeForge/moego/ojson"
)

func TestNormalizeClaudeToolChoiceCoversClaude55And56(t *testing.T) {
	for _, model := range []string{
		"claude-opus-5-5",
		"claude-sonnet-5-5",
		"claude-opus-5-6",
		"claude-opus-5-6[1m]",
		"claude-opus-5-6(high)",
		"claude-sonnet-5-6",
		"claude-sonnet-5-6[1m]",
		"claude-sonnet-5-6(medium)",
	} {
		t.Run(model+"_tool", func(t *testing.T) {
			in := []byte(`{"model":"` + model + `","tool_choice":{"type":"tool","name":"get_weather"}}`)
			out := NormalizeClaudeToolChoice("claude", model, in)
			if got := ojson.GetBytesNoCopy(out, "tool_choice.type").String(); got != "auto" {
				t.Fatalf("tool_choice.type = %q, want auto", got)
			}
			if ojson.GetBytesNoCopy(out, "tool_choice.name").Exists() {
				t.Fatalf("tool_choice.name should be deleted")
			}
		})
		t.Run(model+"_any", func(t *testing.T) {
			in := []byte(`{"model":"` + model + `","tool_choice":{"type":"any"}}`)
			out := NormalizeClaudeToolChoice("claude", model, in)
			if got := ojson.GetBytesNoCopy(out, "tool_choice.type").String(); got != "auto" {
				t.Fatalf("tool_choice.type = %q, want auto", got)
			}
		})
	}

	unchanged := []byte(`{"model":"claude-haiku-5-5","tool_choice":{"type":"any"}}`)
	if got := ojson.GetBytesNoCopy(NormalizeClaudeToolChoice("claude", "claude-haiku-5-5", unchanged), "tool_choice.type").String(); got != "any" {
		t.Fatalf("haiku 5.5 tool_choice.type = %q, want any", got)
	}
}
