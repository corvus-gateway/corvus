#!/bin/sh
# Regression tests for dco-check.sh: builds a throwaway repository, makes commits with and
# without sign-offs, and checks the exit status and output of the script on ranges in it.
# The repository is removed on exit.
set -u

script="$(cd "$(dirname "$0")" && pwd)/dco-check.sh"
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
failures=0

g() { git -C "$repo" -c user.name=Ada -c user.email=ada@example.com -c commit.gpgsign=false "$@"; }

# commit [git commit options...]: an empty commit on the current branch; prints its hash
commit() {
  g commit -q --allow-empty "$@" && g rev-parse HEAD
}

# expect <0|nonzero> <description> <range> [text the output must contain] [text it must not contain]
expect() {
  out=$(cd "$repo" && sh "$script" "$3" 2>&1)
  rc=$?
  ok=1
  if [ "$1" = 0 ]; then [ "$rc" -eq 0 ] || ok=0; else [ "$rc" -ne 0 ] || ok=0; fi
  case "$out" in *"${4:-}"*) ;; *) ok=0 ;; esac
  if [ -n "${5:-}" ]; then case "$out" in *"$5"*) ok=0 ;; esac; fi
  if [ "$ok" -eq 1 ]; then
    echo "ok: $2"
  else
    failures=$((failures + 1))
    printf 'FAIL: %s (exit %s)\n%s\n' "$2" "$rc" "$out"
  fi
}

git -C "$repo" init -q -b main
base=$(commit -m "base")

expect nonzero "an unknown range fails" "nosuch/main..HEAD" "unknown range nosuch/main..HEAD" "are signed off"

c=$(commit -m "author sign-off" -m "Signed-off-by: Ada <ada@example.com>")
expect 0 "a sign-off with the author's email passes" "$base..$c" "all 1 commit(s) are signed off"

c=$(commit -m "author sign-off, other case" -m "Signed-off-by: Ada <ADA@Example.COM>")
expect 0 "the author's email in another letter case passes" "$c~1..$c" "all 1 commit(s) are signed off"

c=$(commit --author="Bob <bob@example.com>" -m "committer sign-off" -m "Signed-off-by: Ada <ada@example.com>")
expect 0 "a sign-off with the committer's email passes" "$c~1..$c" "all 1 commit(s) are signed off"

c=$(commit -m "no sign-off")
expect nonzero "a commit without a sign-off fails and is listed" "$c~1..$c" "missing sign-off: $(g log -1 --format=%h "$c") no sign-off"

c=$(commit -m "other email" -m "Signed-off-by: Ada <someone@example.com>")
expect nonzero "a sign-off with another email fails and is listed" "$c~1..$c" "missing sign-off: $(g log -1 --format=%h "$c") other email"

c=$(commit -m "sign-off in the body" -m "Signed-off-by: Ada <ada@example.com>" -m "More text after it.")
expect nonzero "Signed-off-by text outside the trailer block does not count" "$c~1..$c" "missing sign-off: $(g log -1 --format=%h "$c") sign-off in the body"

c=$(commit --author="dependabot[bot] <49699333+dependabot[bot]@users.noreply.github.com>" -m "bump a dependency")
expect 0 "a commit by dependabot[bot] is skipped" "$c~1..$c" "all 0 commit(s) are signed off"
c=$(commit --author="github-actions[bot] <41898282+github-actions[bot]@users.noreply.github.com>" -m "automated update")
expect 0 "a commit by github-actions[bot] is skipped" "$c~1..$c" "all 0 commit(s) are signed off"
c=$(commit --author="Mallory [bot] <mallory@example.com>" -m "no sign-off")
expect nonzero "a [bot] name with a non-GitHub email is not skipped" "$c~1..$c" "missing sign-off: $(g log -1 --format=%h "$c")"

c=$(commit --author="Mallory [bot] <MALLORY[bot]@USERS.NOREPLY.GITHUB.COM>" -m "no sign-off")
expect 0 "a [bot] name with a GitHub bot email is skipped (case-insensitive)" "$c~1..$c" "all 0 commit(s) are signed off"

start=$(g rev-parse HEAD)
g checkout -q -b topic
commit -m "topic work" -m "Signed-off-by: Ada <ada@example.com>" >/dev/null
g checkout -q main
commit -m "main work" -m "Signed-off-by: Ada <ada@example.com>" >/dev/null
g merge -q --no-ff --no-edit topic
expect 0 "a merge commit is skipped" "$start..HEAD" "all 2 commit(s) are signed off"

if [ "$failures" -gt 0 ]; then
  echo "$failures dco-check test(s) failed"
  exit 1
fi
echo "all dco-check tests passed"
