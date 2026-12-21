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
		out = append(out, claudeOpus56ModelInfo())
	}
	if !hasSonnet {
		out = append(out, claudeSonnet56ModelInfo())
	}
	return out
}

func claudeOpus56ModelInfo() *ModelInfo {
	webSearch := true
	return &ModelInfo{
		ID:                  claudeOpus56ModelID,
		Object:              "model",
		Created:             claude56CreatedUnix,
		OwnedBy:             "anthropic",
		Type:                "claude",
		DisplayName:         "Claude Opus 5.6",
		Description:         "For long-running agentic coding and knowledge work",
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

func claudeSonnet56ModelInfo() *ModelInfo {
	webSearch := true
	return &ModelInfo{
		ID:                  claudeSonnet56ModelID,
		Object:              "model",
		Created:             claude56CreatedUnix,
		OwnedBy:             "anthropic",
		Type:                "claude",
		DisplayName:         "Claude Sonnet 5.6",
		Description:         "The best combination of speed and intelligence",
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
