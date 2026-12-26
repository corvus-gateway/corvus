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
stub id 'echo 0'
stub stat 'echo 10:10'
stub find ':'
stub chown 'echo "chown $*"'
# Which of the two drops privileges depends on the capabilities in /proc/self/status; both stubs
# print the same "drop <uid>:<gid>" line.
stub setpriv 'for a; do case "$a" in --reuid=*) u=${a#*=} ;; --regid=*) g=${a#*=} ;; esac; done
echo "drop $u:$g (setpriv)"'
stub su-exec 'echo "drop $1 (su-exec)"'
unset PUID PGID

# expect <status> <description> [+text the output must contain | -text it must not contain]...
# PUID and PGID come from the caller's environment.
expect() {
  want=$1
  desc=$2
  shift 2
  rm -rf "$work/data"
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

if [ "$failures" -gt 0 ]; then
  echo "$failures entrypoint test(s) failed"
  exit 1
fi
echo "all entrypoint tests passed"
