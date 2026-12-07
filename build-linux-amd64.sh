#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

export GOPROXY="${GOPROXY:-https://goproxy.cn,direct}"
export CGO_ENABLED="${CGO_ENABLED:-0}"

mkdir -p dist

if [ "${OBFUSCATE:-0}" = "1" ]; then
  # Garble obfuscation build. Requires templates/controllers to avoid Go-struct
  # field reflection by name (use map + index in templates). JSON tags are preserved.
  GARBLE_BIN="${GARBLE_BIN:-$(go env GOPATH)/bin/garble}"
  if [ ! -x "$GARBLE_BIN" ]; then
    echo "garble not found, installing..." >&2
    go install mvdan.cc/garble@latest
    GARBLE_BIN="$(go env GOPATH)/bin/garble"
  fi
  GARBLE_FLAGS="${GARBLE_FLAGS:-}"
  "$GARBLE_BIN" $GARBLE_FLAGS build -trimpath -ldflags="-s -w" -o dist/maccms-linux-amd64 ./main.go
  echo "Built (obfuscated): dist/maccms-linux-amd64"
else
  # Safe default: stripped build (removes symbols/debug info + trim paths).
  go build -trimpath -ldflags="-s -w" -o dist/maccms-linux-amd64 ./main.go
  echo "Built (stripped): dist/maccms-linux-amd64"
fi
