package cliproxy

import (
	"context"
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

func newTestWindowStarter(cliOptedIn *bool, accounts ...*coreauth.Auth) (*fiveHourWindowStarter, chan windowStart) {
	starts := make(chan windowStart, 8)
	byID := map[string]*coreauth.Auth{}
	for _, account := range accounts {
		byID[account.ID] = account
	}
	return &fiveHourWindowStarter{
		cliOptedIn: func() bool { return *cliOptedIn },
		account: func(id string) (*coreauth.Auth, bool) {
			account, ok := byID[id]
			return account, ok
		},
		viaProxy: func(_ context.Context, authID, model string) error {
			starts <- windowStart{authID: authID, model: model}
			return nil
		},
		viaCLI: func(_ context.Context, model string) error {
			starts <- windowStart{authID: antigravity.CLILoginSource, model: model}
			return nil
		},
	}, starts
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

func collectStarts(t *testing.T, starts chan windowStart, want int) map[windowStart]bool {
	t.Helper()
	got := map[windowStart]bool{}
	for len(got) < want {
		select {
		case start := <-starts:
			got[start] = true
		case <-time.After(5 * time.Second):
			t.Fatalf("got starts %v, want %d", got, want)
		}
	}
	select {
	case extra := <-starts:
		t.Fatalf("unexpected start %+v", extra)
	case <-time.After(50 * time.Millisecond):
	}
	return got
}

func optedInAccount(id, provider string, keep any) *coreauth.Auth {
	return &coreauth.Auth{ID: id, Provider: provider, Metadata: map[string]any{keepFiveHourWindowRollingKey: keep}}
}

func TestFiveHourWindowStarterStartsEachOptedInAccountThroughItsOwnPath(t *testing.T) {
	cliOptedIn := true
	claude := optedInAccount("claude-a.json", "claude", true)
	codex := optedInAccount("codex-b.json", "codex", "true")
	cli := newAntigravityCLIAuth(time.Now())
	starter, starts := newTestWindowStarter(&cliOptedIn, claude, codex, cli)
	now := time.Now()

	starter.observe(context.Background(), idlePoll(now, claude.ID, codex.ID, cli.ID))
	starter.observe(context.Background(), idlePoll(now.Add(quotahistory.Interval), claude.ID, codex.ID, cli.ID))

	got := collectStarts(t, starts, 3)
	for _, want := range []windowStart{
		{authID: claude.ID, model: "claude-haiku-4-5-20251001"},
		{authID: codex.ID, model: "gpt-5.6-luna"},
		{authID: antigravity.CLILoginSource, model: "gemini-4-neon-low"},
	} {
		if !got[want] {
			t.Fatalf("starts = %v, missing %+v", got, want)
		}
	}
}

func TestFiveHourWindowStarterLeavesAccountsThatDidNotOptIn(t *testing.T) {
	cliOptedIn := false
	unset := &coreauth.Auth{ID: "claude-unset.json", Provider: "claude"}
	off := optedInAccount("claude-off.json", "claude", false)
	cli := newAntigravityCLIAuth(time.Now())
	starter, starts := newTestWindowStarter(&cliOptedIn, unset, off, cli)
	now := time.Now()

	for n := range 3 {
		starter.observe(context.Background(), idlePoll(now.Add(time.Duration(n)*quotahistory.Interval), unset.ID, off.ID, cli.ID))
	}

	collectStarts(t, starts, 0)
}

func TestFiveHourWindowStarterCountsIdleReadingsFromTheOptIn(t *testing.T) {
	cliOptedIn := false
	claude := optedInAccount("claude-a.json", "claude", false)
	starter, starts := newTestWindowStarter(&cliOptedIn, claude)
	now := time.Now()

	starter.observe(context.Background(), idlePoll(now, claude.ID))
	starter.observe(context.Background(), idlePoll(now.Add(quotahistory.Interval), claude.ID))
	claude.Metadata[keepFiveHourWindowRollingKey] = true
	starter.observe(context.Background(), idlePoll(now.Add(2*quotahistory.Interval), claude.ID))
	collectStarts(t, starts, 0)

	starter.observe(context.Background(), idlePoll(now.Add(3*quotahistory.Interval), claude.ID))
	collectStarts(t, starts, 1)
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
