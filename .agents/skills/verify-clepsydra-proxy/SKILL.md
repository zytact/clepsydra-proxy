---
name: verify-clepsydra-proxy
description: Build and run an isolated Clepsydra proxy (this repo, a CLIProxyAPI fork) on its own port, config and auth dir, then drive its Management API with curl and read its logs. Use to prove a change to the proxy's routes, background loops or token refresh, without touching the user's real proxies or accounts.
---

# Verify clepsydra-proxy

The proxy is a Go HTTP server. Verification builds this checkout, runs it on `127.0.0.1:18317` with a generated config, an empty auth dir and its own random management key, and drives `/v8/management/*` with curl.

**Never point this at the user's real accounts.** Do not copy files from `~/.cli-proxy-api` or `/mnt/c/Users/*/.cli-proxy-api`: two proxies refreshing the same OAuth tokens break both. Use `fake-claude.sh` for accounts. Its tokens are placeholders, so upstream rejects every call, which is enough to drive refresh and polling paths for real.

`launch.sh` runs the proxy with `HOME` set to `$STATE_DIR/home` and a `PATH` of only `$STATE_DIR/agy` and the system bin dirs. `$STATE_DIR/agy` holds an `agy` that reports signed out, so the Antigravity CLI loop never runs the user's real `agy`, which lives in `~/.local/bin` or under `/mnt/c`. `fake-agy.sh` swaps in one that reports usage, an idle 5-hour window, or fails. [features/antigravity-cli-login.md](features/antigravity-cli-login.md) has the details.

The user's live proxies run released binaries; `~/dotfiles/AGENTS.md` says where they run and how they are reached. Swapping their binary needs the user's explicit approval each time. Read-only calls to them use the user's management key; a proxy bans an address after five wrong keys, so never guess one.

All commands run from the repo root. `$P` is `.agents/skills/verify-clepsydra-proxy/scripts`.

## Launch

```bash
P=.agents/skills/verify-clepsydra-proxy/scripts
$P/launch.sh
```

It runs `go build ./cmd/server`, writes `/tmp/verify-clepsydra-proxy/run/config.yaml`, starts the binary with that config, and waits until `GET /v8/management/config` answers 200. Ready when it prints `ready: http://127.0.0.1:18317 ...`. `VERIFY_PORT` and `VERIFY_STATE_DIR` override the port and state dir, so two runs can coexist. It refuses to start while `session.env` exists.

Run it directly, not through a pipe such as `| tail`: the pipe stays open after the script returns and the shell hangs.

On Windows, run the scripts from Git Bash, never WSL, with Go on `PATH` (`export PATH="/c/Program Files/Go/bin:$PATH"` if the shell predates the Go install). `platform.sh` builds `cli-proxy-api.exe`, starts it without `setsid`, records its Windows PID, and `cleanup.sh` stops it with `taskkill /T`. Git Bash's `/tmp` is `%TEMP%`.

## Doctor

```bash
source /tmp/verify-clepsydra-proxy/session.env && echo "$BASE"
$P/api.sh GET /config | head -c 200
head -3 /tmp/verify-clepsydra-proxy/proxy.out
```

Healthy: a base URL, a JSON config whose `server.port` is 18317, and the startup lines `CLIProxyAPI Version: dev` and `API server started successfully on: 127.0.0.1:18317`.

## Drive

`api.sh <METHOD> <path under /v8/management> [curl args...]` calls the instance with its own key. `fake-claude.sh <name> [--expired] [--offline]` writes a fake Claude account: `--expired` sets the access token to have expired an hour ago, and `--offline` routes the account through a closed local port so every upstream dial fails, as it does before DNS is up.

`fake-antigravity.sh <name> [--expired] [--base-url URL]` writes a fake Antigravity account. `quota-stub.py <port> [status] [request-log]` is a local stand-in for Google's quota endpoint, and an account whose `base_url` points at it gets real quota windows. [features/quota-history.md](features/quota-history.md) shows both.

```bash
$P/api.sh GET /credentials                      # accounts the instance holds
$P/fake-claude.sh alpha                          # fake Claude account, token valid for 8 hours
$P/fake-claude.sh beta --expired                 # expired token: the refresh loop picks it up at once
$P/fake-claude.sh gamma --expired --offline      # every upstream dial fails, as before DNS is up
rm /tmp/verify-clepsydra-proxy/run/auths/claude-gamma.json   # the watcher drops the account
```

`claude-stub.py <port> <request-log>` is a local stand-in for the Claude Messages API that logs what the proxy sends upstream. [features/claude-5-6.md](features/claude-5-6.md) shows it.

The watcher picks up auth file changes within a second. Logs:

- `/tmp/verify-clepsydra-proxy/run/auths/logs/main.log`: the structured log, with refresh attempts and background loops.
- `/tmp/verify-clepsydra-proxy/proxy.out`: stdout and stderr, including startup.
- `/tmp/verify-clepsydra-proxy/run/`: files the instance writes next to its config.

The feature map in [features/README.md](features/README.md) lists every feature, its entry points and its proof.

## Evidence

```bash
EVIDENCE=~/.cache/verify-clepsydra-proxy/evidence/<branch-or-task>
mkdir -p "$EVIDENCE"
```

- Save the exact responses (`$P/api.sh ... > "$EVIDENCE/<name>.json"`) and the log lines that show the behavior (`grep ... main.log > "$EVIDENCE/<name>.log"`), with timestamps.
- Prove timing with timestamps from the log, not with sleeps in the script.
- Prove side effects on disk by listing the files the instance wrote under `run/`.
- Fake accounts carry `@example.invalid` addresses, so this evidence is safe to attach to a PR.

## Cleanup

```bash
.agents/skills/verify-clepsydra-proxy/scripts/cleanup.sh
```

It kills the process group `launch.sh` recorded and removes `run/`, `agy/`, `home/`, `session.env` and `proxy.out`, so no fake agy carries over into the next run. The built binary in `bin/` stays for the next run, and evidence under `~/.cache/verify-clepsydra-proxy/evidence/` stays.

## Machines

Proven on Windows 11 (Git Bash, Go 1.27). The Linux route predates `platform.sh` and has not been re-run since its start and stop moved there.
