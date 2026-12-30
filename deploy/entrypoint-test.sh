#!/bin/sh
# Regression tests for the PUID/PGID checks in entrypoint.sh, without root or Docker: stubs
# first in PATH make `id -u` report root, and `chown`, `setpriv` and `su-exec` only print their
# arguments, so nothing changes owner and corvus-control is never started. The work directory is
# removed on exit.
set -u

script="$(cd "$(dirname "$0")" && pwd)/entrypoint.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0

mkdir -p "$work/bin"
stub() { # stub <name> <body>
  printf '#!/bin/sh\n%s\n' "$2" > "$work/bin/$1"
  chmod +x "$work/bin/$1"
}
# The stub bodies are written out literally on purpose: they expand when the stub runs.
# shellcheck disable=SC2016
stub id 'case "$1" in -u) echo "${FAKE_UID:-0}";; -g) echo "${FAKE_GID:-0}";; esac'
# shellcheck disable=SC2016
stub stat 'echo "${FAKE_OWNER:-10:10}"'
# shellcheck disable=SC2016
stub find '[ -z "${FAKE_FIND:-}" ] || echo "$FAKE_FIND"'
# shellcheck disable=SC2016
stub chown 'echo "chown $*"
if [ -n "${CHOWN_FAIL:-}" ]; then
  echo "chown: changing ownership: Operation not permitted" >&2
  exit 1
fi'
# Which of the two drops privileges depends on the capabilities in /proc/self/status; both stubs
# print the same "drop <uid>:<gid>" line.
# shellcheck disable=SC2016
stub setpriv 'for a; do case "$a" in --reuid=*) u=${a#*=} ;; --regid=*) g=${a#*=} ;; esac; done
echo "drop $u:$g (setpriv)"'
# shellcheck disable=SC2016
stub su-exec 'echo "drop $1 (su-exec)"'
unset PUID PGID FAKE_UID FAKE_GID FAKE_OWNER FAKE_FIND CHOWN_FAIL DATA_MODE DATA_SUBDIRS CORVUS_BIN

# expect <status> <description> [+text the output must contain | -text it must not contain]...
# PUID and PGID come from the caller's environment.
expect() {
  want=$1
  desc=$2
  shift 2
  chmod 755 "$work/data" 2>/dev/null # a read-only directory from an earlier case must be emptied
  rm -rf "$work/data"
  if [ -n "${DATA_MODE:-}" ]; then # DATA_MODE: create the data directory with this mode
    mkdir -p "$work/data"
    for d in ${DATA_SUBDIRS:-}; do mkdir -p "$work/data/$d"; done # DATA_SUBDIRS: subfolders to create first
    chmod "$DATA_MODE" "$work/data"
  fi
  out=$(PATH="$work/bin:$PATH" CORVUS_DATA_DIR="$work/data" sh "$script" 2>&1)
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

refused="is not allowed"

PUID=0 PGID=10001 expect 1 "PUID=0 is refused" "+$refused" "-drop "
PUID=00 PGID=10001 expect 1 "PUID=00 is refused" "+$refused" "-drop "
PUID=10001 PGID=000 expect 1 "PGID=000 is refused" "+$refused" "-drop "
PUID=abc PGID=10001 expect 1 "a PUID that is not a number is refused" "+must be numbers" "-drop "
PUID=4294967295 PGID=10001 expect 1 "PUID=4294967295 is refused" "+between 1 and 2147483647" "-chown " "-drop "
PUID=10001 PGID=4294967295 expect 1 "PGID=4294967295 is refused" "+between 1 and 2147483647" "-chown " "-drop "
PUID=4294967296 PGID=10001 expect 1 "PUID=4294967296 is refused" "+between 1 and 2147483647" "-chown " "-drop "
PUID=99999999999999999999 PGID=10001 expect 1 "oversized PUID is refused" "+between 1 and 2147483647" "-chown " "-drop "
PUID=10001 PGID=99999999999999999999 expect 1 "oversized PGID is refused" "+between 1 and 2147483647" "-chown " "-drop "
PUID=1 PGID=1 expect 0 "PUID=1 PGID=1 drops privileges to 1:1" "+drop 1:1" "-$refused"
PUID=2147483647 PGID=2147483647 expect 0 "max valid PUID/PGID 2147483647 drops privileges" "+drop 2147483647:2147483647" "-$refused"
PUID=1000 PGID=100 expect 0 "PUID=1000 PGID=100 drops privileges to 1000:100" "+drop 1000:100" "-$refused"
PUID=99 PGID=100 expect 0 "the Unraid example 99/100 drops privileges to 99:100" "+drop 99:100" "-$refused"
PUID=10 PGID=10 expect 0 "PUID=10 PGID=10 on an already-owned directory does not chown" "+drop 10:10" "-setting owner" "-chown "
PUID=010 PGID=010 expect 0 "zero-padded PUID/PGID 010 behaves like 10:10 (no chown)" "+drop 10:10" "-setting owner" "-chown " "-drop 010:010"
PUID=08 PGID=009 expect 0 "zero-padded 08/009 drops privileges to 8:9 (not octal)" "+drop 8:9" "-drop 08:009"
PUID=001000 PGID=0000100 expect 0 "multiple leading zeros are stripped" "+drop 1000:100" "-drop 001000:0000100"
expect 0 "the default drops privileges to 10001:10001" "+drop 10001:10001" "-$refused"
PUID=10001 PGID=10001 FAKE_OWNER=1000:1000 CHOWN_FAIL=1 expect 1 "failed chown suggests matching PUID/PGID and host chown" "+cannot change owner" "+1000:1000" "+PUID=1000 PGID=1000" "+sudo chown -R 10001:10001" "-drop "
PUID=10001 PGID=10001 FAKE_OWNER=0:0 CHOWN_FAIL=1 expect 1 "failed chown on root-owned data does not suggest PUID=0" "+cannot change owner" "+0:0" "+sudo chown -R 10001:10001" "-PUID=0" "-PGID=0" "-drop "
PUID=10001 PGID=10001 FAKE_OWNER=0:1000 CHOWN_FAIL=1 expect 1 "failed chown with root uid does not suggest PUID=0" "+cannot change owner" "+0:1000" "+sudo chown -R 10001:10001" "-PUID=0" "-drop "
PUID=10 PGID=10 FAKE_FIND=/data/keys.db expect 0 "a file with another owner in an already-owned directory is chowned" "+setting owner of files in" "+chown -R 10:10" "+drop 10:10" "-could not be changed"
PUID=10 PGID=10 FAKE_FIND=/data/keys.db CHOWN_FAIL=1 expect 0 "failed chown of a file inside an already-owned directory is not fatal" "+setting owner of files in" "+could not be changed" "+drop 10:10"

# Started as a non-root user (hardened compose): no privilege drop, and a data directory that
# exists but cannot be written is refused with one line. CORVUS_BIN replaces corvus-control.
export FAKE_UID=10001 FAKE_GID=10001
export CORVUS_BIN="$work/corvus-control"
printf '#!/bin/sh\necho "corvus-control started"\n' > "$CORVUS_BIN"
chmod +x "$CORVUS_BIN"
expect 0 "non-root start with no data directory yet is left to corvus-control" "+corvus-control started" "-is not writable"
DATA_MODE=755
expect 0 "non-root start with a writable data directory starts corvus-control" "+corvus-control started" "-is not writable"
DATA_MODE=555 DATA_SUBDIRS="nginx run certs secrets"
if [ "$(id -u)" = "0" ]; then
  echo "skip: the read-only data directory cases need a non-root user (as root, [ -w ] is always true)"
else
  expect 1 "a read-only data directory for uid 10001 is refused even when all subfolders are writable" "+corvus: $work/data is not writable for uid 10001 gid 10001" "+sudo chown -R 10001:10001" "-corvus-control started"
  DATA_SUBDIRS="nginx run certs"
  expect 1 "a read-only data directory for uid 10001 is refused when a subfolder is missing" "+corvus: $work/data is not writable for uid 10001 gid 10001" "+sudo chown -R 10001:10001" "-corvus-control started"
  DATA_SUBDIRS=""
  expect 1 "a read-only data directory for uid 10001 is refused with no subfolders" "+corvus: $work/data is not writable for uid 10001 gid 10001" "+sudo chown -R 10001:10001" "-corvus-control started"
fi
unset DATA_MODE DATA_SUBDIRS

if [ "$failures" -gt 0 ]; then
  echo "$failures entrypoint test(s) failed"
  exit 1
fi
echo "all entrypoint tests passed"
