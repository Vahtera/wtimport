#!/usr/bin/env bash
# Vet, test and build wtimport. ./build.sh --native builds only for this machine.
# VERSION=1.0.0 ./build.sh stamps the version shown by -version.
set -euo pipefail
cd "$(dirname "$0")"
VERSION="${VERSION:-dev}"
go vet ./...
go test ./...
mkdir -p dist
if [[ "${1:-}" == "--native" ]]; then
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o dist/wtimport .
  echo "built dist/wtimport"
  exit 0
fi
for target in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64; do
  os="${target%/*}"; arch="${target#*/}"
  ext=""; [[ "$os" == "windows" ]] && ext=".exe"
  out="dist/wtimport-$os-$arch$ext"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$out" .
  echo "built $out"
done
(cd dist && sha256sum wtimport-* > SHA256SUMS)
