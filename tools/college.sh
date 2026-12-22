#!/bin/sh
# Only the public timestamped edge list, no message content.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
file=build/CollegeMsg.txt.gz
hash=50ae2d98ed3bad9ddb18dbd495a89e5e10cfb8f7e86932827db29fc41b41f9fa
check() { printf '%s  %s\n' "$hash" "$1" | shasum -a 256 -c -; }
if [ -f "$file" ]; then
 check "$file"
else
 tmp=$(mktemp build/college.XXXXXX)
 trap 'rm -f "$tmp"' EXIT
 curl -fsSL --max-time 45 --max-filesize 1048576 https://snap.stanford.edu/data/CollegeMsg.txt.gz -o "$tmp"
 check "$tmp"
 mv "$tmp" "$file"
fi
