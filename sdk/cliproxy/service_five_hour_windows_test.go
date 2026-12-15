package cliproxy

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/antigravity"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/quotahistory"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

type windowStart struct {
	authID string
	model  string
}

type recordingStarter struct {
	*fiveHourWindowStarter
	starts []windowStart
}

func newTestWindowStarter(cliOptedIn *bool, accounts ...*coreauth.Auth) *recordingStarter {
	byID := map[string]*coreauth.Auth{}
	for _, account := range accounts {
		byID[account.ID] = account
	}
	recorder := &recordingStarter{}
	recorder.fiveHourWindowStarter = &fiveHourWindowStarter{
		cliOptedIn: func() bool { return *cliOptedIn },
		account: func(id string) (*coreauth.Auth, bool) {
			account, ok := byID[id]
			return account, ok
		},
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
	now := time.Now()

	first := starter.poll(now, claude.ID, codex.ID, cli.ID)
	second := starter.poll(now.Add(quotahistory.Interval), claude.ID, codex.ID, cli.ID)

	want := []windowStart{
		{authID: claude.ID, model: "claude-haiku-4-5-20251001"},
		{authID: codex.ID, model: "gpt-5.6-luna"},
		{authID: antigravity.CLILoginSource, model: "gemini-4-neon-low"},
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

func TestFiveHourWindowModelPicksTheCheapestModelPerWindow(t *testing.T) {
	for _, tc := range []struct {
		provider, windowID string
		viaCLI             bool
		want               string
	}{
		{"claude", "five-hour", false, "claude-haiku-4-5-20251001"},
		{"codex", "five-hour", false, "gpt-5.6-luna"},
		{"antigravity", "gemini-5h", false, "gemini-3.8-flash-high"},
		{"antigravity", "3p-5h", false, "claude-sonnet-4-6"},
		{"antigravity", "gemini-5h", true, "gemini-4-neon-low"},
		{"antigravity", "3p-5h", true, "claude-sonnet-5-5-low"},
		{"antigravity", "image-5h", false, ""},
		{"gemini", "five-hour", false, ""},
	} {
		if got := fiveHourWindowModel(tc.provider, tc.windowID, tc.viaCLI); got != tc.want {
			t.Errorf("fiveHourWindowModel(%q, %q, %v) = %q, want %q", tc.provider, tc.windowID, tc.viaCLI, got, tc.want)
		}
	}
}
