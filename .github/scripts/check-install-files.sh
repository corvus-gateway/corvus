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
jq -e 'has("type") and has("title") and has("image") and has("ports") and has("volumes") and has("env")' \
  "$template" >/dev/null || fail "$template: missing one of type/title/image/ports/volumes/env"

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
    CORVUS_*) grep -rq "\"$name\"" control/cmd/corvus-control --include='*.go' || fail "$name: not read by corvus-control" ;;
  esac
done
