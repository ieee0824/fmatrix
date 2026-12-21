#!/bin/sh
# MNIST test images only. No labels, no training data. SHA-256 from
# https://github.com/tensorflow/datasets/blob/master/tensorflow_datasets/url_checksums/mnist.txt
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
file=build/t10k-images-idx3-ubyte.gz
hash=8d422c7b0a1c1c79245a5bcf07fe86e33eeafee792b84584aec276f5a2dbc4e6
check() { printf '%s  %s\n' "$hash" "$1" | shasum -a 256 -c -; }
if [ -f "$file" ]; then
 check "$file"
else
 tmp=$(mktemp build/mnist.XXXXXX)
 trap 'rm -f "$tmp"' EXIT
 curl -fsSL --max-time 60 --max-filesize 1648877 https://storage.googleapis.com/cvdf-datasets/mnist/t10k-images-idx3-ubyte.gz -o "$tmp"
 check "$tmp"
 mv "$tmp" "$file"
fi
