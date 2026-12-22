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
 m2-match-mnist m2-match-mnist-cross m2-match-repeat-mnist m2-match-repeat-mnist-cross m2-diagonal m2-diagonal-repeat \
 m2-corrections-2011 m2-corrections-2113 m2-corrections-repeat-2011 m2-corrections-repeat-2113 \
 m2-rhs-1 m2-rhs-4 m2-rhs-8 \
 m2-amortize-2113-1 m2-amortize-2113-4 m2-amortize-2113-8 m2-amortize-2113-16 \
 m2-amortize-2203-1 m2-amortize-2203-4 m2-amortize-2203-8 m2-amortize-2203-16 \
 m2-observe-2011-1 m2-observe-2011-4 m2-observe-2011-8 m2-observe-2011-16 \
 m2-observe-2113-1 m2-observe-2113-4 m2-observe-2113-8 m2-observe-2113-16 \
 m2-observe-2203-1 m2-observe-2203-4 m2-observe-2203-8 m2-observe-2203-16 \
 pi-v4-random pi-v4-large pi-v4-gain pi-v4-int8 pi-digits pi-v12-gain pi-v12-noisy \
 pi-v14-random pi-v14-random-steady pi-v14-spread pi-v14-digits pi-v14-bytes pi-v14-ref-before pi-v14-ref-after \
 pi-v20-ref-before pi-v20-axes pi-v20-bytes pi-v20-digits pi-v20-pixels pi-v20-chess pi-v20-chess-linear \
 pi-v20-binary pi-v20-mixed pi-v20-ternary pi-v20-random pi-v20-spread pi-v20-gain pi-v20-noisy pi-v20-digits-full pi-v20-ref-after \
 pi-v23-image-before pi-v23-mnist pi-v23-cross pi-v23-tiles pi-v23-tiles-cross pi-v23-digits pi-v23-offsets \
 pi-v23-u8-1 pi-v23-u8-5 pi-v23-u8-15 pi-v23-u8-25 pi-v23-u8-40 pi-v23-u8-55 pi-v23-u8-75 pi-v23-u8-100 pi-v23-image-after \
 pi-v24-quad pi-v24-quad-axes pi-v24-quad-spread pi-v24-quad-tail pi-v24-quad-mnist pi-v24-quad-cross \
 pi-v25-strips pi-v25-strips24 pi-v25-strips-spread pi-v25-ref-before pi-v25-ref-after pi-v25-confirm-random pi-v25-confirm-spread \
 pi-v27-before pi-v27-diagonal pi-v27-noisy pi-v27-normal pi-v27-random pi-v27-spread pi-v27-mnist pi-v27-cross \
 pi-v27-tail pi-v27-u8-15 pi-v27-u8-55 pi-v27-after; do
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
  results/pi-v23-files.jsonl results/pi-v24-files.jsonl results/pi-v27-files.jsonl >"$out/usb-summary.csv"
python3 tools/usb_report.py --reference results/pi-v24-files.jsonl \
  results/pi-v24-files-repeat.jsonl >"$out/usb-repeat.csv"
python3 tools/usb_report.py --reference results/pi-v27-files.jsonl \
  results/pi-v27-files-repeat.jsonl >"$out/v27-usb-repeat.csv"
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
# The calibration is external to the structured inputs and the sweeps.
calibration=results/pi-v25-strips.csv
python3 tools/pick_strip.py "$calibration" >"$out/strip-selection.csv"
python3 tools/large_profile.py --pilot results/pi-v25-check-pmu.csv >"$out/v25-pilot.csv"
python3 tools/controls.py --calibration "$calibration" results/pi-v25-ref-before.csv \
 results/pi-v25-xl25.csv results/pi-v25-ref-after.csv >"$out/v25-controls.txt"
set -- results/pi-v25-size25.csv results/pi-v25-xl25.csv
python3 tools/large_profile.py --calibration "$calibration" "$@" >"$out/v25-profile.csv"
python3 tools/large_order.py results/pi-v25 >"$out/v25-order.csv"
"$out/report" -base best -control literal-row16 -candidate row16 \
 -crossover "$out/v25-crossover.svg" "$@" >"$out/v25-size.md"
"$out/report" -base best -control fused -candidate row16 "$@" >"$out/v25-layout.md"
report "$@" >"$out/v25-fused.md"
python3 tools/confirm_audit.py results/pi-v25 >"$out/v25-confirm.csv"
python3 tools/candidates.py audit results/pi-v27 >"$out/v27-candidates.csv" 2>"$out/v27-controls.txt"
python3 tools/paired_effects.py results/pi-v27 >"$out/v27-effects.csv"
python3 tools/check_rhs.py results/m2-rhs- --compare results/pi-v27-diagonal.log >"$out/m2-rhs.csv"
python3 tools/check_rhs.py results/m2-amortize- --confirm >"$out/m2-amortize.csv"
python3 tools/check_rhs.py results/m2-observe- --repeat >"$out/m2-observe.csv"
python3 tools/grid_trial.py audit >"$out/v27-grid.json"
python3 tools/grid_repeat.py audit >"$out/v27-grid-repeat.csv"
python3 tools/crosscheck27.py >"$out/v27-crosscheck.csv"
python3 tools/tiled_trial.py audit >"$out/v27-tiles.json"
python3 tools/placement.py audit >"$out/v28-placement.csv" 2>"$out/v28-placement-controls.txt"
python3 tools/place_effects.py >"$out/v28-place-effects.csv"
python3 tools/reuse_trial.py audit >"$out/v28-retain.csv"
python3 tools/device_repeat.py >"$out/v28-device-repeat.csv"
python3 tools/device_repeat.py --summary >"$out/v28-device-range.csv"
python3 tools/ref_trial.py audit >"$out/v29-reference.csv" 2>"$out/v29-reference-controls.txt"
python3 tools/kernel_trial.py audit >"$out/v29-left.csv" 2>"$out/v29-left-controls.txt"
for series in ref mv int depth hints lanes rows sides output slab1 slab2 wiring short outpack grad dwhead dxtrace block more bhead a16 sum sumform stream4 stream8 six pair6; do
 python3 tools/pixel/trial.py "$series" audit >"$out/pixel-$series.csv" 2>"$out/pixel-$series-controls.txt"
done
python3 tools/pixel/trial.py grad audit --minus-retry-pair >"$out/pixel-grad-clean.csv" 2>"$out/pixel-grad-clean-controls.txt"
python3 tools/pixel/trial.py sum audit --minus-retry-pair >"$out/pixel-sum-clean.csv" 2>"$out/pixel-sum-clean-controls.txt"
for series in early length stages cost8 cost64 fit64 stream cache8 cache64 six32 six64 combine phases phase8 duo math mstage math8; do
 python3 tools/pixel/wm_trial.py "$series" audit >"$out/wm-$series.csv" 2>"$out/wm-$series-controls.txt"
done
python3 tools/pixel/stages.py phases --control combine >"$out/wm-phases-breakdown.csv"
python3 tools/pixel/stages.py phase8 >"$out/wm-phase8-breakdown.csv"
python3 tools/pixel/stages.py mstage --control math >"$out/wm-mstage-breakdown.csv"
python3 tools/pixel/rejected.py >"$out/wm-six-rejection.txt"
python3 tools/pixel/wm_trial.py stages audit --minus-retry-pair >"$out/wm-stages-clean.csv" 2>"$out/wm-stages-clean-controls.txt"
python3 tools/pixel/wm_trial.py six32 audit --minus-retry-pair >"$out/wm-six32-clean.csv" 2>"$out/wm-six32-clean-controls.txt"
set --
for series in size xl fusion paired paired-xl v14-size v14-narrow v14-wide v14-xl v24-check-pmu v25-check-pmu v25-size25 v25-xl25; do
 set -- "$@" "results/pi-$series.csv"
done
go run ./cmd/verifylarge "$@" >"$out/large-checksums.csv"
printf 'Results written to %s\n' "$out"
