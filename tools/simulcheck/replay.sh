#!/bin/sh
# Validate the archived measurements. Does not run a new benchmark.
set -eu
cd "$(dirname "$0")/../.."
go test -count=1 ./tools/simulcheck ./tools/schedulecheck ./internal/benchpair
work=$(go test -count=1 -v ./tools/digitwork) || { printf '%s\n' "$work"; exit 1; }
printf '%s\n' "$work" | sed -n 's/^word-work,//p' | cmp - results/simulcheck/word/work.csv
plan=$(FMATRIX_CHECK_PLAN=1 go test -count=1 -v -run '^TestPortableCarryPlan$' ./tools/simulcheck) || { printf '%s\n' "$plan"; exit 1; }
printf '%s\n' "$plan" | sed -n 's/^plan,//p' | cmp - results/simulcheck/carry/packets.csv
for group in initial fp layout vector inputs depth overlap post rows triple storage tile calls sequence cross axis columns range long widths strides scatter confirm word parity energy carry chain stripe peak geometry; do
    base=results/simulcheck
    case "$group" in
        initial) mode=; series=553 ;;
        fp) mode=--fp-pairs; series=554 ;;
        layout) mode=--layout; series=555 ;;
        vector) mode=--vector; series=556 ;;
        inputs) mode=--raw; series=557 ;;
        depth) mode=--depth; series=558 ;;
        overlap) mode=--overlap; series=559 ;;
        post) mode=--post; series=560 ;;
        rows) mode=--rows; series=561 ;;
        triple) mode=--triple; series=562 ;;
        storage) mode=--storage; series=563 ;;
        tile) mode=--tile; series=564 ;;
        calls) mode=--calls; series=565 ;;
        sequence) mode=--sequence; series=566 ;;
        cross) mode=--cross; series=567 ;;
        axis) mode=--axis; series=568 ;;
        columns) mode=--columns; series=569 ;;
        range) mode=--range; series=570 ;;
        long) mode=--long; series=571 ;;
        widths) mode=--widths; series=572 ;;
        strides) mode=--strides; series=573 ;;
        scatter) mode=--scatter; series=574 ;;
        confirm) mode=--confirm; series=575 ;;
        word) mode=--word; series=576 ;;
        parity) mode=--parity; series=577 ;;
        energy) mode=--energy; series=578 ;;
        carry) mode=--carry; series=579 ;;
        chain) mode=--chain; series=580 ;;
        stripe) mode=--stripe; series=581 ;;
        peak) mode=--peak; series=582 ;;
        geometry) mode=--geometry; series=583 ;;
    esac
    if [ "$group" != initial ]; then base="$base/$group"; fi
    printf '%s\n' "$group"
    python3 tools/simulcheck/report.py --check $mode
    for i in 01 02; do
        seed="$series$i"
        go run ./tools/schedulecheck -phase product -roster "$base/audit.csv" \
            -series "$seed" "$base/raw/product-$seed.csv.gz"
    done
done
python3 -B tools/simulcheck/settle.py
python3 -B tools/simulcheck/settle.py --confirm
python3 -B tools/simulcheck/settle.py --word
python3 -B tools/simulcheck/settle.py --parity
python3 -B tools/simulcheck/settle.py --energy
python3 -B tools/simulcheck/settle.py --carry
python3 -B tools/simulcheck/settle.py --chain
python3 -B tools/simulcheck/settle.py --stripe
python3 -B tools/simulcheck/settle.py --peak
python3 -B tools/simulcheck/settle.py --geometry
python3 -B tools/simulcheck/choose.py --check
python3 -B tools/simulcheck/test_sensitivity.py
python3 -B tools/simulcheck/sensitivity.py --check
python3 -B tools/simulcheck/sensitivity.py --word --check
python3 -B tools/simulcheck/sensitivity.py --parity --check
python3 -B tools/simulcheck/sensitivity.py --energy --check
python3 -B tools/simulcheck/sensitivity.py --carry --check
python3 -B tools/simulcheck/sensitivity.py --chain --check
python3 -B tools/simulcheck/sensitivity.py --stripe --check
python3 -B tools/simulcheck/sensitivity.py --peak --check
python3 -B tools/simulcheck/sensitivity.py --geometry --check
