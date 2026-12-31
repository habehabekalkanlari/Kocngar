#!/bin/sh
# Usage: sh scripts/release.sh v0.1.0-preview.1
set -eu
version=${1:?provide a release tag}
case "$version" in *[!a-zA-Z0-9.-]*) echo "Invalid release tag" >&2; exit 2;; esac
mkdir -p dist
export CGO_ENABLED=0
set --
for os in linux darwin windows; do
  for arch in amd64 arm64; do
    name=artexfight-$os-$arch
    if [ "$os" = windows ]; then name=$name.exe; fi
    GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false \
      -ldflags="-s -w -X main.version=$version" -o "dist/$name" ./cmd/artexfight
    set -- "$@" "$name"
  done
done
go run ./cmd/sbom "$version" dist "$@"
cat LICENSE licenses/Go-LICENSE licenses/YAML-LICENSE licenses/YAML-NOTICE > dist/NOTICES.txt
cd dist
for name do
  sha256sum "$name" "$name.cdx.json"
done > SHA256SUMS
sha256sum NOTICES.txt >> SHA256SUMS
