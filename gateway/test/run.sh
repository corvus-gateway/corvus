#!/bin/sh
# Run every gateway Lua unit test, or the files named on the command line.
# Works from any folder, and keeps going after a failure so one run shows every
# file that needs fixing.
#
#   gateway/test/run.sh [FILE ...]
set -eu
caller_pwd=$(pwd)
cd "$(dirname "$0")/../.." || exit 1

if ! command -v luajit >/dev/null 2>&1; then
  echo "luajit is required to run the gateway tests. Install it with:" >&2
  echo "  apt install luajit   # Debian / Ubuntu" >&2
  echo "  brew install luajit  # macOS" >&2
  echo "  apk add luajit       # Alpine" >&2
  exit 1
fi

# A named file is resolved against the caller's folder before we cd to the
# repository root. Without arguments, every test file is run.
if [ "$#" -gt 0 ]; then
  files=
  for arg in "$@"; do
    case "$arg" in
      /*) files="$files $arg" ;;
      *)  files="$files $caller_pwd/$arg" ;;
    esac
  done
else
  files="gateway/test/"*_test.lua
fi

failed=
count=0
for f in $files; do
  count=$((count + 1))
  if [ -n "${caller_pwd:-}" ]; then rel=${f#"$caller_pwd"/}; else rel=$f; fi
  if ! luajit "$f" >/dev/null; then
    echo "FAILED: $rel" >&2
    failed="$failed $rel"
  fi
done

if [ -n "$failed" ]; then
  echo >&2
  echo "Failed files:" >&2
  for f in $failed; do
    echo "  $f" >&2
  done
  n=$(set -- $failed; echo $#)
  echo "$n of $count test files failed"
  exit 1
fi
echo "$count test files passed"
