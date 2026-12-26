#!/bin/sh
# Recompute the archived guest comparisons and all paired host observations.
# --verify-inputs also needs the public files and Go. Neither mode times new samples.
set -eu
cd "$(dirname "$0")/.."
sh tools/study_check.sh "$@"

if [ "$#" -eq 1 ]; then
    python3 -B tools/palette4.py --check
    python3 -B tools/refpack.py --check
    FMATRIX_ROWROUTE=check FMATRIX_SPACING=check FMATRIX_SPACING_INLINE=check \
        go test -tags chainbench -count=1 -run '^(TestRowRouteStudy|TestSpacing.*)$' ./internal/blockdot
fi
python3 -B tools/partialdict.py "$@"
for study in contest scans rebase raw joint scale cut share price offers bag mixbag guard cursor; do
    printf 'Checking paired native products for %s\n' "$study"
    python3 -B tools/contest_native_report.py --mode "$study" --check
    case "$study" in
        scans|rebase) ;;
        *) python3 -B tools/contest_budget.py --mode "$study" --native --check ;;
    esac
done
python3 -B tools/contest_budget.py --native --extended --check
repeat=results/chain-rebase-native/repeat
python3 -B tools/contest_native_report.py --mode rebase --dir "$repeat" --check
for item in program.sha256 plan.csv; do
    cmp "$repeat/$item" "results/chain-rebase-native/$item"
done
python3 -B tools/timing_windows.py --check
python3 -B tools/repeat_controls.py --check
python3 -B tools/portability.py --check
sh tools/row_check.sh "$@"
printf 'All native comparisons agree.\n'
