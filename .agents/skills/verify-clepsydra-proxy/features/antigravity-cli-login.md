# Antigravity CLI login

While the Antigravity CLI (`agy`) on the proxy's machine is signed in, the proxy shows it as a quota-only Antigravity credential and reads its quota by running `agy usage --json`. The proxy never reads the CLI's token and never calls Google with it. Requests never run on it.

## Sub-features

- A loop runs `agy usage --json` once at startup and then every 60 seconds, from the user's home directory as its working directory. agy treats a `\\wsl.localhost` working directory as WSL and then can't find its Windows login, which is why the directory is fixed.
- The loop runs the `agy` on `PATH`. If there is none, it runs agy's default install, `~/.local/bin/agy` or `%LOCALAPPDATA%\agy\bin\agy.exe` on Windows, so a proxy started by systemd, launchd or a tray app still finds it. On Windows agy runs with `CREATE_NO_WINDOW`, so a proxy without a console doesn't flash a window every minute. Linux can't drive that part; `internal/auth/antigravity/cli_usage_windows.go` holds it.
- agy runs with `AGY_CLI_DISABLE_AUTO_UPDATE=true` in its environment. Without it, about every 15 minutes one of the polls makes agy start its background updater, which on Windows opens a visible console window for its own `agy --version` child that `CREATE_NO_WINDOW` doesn't reach. agy logs `Auto-update disabled via environment variable AGY_CLI_DISABLE_AUTO_UPDATE` for `true` and ignores `1`. The user's own agy runs still update.
- No `agy` at either place, or `Please sign in` on its stderr, removes `antigravity-cli` and the cached usage.
- Any other result adds `antigravity-cli` if it is missing, so a failing agy still shows up. A successful run caches the usage; a failed one caches the error. A reset time of `1970-01-01T00:00:00Z` (a window agy hasn't started) is dropped.
- The log line `antigravity cli login changed state` fires once per state change: `ready`, `failing` (with the error), `absent` or `disabled`.
- The credential lives only in memory. Nothing is written to the auth dir, and the watcher never sees it.
- `GET /credentials` lists it with `id`/`name` `antigravity-cli`, `label: "Antigravity CLI"`, `provider: antigravity`, `quota_only: true`, `login_source: "antigravity-cli"`, `runtime_only: true`, `source: "memory"` and `status: "active"`. It has no email and no `project_id`.
- `GET /antigravity-cli/usage` returns the cached usage: 200 with `groups` (`displayName`, `description`, `buckets` of `bucketId`, `displayName`, `window`, `remainingFraction`, `resetTime`) and `fetched_at`; 502 with `error` and `fetched_at` when the last run failed; 503 before the first read or after sign-out.
- Download, `DELETE /credentials`, `PATCH /credentials/status`, `PATCH /credentials/fields` and `POST /credentials/refresh` return 409. `POST /credentials/verify` also returns 409, with `auth_quota_only`. `POST /requests/api-call` with its `auth_index` returns 403.
- The auto-refresh loop never schedules it, so its status stays `active`.
- It registers no models, so `/v1/models` doesn't grow and a model request can't land on it. Every executor call goes through `sdk/cliproxy/auth/execution_guard.go`, which refuses quota-only credentials.
- `oauth.providers.antigravity.cli-login-quota: false` stops running agy and removes the credential at once on config reload, without running agy on the reload path.

## How to get to it (user POV)

- Sign in to the Antigravity CLI on the machine that runs the proxy (`agy`, then `agy usage` to check). The credential appears within a minute.
- The panel's Auth Files and Quota pages show it as "From Antigravity CLI", with quota from `GET /antigravity-cli/usage`.

## Driving it with a fake agy

`launch.sh` gives the proxy a `PATH` of `$AGY_DIR` and the system bin dirs, with an `agy` in `$AGY_DIR` that reports signed out, so the real CLI never runs. `fake-agy.sh [--signed-out|--fail|--idle] [--installed]` replaces it: with no flag it prints a two-group usage, including a 1970 reset. `--idle` makes `gemini-5h` 0% used with a 1970 reset, which [five-hour-windows.md](five-hour-windows.md) uses. It answers `--print` with a fixed conversation id, `conversations clean` with success, and `models` with `claude-opus-5-5-low` then `gemini-4-neon-high`. `--installed` puts the fake at `$HOME_DIR/.local/bin/agy`, the default install path, and removes the one on `PATH`. Every fake run appends its time, working directory, `AGY_CLI_DISABLE_AUTO_UPDATE` value and arguments to `calls.log` next to the fake: `$AGY_DIR/calls.log`, or `$HOME_DIR/.local/bin/calls.log` after `--installed`.

```bash
source /tmp/verify-clepsydra-proxy/session.env
$P/fake-agy.sh
# within 60 seconds
$P/api.sh GET /credentials
$P/api.sh GET /antigravity-cli/usage -w ' [%{http_code}]'
cat "$AGY_DIR/calls.log"
$P/api.sh GET '/credentials/download?name=antigravity-cli' -w ' [%{http_code}]'
$P/api.sh DELETE '/credentials?name=antigravity-cli' -w ' [%{http_code}]'
$P/api.sh PATCH /credentials/status -H 'Content-Type: application/json' -d '{"name":"antigravity-cli","disabled":true}' -w ' [%{http_code}]'
$P/api.sh PATCH /credentials/fields -H 'Content-Type: application/json' -d '{"name":"antigravity-cli","prefix":"x"}' -w ' [%{http_code}]'
$P/api.sh POST /credentials/verify -H 'Content-Type: application/json' -d '{"name":"antigravity-cli"}' -w ' [%{http_code}]'
$P/api.sh POST '/credentials/refresh?name=antigravity-cli' -w ' [%{http_code}]'
$P/api.sh POST /requests/api-call -H 'Content-Type: application/json' \
  -d '{"method":"POST","url":"https://cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary","auth_index":"<auth_index>"}' -w ' [%{http_code}]'
ls "$AUTH_DIR"
curl -s -H 'Authorization: Bearer verify-client-key' "$BASE/v1/models"
curl -s -H 'Authorization: Bearer verify-client-key' -H 'Content-Type: application/json' "$BASE/v1/chat/completions" \
  -d '{"model":"gemini-3-pro-high","messages":[{"role":"user","content":"hi"}]}'
$P/fake-agy.sh --fail         # usage answers 502 within 60 seconds, credential stays
$P/fake-agy.sh --signed-out   # credential gone and usage 503 within 60 seconds
$P/fake-agy.sh --installed    # agy only at the default install path: credential back within 60 seconds
cat "$HOME_DIR/.local/bin/calls.log"
grep 'cli login changed' "$RUN_DIR/auths/logs/main.log"
```

Proof:
- The list entry carries the fields above, with `status: "active"` a minute later.
- The usage response has both groups, and the `3p-weekly` bucket has no `resetTime`.
- `calls.log` shows the working directory `$HOME_DIR`, `AGY_CLI_DISABLE_AUTO_UPDATE=true`, and the arguments `usage --json`.
- All six mutations answer 409 and api-call answers 403.
- `$AUTH_DIR` holds no `antigravity-cli` file.
- `/v1/models` gains nothing from it: `{"data":[]}` when it is the only account. The chat request is a 400 `unknown provider for model`.
- After `--fail` the usage is a 502 whose `error` quotes agy's stderr, and the credential is still listed. After `--signed-out` the credential leaves the list and the log shows `failing` then `absent`.
- After `--installed` the credential is back with the usage at 200, `$AGY_DIR` holds no `agy`, `$HOME_DIR/.local/bin/calls.log` shows `AGY_CLI_DISABLE_AUTO_UPDATE=true usage --json`, and the log shows `ready`.

For the config key, add `providers: antigravity: cli-login-quota: false` under `oauth` in `$RUN_DIR/config.yaml`, then set it back to `true`. Proof is `state=disabled` in the log and the credential gone within seconds, then `state=ready` and the credential back within a minute of the key returning to `true`.

The credits fallback and pinned-auth refusals have no HTTP entry point. `sdk/cliproxy/auth/quota_only_test.go`, `execution_guard_test.go` and `execution_guard_source_test.go` cover them.

## Gotchas

- Edit the config in place (`python3 -c "open(p,'w').write(...)"`), not with `sed -i`. In one run a `sed -i` rename made the config watcher stop reloading until relaunch.
- On Windows `launch.sh` puts an `agy.cmd` shim next to the fake, because `exec.LookPath` only finds `PATHEXT` files there, and gives the proxy its own `USERPROFILE` and `LOCALAPPDATA` so it can't reach the user's `%LOCALAPPDATA%\agy\bin\agy.exe`. `calls.log` shows the working directory in Git Bash form. `fake-agy.sh --installed` writes a script where Windows wants `agy.exe`, so the default-install fallback is Linux-only to drive.
- Running the real `agy usage` against the user's own login needs the user's explicit approval each time. On WSL a Windows `agy.exe` launched from a `\\wsl.localhost` working directory reports signed out; `cd /mnt/c/Users/<user>` first.
