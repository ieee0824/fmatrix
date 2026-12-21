#!/bin/sh
# Rebuild the principal tables in a fresh folder. No board required.
# The independent cubic checksum for 4096 may take several minutes.
set -eu
cd "$(dirname "$0")/.."
export GOFLAGS="${GOFLAGS:-} -buildvcs=false"
mkdir -p build
out=${1:-build/reports-$(date -u +%Y%m%d-%H%M%S)}
mkdir "$out"
set --
for series in m2-dense m2-gain m2-repeat-dense m2-repeat-gain m2-axes-base m2-axes m2-row16-base m2-row16 m2-chess-base m2-chess \
 m2-mnist m2-mnist-cross m2-repeat-mnist m2-repeat-mnist-cross \
 m2-pairs-mnist m2-pairs-mnist-cross m2-pairs-repeat-mnist m2-pairs-repeat-mnist-cross \
 pi-v4-random pi-v4-large pi-v4-gain pi-v4-int8 pi-digits pi-v12-gain pi-v12-noisy \
 pi-v14-random pi-v14-random-steady pi-v14-spread pi-v14-digits pi-v14-bytes pi-v14-ref-before pi-v14-ref-after \
 pi-v20-ref-before pi-v20-axes pi-v20-bytes pi-v20-digits pi-v20-pixels pi-v20-chess pi-v20-chess-linear \
 pi-v20-binary pi-v20-mixed pi-v20-ternary pi-v20-random pi-v20-spread pi-v20-gain pi-v20-noisy pi-v20-digits-full pi-v20-ref-after \
 pi-v23-image-before pi-v23-mnist pi-v23-cross pi-v23-tiles pi-v23-tiles-cross pi-v23-digits pi-v23-offsets \
 pi-v23-u8-1 pi-v23-u8-5 pi-v23-u8-15 pi-v23-u8-25 pi-v23-u8-40 pi-v23-u8-55 pi-v23-u8-75 pi-v23-u8-100 pi-v23-image-after \
 pi-v24-quad pi-v24-quad-axes pi-v24-quad-spread pi-v24-quad-tail pi-v24-quad-mnist pi-v24-quad-cross; do
 set -- "$@" "results/$series.csv"
done
go run ./cmd/summarize "$@" >"$out/summary.csv"
# Use the archived counts when replaying without the external dataset.
if [ -f build/t10k-images-idx3-ubyte.gz ]; then
 go run ./cmd/pairplan >"$out/pair-plan.csv"
 cmp "$out/pair-plan.csv" results/pair-plan.csv
 python3 tools/image_work.py >"$out/image-work.csv"
 cmp "$out/image-work.csv" results/image-work.csv
fi
python3 tools/image_audit.py >"$out/image-audit.csv" 2>"$out/image-check.log"
python3 tools/match_audit.py >"$out/match-audit.csv"
python3 tools/large_profile.py --pilot results/pi-v24-check-pmu.csv >"$out/v24-pilot.csv"
python3 tools/usb_report.py --all results/pi-v14-files.jsonl results/pi-v20-files.jsonl \
  results/pi-v23-files.jsonl results/pi-v24-files.jsonl >"$out/usb-summary.csv"
python3 tools/usb_report.py --reference results/pi-v24-files.jsonl \
  results/pi-v24-files-repeat.jsonl >"$out/usb-repeat.csv"
go build -o "$out/report" ./cmd/report
report() {
 "$out/report" -base best -control literal-fused -candidate fused "$@"
}
report -crossover "$out/v14-crossover.svg" results/pi-v14-size.csv results/pi-v14-xl.csv >"$out/v14-size.md"
for kind in narrow wide; do
 report "results/pi-v14-$kind.csv" >"$out/v14-$kind.md"
done
python3 tools/controls.py results/pi-v14-ref-before.csv results/pi-v14-xl.csv \
 results/pi-v14-ref-after.csv >"$out/v14-controls.txt"
set --
for series in size xl fusion paired paired-xl v14-size v14-narrow v14-wide v14-xl v24-check-pmu; do
 set -- "$@" "results/pi-$series.csv"
done
go run ./cmd/verifylarge "$@" >"$out/large-checksums.csv"
printf 'Results written to %s\n' "$out"
