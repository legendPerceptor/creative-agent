#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p dist
export CGO_ENABLED=0
go build -trimpath -buildvcs=false -o dist/creative ./cmd/creative
for pair in windows/amd64 windows/arm64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
    os=${pair%/*}
    arch=${pair#*/}
    suffix=""
    if [ "$os" = windows ]; then suffix=".exe"; fi
    echo "Building $pair"
    GOOS="$os" GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="-s -w" -o "dist/creative-$os-$arch$suffix" ./cmd/creative
done
GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false -o dist/policy.wasm ./cmd/policywasm
GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false -o dist/policy-wasi.wasm ./cmd/wasi
