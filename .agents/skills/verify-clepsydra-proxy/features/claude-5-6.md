# Claude 5.6 models

`claude-opus-5-6` and `claude-sonnet-5-6` come from upstream CLIProxyAPI: the embedded and remote `models.json` list them, and the Claude executor shapes their requests. The fork adds nothing of its own.

## Sub-features

- With a Claude account loaded, `GET /v1/models` and `GET /v8/management/credentials/models?name=<file>` list both models.
- `POST /v1/messages` with either model reaches the Claude executor.
- `thinking.type` of `enabled` or `disabled` goes upstream as `adaptive` with an `output_config.effort`. `between_tools` goes upstream unchanged, and Anthropic documents it as a 400 on both models.
- A forced `tool_choice` goes upstream as `auto`, also when a Claude API key group names the model `anthropic/claude-opus-5-6`.

## How to get to it (user POV)

- Load a Claude OAuth credential or an `api-keys.claude` group and send a Messages request with either model ID.

## Driving it

`claude-stub.py <port> <request-log>` answers every POST with a non-streaming Messages reply and logs the path, `Anthropic-Beta` header and body as one JSON line each.

Send the OAuth request before adding the API key group. The group also registers the bare model IDs, so afterwards a bare ID can go to the stub instead of the OAuth account.

```bash
source /tmp/verify-clepsydra-proxy/session.env
send() { curl -s -m 60 -H 'Authorization: Bearer verify-client-key' -H 'Content-Type: application/json' -w '\n[http %{http_code}]\n' "$BASE/v1/messages" -d "$1"; }
M='"max_tokens":4096,"messages":[{"role":"user","content":"hi"}]'

$P/fake-claude.sh alpha
sleep 4
curl -s -H 'Authorization: Bearer verify-client-key' "$BASE/v1/models"
$P/api.sh GET '/credentials/models?name=claude-alpha.json'
send "{\"model\":\"claude-opus-5-6\",$M}"

python3 -I $P/claude-stub.py 18493 "$RUN_DIR/claude-stub.log" >/dev/null 2>&1 &
STUB=$!
cat >>"$RUN_DIR/config.yaml" <<'YAML'
api-keys:
  claude:
    - name: claude-stub
      prefix: "stub"
      base-url: "http://127.0.0.1:18493"
      models:
        - name: "claude-opus-5-6"
        - name: "claude-sonnet-5-6"
        - name: "anthropic/claude-opus-5-6"
          alias: "qualified-opus"
      keys:
        - api-key: "stub-key"
YAML
sleep 5
for model in stub/claude-opus-5-6 stub/claude-sonnet-5-6 stub/qualified-opus; do
  for thinking in '{"type":"adaptive"}' '{"type":"enabled","budget_tokens":2048}' '{"type":"disabled"}' '{"type":"between_tools"}'; do
    send "{\"model\":\"$model\",\"thinking\":$thinking,$M}"
  done
  send "{\"model\":\"$model\",\"tools\":[{\"name\":\"f\",\"input_schema\":{\"type\":\"object\"}}],\"tool_choice\":{\"type\":\"tool\",\"name\":\"f\"},$M}"
done
cat "$RUN_DIR/claude-stub.log"
kill $STUB
```

On Windows (Git Bash), run `python -I` and pass the log path through `cygpath -w`.

Proof:

- Both model lists include both models.
- The OAuth request fails with Anthropic's 401 for the fake token, never `400 unknown provider for model`.
- All 15 stub requests answer 200. In the log, `enabled` became `adaptive` with effort `medium`, `disabled` became `adaptive` with effort `low`, `between_tools` is unchanged, and `tool_choice` is `{"type":"auto"}`. The aliased model keeps its `anthropic/` prefix.

## Gotchas

- After the 401, the proxy tries to refresh the fake account and marks it unavailable, so a second OAuth request answers 503 `auth_unavailable`. Remove and rewrite the account to test the other model.
- The startup catalog refresh replaces the embedded catalog with the remote one. Both list the models.
