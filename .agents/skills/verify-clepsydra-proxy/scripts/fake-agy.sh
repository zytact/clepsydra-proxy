#!/usr/bin/env bash
set -euo pipefail
STATE_DIR="${VERIFY_STATE_DIR:-/tmp/verify-clepsydra-proxy}"
source "$STATE_DIR/session.env"
target_dir="$AGY_DIR"
gemini_5h='"remaining_fraction":0.98,"reset_time":"2030-01-01T00:00:00Z"'
for flag in "$@"; do
  [ "$flag" = --idle ] && gemini_5h='"remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"'
done
body='case "$1" in
  --print) echo '"'"'{"conversation_id":"0b9d3f8e-4c1a-4f5e-9a51-2f0c6d7e8a90","status":"SUCCESS","response":"OK"}'"'"' ;;
  conversations) echo "Deleted 1 conversation(s)" ;;
  models) printf '"'"'Fetching available models...\nclaude-opus-5-5-low\tClaude Opus 5.5 (Low)\ngemini-4-neon-high\tGemini 4 Neon (High)\n'"'"' ;;
  *) cat <<'"'"'JSON'"'"'
{"conversation_id":"","status":"SUCCESS","command":{"name":"usage","data":{"groups":[{"name":"Gemini Models","description":"Models within this group: Gemini 4 Neon","buckets":[{"id":"gemini-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0.78,"reset_time":"2030-01-01T00:00:00Z"},{"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h",'"$gemini_5h"'}]},{"name":"Claude and GPT models","buckets":[{"id":"3p-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"}]}]}}}
JSON
  ;;
esac'
for flag in "$@"; do
  case "$flag" in
    --signed-out) body='echo "Error: Please sign in to view account usage. Launch the CLI without arguments to sign in." >&2; exit 1' ;;
    --fail) body='echo "Error: quota service unavailable" >&2; exit 1' ;;
    --installed) target_dir="$HOME_DIR/.local/bin" ;;
    --idle) ;;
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
