# Quota history

The background recorder that reads every enabled Claude, Codex and Antigravity account's usage windows on a timer and keeps a JSON line per account per poll on disk.

## Sub-features

- The recorder starts 30 seconds after the proxy and polls every 5 minutes.
- Each poll appends one JSON line per enabled Claude, Codex or Antigravity account to `quota-history/<UTC date>.jsonl`, in the folder that holds the config file.
- A failed poll stores the reason in `error` and no windows, so a rejected or expired token still leaves a reading.
- Disabled accounts are skipped, and so is every other provider.
- Antigravity readings come from a POST to `/v1internal:retrieveUserQuotaSummary` with `{"project": <project_id>}` (or `{}` without one). There is one window per enabled bucket: `id` is the `bucketId`, `window_seconds` is 18000 for `5h` and 604800 for `weekly`, and `scope` is `model`. Disabled buckets are dropped.
- The Antigravity CLI login (`login_source: "antigravity-cli"`) never calls Google. Its reading takes the windows from the proxy's latest `agy usage` result, or stores that run's error, or `antigravity cli usage has not been read` before the first run. [antigravity-cli-login.md](antigravity-cli-login.md) drives it with `fake-agy.sh`; its first reading lands on the first poll after the credential appears.
- Antigravity tries the daily host, then prod, unless an administrator endpoint is set, which is then the only host. That endpoint comes from the credential's `base_url` attribute (set by config, never by the auth file) or from `ANTIGRAVITY_MODEL_ENDPOINT_URL`. A `base_url` inside the auth file's JSON is ignored, as it is for requests, so a credential file can't send its token elsewhere. A 401 or 403 from any host stops the fallback and is the error stored. Otherwise, when every host fails, the first host's error is stored.
- Day files older than 21 days are pruned.
- `GET /v8/management/quota/history?since=<RFC 3339 time>` returns `interval_seconds`, `since` and `readings` oldest first, defaulting to the last 15 days.

## How to get to it (user POV)

- The panel's Pool Quota page reads `GET /v8/management/quota/history` and draws its graphs from the readings.
- The JSONL files are the durable copy, so the graphs survive a restart.

## Driving it with api.sh

```bash
$P/fake-claude.sh alpha
$P/fake-claude.sh beta --expired
# the first poll is 30 seconds after launch
$P/api.sh GET /quota/history
ls /tmp/verify-clepsydra-proxy/run/quota-history/
$P/api.sh GET '/quota/history?since=yesterday'
```

Proof: the response has `interval_seconds: 300`; alpha has `error: "usage request returned status 401"` and beta has `error: "access token expired"`, each with `at`, `auth_id` and `auth_index`; the JSONL file under `run/quota-history/` holds the same lines; `since=yesterday` answers 400 `since must be an RFC 3339 time`.

Disabling an account needs the next poll to show the skip:

```bash
python3 - <<'PY'
import json; p='/tmp/verify-clepsydra-proxy/run/auths/claude-alpha.json'
d=json.load(open(p)); d['disabled']=True; json.dump(d, open(p,'w'))
PY
# wait for the next 5-minute poll, then
$P/api.sh GET /quota/history
```

Proof: no reading for `claude-alpha.json` after the poll that follows the edit. `/credentials` shows the file as `disabled` immediately, but the recorder only acts on its own schedule.

## Driving Antigravity with a local stub

`quota-stub.py <port> [status] [request-log]` answers `retrieveUserQuotaSummary`, and the model probe `fetchAvailableModels` with `claude-opus-5-5-high` and `gemini-4-neon-xhigh`, returning 404 without logging for any other path. It returns four enabled buckets and one disabled one, or with the given error status, and logs each request's path, body and user agent. `fake-antigravity.sh <name> [--expired] [--base-url URL]` writes a fake Antigravity account with `project_id: fake-project-<name>`; `--base-url` goes into the file's JSON, which the proxy ignores. Launch with `ANTIGRAVITY_MODEL_ENDPOINT_URL` pointing at the stub so every Antigravity account reads from it, and write the accounts within 30 seconds of launch to catch the first poll.

```bash
STATE_DIR=${VERIFY_STATE_DIR:-/tmp/verify-clepsydra-proxy}
$P/cleanup.sh
mkdir -p "$STATE_DIR/stub"
(setsid python3 -I $P/quota-stub.py 18491 200 "$STATE_DIR/stub/ok.log" >/dev/null 2>&1 & echo $! >"$STATE_DIR/stub/ok.pid")
(setsid python3 -I $P/quota-stub.py 18492 401 "$STATE_DIR/stub/denied.log" >/dev/null 2>&1 & echo $! >"$STATE_DIR/stub/denied.pid")
ANTIGRAVITY_MODEL_ENDPOINT_URL=http://127.0.0.1:18491 $P/launch.sh
$P/fake-antigravity.sh ok
$P/fake-antigravity.sh denied --base-url http://127.0.0.1:18492
# after the next poll
$P/api.sh GET /quota/history
cat "$STATE_DIR/stub/"*.log
kill "$(cat "$STATE_DIR/stub/ok.pid")" "$(cat "$STATE_DIR/stub/denied.pid")"   # before cleanup.sh, which removes $STATE_DIR/stub
```

On Windows (Git Bash) there is no `setsid`: start each stub with `python -I $P/quota-stub.py 18491 200 "$(cygpath -w "$STATE_DIR/stub/ok.log") ... & cat /proc/$!/winpid >"$STATE_DIR/stub/ok.pid"`, and stop it with `taskkill //PID "$(cat "$STATE_DIR/stub/ok.pid")" //T //F`.

Proof:
- `antigravity-ok.json` has windows `gemini-5h` (used 25, 18000s), `gemini-weekly` (10, 604800s), `3p-5h` (0) and `3p-weekly` (50), all with scope `model` and no `3p-disabled`.
- `antigravity-denied.json` gets the same windows from the 18491 stub, and the 18492 stub's log stays empty: the `base_url` in its file never redirects the poll.
- Each stub log line has body `{"project":"fake-project-<name>"}` and an `antigravity/hub/...` user agent.

The prod fallback after a daily 5xx or an unreadable 200 can't be driven live, because the public hosts can't be stubbed. `internal/quotahistory/recorder_test.go` covers it.

## Gotchas

- Fake tokens are rejected by Anthropic and Google, so a healthy fake account with no stub still stores an error reading with no windows. That is the expected result, not a failure.
- There is no on-demand poll endpoint. The first poll is at +30s, then every 5 minutes, so anything that waits on a poll costs minutes.
- The recorder reads the account's current access token and never refreshes it. An expired token is recorded as `access token expired` and the refresh loop handles the account separately.
- Files live next to the config file, not in the auth dir: `/tmp/verify-clepsydra-proxy/run/quota-history/` for the isolated instance.
- `since` older than the 21-day retention is clamped to the retention cutoff, and a malformed value is a 400 rather than a default.
- `launch.sh` logs `quota history recorder started (interval=5m0s, dir=...)` at startup, which proves the recorder is running before any poll lands.
