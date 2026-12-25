#!/bin/sh
# Rebuild summaries in memory and compare with the committed CSVs.
# No network, device access, long-running guest or generated report.
set -eu
cd "$(dirname "$0")/../.."

verify=
if [ "$#" -eq 1 ] && [ "$1" = --verify-inputs ]; then
    verify=--verify-inputs
    for file in build/t10k-images-idx3-ubyte.gz build/kr-vs-kp.data build/tworange-networkx-3.5.txt \
        build/rightmost-inputs/lock_700.tar.gz build/rightmost-inputs/can_1072.tar.gz \
        build/rightmost-inputs/email-Eu-core.txt.gz build/rightmost-inputs/soc-sign-bitcoinalpha.csv.gz; do
        if [ ! -f "$file" ]; then
            printf 'Missing %s. See tools/armprobe/README.md.\n' "$file" >&2
            exit 1
        fi
    done
elif [ "$#" -ne 0 ]; then
    printf 'usage: sh tools/armprobe/check.sh [--verify-inputs]\n' >&2
    exit 2
fi

audit_summary() {
    printf 'Checking %s\n' "$*"
    program=$1
    shift
    python3 -B "tools/armprobe/$program.py" "$@" --check
}

for result in armprobe runs scaled lifts streams; do
    audit_summary report --dir "results/$result"
done
for kind in visits rank strata balanced windows; do
    audit_summary diagnostics "$kind"
done
for result in repeat panels; do
    audit_summary repeat_report --dir "results/$result"
done
audit_summary large_report
audit_summary column_report
audit_summary column_report --masks
audit_summary cycle_report
audit_summary cycle_report --dir results/detectors --detectors
audit_summary cycle_report --dir results/cycle-shared --shared
# A nonempty $verify adds exactly one fixed argument.
audit_summary layout_report $verify
audit_summary layout_report --indexed $verify
audit_summary layout_report --bitmap $verify
audit_summary band_report $verify
audit_summary band_report --csr $verify
audit_summary band_report --near $verify
audit_summary band_report --near --dir results/near-words $verify
audit_summary band_report --shared $verify
for stage in shared-scan shared-emit shared-bounded; do
    audit_summary band_report --shared --dir "results/$stage" $verify
done
audit_summary shared_delta
audit_summary shared_delta --bounded
audit_summary fork_report $verify
audit_summary tail_report $verify
audit_summary panel4_report $verify
audit_summary panel4_report --offsets $verify
audit_summary panel4_report --offsets --dir results/panel4-fused $verify
audit_summary panel_cost
audit_summary product_report $verify
audit_summary product_report --dir results/product-scan $verify
audit_summary product_report --dir results/product-ends $verify
audit_summary product_delta
audit_summary product_report --dir results/product-copy $verify
audit_summary product_copy
audit_summary product_report --patch $verify
audit_summary product_report --patch --dir results/product-single $verify
audit_summary product_report --patch --dir results/product-runs $verify
audit_summary patch_delta
audit_summary product_report --patch --dir results/product-stream $verify
audit_summary product_report --patch --dir results/product-controls $verify
audit_summary stream_delta
audit_summary product_report --align $verify
audit_summary product_report --align --dir results/product-skew-ends $verify
audit_summary align_delta
audit_summary product_report --patch --dir results/product-preflight $verify
audit_summary align_delta --patch
audit_summary product_report --patch --dir results/product-select $verify
audit_summary select_report
for stage in product-strata product-filter; do
    audit_summary product_report --patch --dir "results/$stage" $verify
    audit_summary select_report --dir "results/$stage"
done
for stage in product-overlap product-vote; do
    audit_summary product_report --patch --dir "results/$stage" $verify
    audit_summary select_report --overlap --dir "results/$stage"
done
audit_summary product_report --holdout --dir results/product-holdout $verify
audit_summary select_report --holdout --dir results/product-holdout
# The final stage regenerates the input bytes if requested. two_delta
# checks every earlier stage against those same digests and geometries.
for stage in two separated mask cuts parity; do
    audit_summary two_report --dir "results/product-$stage"
    audit_summary two_report --development --dir "results/product-$stage-known"
done
audit_summary two_report --dir results/product-final $verify
audit_summary two_report --development --dir results/product-final-known $verify
audit_summary two_report --addresses --dir results/product-address
audit_summary two_report --addresses --dir results/product-carry $verify
audit_summary two_delta
for stage in scan cuts runs; do
    audit_summary chain_report --dir "results/chain-$stage"
done
audit_summary chain_report --segmented --dir results/chain-stream $verify
audit_summary chain_report --segmented --prior --dir results/chain-stream-prior $verify
audit_summary chain_report --segmented --development --dir results/chain-stream-known $verify
audit_summary chain_delta
audit_summary cover_report $verify
audit_summary cover_report --zip $verify
audit_summary cover_report --votes $verify
audit_summary half_report $verify
audit_summary cell_report $verify
audit_summary pairs_report $verify
for step in direct aligned one single; do
    audit_summary pairs_report --dir "results/chain-pairs-$step" $verify
done
for step in tiny tiny-aligned tiny-one tiny-single; do
    audit_summary pairs_report --tiny --dir "results/chain-pairs-$step" $verify
done
audit_summary pairs_delta
audit_summary one_cell
audit_summary one_cell --target single
audit_summary octet_report $verify
audit_summary frame_report $verify
audit_summary frame_report --dir results/chain-frames-direct $verify
audit_summary frame_packing
audit_summary base8_report $verify
audit_summary right_report $verify
audit_summary countdown_report $verify
audit_summary entry_report $verify
audit_summary direct_report $verify
audit_summary factor_report $verify
audit_summary gather_report $verify
for study in contest scans rebase; do
    printf 'Checking %s\n' "$study"
    python3 -B tools/contest_arm.py --mode "$study" --check
done
python3 -B tools/contest_budget.py --check
if [ -n "$verify" ]; then
    python3 -B tools/factor_inputs.py
    python3 -B tools/scan_oracle.py --check
fi
if [ -n "$verify" ]; then
    audit_summary chain_ablation --dir results/chain-stream
fi
audit_summary radius_report $verify
audit_summary radius_report --compact $verify
audit_summary periodic_report $verify
audit_summary periodic_report --walk $verify
audit_summary periodic_report --select $verify
audit_summary periodic_report --budget $verify
printf 'All ARM summaries agree.\n'
