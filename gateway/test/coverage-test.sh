#!/bin/sh
# Regression tests for gateway/test/coverage.sh without requiring luajit or LuaCov:
# stubs first in PATH simulate missing luajit, missing LuaCov, failing tests, and
# running from different working directories.
set -u

repo_root="$(cd "$(dirname "$0")/../.." && pwd)"
script="$repo_root/gateway/test/coverage.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0

# Minimal PATH containing standard utilities needed by coverage.sh, without luajit.
mkdir -p "$work/nolua"
for cmd in sh awk dirname grep mktemp rm; do
  p=$(command -v "$cmd") || { echo "missing required tool: $cmd" >&2; exit 1; }
  ln -s "$p" "$work/nolua/$cmd"
done

mkdir -p "$work/bin"
stub_luajit() {
  printf '#!/bin/sh\n%s\n' "$1" > "$work/bin/luajit"
  chmod +x "$work/bin/luajit"
}

# expect <exit> <cwd> <path> <desc> <arg...> -- [+must-contain | -must-not-contain]...
expect_run() {
  want=$1
  run_dir=$2
  run_path=$3
  desc=$4
  shift 4
  args=""
  while [ "$#" -gt 0 ] && [ "$1" != "--" ]; do
    args="$args $1"
    shift
  done
  [ "${1:-}" = "--" ] && shift

  # shellcheck disable=SC2086 # args holds 0..2 simple tokens for coverage.sh
  out=$(cd "$run_dir" && PATH="$run_path" sh "$script" $args 2>&1)
  rc=$?
  ok=1
  [ "$rc" -eq "$want" ] || ok=0
  for text in "$@"; do
    case "$text" in
      +*) case "$out" in *"${text#+}"*) ;; *) ok=0 ;; esac ;;
      -*) case "$out" in *"${text#-}"*) ok=0 ;; esac ;;
    esac
  done
  if [ "$ok" -eq 1 ]; then
    echo "ok: $desc"
  else
    echo "FAIL: $desc (exit $rc, want $want)"
    printf '%s\n' "$out" | sed 's/^/    /'
    failures=$((failures + 1))
  fi
}

# 1. Invalid minimum percentages
expect_run 1 "$repo_root" "$work/nolua" "non-numeric minimum is rejected" abc -- "+Usage:" "-FAILED:"
expect_run 1 "$repo_root" "$work/nolua" "negative minimum is rejected" -5 -- "+Usage:" "-FAILED:"
expect_run 1 "$repo_root" "$work/nolua" "minimum over 100 is rejected" 101 -- "+Usage:" "-FAILED:"

# 2. Missing luajit
expect_run 1 "$repo_root" "$work/nolua" "missing luajit prints install hint" -- "+luajit is required" "+brew install luajit" "-FAILED:"

# 3. Missing LuaCov
stub_luajit 'exit 1'
expect_run 1 "$repo_root" "$work/bin:$work/nolua" "missing LuaCov prints install command" -- "+LuaCov" "+luarocks install luacov 0.16.0" "-FAILED:"

# 4. Real failing test is still reported as FAILED: <file>
stub_luajit 'case "$*" in *luacov.runner*) exit 1 ;; *luacov*) exit 0 ;; *) exit 1 ;; esac'
expect_run 1 "$repo_root" "$work/bin:$work/nolua" "failing test reports FAILED: <file>" -- "+FAILED: gateway/test/"

# 5. Works identically from repo root, gateway/, and gateway/test/
stub_luajit 'case "$*" in
  *luacov.reporter*)
    {
      echo "Summary"
      echo "File Hits Missed Coverage"
      for f in gateway/lua/corvus/*.lua gateway/redis/*.lua; do
        echo "$f 10 0 100.00%"
      done
      echo "Total 100 0 100.00%"
    } > "$LUACOV_DIR/luacov.report.out"
    exit 0
    ;;
  *) exit 0 ;;
esac'
expect_run 0 "$repo_root" "$work/bin:$work/nolua" "runs from repo root" 80 -- "+gateway Lua line coverage: 100.0% (minimum 80%)"
expect_run 0 "$repo_root/gateway" "$work/bin:$work/nolua" "runs from gateway/" 80 -- "+gateway Lua line coverage: 100.0% (minimum 80%)"
expect_run 0 "$repo_root/gateway/test" "$work/bin:$work/nolua" "runs from gateway/test/" 80 -- "+gateway Lua line coverage: 100.0% (minimum 80%)"

if [ "$failures" -gt 0 ]; then
  echo "$failures test(s) failed" >&2
  exit 1
fi
echo "all coverage.sh tests passed"
