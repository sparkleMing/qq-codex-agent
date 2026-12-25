#!/bin/sh
# Recreate a private, disposable upstream tree. No changes to installed services.
set -eu
cd "$(dirname "$0")/.."
root=$(pwd -P)
test "$(uname -s)" = Darwin || { echo "macOS required (IOKit)." >&2; exit 1; }
export GOTOOLCHAIN=go1.25.8 GOWORK=off
test "$(go env CGO_ENABLED)" = 1 || { echo "Enable cgo and install Xcode Command Line Tools." >&2; exit 1; }
mkdir -p .build
archive=.build/cc-connect-v1.5.5.tar.gz
if [ ! -f "$archive" ]; then
  curl -fLsS --retry 3 --proto '=https' --proto-redir '=https' \
    https://codeload.github.com/chenhg5/cc-connect/tar.gz/refs/tags/v1.5.5 -o "$archive.part"
  mv "$archive.part" "$archive"
fi
echo "22476dc35652cc0385186a62a2451ce910852ed9144c73b5fa174ee1559d3d08  $archive" | shasum -a 256 -c -
tree=$(mktemp -d "$root/.build/src.XXXXXX")
trap 'rm -rf "$tree"' EXIT
tar -xzf "$archive" --strip-components 1 -C "$tree"
cd "$tree"
patch -s -p1 -F 0 < "$root/patches/cc-connect-v1.5.5.patch"
src="$root/bridge"
dst=cmd/qq-group
mkdir -p "$dst/skills/qq-group-reply/scripts"
cp "$src"/skills/qq-group-reply/scripts/render_*.py "$dst/skills/qq-group-reply/scripts/"
cp "$src/skills/qq-group-reply/SKILL.md" "$dst/skills/qq-group-reply/"
cp "$src"/sandbox.toml.in "$src"/main.go "$src"/group*.go "$src"/integration_test.go "$dst/"
cp "$src"/office_cases/live_test.go "$dst/office_live_test.go"
cp "$src/codex_skill.go" agent/codex/qq_skill.go
cp "$src/codex_skill_test.go" agent/codex/qq_skill_test.go
cp "$src/gateway.go" platform/qqbot/local_group.go
cp "$src/gateway_test.go" platform/qqbot/local_group_test.go
unset QQ_OFFICE_LAB QQ_OFFICE_ID
go test -mod=readonly -count=1 ./cmd/qq-group ./platform/qqbot
go test -mod=readonly -count=1 -run '^TestQQCompactionSignals$' ./agent/codex
go vet -mod=readonly ./cmd/qq-group
go build -mod=readonly -trimpath -o "$root/.build/qq-agent" ./cmd/qq-group
if [ "${1:-}" = "--lab" ]; then
  go test -mod=readonly -c -o "$root/.build/check.test" ./cmd/qq-group
fi
