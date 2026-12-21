# Claude 5.6 models

The proxy supplements the loaded Claude model catalog with `claude-opus-5-6` and `claude-sonnet-5-6` whenever the embedded or remote `models.json` does not yet list them, and yields automatically once upstream includes them.

## Sub-features

- With a Claude account loaded, `GET /v1/models` and `GET /v8/management/credentials/models?name=<file>` list both `claude-opus-5-6` and `claude-sonnet-5-6` (1M context, 128K max output, adaptive-only thinking levels `low` through `max`).
- Both models survive an on-demand or startup catalog refresh (`POST /v8/management/models/refresh`) even when the remote catalog does not include them yet.
- `POST /v1/messages` with `model: "claude-opus-5-6"` or `"claude-sonnet-5-6"` routes to the Claude executor instead of returning `400 unknown provider for model`.
- Executor-level thinking normalization (`disabled`, `between_tools`, manual `enabled` budgets -> adaptive), preserved thinking `block_binding`, per-turn effort/timing betas, and forced `tool_choice` downgrade are covered by unit tests in `internal/thinking/claude_56_test.go`, `internal/runtime/executor/claude_56_test.go`, and `internal/runtime/executor/helps/claude_tool_choice_test.go`.

## How to get to it (user POV)

- Load any Claude OAuth credential and select `claude-opus-5-6` or `claude-sonnet-5-6` from `/v1/models` or send a Messages API request with either model ID.

## Driving it with api.sh

```bash
source /tmp/verify-clepsydra-proxy/session.env
$P/fake-claude.sh alpha
sleep 2
curl -s -H 'Authorization: Bearer verify-client-key' "$BASE/v1/models"
$P/api.sh GET '/credentials/models?name=claude-alpha.json'
curl -s -H 'Authorization: Bearer verify-client-key' -H 'Content-Type: application/json' \
  -w '\n[http %{http_code}]\n' "$BASE/v1/messages" \
  -d '{"model":"claude-opus-5-6","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}'
curl -s -H 'Authorization: Bearer verify-client-key' -H 'Content-Type: application/json' \
  -w '\n[http %{http_code}]\n' "$BASE/v1/messages" \
  -d '{"model":"claude-sonnet-5-6","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}'
```

Proof:

- `/v1/models` and `/v8/management/credentials/models?name=claude-alpha.json` both include `claude-opus-5-6` and `claude-sonnet-5-6`, even after startup remote catalog refresh completes.
- Both `POST /v1/messages` calls reach the Claude executor and fail upstream authentication with the fake token (401/auth error, never `400 unknown provider for model`).

## Gotchas

- Fake Claude tokens are rejected by Anthropic with 401 when a Messages request reaches the Claude executor. A 401 from Anthropic (not `unknown provider for model`) is the expected live proof of routing without touching real accounts.
