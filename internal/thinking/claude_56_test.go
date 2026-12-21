package thinking_test

import (
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/thinking"
	_ "github.com/router-for-me/CLIProxyAPI/v8/internal/thinking/provider/claude"
)

func TestApplyThinking_Claude56NormalizesUnsupportedModes(t *testing.T) {
	const msgs = `"messages":[{"role":"user","content":"hi"}]`
	models := []string{"claude-opus-5-6", "claude-sonnet-5-6"}
	cases := []struct {
		name       string
		body       string
		wantEffort string
	}{
		{
			name:       "disabled falls back to adaptive low",
			body:       `{"thinking":{"type":"disabled"},` + msgs + `}`,
			wantEffort: "low",
		},
		{
			name:       "between_tools falls back to adaptive low",
			body:       `{"thinking":{"type":"between_tools"},` + msgs + `}`,
			wantEffort: "low",
		},
		{
			name:       "manual enabled budget converts to adaptive level",
			body:       `{"thinking":{"type":"enabled","budget_tokens":8192},` + msgs + `}`,
			wantEffort: "medium",
		},
	}

	for _, model := range models {
		for _, tc := range cases {
			t.Run(model+"/"+tc.name, func(t *testing.T) {
				out, errApply := thinking.ApplyThinking([]byte(tc.body), model, "claude", "claude", "claude")
				if errApply != nil {
					t.Fatalf("ApplyThinking: %v", errApply)
				}
				if got := ojson.GetBytes(out, "thinking.type").String(); got != "adaptive" {
					t.Fatalf("thinking.type = %q, want adaptive; body=%s", got, out)
				}
				if ojson.GetBytes(out, "thinking.budget_tokens").Exists() {
					t.Fatalf("thinking.budget_tokens should be removed; body=%s", out)
				}
				if got := ojson.GetBytes(out, "output_config.effort").String(); got != tc.wantEffort {
					t.Fatalf("output_config.effort = %q, want %q; body=%s", got, tc.wantEffort, out)
				}
			})
		}
	}

	sonnet55Body := []byte(`{"thinking":{"type":"between_tools"},` + msgs + `}`)
	out55, errApply55 := thinking.ApplyThinking(sonnet55Body, "claude-sonnet-5-5", "claude", "claude", "claude")
	if errApply55 != nil {
		t.Fatalf("ApplyThinking sonnet-5-5: %v", errApply55)
	}
	if got := ojson.GetBytes(out55, "thinking.type").String(); got != "between_tools" {
		t.Fatalf("sonnet-5-5 thinking.type = %q, want between_tools; body=%s", got, out55)
	}
}
