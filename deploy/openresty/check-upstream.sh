#!/bin/sh
# Compares the versions pinned in build.sh with the newest upstream releases (same branch:
# OpenSSL stays on the 3.5 LTS line). Uses only `git ls-remote` (no API tokens).
#
# Prints one line per component:
#   ok <name> <pinned>               the pinned version is the newest upstream release
#   !! <name> <pinned> -> <latest>   a newer upstream release exists
#   ?  <name> <pinned> (<reason>)    the newest upstream release could not be determined
#
# Exit status, the contract .github/workflows/security.yml relies on:
#   0  every component is up to date
#   1  at least one update is available; lookups that failed in the same run are listed as
#      well, but they never hide a confirmed update
#   2  no update was found, but at least one lookup failed, so the result is incomplete
# Any other status means the script itself failed, for example 3 when build.sh cannot be read.
set -eu
here=$(dirname "$0")
# a missing or renamed repository must fail the lookup instead of waiting for credentials
GIT_TERMINAL_PROMPT=0
export GIT_TERMINAL_PROMPT

if [ ! -r "$here/build.sh" ]; then
  echo "check-upstream: cannot read $here/build.sh" >&2
  exit 3
fi

pinned() { sed -n "s/^$1=//p" "$here/build.sh"; }

# latest <repo> <tag-prefix> <version-regex>: prints the newest matching version, or the reason
# the lookup failed (with a nonzero status).
latest() {
  if ! tags=$(git ls-remote --tags --refs "https://github.com/$1" 2>/dev/null); then
    echo "lookup failed"
    return 1
  fi
  version=$(printf '%s\n' "$tags" | sed -n "s#.*refs/tags/$2##p" | grep -E "^$3\$" | sort -V | tail -1)
  if [ -z "$version" ]; then
    echo "no matching tags"
    return 1
  fi
  echo "$version"
}

updates=0
failures=0
check() { # name pinned-variable repo tag-prefix version-regex
  have=$(pinned "$2")
  if [ -z "$have" ]; then
    echo "?  $1 ($2 not found in build.sh)"
    failures=$((failures + 1))
  elif ! want=$(latest "$3" "$4" "$5"); then
    echo "?  $1 $have ($want)"
    failures=$((failures + 1))
  elif [ "$have" = "$want" ]; then
    echo "ok $1 $have"
  else
    echo "!! $1 $have -> $want"
    updates=$((updates + 1))
  fi
}

check openresty OPENRESTY_VERSION openresty/openresty v '[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+'
check openssl   OPENSSL_VERSION   openssl/openssl openssl- '3\.5\.[0-9]+'
check pcre2     PCRE2_VERSION     PCRE2Project/pcre2 pcre2- '10\.[0-9]+'
check zlib      ZLIB_VERSION      madler/zlib v '1\.[0-9]+(\.[0-9]+)*'

if [ "$updates" -gt 0 ]; then exit 1; fi
if [ "$failures" -gt 0 ]; then exit 2; fi
exit 0
