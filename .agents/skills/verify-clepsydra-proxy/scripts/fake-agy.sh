#!/usr/bin/env bash
set -euo pipefail
STATE_DIR="${VERIFY_STATE_DIR:-/tmp/verify-clepsydra-proxy}"
source "$STATE_DIR/session.env"
target_dir="$AGY_DIR"
body='cat <<'"'"'JSON'"'"'
{"conversation_id":"","status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"name":"Gemini Models","description":"Models within this group: Gemini 4 Neon","buckets":[{"id":"gemini-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0.78,"reset_time":"2030-01-01T00:00:00Z"},{"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":0.98,"reset_time":"2030-01-01T00:00:00Z"}]},{"name":"Claude and GPT models","buckets":[{"id":"3p-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"}]}]}}}
JSON'
for flag in "$@"; do
  case "$flag" in
    --signed-out) body='echo "Error: Please sign in to view account usage. Launch the CLI without arguments to sign in." >&2; exit 1' ;;
    --fail) body='echo "Error: quota service unavailable" >&2; exit 1' ;;
    --installed) target_dir="$HOME_DIR/.local/bin" ;;
    *) echo "unknown flag $flag" >&2; exit 2 ;;
  esac
done
mkdir -p "$target_dir"
next="$target_dir/agy.next"
printf '#!/usr/bin/env bash\necho "$(date -u +%%FT%%TZ) $PWD AGY_CLI_DISABLE_AUTO_UPDATE=${AGY_CLI_DISABLE_AUTO_UPDATE-} $*" >>"$(dirname "$0")/calls.log"\n%s\n' "$body" >"$next"
chmod +x "$next"
mv "$next" "$target_dir/agy"
[ "$target_dir" = "$AGY_DIR" ] || rm -f "$AGY_DIR/agy"
echo "$target_dir/agy"
