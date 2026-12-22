#!/bin/sh
# Use the exact same executable as the product experiment.
set -eu
cd "$(dirname "$0")/.."
out=$1
main=$2
mkdir "$out"
cp "$main/environment.txt" "$out/environment.txt"
export GOMAXPROCS=1
"$main/native" -cases q11:1280,down23:4480,mnist:784 -rights 4 \
 -prepare std32,std512,best32,best512,peak,fit,match32,match512,tight32,tight512,read-fit,read-match32,read-tight32 \
 -apply -seed 20270110 -order 20273110 -pairs 10 -probe 10ms -target 20ms \
 >"$out/raw.csv"
python3 tools/part_setup.py "$out"
