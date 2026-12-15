# 5-hour window starter

For accounts that opt in, the proxy starts an idle 5-hour usage window with one tiny request, so a fresh window is always counting down. It reads idleness from the quota history recorder's polls, so it acts only on the poll schedule.

## Sub-features

- An auth file opts in with `"keep_five_hour_window_rolling": true` (a JSON bool, or a string `strconv.ParseBool` accepts). `PATCH /credentials/fields` writes it, or edit the file by hand. Every other account is left alone.
- The Antigravity CLI login has no auth file and refuses field edits, so it opts in with `oauth.providers.antigravity.cli-login-keep-five-hour-window-rolling: true` in the config.
- A window is idle when it has `window_seconds` 18000, `used_percent` 0, and either no `resets_at` (Claude, and the CLI login's dropped 1970 reset) or a `resets_at` at least 5 hours minus 3 minutes after the reading (Antigravity moves it forward while idle). Weekly windows never count.
- A window starts on its second consecutive idle reading, once per idle stretch. A used, started, missing or failed reading ends the stretch. Opting in mid-stretch counts readings from the opt-in.
- The ping model is the first model the account lists that answers in text and counts against the window. Antigravity `gemini-*` windows take `gemini-*` models and `3p-*` windows take `claude-*` or `gpt-*` models. Claude and Codex `five-hour` windows take any model. Prefixed or aliased ids match on their upstream id. With no such model, or a failed listing, the log says so and nothing is sent.
- Auth files list the models the proxy registered for them (`GET /credentials/models`), and are started through the proxy's own executor, pinned to that account (`Manager.Execute` with `pinned_auth_id`). With the built-in catalogs that's `claude-haiku-4-5-20251001` for Claude and `gpt-6.3-astra` for Codex pro.
- The CLI login runs `agy --print OK --model <m> --print-timeout 60s --output-format json` from the home dir, then `agy conversations clean --yes <conversation_id>` only when that id is a UUID. Its models come from `agy models`, whose lines are `id<TAB>Display Name` under a `Fetching available models...` header.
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
# polls land at +30s, +5m30s, +10m30s and +15m30s
grep 'idle 5-hour window' "$RUN_DIR/auths/logs/main.log"
$P/api.sh GET '/credentials/models?name=antigravity-keep.json'
grep -v usage "$AGY_DIR/calls.log"
```

Proof:
- The PATCH answers `{"status":"ok"}` and the file holds `"keep_five_hour_window_rolling":true`.
- The keep file lists the stub's models, `claude-opus-5-5-high` first. On the second poll it logs `failed to start idle 5-hour window provider=antigravity model=claude-opus-5-5-high window=3p-5h error=status 404`: the ping went to the stub, which doesn't serve generation. The plain file, idle the same way, logs nothing.
- On the CLI login's second idle poll (its first reading lands after agy's first minute), the log shows `started idle 5-hour window provider=antigravity model=gemini-4-neon-high window=gemini-5h`, the first `gemini-` line of the fake's `agy models`. `calls.log` shows `models`, then `--print OK --model gemini-4-neon-high --print-timeout 60s --output-format json`, then `conversations clean --yes 0b9d3f8e-4c1a-4f5e-9a51-2f0c6d7e8a90`.
- The keep file doesn't start again on the third poll. The CLI login starts on the third poll, so showing it doesn't repeat takes a fourth poll at +15m30s.

## Gotchas

- Fake Antigravity accounts get their models from the stub's `fetchAvailableModels` answer, so they register only when launched with `ANTIGRAVITY_MODEL_ENDPOINT_URL` pointing at it. The stub answers generation with 404, so the keep file's start always fails. That still proves the opt-in, the idle detection, the model pick and the pinned dispatch. `TestPingPinnedAccountSendsEachPromptToThatAccountInItsOwnSession` in `sdk/cliproxy/service_idle_window_starter_test.go` proves that the ping lands on the pinned account.
- Stop the stub before `cleanup.sh`, which deletes `$STATE_DIR/stub` and its pid file.
- Claude and Codex usage endpoints can't be stubbed, so fake Claude and Codex accounts never read idle. `internal/quotahistory/idle_test.go` covers their shapes.
- Never drive this with the user's real agy. One real `--print` sends about 17.5k input tokens of agy's system prompt.
