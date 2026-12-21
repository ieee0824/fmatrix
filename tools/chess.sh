#!/bin/sh
# Downloads only the official UCI Chess (King-Rook vs. King-Pawn) dataset.
# Attribution and license are in docs/RESULTS.md.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
file=build/kr-vs-kp.data
hash=70a5540902b4063d3977d3e820ac5b9fe5624eb5d93709eee5d50d7a94fca205
check() { printf '%s  %s\n' "$hash" "$1" | shasum -a 256 -c -; }
if [ -f "$file" ]; then
 check "$file"
else
 tmp=$(mktemp build/chess.XXXXXX)
 trap 'rm -f "$tmp"' EXIT
 curl -fsSL --max-time 60 https://archive.ics.uci.edu/ml/machine-learning-databases/chess/king-rook-vs-king-pawn/kr-vs-kp.data -o "$tmp"
 check "$tmp"
 mv "$tmp" "$file"
fi
