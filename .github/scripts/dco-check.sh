#!/bin/sh
# Checks that every commit in a range carries a Developer Certificate of Origin sign-off
# (https://developercertificate.org/): a "Signed-off-by: Name <email>" trailer whose email is
# the commit author's (or committer's) email. See CONTRIBUTING.md.
#
#   .github/scripts/dco-check.sh <base>..<head>      e.g. origin/main..HEAD
#
# Skipped: merge commits (GitHub's "Update branch") and commits authored by GitHub bots
# (a "[bot]" name suffix together with a "[bot]@users.noreply.github.com" author email).
# Exit status 1 lists the commits that need a sign-off and how to add one; 2 means the range
# could not be read (for example a base branch that was not fetched).
set -eu

range=${1:?usage: dco-check.sh <base>..<head>}
missing=0
total=0

# assigned first: set -e ignores a failing command substitution in a for word list
if ! commits=$(git rev-list --no-merges "$range"); then
  echo "dco-check: unknown range $range; fetch the base branch first (git fetch origin main)" >&2
  exit 2
fi

for c in $commits; do
  author=$(git log -1 --format='%an' "$c")
  ae=$(git log -1 --format='%ae' "$c" | tr '[:upper:]' '[:lower:]')
  # Only GitHub's own bot addresses are exempt; a "[bot]" author name alone is not.
  case "$author" in
    *"[bot]")
      case "$ae" in
        *"[bot]@users.noreply.github.com") continue ;;
      esac
      ;;
  esac
  total=$((total + 1))
  ce=$(git log -1 --format='%ce' "$c" | tr '[:upper:]' '[:lower:]')
  ok=0
  # one "Name <email>" per line; the trailer parser ignores "Signed-off-by" text in the body
  signers=$(git log -1 --format='%(trailers:key=Signed-off-by,valueonly,unfold)' "$c" | tr '[:upper:]' '[:lower:]')
  for e in $(printf '%s\n' "$signers" | sed -n 's/.*<\([^<>]*\)>[[:space:]]*$/\1/p'); do
    if [ "$e" = "$ae" ] || [ "$e" = "$ce" ]; then ok=1; fi
  done
  if [ "$ok" -eq 0 ]; then
    missing=$((missing + 1))
    echo "missing sign-off: $(git log -1 --format='%h %s (%an <%ae>)' "$c")"
  fi
done

if [ "$missing" -gt 0 ]; then
  cat <<'EOF'

Each commit needs a line like

    Signed-off-by: Your Name <you@example.com>

with the same email address as the commit author. It states that you have the right to
contribute the change (Developer Certificate of Origin, https://developercertificate.org/).

  the last commit:       git commit --amend --signoff --no-edit && git push --force-with-lease
  every commit of a PR:  git rebase --signoff origin/main && git push --force-with-lease

Details: CONTRIBUTING.md, "Developer Certificate of Origin".
EOF
  exit 1
fi
echo "DCO: all $total commit(s) are signed off."
