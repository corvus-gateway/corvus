#!/bin/sh
# Runs the website accessibility checks (check.mjs) in the Playwright container, against
# the site already built into site/ by website/build.sh. Usage, from anywhere:
#   website/tools/a11y/run.sh
# The image tag must match the playwright version in package.json.
set -eu
root=$(cd "$(dirname "$0")/../../.." && pwd)
image=mcr.microsoft.com/playwright:v1.65.2-noble
test -f "$root/site/index.html" || { echo "build the site first: sh website/build.sh" >&2; exit 1; }
exec docker run --rm --init --ipc=host --user "$(id -u):$(id -g)" -e HOME=/tmp \
  -e A11Y_PORT="${A11Y_PORT:-23100}" -e A11Y_ALL_SCHEMES="${A11Y_ALL_SCHEMES:-}" \
  -v "$root":/src -w /src/website/tools/a11y "$image" \
  sh -c 'npm ci --no-audit --no-fund >/dev/null && node check.mjs /src/site'
