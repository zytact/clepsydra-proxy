package cliproxy

import (
	"context"
	"errors"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/antigravity"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/watcher"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

type fakeAntigravityCLI struct {
	usage antigravity.CLIUsage
	err   error
	reads int
}

func (f *fakeAntigravityCLI) read(context.Context) (antigravity.CLIUsage, error) {
	f.reads++
	return f.usage, f.err
}

var sampleCLIUsage = antigravity.CLIUsage{Groups: []antigravity.CLIUsageGroup{{
	DisplayName: "Gemini Models",
	Buckets:     []antigravity.CLIUsageBucket{{BucketID: "gemini-5h", Window: "5h", RemainingFraction: 0.9}},
}}}

func newAntigravityCLILoop(cfg *config.Config, fake *fakeAntigravityCLI) (*Service, *antigravityCLILoginLoop) {
	svc := &Service{cfg: cfg, coreManager: coreauth.NewManager(nil, nil, nil)}
	return svc, &antigravityCLILoginLoop{service: svc, read: fake.read}
}

func TestAntigravityCLILoginLoopTracksTheCLI(t *testing.T) {
	fake := &fakeAntigravityCLI{usage: sampleCLIUsage}
	svc, loop := newAntigravityCLILoop(&config.Config{}, fake)
	ctx := context.Background()

	loop.sync(ctx)
	auth, ok := svc.coreManager.GetByID(antigravity.CLILoginSource)
	if !ok || !auth.QuotaOnly || auth.Provider != "antigravity" || auth.Attributes[coreauth.AttributeLoginSource] != antigravity.CLILoginSource {
		t.Fatalf("registered auth = %+v", auth)
	}
	if auth.CurrentAccessToken() != "" || auth.MetadataString("refresh_token") != "" {
		t.Fatal("CLI auth carries a token")
	}
	if models := registry.GetGlobalRegistry().GetModelsForClient(antigravity.CLILoginSource); len(models) != 0 {
		t.Fatalf("quota-only auth registered models %v", models)
	}
	if snapshot := svc.latestAntigravityCLIUsage(); snapshot == nil || snapshot.Err != "" || len(snapshot.Usage.Groups) != 1 {
		t.Fatalf("snapshot = %+v", snapshot)
	}

	fake.err = antigravity.ErrNoCLILogin
	loop.sync(ctx)
	if _, ok = svc.coreManager.GetByID(antigravity.CLILoginSource); ok {
		t.Fatal("auth kept after the CLI signed out")
	}
	if snapshot := svc.latestAntigravityCLIUsage(); snapshot != nil {
		t.Fatalf("usage kept after the CLI signed out: %+v", snapshot)
	}
}

func TestAntigravityCLILoginLoopKeepsTheEntryWhenUsageFails(t *testing.T) {
	fake := &fakeAntigravityCLI{err: errors.New("agy usage: network down")}
	svc, loop := newAntigravityCLILoop(&config.Config{}, fake)

	loop.sync(context.Background())
	if _, ok := svc.coreManager.GetByID(antigravity.CLILoginSource); !ok {
		t.Fatal("auth missing while agy is signed in but failing")
	}
	if snapshot := svc.latestAntigravityCLIUsage(); snapshot == nil || snapshot.Err != "agy usage: network down" {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if loop.state != antigravityCLILoginFailing {
		t.Fatalf("state = %q, want %q", loop.state, antigravityCLILoginFailing)
	}

	fake.err = nil
	fake.usage = sampleCLIUsage
	loop.sync(context.Background())
	if snapshot := svc.latestAntigravityCLIUsage(); snapshot == nil || snapshot.Err != "" {
		t.Fatalf("snapshot after recovery = %+v", snapshot)
	}
}

func TestAntigravityCLILoginLoopHonorsConfigToggle(t *testing.T) {
	disabled := false
	fake := &fakeAntigravityCLI{usage: sampleCLIUsage}
	svc, loop := newAntigravityCLILoop(&config.Config{Antigravity: config.AntigravityConfig{CLILoginQuota: &disabled}}, fake)

	loop.sync(context.Background())
	if _, ok := svc.coreManager.GetByID(antigravity.CLILoginSource); ok {
		t.Fatal("auth registered while cli-login-quota is false")
	}
	if fake.reads != 0 {
		t.Fatalf("agy ran %d times while cli-login-quota is false", fake.reads)
	}
}

func TestAntigravityCLILoginBypassesTheWatcher(t *testing.T) {
	fake := &fakeAntigravityCLI{usage: sampleCLIUsage}
	svc, loop := newAntigravityCLILoop(&config.Config{}, fake)
	watcherDispatches := 0
	svc.setWatcher(&WatcherWrapper{dispatchRuntimeUpdate: func(watcher.AuthUpdate) bool {
		watcherDispatches++
		return true
	}})

	loop.sync(context.Background())
	fake.err = antigravity.ErrNoCLILogin
	loop.sync(context.Background())
	if watcherDispatches != 0 {
		t.Fatalf("watcher received %d CLI login updates", watcherDispatches)
	}
}

func TestBuilderLeavesTheCLILoginOffUnlessAsked(t *testing.T) {
	plain, errPlain := NewBuilder().WithConfig(&config.Config{}).WithConfigPath(t.TempDir() + "/config.yaml").Build()
	if errPlain != nil {
		t.Fatal(errPlain)
	}
	if plain.antigravityCLIRead != nil {
		t.Fatal("a plain Builder wires the real agy usage reader")
	}
	opted, errOpted := NewBuilder().WithConfig(&config.Config{}).WithConfigPath(t.TempDir() + "/config.yaml").WithAntigravityCLILogin().Build()
	if errOpted != nil {
		t.Fatal(errOpted)
	}
	if opted.antigravityCLIRead == nil {
		t.Fatal("WithAntigravityCLILogin did not wire the reader")
	}
}

func TestAntigravityCLILoginLeavesAsSoonAsConfigTurnsItOff(t *testing.T) {
	fake := &fakeAntigravityCLI{usage: sampleCLIUsage}
	svc, loop := newAntigravityCLILoop(&config.Config{}, fake)
	svc.antigravityCLILoop.Store(loop)
	loop.sync(context.Background())
	if _, ok := svc.coreManager.GetByID(antigravity.CLILoginSource); !ok {
		t.Fatal("auth not registered")
	}

	disabled := false
	cfg := &config.Config{Antigravity: config.AntigravityConfig{CLILoginQuota: &disabled}}
	svc.cfg = cfg
	svc.applyAntigravityCLILoginConfig(context.Background(), cfg)
	if _, ok := svc.coreManager.GetByID(antigravity.CLILoginSource); ok {
		t.Fatal("auth kept after cli-login-quota was turned off")
	}
	if svc.latestAntigravityCLIUsage() != nil {
		t.Fatal("usage kept after cli-login-quota was turned off")
	}
	if fake.reads != 1 {
		t.Fatalf("agy ran %d times; turning cli-login-quota off must not run it", fake.reads)
	}
}
