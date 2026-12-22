#!/bin/sh
# Line coverage of the gateway Lua code (gateway/lua/corvus/*.lua, gateway/redis/*.lua) by the
# unit tests in gateway/test/, measured with LuaCov. Works from any folder:
#
#   gateway/test/coverage.sh [minimum-percent]
#
# Needs luajit and LuaCov (`luarocks install luacov 0.16.0`). The JIT compiler is switched off
# (-joff) because the line hooks LuaCov counts with do not fire in compiled traces.
# Prints the per-file table and fails when a test fails or the total is below the minimum
# (default 80). Shipped files that no test loads count as not covered.
set -eu

if [ "$#" -gt 1 ]; then
  echo "Usage: $0 [minimum-percent]" >&2
  exit 1
fi
min="${1:-80}"
if ! awk -v m="$min" 'BEGIN { exit !(m ~ /^[0-9]+(\.[0-9]+)?$/ && m + 0 >= 0 && m + 0 <= 100) }'; then
  echo "Usage: $0 [minimum-percent] (must be a number from 0 to 100)" >&2
  exit 1
fi

cd "$(dirname "$0")/../.." || exit 1

if ! command -v luajit >/dev/null 2>&1; then
  echo "luajit is required to measure gateway coverage. Install it with:" >&2
  echo "  apt install luajit   # Debian / Ubuntu" >&2
  echo "  brew install luajit  # macOS" >&2
  echo "  apk add luajit       # Alpine" >&2
  exit 1
fi

if ! luajit -e "require('luacov')" >/dev/null 2>&1; then
  echo "LuaCov is required to measure gateway coverage. Install it with:" >&2
  echo "  luarocks install luacov 0.16.0" >&2
  exit 1
fi

conf=gateway/test/.luacov
LUACOV_DIR=$(mktemp -d)
export LUACOV_DIR
trap 'rm -rf "$LUACOV_DIR"' EXIT
report="$LUACOV_DIR/luacov.report.out"

for f in gateway/test/*_test.lua; do
  luajit -joff -e "require('luacov.runner')('$conf')" "$f" >/dev/null || { echo "FAILED: $f" >&2; exit 1; }
done
luajit -e "require('luacov.runner').load_config('$conf'); require('luacov.reporter').report()" >/dev/null

summary() { awk '/^Summary$/ { s = 1 } s { print }' "$report"; }
summary

# A shipped file that is missing from the report was not loaded by any test: its lines
# with code (not blank, not comment-only; an upper bound) count as missed.
missed_extra=0
for f in gateway/lua/corvus/*.lua gateway/redis/*.lua; do
  if ! grep -q "^$f " "$report"; then
    n=$(grep -c -v -E '^[[:space:]]*(--.*)?$' "$f")
    echo "not loaded by any test: $f ($n lines counted as missed)"
    missed_extra=$((missed_extra + n))
  fi
done

total=$(awk -v extra="$missed_extra" '$1 == "Total" { printf "%.1f", 100 * $2 / ($2 + $3 + extra) }' "$report")
echo "gateway Lua line coverage: ${total}% (minimum ${min}%)"
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
  {
    echo "### Gateway Lua line coverage: ${total}% (minimum ${min}%)"
    echo
    echo '```'
    summary
    echo '```'
  } >> "$GITHUB_STEP_SUMMARY"
fi
awk -v t="$total" -v m="$min" 'BEGIN { exit !(t >= m) }' || { echo "below the minimum of ${min}%" >&2; exit 1; }
