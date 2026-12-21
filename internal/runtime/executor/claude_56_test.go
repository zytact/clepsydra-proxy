package executor

import (
	"testing"

	"github.com/MoeForge/moego/ojson"
)

func TestClaude56CLIBetasAndTiming(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-sonnet-5-6"} {
		t.Run(model, func(t *testing.T) {
			body := claudeCode2321MainBody(model, "updates")
			requested := claudeRequestedBetas(claudeCode2321MainBetas, nil)
			if got := claudeCodeCLIBetas(body, requested, true); got != claudeCode2321MainBetas {
				t.Fatalf("with native betas:\n got: %s\nwant: %s", got, claudeCode2321MainBetas)
			}
			wantNoRequested := withoutClaudeBeta(claudeCode2321MainBetas, claudeAFKModeBeta)
			if got := claudeCodeCLIBetas(body, nil, true); got != wantNoRequested {
				t.Fatalf("with no requested betas:\n got: %s\nwant: %s", got, wantNoRequested)
			}

			timingBody := []byte(`{"model":"` + model + `","output_config":{"timing":{"type":"enabled"}}}`)
			if !claudeIncludePerTurnTiming(timingBody, nil) {
				t.Fatalf("claudeIncludePerTurnTiming(%s) = false, want true", model)
			}
		})
	}
}

func TestClaude56PreservedThinkingAndProgressDisplay(t *testing.T) {
	for _, model := range []string{"claude-opus-5-6", "claude-opus-5-6[1m]", "claude-sonnet-5-6", "claude-sonnet-5-6[1m]"} {
		t.Run(model, func(t *testing.T) {
			if !isClaudePreservedThinkingModel(model) {
				t.Fatalf("isClaudePreservedThinkingModel(%s) = false, want true", model)
			}
			if !claudeThinkingTypeAcceptsBlockBinding(model, "adaptive") {
				t.Fatalf("adaptive block_binding rejected for %s", model)
			}
			if claudeThinkingTypeAcceptsBlockBinding(model, "enabled") {
				t.Fatalf("manual enabled block_binding accepted for adaptive-only %s", model)
			}

			doc := ojson.NewDoc([]byte(`{"model":"` + model + `","messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"x","signature":"sig"}]},{"role":"user","content":"next"}]}`))
			if !applyClaudePreservedThinkingBindingDoc(doc) {
				t.Fatalf("applyClaudePreservedThinkingBindingDoc(%s) = false, want true", model)
			}
			if got := doc.Get("thinking.block_binding.prefix_mismatch_behavior").String(); got != "drop_block" {
				t.Fatalf("prefix_mismatch_behavior = %q, want drop_block", got)
			}
			if got := doc.Get("thinking.type").String(); got != "adaptive" {
				t.Fatalf("thinking.type = %q, want adaptive", got)
			}

			displayDoc := ojson.NewDoc([]byte(`{"model":"` + model + `","thinking":{"type":"adaptive"}}`))
			if !applyClaudeCloakThinkingDisplayDoc(displayDoc, false) {
				t.Fatalf("applyClaudeCloakThinkingDisplayDoc(%s) = false, want true", model)
			}
			if got := displayDoc.Get("thinking.display").String(); got != "updates" {
				t.Fatalf("thinking.display = %q, want updates", got)
			}
		})
	}
}
