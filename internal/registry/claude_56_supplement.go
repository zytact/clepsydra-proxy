package registry

import "strings"

const (
	claudeOpus56ModelID   = "claude-opus-5-6"
	claudeSonnet56ModelID = "claude-sonnet-5-6"
	claude56CreatedUnix   = 1797811200
)

func appendMissingClaude56Models(models []*ModelInfo) []*ModelInfo {
	if len(models) == 0 {
		return models
	}
	hasOpus := false
	hasSonnet := false
	for _, model := range models {
		if model == nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(model.ID)) {
		case claudeOpus56ModelID:
			hasOpus = true
		case claudeSonnet56ModelID:
			hasSonnet = true
		}
	}
	if hasOpus && hasSonnet {
		return models
	}
	out := make([]*ModelInfo, 0, len(models)+2)
	out = append(out, models...)
	if !hasOpus {
		out = append(out, claude56ModelInfo(
			claudeOpus56ModelID,
			"Claude Opus 5.6",
			"For long-running agentic coding and knowledge work",
		))
	}
	if !hasSonnet {
		out = append(out, claude56ModelInfo(
			claudeSonnet56ModelID,
			"Claude Sonnet 5.6",
			"The best combination of speed and intelligence",
		))
	}
	return out
}

func claude56ModelInfo(id, displayName, description string) *ModelInfo {
	webSearch := true
	return &ModelInfo{
		ID:                  id,
		Object:              "model",
		Created:             claude56CreatedUnix,
		OwnedBy:             "anthropic",
		Type:                "claude",
		DisplayName:         displayName,
		Description:         description,
		ContextLength:       1000000,
		MaxCompletionTokens: 128000,
		NativeCapabilities: &NativeCapabilities{
			WebSearch: &webSearch,
		},
		Thinking: &ThinkingSupport{
			ZeroAllowed:    false,
			DynamicAllowed: true,
			Levels:         []string{"low", "medium", "high", "xhigh", "max"},
		},
		SupportedInputModalities:  []string{"text", "image"},
		SupportedOutputModalities: []string{"text"},
	}
}
