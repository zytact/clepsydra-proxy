package cliproxy

import (
	"context"
	"net/http"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/google/uuid"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/antigravity"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/quotahistory"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
	log "github.com/sirupsen/logrus"
)

const keepFiveHourWindowRollingKey = "keep_five_hour_window_rolling"

type fiveHourWindowStarter struct {
	cliOptedIn  func() bool
	account     func(id string) (*coreauth.Auth, bool)
	proxyModels func(authID string) []*registry.ModelInfo
	cliModels   func(ctx context.Context) ([]string, error)
	viaProxy    func(ctx context.Context, account *coreauth.Auth, model string) error
	viaCLI      func(ctx context.Context, model string) error
	idle        quotahistory.IdleTracker
}

func (s *Service) newFiveHourWindowStarter() *fiveHourWindowStarter {
	return &fiveHourWindowStarter{
		cliOptedIn: func() bool {
			cfg := s.currentConfig()
			return cfg != nil && cfg.Antigravity.CLILoginKeepFiveHourWindowRolling
		},
		account:     s.coreManager.GetByID,
		proxyModels: registry.GetGlobalRegistry().GetModelsForClient,
		cliModels:   antigravity.ListCLIModels,
		viaProxy:    s.pingPinnedAccount,
		viaCLI:      s.antigravityCLIStart,
	}
}

func (s *Service) pingPinnedAccount(ctx context.Context, account *coreauth.Auth, model string) error {
	doc := ojson.NewDocString(`{"model":"","input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"OK"}]}],"store":false}`)
	_ = doc.Set("model", model)
	if account.Provider == "codex" {
		_ = doc.Set("max_output_tokens", 16)
	}
	payload := doc.Bytes()
	sessionID := "five-hour-window-" + uuid.NewString()
	_, errExecute := s.coreManager.Execute(ctx, []string{account.Provider}, cliproxyexecutor.Request{Model: model, Payload: payload}, cliproxyexecutor.Options{
		SourceFormat:    sdktranslator.FormatOpenAIResponse,
		ResponseFormat:  sdktranslator.FormatOpenAIResponse,
		OriginalRequest: payload,
		Headers:         http.Header{"X-Session-Id": {sessionID}},
		Metadata: map[string]any{
			cliproxyexecutor.PinnedAuthMetadataKey:         account.ID,
			cliproxyexecutor.CanonicalSessionIDMetadataKey: sessionID,
		},
	})
	return errExecute
}

func (w *fiveHourWindowStarter) due(readings []quotahistory.Reading) []quotahistory.IdleWindow {
	optedIn := make([]quotahistory.Reading, 0, len(readings))
	for _, reading := range readings {
		if account, ok := w.account(reading.AuthID); ok && w.optedIn(account) {
			optedIn = append(optedIn, reading)
		}
	}
	return w.idle.Observe(optedIn)
}

func (w *fiveHourWindowStarter) optedIn(account *coreauth.Auth) bool {
	if account.IsAntigravityCLILogin() {
		return w.cliOptedIn()
	}
	keep, _ := coreauth.ParseCredentialBool(account.Metadata[keepFiveHourWindowRollingKey])
	return keep
}

func (w *fiveHourWindowStarter) start(ctx context.Context, window quotahistory.IdleWindow) {
	account, ok := w.account(window.AuthID)
	if !ok || !w.optedIn(account) {
		return
	}
	entry := log.WithFields(log.Fields{"provider": account.Provider, "auth_index": window.AuthIndex, "window": window.WindowID})
	models, errModels := w.availableModels(ctx, account)
	if errModels != nil {
		entry.WithError(errModels).Warn("failed to list models to start idle 5-hour window")
		return
	}
	model := windowModel(window.WindowID, models)
	entry = entry.WithField("model", model)
	if model == "" {
		entry.Warn("no model this account serves counts against the idle 5-hour window")
		return
	}
	var errStart error
	if account.IsAntigravityCLILogin() {
		errStart = w.viaCLI(ctx, model)
	} else {
		errStart = w.viaProxy(ctx, account, model)
	}
	if errStart != nil {
		entry.WithError(errStart).Warn("failed to start idle 5-hour window")
		return
	}
	entry.Info("started idle 5-hour window")
}

func (w *fiveHourWindowStarter) availableModels(ctx context.Context, account *coreauth.Auth) ([]*registry.ModelInfo, error) {
	if !account.IsAntigravityCLILogin() {
		return w.proxyModels(account.ID), nil
	}
	ids, errList := w.cliModels(ctx)
	if errList != nil {
		return nil, errList
	}
	models := make([]*registry.ModelInfo, 0, len(ids))
	for _, id := range ids {
		models = append(models, &registry.ModelInfo{ID: id})
	}
	return models, nil
}

func windowModel(windowID string, models []*registry.ModelInfo) string {
	for _, model := range models {
		if model != nil && answersInText(model) && countsAgainstWindow(windowID, upstreamModelID(model)) {
			return model.ID
		}
	}
	return ""
}

func answersInText(model *registry.ModelInfo) bool {
	for _, modality := range model.SupportedOutputModalities {
		if !strings.EqualFold(modality, "text") {
			return false
		}
	}
	return true
}

func upstreamModelID(model *registry.ModelInfo) string {
	if model.MetadataModelID != "" {
		return model.MetadataModelID
	}
	return model.ID
}

func countsAgainstWindow(windowID, modelID string) bool {
	switch {
	case strings.HasPrefix(windowID, "gemini-"):
		return strings.HasPrefix(modelID, "gemini-")
	case strings.HasPrefix(windowID, "3p-"):
		return strings.HasPrefix(modelID, "claude-") || strings.HasPrefix(modelID, "gpt-")
	default:
		return true
	}
}
