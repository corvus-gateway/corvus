#!/usr/bin/env bash
# Regression tests for the pre-flight checks of ci-itest.sh: with the image not built, the
# script stops before the stack starts and names the missing image and the build command;
# a missing tool or a stopped daemon is named as such; no temp directory is left behind.
# docker is faked, so no daemon is needed.
set -u
cd "$(dirname "$0")" || exit 1
FAKE_DAEMON=up FAKE_COMPOSE=yes FAKE_IMAGE=missing FAKE_NO_TOOL=
docker() {
  case "$1" in
    info) [ "$FAKE_DAEMON" = up ] ;;
    compose) [ "$FAKE_COMPOSE" = yes ] && [ "$2" = version ] ;;
    image) [ "$FAKE_IMAGE" = present ] ;;
    *) return 1 ;;
  esac
}
# hide one tool from the pre-flight check: command -v NAME fails when NAME is FAKE_NO_TOOL
command() {
  if [ "$1" = -v ] && [ -n "$FAKE_NO_TOOL" ] && [ "$2" = "$FAKE_NO_TOOL" ]; then return 1; fi
  builtin command "$@"
}
export -f docker command
export FAKE_DAEMON FAKE_COMPOSE FAKE_IMAGE FAKE_NO_TOOL CORVUS_IMAGE=corvus/gateway:missing-test
TMPDIR_TEST=$(mktemp -d)
export TMPDIR=$TMPDIR_TEST

out=$(bash ./ci-itest.sh 2>&1); rc=$?
echo "$out"
[ "$rc" != 0 ] || { echo "expected ci-itest.sh to fail"; exit 1; }
case "$out" in
  *"image corvus/gateway:missing-test not found"*"docker build -f deploy/Dockerfile -t corvus/gateway:ci ."*) ;;
  *) echo "expected image-missing message"; exit 1 ;;
esac

# no temp directory left behind by the pre-flight exit
[ -z "$(ls -A "$TMPDIR_TEST")" ] || { echo "expected no temp directory left behind"; exit 1; }

# daemon not running: named as the daemon, not as a missing image
out=$(FAKE_DAEMON=down bash ./ci-itest.sh 2>&1); rc=$?
echo "$out"
[ "$rc" != 0 ] && case "$out" in
  *"docker daemon is not running"*) ;;
  *) false ;;
esac || { echo "expected daemon-down message"; exit 1; }

# a tool the checks need: named before anything starts
for t in curl python3 openssl; do
  out=$(FAKE_NO_TOOL=$t bash ./ci-itest.sh 2>&1); rc=$?
  echo "$out"
  [ "$rc" != 0 ] && case "$out" in
    *"ci-itest: $t is not installed"*) ;;
    *) false ;;
  esac || { echo "expected $t-missing message"; exit 1; }
done

# docker compose v2 missing: named before anything starts
out=$(FAKE_COMPOSE=no bash ./ci-itest.sh 2>&1); rc=$?
echo "$out"
[ "$rc" != 0 ] && case "$out" in
  *"docker compose v2 is not available"*) ;;
  *) false ;;
esac || { echo "expected compose-missing message"; exit 1; }

rm -rf "$TMPDIR_TEST"
echo "ci-itest-test: ok"
