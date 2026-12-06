#!/bin/sh
# usage: build-release.sh <X.Y.Z> <output folder>
# The files of one release: iroost for macOS and Linux on arm64 and amd64, each stamped with the version, and
# checksums.txt (sha256, the format install.sh and `shasum -c` read). Run from the repository's root.
set -eu
version=${1:-} out=${2:-}
case $version in
  *[!0-9.]* | '' | .* | *. | *..*) echo "usage: build-release.sh X.Y.Z FOLDER (got version '$version')" >&2; exit 1 ;;
esac
[ -n "$out" ] || { echo "usage: build-release.sh X.Y.Z FOLDER" >&2; exit 1; }
mkdir -p "$out"
for target in darwin/arm64 darwin/amd64 linux/arm64 linux/amd64; do
  CGO_ENABLED=0 GOOS=${target%/*} GOARCH=${target#*/} go build -trimpath \
    -ldflags "-s -w -X main.version=$version" -o "$out/iroost-${target%/*}-${target#*/}" ./cmd/iroost
done
cd "$out"
if command -v sha256sum >/dev/null; then sha256sum iroost-*; else shasum -a 256 iroost-*; fi >checksums.txt
