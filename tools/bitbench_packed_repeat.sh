#!/bin/sh
# Run from a previous complete bitbench_packed.sh directory, same binary.
set -eu
cd "$(dirname "$0")/.."
prev=$1
out=$2
test -x "$prev/native"
mkdir "$out"
export GOMAXPROCS=1
cp "$prev/environment.txt" "$out/environment.txt"
measure(){
 "$prev/native" -seed 20270104 -pairs 18 -probe 12ms -target 21ms -cases "$2" -methods "$3" -order "$4" -rights 4 -right "$5" > "$out/$1.csv"
 python3 tools/single.py --base "$6" "$out/$1.csv" > "$out/$1-summary.csv"
}
measure both 4096x4096x8,384x4096x2,384x1280x8,1024x1024x3,384x1280x2,384x4096x16,1024x1024x16,384x1280x1,384x4096x4,4096x4096x2,384x1280x16,384x4096x8,1024x1024x2,384x4096x1,384x1280x4,1024x1024x8,384x1280x3,384x4096x3 prefix,right8,bytes,blas 83123 4 right8
measure tail 2048x1537x1,1032x1027x1,384x4097x1,384x4096x1,384x4095x1,384x1281x1,384x1280x1,384x1279x1,384x127x1,384x31x1,384x7x1 prefix,fresh,tail,scaled,bytes 83143 8 tail
python3 tools/bit_report.py "$out" --seed 20270104 --pairs 18 --suites tail,both
