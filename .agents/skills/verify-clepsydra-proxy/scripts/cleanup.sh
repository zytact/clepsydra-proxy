#!/usr/bin/env bash
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
STATE_DIR="${VERIFY_STATE_DIR:-/tmp/verify-clepsydra-proxy}"
source "$HERE/platform.sh"
stop_isolated_proxy "$STATE_DIR"
rm -rf "$STATE_DIR/run" "$STATE_DIR/stub" "$STATE_DIR/agy" "$STATE_DIR/home" "$STATE_DIR/session.env" "$STATE_DIR/proxy.out"
echo "cleaned up"
