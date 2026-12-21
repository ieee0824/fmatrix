#!/bin/sh
# Downloads only the official UCI Optical Digits test split.
# Attribution and license are in docs/RESULTS.md.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
file=build/optdigits.tes
hash=6ebb3d2fee246a4e99363262ddf8a00a3c41bee6014c373ed9d9216ba7f651b8
check() { printf '%s  %s\n' "$hash" "$1" | shasum -a 256 -c -; }
if [ -f "$file" ]; then
 check "$file"
else
 tmp=$(mktemp build/optdigits.XXXXXX)
 trap 'rm -f "$tmp"' EXIT
 curl -fsSL --max-time 60 https://archive.ics.uci.edu/ml/machine-learning-databases/optdigits/optdigits.tes -o "$tmp"
 check "$tmp"
 mv "$tmp" "$file"
fi
