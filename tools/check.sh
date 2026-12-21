#!/bin/sh
# Host-only checks. No board or SD card is accessed.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
go test ./...
go vet ./...
go test -tags purego ./...
GOOS=linux GOARCH=arm GOARM=6 CGO_ENABLED=0 go test -c -o build/arm.test .
if [ "${RACE:-0}" = 1 ]; then
 if [ -x /opt/homebrew/opt/lld@20/bin/ld64.lld ] && [ "$(uname -s)" = Darwin ]; then
  go test -race -ldflags='-w -extldflags=-fuse-ld=/opt/homebrew/opt/lld@20/bin/ld64.lld' ./...
 else
  go test -race ./...
 fi
fi
