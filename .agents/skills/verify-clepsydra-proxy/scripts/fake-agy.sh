#!/usr/bin/env bash
set -euo pipefail
STATE_DIR="${VERIFY_STATE_DIR:-/tmp/verify-clepsydra-proxy}"
source "$STATE_DIR/session.env"
file="$AGY_DIR/agy"
mkdir -p "$AGY_DIR"
case "${1:-}" in
  "")
    cat >"$file" <<'SH'
#!/usr/bin/env bash
echo "$(date -u +%FT%TZ) $PWD $*" >>"$(dirname "$0")/calls.log"
cat <<'JSON'
{"conversation_id":"","status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"name":"Gemini Models","description":"Models within this group: Gemini 4 Neon","buckets":[{"id":"gemini-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0.78,"reset_time":"2030-01-01T00:00:00Z"},{"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":0.98,"reset_time":"2030-01-01T00:00:00Z"}]},{"name":"Claude and GPT models","buckets":[{"id":"3p-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"}]}]}}}
JSON
SH
    ;;
  --signed-out)
    cat >"$file" <<'SH'
#!/usr/bin/env bash
echo "$(date -u +%FT%TZ) $PWD $*" >>"$(dirname "$0")/calls.log"
echo "Error: Please sign in to view account usage. Launch the CLI without arguments to sign in." >&2
exit 1
SH
    ;;
  --fail)
    cat >"$file" <<'SH'
#!/usr/bin/env bash
echo "$(date -u +%FT%TZ) $PWD $*" >>"$(dirname "$0")/calls.log"
echo "Error: quota service unavailable" >&2
exit 1
SH
    ;;
  *) echo "unknown flag $1" >&2; exit 2 ;;
esac
chmod +x "$file"
echo "$file"
