#!/bin/sh
# Run what CI runs before tagging a release: the tests on macOS and in a
# Linux container with no developer git config, then the macOS bundle and
# its smoke test. A green run here means a tag's Release job should pass.
set -e
cd "$(dirname "$0")/.."

echo "== Tests on macOS"
env -u GIT_SEQUENCE_EDITOR -u GIT_EDITOR go test ./...

if ! command -v docker >/dev/null 2>&1; then
    echo "docker is needed for the Linux tests" >&2
    exit 1
fi
echo "== Tests on Linux"
docker run --rm -v "$PWD":/src -w /src golang:1.27-bookworm \
    bash -lc 'git --version && /usr/local/go/bin/go test ./...'

echo "== macOS bundle"
scripts/bundle.sh >/dev/null
BANYAN_SMOKE_TEST=1 build/Banyan.app/Contents/MacOS/banyan . | grep -q "smoke test passed"

echo "preflight passed"
