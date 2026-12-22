#!/bin/sh
# Use the same binaries with fresh inputs and reversed order of shapes.
set -eu
cd "$(dirname "$0")/.."
prev=$1
out=$2
test -x "$prev/native" && test -x "$prev/pure"
mkdir "$out"
export GOMAXPROCS=1
cp "$prev/environment.txt" "$out/environment.txt"
measure(){
 shapes=$(python3 - "$prev/$2.csv" <<'PY'
import csv,sys
data=csv.DictReader(open(sys.argv[1]))
shapes=dict.fromkeys(r["case"].split("-")[0] for r in data)
print(",".join(reversed(shapes)))
PY
 )
 "$prev/$1" -seed 20270101 -pairs 16 -probe 12ms -target 20ms -cases "$shapes" -methods "$3" -order "$4" -rights "$5" > "$out/$2.csv"
 python3 tools/single.py --base scaled "$out/$2.csv" > "$out/$2-summary.csv"
}
one=prefix,fresh,scaled,shift,expand,bytes,blas,sgemm
many=prefix,serial,scaled,shift,expand,bytes,blas
measure native short "$many" 12692 4
measure native columns "$many" 12702 4
measure native large "$one" 12722 2
measure native edges "$one" 12742 4
measure native vector "$one" 12752 8
measure pure portable prefix,scaled,shift,expand,bytes,blas 12772 2
python3 tools/bit_report.py "$out" --seed 20270101 --pairs 16
