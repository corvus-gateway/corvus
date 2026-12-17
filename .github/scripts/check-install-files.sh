#!/bin/sh
# Checks the install files users copy: both compose files parse, the Portainer
# template is valid JSON with the fields it needs (present and of the expected
# type), its image matches the compose image, and every CORVUS_* setting named
# there is read by the control plane (Go test files do not count as evidence).
set -eu

fail() { printf 'check-install-files: %s\n' "$1" >&2; exit 1; }

for f in deploy/docker-compose.yml deploy/docker-compose.hardened.yml; do
  docker compose -f "$f" config -q || fail "$f: invalid compose file"
done

template=portainer-template.json
jq -e 'type == "object"' "$template" >/dev/null 2>&1 || fail "$template: not a JSON object"

# field:expected-type for the template fields this check relies on
for spec in type:number title:string image:string ports:array volumes:array env:array; do
  field=${spec%%:*}
  want=${spec#*:}
  jq -e --arg f "$field" 'has($f)' "$template" >/dev/null || fail "$template: missing $field"
  got=$(jq -r --arg f "$field" '.[$f] | type' "$template")
  [ "$got" = "$want" ] || fail "$template: $field must be of type $want, got $got"
done

jq -e '.image | test("\\S")' "$template" >/dev/null || fail "$template: image must not be empty"
jq -e '.title | test("\\S")' "$template" >/dev/null || fail "$template: title must not be empty"

# Every env entry needs a nonempty string name.
bad=$(jq -r '[.env | to_entries[] | select((.value | type) != "object" or (.value.name | type) != "string" or ((.value.name | test("\\S")) | not)) | .key] | join(", ")' "$template")
[ -z "$bad" ] || fail "$template: env entry without a nonempty string name at index $bad"

tpl_image=$(jq -r '.image' "$template")
compose_image=$(docker compose -f deploy/docker-compose.yml config --format json | jq -r '.services.corvus.image')
[ "$tpl_image" = "$compose_image" ] || fail "$template: image $tpl_image != compose image $compose_image"

names=$(
  {
    jq -r '.env[].name' "$template"
    for f in deploy/docker-compose.yml deploy/docker-compose.hardened.yml; do
      docker compose -f "$f" config --format json | jq -r '.services.corvus.environment // {} | keys[]'
    done
  } | sort -u
)
for name in $names; do
  case "$name" in
    PUID|PGID) grep -q "$name" deploy/entrypoint.sh || fail "deploy/entrypoint.sh: $name not read" ;;
    CORVUS_*)
      # Only non-test Go files show that the control plane reads a setting.
      found=0
      for go in control/cmd/corvus-control/*.go; do
        case "$go" in *_test.go) continue ;; esac
        if grep -q "\"$name\"" "$go"; then found=1; break; fi
      done
      [ "$found" -eq 1 ] || fail "$name: not read by corvus-control"
      ;;
  esac
done
