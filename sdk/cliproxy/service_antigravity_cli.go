package cliproxy

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/antigravity"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/watcher"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	log "github.com/sirupsen/logrus"
)

const antigravityCLIPollInterval = time.Minute

type antigravityCLIUsageReader func(ctx context.Context) (antigravity.CLIUsage, error)

type antigravityCLIWindowStarter func(ctx context.Context, model string) error

type antigravityCLILoginState string

const (
	antigravityCLILoginDisabled antigravityCLILoginState = "disabled"
	antigravityCLILoginAbsent   antigravityCLILoginState = "absent"
	antigravityCLILoginFailing  antigravityCLILoginState = "failing"
	antigravityCLILoginReady    antigravityCLILoginState = "ready"
)

type antigravityCLILoginLoop struct {
	mu      sync.Mutex
	service *Service
	read    antigravityCLIUsageReader
	state   antigravityCLILoginState
}

func (s *Service) startAntigravityCLILogin(ctx context.Context) {
	if s.antigravityCLIRead == nil {
		return
	}
	loop := &antigravityCLILoginLoop{service: s, read: s.antigravityCLIRead}
	s.antigravityCLILoop.Store(loop)
	go func() {
		ticker := time.NewTicker(antigravityCLIPollInterval)
		defer ticker.Stop()
		for {
			loop.sync(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (s *Service) applyAntigravityCLILoginConfig(ctx context.Context, cfg *config.Config) {
	loop := s.antigravityCLILoop.Load()
	if loop == nil || cfg == nil || cfg.Antigravity.CLILoginQuotaEnabled() {
		return
	}
	loop.disable(ctx)
}

func (s *Service) latestAntigravityCLIUsage() *antigravity.CLIUsageSnapshot {
	return s.antigravityCLIUsage.Load()
}

func (l *antigravityCLILoginLoop) sync(ctx context.Context) {
	s := l.service
	if s == nil || s.coreManager == nil || ctx.Err() != nil {
		return
	}
	if !s.antigravityCLILoginEnabled() {
		l.disable(ctx)
		return
	}
	usage, errRead := l.read(ctx)
	if ctx.Err() != nil {
		return
	}
	l.apply(ctx, usage, errRead)
}

func (l *antigravityCLILoginLoop) disable(ctx context.Context) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.service.antigravityCLILoginEnabled() {
		return
	}
	_, exists := l.service.coreManager.GetByID(antigravity.CLILoginSource)
	l.remove(ctx, exists)
	l.report(antigravityCLILoginDisabled, nil)
}

func (l *antigravityCLILoginLoop) apply(ctx context.Context, usage antigravity.CLIUsage, errRead error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.service
	if !s.antigravityCLILoginEnabled() {
		return
	}
	_, exists := s.coreManager.GetByID(antigravity.CLILoginSource)
	if errors.Is(errRead, antigravity.ErrNoCLILogin) {
		l.remove(ctx, exists)
		l.report(antigravityCLILoginAbsent, nil)
		return
	}
	now := time.Now()
	if errRead != nil {
		s.antigravityCLIUsage.Store(&antigravity.CLIUsageSnapshot{Err: errRead.Error(), At: now})
		l.report(antigravityCLILoginFailing, errRead)
	} else {
		s.antigravityCLIUsage.Store(&antigravity.CLIUsageSnapshot{Usage: usage, At: now})
		l.report(antigravityCLILoginReady, nil)
	}
	if !exists {
		s.handleAuthUpdate(ctx, watcher.AuthUpdate{Action: watcher.AuthUpdateActionAdd, ID: antigravity.CLILoginSource, Auth: newAntigravityCLIAuth(now)})
	}
}

func (l *antigravityCLILoginLoop) remove(ctx context.Context, exists bool) {
	l.service.antigravityCLIUsage.Store(nil)
	if !exists {
		return
	}
	l.service.handleAuthUpdate(ctx, watcher.AuthUpdate{Action: watcher.AuthUpdateActionDelete, ID: antigravity.CLILoginSource})
}

func (s *Service) antigravityCLILoginEnabled() bool {
	cfg := s.currentConfig()
	return cfg == nil || cfg.Antigravity.CLILoginQuotaEnabled()
}

func (l *antigravityCLILoginLoop) report(state antigravityCLILoginState, err error) {
	if state == l.state {
		return
	}
	l.state = state
	entry := log.WithField("state", state)
	if err != nil {
		entry.WithError(err).Warn("antigravity cli login changed state")
		return
	}
	entry.Info("antigravity cli login changed state")
}

func newAntigravityCLIAuth(now time.Time) *coreauth.Auth {
	return &coreauth.Auth{
		ID:        antigravity.CLILoginSource,
		Provider:  "antigravity",
		Label:     "Antigravity CLI",
		Status:    coreauth.StatusActive,
		QuotaOnly: true,
		Attributes: map[string]string{
			coreauth.AttributeRuntimeOnly: "true",
			coreauth.AttributeLoginSource: antigravity.CLILoginSource,
		},
		Metadata:  map[string]any{"type": "antigravity"},
		CreatedAt: now,
		UpdatedAt: now,
	}
}
