package cliproxy

import (
	"context"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/antigravity"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/quotahistory"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	log "github.com/sirupsen/logrus"
)

const keepFiveHourWindowRollingKey = "keep_five_hour_window_rolling"

type fiveHourWindowStarter struct {
	cliOptedIn func() bool
	account    func(id string) (*coreauth.Auth, bool)
	viaProxy   func(ctx context.Context, authID, model string) error
	viaCLI     func(ctx context.Context, model string) error
	idle       quotahistory.IdleTracker
}

func (s *Service) newFiveHourWindowStarter() *fiveHourWindowStarter {
	return &fiveHourWindowStarter{
		cliOptedIn: func() bool {
			cfg := s.currentConfig()
			return cfg != nil && cfg.Antigravity.CLILoginKeepFiveHourWindowRolling
		},
		account: s.coreManager.GetByID,
		viaProxy: func(ctx context.Context, authID, model string) error {
			_, errVerify := s.coreManager.VerifyInference(ctx, authID, model)
			return errVerify
		},
		viaCLI: s.antigravityCLIStart,
	}
}

func (w *fiveHourWindowStarter) observe(ctx context.Context, readings []quotahistory.Reading) {
	optedIn := make([]quotahistory.Reading, 0, len(readings))
	for _, reading := range readings {
		if account, ok := w.account(reading.AuthID); ok && w.optedIn(account) {
			optedIn = append(optedIn, reading)
		}
	}
	for _, window := range w.idle.Observe(optedIn) {
		go w.start(ctx, window)
	}
}

func (w *fiveHourWindowStarter) optedIn(account *coreauth.Auth) bool {
	if viaAntigravityCLI(account) {
		return w.cliOptedIn()
	}
	keep, _ := coreauth.ParseCredentialBool(account.Metadata[keepFiveHourWindowRollingKey])
	return keep
}

func viaAntigravityCLI(account *coreauth.Auth) bool {
	return account.Attributes[coreauth.AttributeLoginSource] == antigravity.CLILoginSource
}

func (w *fiveHourWindowStarter) start(ctx context.Context, window quotahistory.IdleWindow) {
	account, ok := w.account(window.AuthID)
	if !ok || !w.optedIn(account) {
		return
	}
	viaCLI := viaAntigravityCLI(account)
	model := fiveHourWindowModel(account.Provider, window.WindowID, viaCLI)
	entry := log.WithFields(log.Fields{"provider": account.Provider, "auth_index": window.AuthIndex, "window": window.WindowID, "model": model})
	if model == "" {
		entry.Debug("no model is known to start this idle 5-hour window")
		return
	}
	var errStart error
	if viaCLI {
		errStart = w.viaCLI(ctx, model)
	} else {
		errStart = w.viaProxy(ctx, account.ID, model)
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
