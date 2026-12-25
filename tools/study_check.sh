#!/bin/sh
# Shared by the guest and host audits. All measurements here are immutable.
set -eu
cd "$(dirname "$0")/.."
verify=
if [ "$#" -eq 1 ] && [ "$1" = --verify-inputs ]; then
    verify=--verify-inputs
elif [ "$#" -ne 0 ]; then
    printf 'usage: sh tools/study_check.sh [--verify-inputs]\n' >&2
    exit 2
fi

if [ -n "$verify" ]; then
    python3 -B tools/factor_inputs.py
    python3 -B tools/scan_oracle.py --check
    for study in raw joint scale cut share lattice; do
        printf 'Checking source inputs and costs for %s\n' "$study"
        python3 -B "tools/${study}_common.py" --check
    done
fi
python3 -B tools/study_counts.py --check
python3 -B tools/joint_state_gen.py
for module in price_common share_certificate row_costs offer_common guard_common cursor_common; do
    printf 'Checking %s\n' "$module"
    python3 -B "tools/$module.py" --check $verify
done
if [ -n "$verify" ]; then
    python3 -B tools/bag_common.py --check
    python3 -B tools/mixbag_common.py --check
    python3 -B tools/bag_checks.py
    printf 'Checking capacity, access and row-price bounds by enumeration\n'
    python3 -B tools/share_bound.py --extended
    python3 -B tools/share_frontier.py --extended
    python3 -B tools/share_dual.py
    python3 -B tools/share_row_prices.py --all-five
    python3 -B tools/share_guard_bound.py
    python3 -B tools/guard_lattice.py
    python3 -B tools/share_full_io_bound.py
    python3 -B tools/cursor_bound.py
fi
for study in contest scans rebase raw joint scale cut share price offers bag mixbag guard cursor; do
    printf 'Checking guest products for %s\n' "$study"
    python3 -B tools/contest_arm.py --mode "$study" --check
    case "$study" in
        scans|rebase) ;;
        *) python3 -B tools/contest_budget.py --mode "$study" --check ;;
    esac
done
for report in state_report lattice_report screen_report bag_delta cursor_report cursorauto_report; do
    printf 'Checking %s\n' "$report"
    python3 -B "tools/$report.py" --check
done
python3 -B tools/product_intervals.py --check
printf 'All four-column guest summaries agree.\n'
