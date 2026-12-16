#!/bin/sh
# Regression tests for check-install-files.sh: copies the install files into throwaway
# directories, changes one thing per case, and checks the exit status and message of the
# checker. The checkout is not modified and no containers are started (docker compose config
# only parses the files). The copies are removed on exit.
set -u

root=$(cd "$(dirname "$0")/../.." && pwd)
script="$root/.github/scripts/check-install-files.sh"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0

# fixture NAME: a fresh copy of the install files in $work/NAME
fixture() {
  dir="$work/$1"
  mkdir -p "$dir/control/cmd"
  cp -R "$root/deploy" "$root/portainer-template.json" "$dir/"
  cp -R "$root/control/cmd/corvus-control" "$dir/control/cmd/"
}

# edit NAME JQ_FILTER: applies a jq filter to the template copy in fixture NAME
edit() {
  jq "$2" "$work/$1/portainer-template.json" >"$work/$1/t.json" && mv "$work/$1/t.json" "$work/$1/portainer-template.json"
}

# expect <0|nonzero> <description> <fixture> [text the output must contain]
expect() {
  out=$(cd "$work/$3" && sh "$script" 2>&1)
  rc=$?
  ok=1
  if [ "$1" = 0 ]; then [ "$rc" -eq 0 ] || ok=0; else [ "$rc" -ne 0 ] || ok=0; fi
  case "$out" in *"${4:-}"*) ;; *) ok=0 ;; esac
  if [ "$ok" -eq 1 ]; then
    echo "ok: $2"
  else
    failures=$((failures + 1))
    printf 'FAIL: %s (exit %s)\n%s\n' "$2" "$rc" "$out"
  fi
}

shape='missing or wrong type'

fixture valid
expect 0 "the current install files pass" valid

fixture null-type
edit null-type '.type = null'
expect nonzero "a null type fails" null-type "$shape"

fixture string-type
edit string-type '.type = "1"'
expect nonzero "a type that is a string instead of a number fails" string-type "$shape"

fixture empty-image
edit empty-image '.image = ""'
expect nonzero "an empty image fails" empty-image "$shape"

fixture ports-string
edit ports-string '.ports = "80:80/tcp"'
expect nonzero "ports that are not an array fails" ports-string "$shape"

fixture null-env-name
edit null-env-name '.env[0].name = null'
expect nonzero "an environment entry with a null name fails" null-env-name "$shape"

fixture lowercase-env-name
edit lowercase-env-name '.env[0].name = "corvus setup"'
expect nonzero "an environment name that is not an identifier fails" lowercase-env-name "$shape"

fixture image-mismatch
edit image-mismatch '.image = "ghcr.io/corvus-gateway/gateway:1.0"'
expect nonzero "an image that differs from the compose image fails" image-mismatch "!= compose image"

fixture unknown-setting
edit unknown-setting '.env += [{"name": "CORVUS_NOT_READ_ANYWHERE"}]'
expect nonzero "an unknown CORVUS setting fails" unknown-setting "CORVUS_NOT_READ_ANYWHERE: not read by corvus-control"

fixture test-only-setting
edit test-only-setting '.env += [{"name": "CORVUS_ISSUE_AUDIT_UNUSED"}]'
cat >"$work/test-only-setting/control/cmd/corvus-control/audit_unused_test.go" <<'EOF'
package main

import "testing"

func TestAuditUnused(t *testing.T) {
	_ = "CORVUS_ISSUE_AUDIT_UNUSED"
}
EOF
expect nonzero "a CORVUS setting that only a Go test mentions fails" test-only-setting "CORVUS_ISSUE_AUDIT_UNUSED: not read by corvus-control"

fixture read-setting
edit read-setting '.env += [{"name": "CORVUS_FIXTURE_READ"}]'
cat >"$work/read-setting/control/cmd/corvus-control/read_setting.go" <<'EOF'
package main

var fixtureSetting = "CORVUS_FIXTURE_READ"
EOF
expect 0 "a CORVUS setting read by non-test Go code passes" read-setting

if [ "$failures" -gt 0 ]; then
  echo "$failures check-install-files test(s) failed"
  exit 1
fi
echo "all check-install-files tests passed"
