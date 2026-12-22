#!/bin/sh
# Use the exact same executable as the product experiment.
set -eu
cd "$(dirname "$0")/.."
out=$1
main=$2
case ${3:-sweep} in
 sweep) solver=; seed=20270110; order=20273110 ;;
 chord) solver=-chord; seed=20270117; order=20280117 ;;
 *) echo "expected sweep or chord" >&2; exit 2 ;;
esac
mkdir "$out"
cp "$main/environment.txt" "$out/environment.txt"
export GOMAXPROCS=1
"$main/native" $solver -cases q11:1280,down23:4480,mnist:784 -rights 4 \
 -prepare std32,std512,best32,best512,peak,fit,match32,match512,tight32,tight512,read-fit,read-match32,read-tight32 \
 -apply -seed "$seed" -order "$order" -pairs 10 -probe 10ms -target 20ms \
 >"$out/raw.csv"
python3 tools/part_setup.py "$out"
