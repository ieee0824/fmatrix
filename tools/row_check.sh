#!/bin/sh
# No QEMU, solver, or new timings. Use the full data only when requested.
set -eu
cd "$(dirname "$0")/.."
if [ "$#" -eq 1 ] && [ "$1" = --verify-inputs ]; then
    printf 'Rebuilding row schedules and verifying all integer certificates\n'
    python3 -B tools/row_certificate_test.py
    python3 -B tools/row_balance.py
    python3 -B tools/row_matching.py
    python3 -B tools/row_order.py --plans-only --check
    python3 -B tools/row_certify.py --check
    python3 -B tools/row_arm.py --plans-only --check
    python3 -B tools/row_joint_order.py --check
    python3 -B tools/row_compromise.py --plans-only --check
    python3 -B tools/row_shared.py --check
    python3 -B tools/row_frontier.py --check
    python3 -B tools/row_reconnect.py --plans-only --check
    python3 -B tools/row_levels.py --plans-only --check
elif [ "$#" -ne 0 ]; then
    printf 'usage: sh tools/row_check.sh [--verify-inputs]\n' >&2
    exit 2
fi

printf 'Checking the row-order guest records and L1 placement sweeps\n'
python3 -B tools/row_evidence.py
python3 -B tools/row_layout.py --check
python3 -B tools/row_alignment.py --check
python3 -B tools/row_alignment.py --matched --check
for mode in row-order row-shared; do
    printf 'Replaying both timing reports for %s\n' "$mode"
    python3 -B tools/row_repeat.py --mode "$mode" --check
done
python3 -B tools/row_repeat.py --mode row-shared --dir results/chain-row-shared-native/replication --check
python3 -B tools/row_load.py --check
python3 -B tools/row_overview.py --check
sh tools/column_check.sh "$@"
printf 'All row-order comparisons agree.\n'
