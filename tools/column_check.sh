#!/bin/sh
# Default is entirely offline. No QEMU, new timings, or input downloads.
set -eu
cd "$(dirname "$0")/.."
if [ "$#" -eq 1 ] && [ "$1" = --verify-inputs ]; then
    # Require the pinned UCI archives, fetched separately and explicitly.
    python3 -B tools/row_public.py --check
    python3 -B tools/row_groups.py --check
    python3 -B tools/row_match.py --check
    python3 -B tools/column_lower.py
    go test -count=1 ./internal/indexpanel
    go test -count=1 -tags purego ./internal/indexpanel
    audit=--check
elif [ "$#" -eq 0 ]; then
    python3 -B tools/column_lower.py --witnesses-only
    audit=--offline
else
    printf 'usage: sh tools/column_check.sh [--verify-inputs]\n' >&2
    exit 2
fi
python3 -B tools/local_indices.py
python3 -B tools/column_probability.py
python3 -B tools/row_categorical_check.py
python3 -B tools/row_public_arm.py --offline
python3 -B tools/row_groups_arm.py --offline
python3 -B tools/hidden_attributes.py "$audit"
python3 -B tools/hidden_attributes.py --color "$audit"
python3 -B tools/row_compact.py "$audit"
python3 -B tools/row_compact.py --spread "$audit"
python3 -B tools/row_compact_arm.py --offline
python3 -B tools/row_match_arm.py --offline
go test -count=1 ./cmd/matchbound
go run ./cmd/matchbound -check -out results/row-order/match-bound
python3 -B tools/row_match_report.py --check
for mode in row-public row-groups row-compact row-spread; do
    printf 'Auditing both %s sessions\n' "$mode"
    python3 -B tools/row_repeat.py --mode "$mode" --check
    case "$mode" in
        row-compact|row-spread) python3 -B tools/compact_reuse.py --mode "$mode" --check ;;
    esac
done
printf 'All column tests passed.\n'
