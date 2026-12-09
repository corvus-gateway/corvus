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
if [ "$#" -eq 0 ]; then
  set -- gateway/test/*_test.lua
else
  for arg do
    shift
    case "$arg" in
      /*) set -- "$@" "$arg" ;;
      *) set -- "$@" "$caller_pwd/$arg" ;;
    esac
  done
fi

count=$#
failed=0
for f do
  if ! luajit "$f" >/dev/null; then
    echo "FAILED: ${f#"$caller_pwd"/}" >&2
    failed=$((failed + 1))
  fi
done

if [ "$failed" -gt 0 ]; then
  echo "$failed of $count test files failed" >&2
  exit 1
fi
if [ "$count" -eq 1 ]; then echo "1 test file passed"; else echo "$count test files passed"; fi
