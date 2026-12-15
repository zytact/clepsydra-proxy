package cliproxy

import (
	"context"
	"net/http"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/google/uuid"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/quotahistory"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
	log "github.com/sirupsen/logrus"
)

const keepFiveHourWindowRollingKey = "keep_five_hour_window_rolling"

type fiveHourWindowStarter struct {
	cliOptedIn func() bool
	account    func(id string) (*coreauth.Auth, bool)
	viaProxy   func(ctx context.Context, account *coreauth.Auth, model string) error
	viaCLI     func(ctx context.Context, model string) error
	idle       quotahistory.IdleTracker
}

func (s *Service) newFiveHourWindowStarter() *fiveHourWindowStarter {
	return &fiveHourWindowStarter{
		cliOptedIn: func() bool {
			cfg := s.currentConfig()
			return cfg != nil && cfg.Antigravity.CLILoginKeepFiveHourWindowRolling
		},
		account:  s.coreManager.GetByID,
		viaProxy: s.pingPinnedAccount,
		viaCLI:   s.antigravityCLIStart,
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
	viaCLI := account.IsAntigravityCLILogin()
	model := fiveHourWindowModel(account.Provider, window.WindowID, viaCLI)
	entry := log.WithFields(log.Fields{"provider": account.Provider, "auth_index": window.AuthIndex, "window": window.WindowID, "model": model})
	if model == "" {
		entry.Warn("no model is known to start this idle 5-hour window")
		return
	}
	var errStart error
	if viaCLI {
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

func fiveHourWindowModel(provider, windowID string, viaCLI bool) string {
	gemini := strings.HasPrefix(windowID, "gemini-")
	thirdParty := strings.HasPrefix(windowID, "3p-")
	switch {
	case provider == "claude":
		return "claude-haiku-4-5-20251001"
	case provider == "codex":
		return "gpt-5.6-luna"
	case provider != "antigravity":
		return ""
	case gemini && viaCLI:
		return "gemini-4-neon-low"
	case gemini:
		return "gemini-3.8-flash-high"
	case thirdParty && viaCLI:
		return "claude-sonnet-5-5-low"
	case thirdParty:
		return "claude-sonnet-4-6"
	default:
		return ""
	}
}
