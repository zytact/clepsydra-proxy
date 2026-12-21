package registry

import (
	"reflect"
	"testing"

	"github.com/MoeForge/moego/json"
)

func TestGetClaudeModelsIncludesClaude56Supplement(t *testing.T) {
	models := GetClaudeModels()
	byID := make(map[string]*ModelInfo, len(models))
	for _, model := range models {
		byID[model.ID] = model
	}

	wantLevels := []string{"low", "medium", "high", "xhigh", "max"}
	for _, tc := range []struct {
		id          string
		displayName string
	}{
		{id: "claude-opus-5-6", displayName: "Claude Opus 5.6"},
		{id: "claude-sonnet-5-6", displayName: "Claude Sonnet 5.6"},
	} {
		model, ok := byID[tc.id]
		if !ok {
			t.Fatalf("missing %s from GetClaudeModels()", tc.id)
		}
		if model.DisplayName != tc.displayName {
			t.Fatalf("%s display_name = %q, want %q", tc.id, model.DisplayName, tc.displayName)
		}
		if model.ContextLength != 1000000 || model.MaxCompletionTokens != 128000 {
			t.Fatalf("%s limits = (%d, %d), want (1000000, 128000)", tc.id, model.ContextLength, model.MaxCompletionTokens)
		}
		if model.Thinking == nil || model.Thinking.ZeroAllowed || !model.Thinking.DynamicAllowed || model.Thinking.DisableType != "" || !reflect.DeepEqual(model.Thinking.Levels, wantLevels) {
			t.Fatalf("%s thinking = %#v, want adaptive-only 5 levels", tc.id, model.Thinking)
		}
		if model.NativeCapabilities == nil || model.NativeCapabilities.WebSearch == nil || !*model.NativeCapabilities.WebSearch {
			t.Fatalf("%s native_capabilities.web_search missing or false: %#v", tc.id, model.NativeCapabilities)
		}
		if lookedUp := LookupStaticModelInfo(tc.id + "[1m]"); lookedUp == nil || lookedUp.ID != tc.id {
			t.Fatalf("LookupStaticModelInfo(%s[1m]) = %#v, want %s", tc.id, lookedUp, tc.id)
		}
	}
}

func TestPublishCatalogBytesPreservesAndYieldsClaude56(t *testing.T) {
	original := getModels()
	t.Cleanup(func() {
		modelsCatalogStore.mu.Lock()
		modelsCatalogStore.data = original
		modelsCatalogStore.mu.Unlock()
	})

	without56 := *original
	without56.Claude = []*ModelInfo{
		{ID: "claude-opus-5-5", Object: "model", OwnedBy: "anthropic", Type: "claude", DisplayName: "Claude Opus 5.5"},
	}
	payloadWithout56, err := json.Marshal(&without56)
	if err != nil {
		t.Fatal(err)
	}
	if _, errPublish := publishCatalogBytes(payloadWithout56); errPublish != nil {
		t.Fatalf("publishCatalogBytes without 5.6: %v", errPublish)
	}

	got := GetClaudeModels()
	if len(got) != 3 {
		t.Fatalf("len(GetClaudeModels()) = %d, want 3", len(got))
	}

	upstreamOpus := &ModelInfo{
		ID:          "claude-opus-5-6",
		Object:      "model",
		OwnedBy:     "anthropic",
		Type:        "claude",
		DisplayName: "Upstream Opus 5.6",
	}
	upstreamSonnet := &ModelInfo{
		ID:          "claude-sonnet-5-6",
		Object:      "model",
		OwnedBy:     "anthropic",
		Type:        "claude",
		DisplayName: "Upstream Sonnet 5.6",
	}
	with56 := *original
	with56.Claude = []*ModelInfo{upstreamOpus, upstreamSonnet}
	payloadWith56, err := json.Marshal(&with56)
	if err != nil {
		t.Fatal(err)
	}
	if _, errPublish := publishCatalogBytes(payloadWith56); errPublish != nil {
		t.Fatalf("publishCatalogBytes with upstream 5.6: %v", errPublish)
	}

	gotUpstream := GetClaudeModels()
	if len(gotUpstream) != 2 {
		t.Fatalf("len(GetClaudeModels()) with upstream 5.6 = %d, want 2", len(gotUpstream))
	}
	if gotUpstream[0].DisplayName != "Upstream Opus 5.6" || gotUpstream[1].DisplayName != "Upstream Sonnet 5.6" {
		t.Fatalf("upstream entries overridden: %#v", gotUpstream)
	}

	emptyClaude := *original
	emptyClaude.Claude = nil
	payloadEmpty, err := json.Marshal(&emptyClaude)
	if err != nil {
		t.Fatal(err)
	}
	if _, errPublish := publishCatalogBytes(payloadEmpty); errPublish != nil {
		t.Fatalf("publishCatalogBytes empty claude: %v", errPublish)
	}
	if len(GetClaudeModels()) != 0 {
		t.Fatalf("expected empty claude section to stay empty, got %d", len(GetClaudeModels()))
	}
}
