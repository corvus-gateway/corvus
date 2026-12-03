#!/bin/sh
# Repeatable-build check: builds the image twice from scratch and compares the results bit for bit.
#
#   deploy/dev/repro-check.sh [out-dir]          (default: results/repro, ignored by git)
#
# Each build gets its own copy of the tracked source files and its own BuildKit instance
# (a docker-container builder created here and removed afterwards), and runs with --no-cache,
# so nothing is shared between the two builds except the inputs: the source tree, the base
# images pinned by digest in deploy/Dockerfile, the source tarballs pinned by SHA-256 in
# deploy/openresty/build.sh, go.sum, web/package-lock.json and the Alpine package repository
# as it is at the time of the check.
#
# Compared (the check fails if any of them differs):
#   corvus-control        the Go control plane binary
#   web/                  the admin console bundle that is embedded into corvus-control
#   openresty/            everything installed under /usr/local/openresty (nginx, LuaJIT, lualib)
#   image                 the digest of the OCI image manifest, i.e. the configuration and every
#                         layer of the final image, exported with rewrite-timestamp
# Not compared, because they are statements about one particular build run and differ by
# design: signatures, SLSA provenance and SBOM attestations (the builds here run with
# --provenance=false --sbom=false).
#
# Environment: VERSION (default 0.0.0-repro), SOURCE_DATE_EPOCH (default: commit time of HEAD),
# JOBS1 / JOBS2 (make jobs of the first / second build, default: all CPUs — set them to
# different values to show that parallelism does not change the output), REPRO_PREFIX (name
# prefix of the temporary builders, default corvus-repro).
set -eu

root=$(cd "$(dirname "$0")/../.." && pwd)
out=${1:-$root/results/repro}
prefix=${REPRO_PREFIX:-corvus-repro}
version=${VERSION:-0.0.0-repro}
sde=${SOURCE_DATE_EPOCH:-$(git -C "$root" log -1 --format=%ct)}

mkdir -p "$out"
out=$(cd "$out" && pwd)
for n in 1 2; do
  [ ! -d "$out/rootfs$n" ] || chmod -R u+rwX "$out/rootfs$n"
  rm -rf "$out/ctx$n" "$out/artifacts$n" "$out/rootfs$n" "$out/image$n.tar"
done

# Content, permissions and link targets of every file below a directory; no timestamps
# (the image comparison below covers those).
manifest() {
  (cd "$1" && {
    find . -type f -exec sha256sum {} + | LC_ALL=C sort -k2
    find . \( -type l -o -type d \) -printf '%y %m %p -> %l\n' | LC_ALL=C sort
    find . -type f -printf 'f %m %p\n' | LC_ALL=C sort
  })
}

build() {
  n=$1 jobs=$2
  ctx="$out/ctx$n" builder="$prefix-$n"
  mkdir -p "$ctx" "$out/rootfs$n"
  (cd "$root" && git ls-files -z | tar --null -T - -cf -) | tar -xf - -C "$ctx"
  docker buildx rm -f "$builder" >/dev/null 2>&1 || true
  docker buildx create --name "$builder" --driver docker-container >/dev/null
  set -- --builder "$builder" -f "$ctx/deploy/Dockerfile" --provenance=false --sbom=false \
    --build-arg "VERSION=$version" --build-arg "SOURCE_DATE_EPOCH=$sde"
  [ -z "$jobs" ] || set -- "$@" --build-arg "JOBS=$jobs"
  echo "== build $n: artifacts (no cache)"
  docker buildx build "$@" --no-cache --target artifacts --output "type=local,dest=$out/artifacts$n" "$ctx"
  echo "== build $n: image"
  docker buildx build "$@" --output "type=oci,dest=$out/image$n.tar,rewrite-timestamp=true" "$ctx"
  docker buildx build "$@" --output type=tar,dest=- "$ctx" \
    | tar -xf - -C "$out/rootfs$n" --no-same-owner --exclude='./dev/*' 2>/dev/null || true
  chmod -R u+rwX "$out/rootfs$n"
  docker buildx rm -f "$builder" >/dev/null
  manifest "$out/artifacts$n/web" > "$out/web$n.manifest"
  manifest "$out/artifacts$n/openresty" > "$out/openresty$n.manifest"
  manifest "$out/rootfs$n" > "$out/rootfs$n.manifest"
}

build 1 "${JOBS1:-}"
build 2 "${JOBS2:-}"

sum() { sha256sum "$1" | cut -d' ' -f1; }
image_digest() { tar -xOf "$1" index.json | grep -o '"digest":"sha256:[0-9a-f]*"' | head -n1 | cut -d'"' -f4; }

fail=0
report="$out/SUMMARY.md"
{
  echo "### Repeatable build check"
  echo
  echo "Source \`$(git -C "$root" rev-parse HEAD 2>/dev/null || echo unknown)\`, $(uname -m), SOURCE_DATE_EPOCH=$sde, make jobs: ${JOBS1:-all CPUs} / ${JOBS2:-all CPUs}."
  echo "Two builds from scratch, each in its own BuildKit instance and source copy."
  echo
  echo "| Output | Build 1 (SHA-256) | Build 2 (SHA-256) | Same |"
  echo "|---|---|---|---|"
} > "$report"
row() { # name value1 value2
  if [ "$2" = "$3" ] && [ -n "$2" ]; then same=yes; else same="**NO**"; fail=1; fi
  echo "| $1 | \`$2\` | \`$3\` | $same |" >> "$report"
}
row "corvus-control" "$(sum "$out/artifacts1/corvus-control")" "$(sum "$out/artifacts2/corvus-control")"
row "web bundle ($(grep -c '^f ' "$out/web1.manifest") files)" "$(sum "$out/web1.manifest")" "$(sum "$out/web2.manifest")"
row "openresty tree ($(grep -c '^f ' "$out/openresty1.manifest") files)" "$(sum "$out/openresty1.manifest")" "$(sum "$out/openresty2.manifest")"
row "openresty: nginx" "$(sum "$out/artifacts1/openresty/nginx/sbin/nginx")" "$(sum "$out/artifacts2/openresty/nginx/sbin/nginx")"
row "image root filesystem ($(grep -c '^f ' "$out/rootfs1.manifest") files)" "$(sum "$out/rootfs1.manifest")" "$(sum "$out/rootfs2.manifest")"
row "image manifest digest" "$(image_digest "$out/image1.tar")" "$(image_digest "$out/image2.tar")"
{
  echo
  echo "For the web bundle, the openresty tree and the root filesystem the value is the hash of a"
  echo "list with the SHA-256, permissions and link target of every file."
  echo
  echo "<details><summary>Build environment recorded in the image (openresty/BUILD-ENV)</summary>"
  echo
  echo '```'
  cat "$out/artifacts1/openresty/BUILD-ENV"
  echo '```'
  echo "</details>"
} >> "$report"

cat "$report"
if [ "$fail" != 0 ]; then
  echo
  echo "DIFFERENCES:"
  for what in web openresty rootfs; do
    diff "$out/${what}1.manifest" "$out/${what}2.manifest" | head -n 40 || true
  done
  exit 1
fi
echo
echo "OK: both builds are bit-for-bit identical."
