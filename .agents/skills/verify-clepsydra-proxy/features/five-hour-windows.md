# 5-hour window starter

For accounts that opt in, the proxy starts an idle 5-hour usage window with one tiny request, so a fresh window is always counting down. It reads idleness from the quota history recorder's polls, so it acts only on the poll schedule.

## Sub-features

- An auth file opts in with `"keep_five_hour_window_rolling": true` (a JSON bool, or a string `strconv.ParseBool` accepts). `PATCH /credentials/fields` writes it, or edit the file by hand. Every other account is left alone.
- The Antigravity CLI login has no auth file and refuses field edits, so it opts in with `oauth.providers.antigravity.cli-login-keep-five-hour-window-rolling: true` in the config.
- A window is idle when it has `window_seconds` 18000, `used_percent` 0, and either no `resets_at` (Claude, and the CLI login's dropped 1970 reset) or a `resets_at` at least 5 hours minus 3 minutes after the reading (Antigravity moves it forward while idle). Weekly windows never count.
- A window starts on its second consecutive idle reading, once per idle stretch. A used, started, missing or failed reading ends the stretch. Opting in mid-stretch counts readings from the opt-in.
- Auth files are started through the proxy's own executor, pinned to that account (`Manager.Execute` with `pinned_auth_id`). Models: Claude `claude-haiku-4-5-20251001`, Codex `gpt-5.6-luna`, Antigravity `gemini-*` windows `gemini-3.8-flash-high` and `3p-*` windows `claude-sonnet-4-6`.
- The CLI login runs `agy --print OK --model <m> --print-timeout 60s --output-format json` from the home dir, then `agy conversations clean --yes <conversation_id>` only when that id is a UUID. Models: `gemini-4-neon-low` and `claude-sonnet-5-5-low`.
- The log line `started idle 5-hour window` or `failed to start idle 5-hour window` carries `provider`, `auth_index`, `window` and `model`.

## How to get to it (user POV)

- The panel's auth file details sheet has a "Keep 5-hour window rolling" switch for Claude, Codex and Antigravity files. Config > Advanced > Antigravity has the CLI login's switch.

## Driving it

The Antigravity quota stub reports `3p-5h` at 0% with a reset 5 hours away, which is idle. `fake-agy.sh --idle` reports the CLI login's `gemini-5h` at 0% with a 1970 reset, which is idle too. Start the stub as in [quota-history.md](quota-history.md), then:

```bash
ANTIGRAVITY_MODEL_ENDPOINT_URL=http://127.0.0.1:18491 $P/launch.sh
source /tmp/verify-clepsydra-proxy/session.env
$P/fake-antigravity.sh keep
$P/fake-antigravity.sh plain
$P/fake-agy.sh --idle
python3 - "$RUN_DIR/config.yaml" <<'PY'
import sys; p = sys.argv[1]; s = open(p).read()
open(p, 'w').write(s.replace("oauth:\n", "oauth:\n  providers:\n    antigravity:\n      cli-login-keep-five-hour-window-rolling: true\n", 1))
PY
$P/api.sh PATCH /credentials/fields -H 'Content-Type: application/json' \
  -d '{"name":"antigravity-keep.json","keep_five_hour_window_rolling":true}'
grep keep_five_hour "$AUTH_DIR/antigravity-keep.json"
# polls land at +30s, +5m30s and +10m30s
grep 'idle 5-hour window' "$RUN_DIR/auths/logs/main.log"
grep -v usage "$AGY_DIR/calls.log"
```

Proof:
- The PATCH answers `{"status":"ok"}` and the file holds `"keep_five_hour_window_rolling":true`.
- On the second poll, the keep file logs a start attempt for `window=3p-5h model=claude-sonnet-4-6`. The plain file, idle the same way, logs nothing.
- On the CLI login's second idle poll (its first reading lands after agy's first minute), the log shows `started idle 5-hour window provider=antigravity model=gemini-4-neon-low`. `calls.log` shows `--print OK --model gemini-4-neon-low --print-timeout 60s --output-format json`, then `conversations clean --yes 0b9d3f8e-4c1a-4f5e-9a51-2f0c6d7e8a90`.
- The third poll reads every window idle again and nothing new starts.

## Gotchas

- Fake Antigravity accounts register no models (`GET /credentials/models` is `{"models":[]}`), so the keep file's attempt fails with `auth_not_found: no auth available`. That still proves the opt-in, the idle detection and the pinned dispatch. `TestPingPinnedAccountSendsEachPromptToThatAccountInItsOwnSession` in `sdk/cliproxy/service_idle_window_starter_test.go` proves that the ping lands on the pinned account.
- Claude and Codex usage endpoints can't be stubbed, so fake Claude and Codex accounts never read idle. `internal/quotahistory/idle_test.go` covers their shapes.
- Never drive this with the user's real agy. One real `--print` sends about 17.5k input tokens of agy's system prompt.
