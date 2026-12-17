#!/bin/sh
# Regression tests for check-install-files.sh: copies the install files and the
# control plane sources into a throwaway directory, changes one thing at a time
# there, and checks the exit status and message of the checker. The repository
# checkout itself is never modified, and no containers are started (the checker
# only runs "docker compose config"). The copy is removed on exit.
set -u

root="$(cd "$(dirname "$0")/../.." && pwd)"
script="$root/.github/scripts/check-install-files.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0

# fresh: reset the copy to the files as they are in the checkout
fresh() {
  rm -rf "$work/repo"
  mkdir -p "$work/repo/control/cmd"
  cp -R "$root/deploy" "$work/repo/deploy"
  cp "$root/portainer-template.json" "$work/repo/"
  cp -R "$root/control/cmd/corvus-control" "$work/repo/control/cmd/"
}

# edit <jq filter>: rewrite the template in the copy
edit() { jq "$1" "$work/repo/portainer-template.json" >"$work/tpl" && mv "$work/tpl" "$work/repo/portainer-template.json"; }

# expect <0|nonzero> <description> [text the output must contain]
expect() {
  out=$(cd "$work/repo" && sh "$script" 2>&1)
  rc=$?
  ok=1
  if [ "$1" = 0 ]; then [ "$rc" -eq 0 ] || ok=0; else [ "$rc" -ne 0 ] || ok=0; fi
  case "$out" in *"${3:-}"*) ;; *) ok=0 ;; esac
  if [ "$ok" -eq 1 ]; then
    echo "ok: $2"
  else
    failures=$((failures + 1))
    printf 'FAIL: %s (exit %s)\n%s\n' "$2" "$rc" "$out"
  fi
}

fresh
expect 0 "the current install files pass"

for field in type title image ports volumes env; do
  fresh
  edit ".$field = null"
  expect nonzero "a null $field fails" "portainer-template.json: $field must be of type"
  fresh
  edit "del(.$field)"
  expect nonzero "a missing $field fails" "portainer-template.json: missing $field"
done

fresh
edit '.type = "1"'
expect nonzero "a string type fails" "type must be of type number, got string"
fresh
edit '.title = 5'
expect nonzero "a numeric title fails" "title must be of type string, got number"
fresh
edit '.image = ["ghcr.io/corvus-gateway/gateway:latest"]'
expect nonzero "an image that is a list fails" "image must be of type string, got array"
fresh
edit '.ports = "80:80/tcp"'
expect nonzero "ports given as a string fail" "ports must be of type array, got string"
fresh
edit '.volumes = {}'
expect nonzero "volumes given as an object fail" "volumes must be of type array, got object"
fresh
edit '.env = {}'
expect nonzero "env given as an object fails" "env must be of type array, got object"

fresh
edit '.image = ""'
expect nonzero "an empty image fails" "image must not be empty"
fresh
edit '.image = "   "'
expect nonzero "a blank image fails" "image must not be empty"

fresh
edit '.env[0].name = ""'
expect nonzero "an empty env name fails" "env entry without a nonempty string name at index 0"
fresh
edit '.env[1].name = null'
expect nonzero "a null env name fails" "env entry without a nonempty string name at index 1"
fresh
edit 'del(.env[2].name)'
expect nonzero "an env entry without a name fails" "env entry without a nonempty string name at index 2"

fresh
edit '.image = "ghcr.io/corvus-gateway/gateway:other"'
expect nonzero "an image that differs from the compose image fails" "image ghcr.io/corvus-gateway/gateway:other != compose image"

fresh
edit '.env += [{"name": "CORVUS_ISSUE_AUDIT_UNUSED"}]'
expect nonzero "an unknown CORVUS_ setting fails" "CORVUS_ISSUE_AUDIT_UNUSED: not read by corvus-control"

fresh
edit '.env += [{"name": "CORVUS_ISSUE_AUDIT_UNUSED"}]'
printf 'package main\n\nvar _ = "CORVUS_ISSUE_AUDIT_UNUSED"\n' >"$work/repo/control/cmd/corvus-control/issue_audit_test.go"
expect nonzero "a CORVUS_ setting found only in a Go test file fails" "CORVUS_ISSUE_AUDIT_UNUSED: not read by corvus-control"

fresh
edit '.env += [{"name": "CORVUS_ISSUE_AUDIT_UNUSED"}]'
printf 'package main\n\nvar _ = "CORVUS_ISSUE_AUDIT_UNUSED"\n' >"$work/repo/control/cmd/corvus-control/issue_audit.go"
expect 0 "a CORVUS_ setting read by a non-test Go file passes"

if [ "$failures" -ne 0 ]; then
  printf 'check-install-files-test: %s failure(s)\n' "$failures" >&2
  exit 1
fi
echo "check-install-files-test: all cases passed"
