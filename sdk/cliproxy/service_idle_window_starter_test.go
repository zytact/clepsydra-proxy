package cliproxy

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/antigravity"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/quotahistory"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

type windowStart struct {
	authID string
	model  string
}

type recordingStarter struct {
	*fiveHourWindowStarter
	starts      []windowStart
	proxyModels map[string][]*registry.ModelInfo
	cliModels   []string
	cliErr      error
}

func newTestWindowStarter(cliOptedIn *bool, accounts ...*coreauth.Auth) *recordingStarter {
	byID := map[string]*coreauth.Auth{}
	for _, account := range accounts {
		byID[account.ID] = account
	}
	recorder := &recordingStarter{
		proxyModels: map[string][]*registry.ModelInfo{},
		cliModels:   []string{"gemini-4-neon-high", "claude-opus-5-5-low"},
	}
	recorder.fiveHourWindowStarter = &fiveHourWindowStarter{
		cliOptedIn: func() bool { return *cliOptedIn },
		account: func(id string) (*coreauth.Auth, bool) {
			account, ok := byID[id]
			return account, ok
		},
		proxyModels: func(authID string) []*registry.ModelInfo { return recorder.proxyModels[authID] },
		cliModels:   func(context.Context) ([]string, error) { return recorder.cliModels, recorder.cliErr },
		viaProxy: func(_ context.Context, account *coreauth.Auth, model string) error {
			recorder.starts = append(recorder.starts, windowStart{authID: account.ID, model: model})
			return nil
		},
		viaCLI: func(_ context.Context, model string) error {
			recorder.starts = append(recorder.starts, windowStart{authID: antigravity.CLILoginSource, model: model})
			return nil
		},
	}
	return recorder
}

func (r *recordingStarter) poll(at time.Time, authIDs ...string) []windowStart {
	r.starts = nil
	for _, window := range r.due(idlePoll(at, authIDs...)) {
		r.start(context.Background(), window)
	}
	return r.starts
}

func idlePoll(at time.Time, authIDs ...string) []quotahistory.Reading {
	readings := []quotahistory.Reading{}
	for _, authID := range authIDs {
		windowID := "five-hour"
		if authID == antigravity.CLILoginSource {
			windowID = "gemini-5h"
		}
		readings = append(readings, quotahistory.Reading{At: at, AuthID: authID, Windows: []quotahistory.Window{
			{ID: windowID, WindowSeconds: 5 * 3600},
		}})
	}
	return readings
}

func optedInAccount(id, provider string, keep any) *coreauth.Auth {
	return &coreauth.Auth{ID: id, Provider: provider, Metadata: map[string]any{keepFiveHourWindowRollingKey: keep}}
}

func TestFiveHourWindowStarterStartsEachOptedInAccountThroughItsOwnPath(t *testing.T) {
	cliOptedIn := true
	claude := optedInAccount("claude-a.json", "claude", true)
	codex := optedInAccount("codex-b.json", "codex", "true")
	cli := newAntigravityCLIAuth(time.Now())
	starter := newTestWindowStarter(&cliOptedIn, claude, codex, cli)
	starter.proxyModels[claude.ID] = []*registry.ModelInfo{
		{ID: "claude-opus-5-5", Thinking: &registry.ThinkingSupport{Levels: []string{"high"}}},
		{ID: "claude-haiku-5-5"},
	}
	starter.proxyModels[codex.ID] = []*registry.ModelInfo{{ID: "gpt-5.6", Thinking: &registry.ThinkingSupport{Levels: []string{"low"}}}}
	now := time.Now()

	first := starter.poll(now, claude.ID, codex.ID, cli.ID)
	second := starter.poll(now.Add(quotahistory.Interval), claude.ID, codex.ID, cli.ID)

	want := []windowStart{
		{authID: claude.ID, model: "claude-haiku-5-5"},
		{authID: codex.ID, model: "gpt-5.6"},
		{authID: antigravity.CLILoginSource, model: "gemini-4-neon-high"},
	}
	if len(first) != 0 || !reflect.DeepEqual(second, want) {
		t.Fatalf("starts = %v then %v, want none then %v", first, second, want)
	}
}

func TestFiveHourWindowStarterLeavesAccountsThatDidNotOptIn(t *testing.T) {
	cliOptedIn := false
	unset := &coreauth.Auth{ID: "claude-unset.json", Provider: "claude"}
	off := optedInAccount("claude-off.json", "claude", false)
	cli := newAntigravityCLIAuth(time.Now())
	starter := newTestWindowStarter(&cliOptedIn, unset, off, cli)
	now := time.Now()

	for n := range 3 {
		if starts := starter.poll(now.Add(time.Duration(n)*quotahistory.Interval), unset.ID, off.ID, cli.ID); len(starts) != 0 {
			t.Fatalf("poll %d started %v", n, starts)
		}
	}
}

func TestFiveHourWindowStarterCountsIdleReadingsFromTheOptIn(t *testing.T) {
	cliOptedIn := false
	claude := optedInAccount("claude-a.json", "claude", false)
	starter := newTestWindowStarter(&cliOptedIn, claude)
	starter.proxyModels[claude.ID] = []*registry.ModelInfo{{ID: "claude-haiku-5-5"}}
	now := time.Now()

	starter.poll(now, claude.ID)
	starter.poll(now.Add(quotahistory.Interval), claude.ID)
	claude.Metadata[keepFiveHourWindowRollingKey] = true
	if starts := starter.poll(now.Add(2*quotahistory.Interval), claude.ID); len(starts) != 0 {
		t.Fatalf("first idle reading after opting in started %v", starts)
	}
	if starts := starter.poll(now.Add(3*quotahistory.Interval), claude.ID); len(starts) != 1 {
		t.Fatalf("second idle reading after opting in started %v, want one start", starts)
	}
}

func TestFiveHourWindowStarterSkipsWhenNoModelCanStartTheWindow(t *testing.T) {
	cliOptedIn := true
	claude := optedInAccount("claude-a.json", "claude", true)
	cli := newAntigravityCLIAuth(time.Now())
	starter := newTestWindowStarter(&cliOptedIn, claude, cli)
	starter.cliErr = errors.New("agy models failed")
	now := time.Now()

	starter.poll(now, claude.ID, cli.ID)
	if starts := starter.poll(now.Add(quotahistory.Interval), claude.ID, cli.ID); len(starts) != 0 {
		t.Fatalf("started %v with no model and a failed agy listing", starts)
	}
}

func TestWindowModelPicksATextModelThatCountsAgainstTheWindow(t *testing.T) {
	thinking := &registry.ThinkingSupport{Levels: []string{"low", "high"}}
	antigravityModels := []*registry.ModelInfo{
		{ID: "gemini-3.1-flash-image"},
		{ID: "claude-sonnet-5-5", Thinking: thinking},
		{ID: "gemini-4-neon", Thinking: thinking},
		{ID: "gpt-oss-120b"},
	}
	for _, tc := range []struct {
		windowID string
		models   []*registry.ModelInfo
		want     string
	}{
		{"gemini-5h", antigravityModels, "gemini-4-neon"},
		{"3p-5h", antigravityModels, "gpt-oss-120b"},
		{"five-hour", []*registry.ModelInfo{{ID: "gpt-5.6", Thinking: thinking}, {ID: "gpt-5.6-mini"}}, "gpt-5.6-mini"},
		{"gemini-5h", []*registry.ModelInfo{{ID: "claude-sonnet-5-5"}}, ""},
		{"five-hour", nil, ""},
	} {
		if got := windowModel(tc.windowID, tc.models); got != tc.want {
			t.Errorf("windowModel(%q) = %q, want %q", tc.windowID, got, tc.want)
		}
	}
}

type pingRecordingExecutor struct {
	authIDs    []string
	models     []string
	payloads   []string
	sessionIDs map[string]bool
}

func (e *pingRecordingExecutor) Identifier() string { return "claude" }

func (e *pingRecordingExecutor) Execute(_ context.Context, auth *coreauth.Auth, req cliproxyexecutor.Request, opts cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
	e.authIDs = append(e.authIDs, auth.ID)
	e.models = append(e.models, req.Model)
	e.payloads = append(e.payloads, string(opts.OriginalRequest))
	e.sessionIDs[opts.Headers.Get("X-Session-Id")] = true
	return cliproxyexecutor.Response{Payload: []byte(`{}`)}, nil
}

func (e *pingRecordingExecutor) ExecuteStream(context.Context, *coreauth.Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (*cliproxyexecutor.StreamResult, error) {
	return nil, nil
}

func (e *pingRecordingExecutor) Refresh(_ context.Context, auth *coreauth.Auth) (*coreauth.Auth, error) {
	return auth, nil
}

func (e *pingRecordingExecutor) CountTokens(context.Context, *coreauth.Auth, cliproxyexecutor.Request, cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
	return cliproxyexecutor.Response{}, nil
}

func (e *pingRecordingExecutor) HttpRequest(context.Context, *coreauth.Auth, *http.Request) (*http.Response, error) {
	return nil, nil
}

func TestPingPinnedAccountSendsEachPromptToThatAccountInItsOwnSession(t *testing.T) {
	const model = "claude-haiku-4-5-20251001"
	mgr := coreauth.NewManager(nil, nil, nil)
	mgr.SetConfig(&config.Config{})
	executor := &pingRecordingExecutor{sessionIDs: map[string]bool{}}
	mgr.RegisterExecutor(executor)
	var target *coreauth.Auth
	for _, id := range []string{t.Name() + "-other", t.Name() + "-target"} {
		registered, errRegister := mgr.Register(t.Context(), &coreauth.Auth{ID: id, Provider: "claude", Status: coreauth.StatusActive, Metadata: map[string]any{"access_token": "token"}})
		if errRegister != nil {
			t.Fatal(errRegister)
		}
		t.Cleanup(func() { GlobalModelRegistry().UnregisterClient(registered.ID) })
		GlobalModelRegistry().RegisterClient(registered.ID, "claude", []*registry.ModelInfo{{ID: model}})
		target = registered
	}
	s := &Service{cfg: &config.Config{}, coreManager: mgr}

	for range 3 {
		if errPing := s.pingPinnedAccount(t.Context(), target, model); errPing != nil {
			t.Fatal(errPing)
		}
	}

	for i, authID := range executor.authIDs {
		if authID != target.ID || executor.models[i] != model || !strings.Contains(executor.payloads[i], `"text":"OK"`) {
			t.Fatalf("ping %d ran on %s with model %s and payload %s", i, authID, executor.models[i], executor.payloads[i])
		}
	}
	if len(executor.authIDs) != 3 || len(executor.sessionIDs) != 3 || executor.sessionIDs[""] {
		t.Fatalf("executor ran %d times with sessions %v, want 3 runs with 3 distinct sessions", len(executor.authIDs), executor.sessionIDs)
	}
}
