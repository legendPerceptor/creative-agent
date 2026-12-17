#!/bin/sh
# Run from a source checkout. Optional integrations are explicit and local.
set -eu
cd "$(dirname "$0")/.."
mkdir -p dist
go test ./...
go vet ./...
if [ -n "$(gofmt -l bridge cmd internal photo publishing runtime video)" ]; then
    echo "Run gofmt before packaging" >&2
    exit 1
fi
sh scripts/build.sh
node scripts/check-wasm.mjs
node scripts/check-wasi.mjs
node scripts/check-uxp.cjs
node scripts/check-exchange.cjs
python3 -B scripts/check-resolve.py
python3 -B scripts/check-session.py
if [ -n "${CREATIVE_FFMPEG:-}" ]; then
    python3 -B scripts/check-video.py
elif [ -n "${CREATIVE_MCP_PYTHON:-}" ]; then
    "$CREATIVE_MCP_PYTHON" -B scripts/check-mcp.py
fi
