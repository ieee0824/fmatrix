#!/bin/sh
# Verify the three recorded studies without launching QEMU or timing new samples.
# --verify-inputs also reconstructs the operands and reruns the five Go studies.
set -eu
cd "$(dirname "$0")/.."
verify=
if [ "$#" -eq 1 ] && [ "$1" = --verify-inputs ]; then
    verify=--verify-inputs
elif [ "$#" -ne 0 ]; then
    printf 'usage: sh tools/contest_check.sh [--verify-inputs]\n' >&2
    exit 2
fi

if [ -n "$verify" ]; then
    printf 'Rebuilding the input files and checking the independent controls.\n'
    python3 -B tools/factor_inputs.py
    python3 -B tools/scan_oracle.py --check
    python3 -B tools/palette4.py --check
    python3 -B tools/refpack.py --check
    FMATRIX_ROWROUTE=check FMATRIX_SPACING=check FMATRIX_SPACING_INLINE=check \
        go test -tags chainbench -count=1 -run '^(TestRowRouteStudy|TestSpacing.*)$' ./internal/blockdot
fi
python3 -B tools/partialdict.py $verify
for study in contest scans rebase; do
    printf 'Checking %s on ARMv6 and arm64.\n' "$study"
    python3 -B tools/contest_arm.py --mode "$study" --check
    python3 -B tools/contest_native_report.py --mode "$study" --check
done
python3 -B tools/contest_budget.py --check
python3 -B tools/contest_budget.py --native --check
python3 -B tools/contest_budget.py --native --extended --check
printf 'All three studies agree.\n'
