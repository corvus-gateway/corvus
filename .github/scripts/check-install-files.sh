#!/bin/sh
# Checks the install files users copy: both compose files parse, the Portainer
# template is valid JSON with the fields it needs, its image matches the compose
# image, and every CORVUS_* setting named there is read by the control plane.
set -eu

fail() { printf 'check-install-files: %s\n' "$1" >&2; exit 1; }

for f in deploy/docker-compose.yml deploy/docker-compose.hardened.yml; do
  docker compose -f "$f" config -q || fail "$f: invalid compose file"
done

template=portainer-template.json
jq -e '
  (.type | type) == "number"
  and (.title | type) == "string" and .title != ""
  and (.image | type) == "string" and .image != ""
  and (.ports | type) == "array" and all(.ports[]; type == "string")
  and (.volumes | type) == "array" and all(.volumes[]; type == "object")
  and (.env | type) == "array" and all(.env[];
    type == "object" and (.name | type) == "string" and (.name | test("^[A-Z][A-Z0-9_]*$")))
' "$template" >/dev/null || fail "$template: type/title/image/ports/volumes/env missing or wrong type (env names must be UPPER_CASE identifiers)"

tpl_image=$(jq -r '.image' "$template")
compose_image=$(docker compose -f deploy/docker-compose.yml config --format json | jq -r '.services.corvus.image')
[ "$tpl_image" = "$compose_image" ] || fail "$template: image $tpl_image != compose image $compose_image"

names=$(
  {
    jq -r '.env[]?.name' "$template"
    for f in deploy/docker-compose.yml deploy/docker-compose.hardened.yml; do
      docker compose -f "$f" config --format json | jq -r '.services.corvus.environment // {} | keys[]'
    done
  } | sort -u
)
for name in $names; do
  case "$name" in
    PUID|PGID) grep -q "$name" deploy/entrypoint.sh || fail "deploy/entrypoint.sh: $name not read" ;;
    CORVUS_*) grep -rq "\"$name\"" control/cmd/corvus-control --include='*.go' --exclude='*_test.go' || fail "$name: not read by corvus-control" ;;
  esac
done
