#!/bin/sh
# Validate the archived measurements. Does not run a new benchmark.
set -eu
cd "$(dirname "$0")/../.."
recompute=0
if [ "$#" -eq 1 ] && [ "$1" = --recompute ]; then
    recompute=1
    export GOMAXPROCS=1 VECLIB_MAXIMUM_THREADS=1
    mkdir -p build
    scratch=$(mktemp -d build/simul-recompute.XXXXXXXX)
    printf 'Recomputing all answers under %s\n' "$scratch"
    GOEXPERIMENT=simd go build -tags accelerate -o "$scratch/simul" ./tools/simulcheck
elif [ "$#" -ne 0 ]; then
    echo "usage: sh tools/simulcheck/replay.sh [--recompute]" >&2
    exit 2
fi

# Repeat every output comparison. For the opt-in large studies, also
# compare the per-input counts, including repairs and fallback branches.
# The word table and portable packet counts are checked below on all hosts.
recompute_answers() {
    "$scratch/simul" -audit $mode > "$scratch/$group-audit.csv"
    cmp "$scratch/$group-audit.csv" "$base/audit.csv"
    # Starting at 577 every study stores an opt-in work.csv.
    if [ "$series" -lt 577 ]; then return; fi
    prefix=$group
    if [ "$group" = parity ]; then prefix=odd; fi
    key=$(printf '%s' "$group" | tr '[:lower:]' '[:upper:]')
    log="$scratch/$group-work.log"
    env "FMATRIX_CHECK_$key=1" GOEXPERIMENT=simd go test -count=1 -v -tags accelerate \
        -run '^Test(.*StudyWork|GeoFallbackInput)$' ./tools/simulcheck > "$log" || {
        tail -30 "$log" >&2
        exit 1
    }
    sed -n "s/^$prefix-work,//p" "$log" | cmp - "$base/work.csv"
    if [ -f "$base/cuts.csv" ]; then
        sed -n "s/^$prefix-cuts,//p" "$log" | cmp - "$base/cuts.csv"
    fi
    if [ "$group" = carry ]; then
        sed -n 's/^carry-packets,//p' "$log" | cmp - "$base/packets.csv"
    fi
}

go test -count=1 ./tools/simulcheck ./tools/schedulecheck ./internal/benchpair ./tools/endpointcheck ./tools/columncheck ./internal/depthplan ./internal/tritmeta
go run ./tools/endpointcheck | cmp - results/simulcheck/endpoint.csv
go run ./tools/columncheck | cmp - results/simulcheck/column-packing.csv
go run ./tools/columncheck -chain | cmp - results/simulcheck/column-chain.csv
go run ./tools/columncheck -five | cmp - results/simulcheck/column-five.csv
go run ./tools/columncheck -digits | cmp - results/simulcheck/column-digits.csv
go run ./tools/columncheck -approx | cmp - results/simulcheck/column-approx.csv
go run ./tools/columncheck -lift | cmp - results/simulcheck/column-lift.csv
go run ./tools/columncheck -half | cmp - results/simulcheck/column-half.csv
go run ./tools/columncheck -peel | cmp - results/simulcheck/column-peel.csv
go run ./tools/columncheck -stairs | cmp - results/simulcheck/column-stairs.csv
go run ./tools/columncheck -seven | cmp - results/simulcheck/column-seven.csv
go run ./tools/columncheck -slope | cmp - results/simulcheck/column-slope.csv
go run ./tools/columncheck -aux | cmp - results/simulcheck/column-aux.csv
go run ./tools/columncheck -spacing | cmp - results/simulcheck/column-spacing.csv
go run ./tools/columncheck -depth | cmp - results/simulcheck/column-depth.csv
go run ./tools/columncheck -strips | cmp - results/simulcheck/column-strips.csv
go run ./tools/columncheck -turns | cmp - results/simulcheck/column-turns.csv
go run ./tools/columncheck -frontier | cmp - results/simulcheck/column-frontier.csv
FMATRIX_CHECK_FRONTIER=1 go test -count=1 -run '^TestArchivedFrontierVisits$' ./internal/depthplan
go run ./tools/columncheck -labels | cmp - results/simulcheck/column-labels.csv
go run ./tools/columncheck -maxima | cmp - results/simulcheck/column-maxima.csv
python3 -B tools/simulcheck/preflight.py
work=$(go test -count=1 -v ./tools/digitwork) || { printf '%s\n' "$work"; exit 1; }
printf '%s\n' "$work" | sed -n 's/^word-work,//p' | cmp - results/simulcheck/word/work.csv
plan=$(FMATRIX_CHECK_PLAN=1 go test -count=1 -v -run '^TestPortableCarryPlan$' ./tools/simulcheck) || { printf '%s\n' "$plan"; exit 1; }
printf '%s\n' "$plan" | sed -n 's/^plan,//p' | cmp - results/simulcheck/carry/packets.csv
for group in initial fp layout vector inputs depth overlap post rows triple storage tile calls sequence cross axis columns range long widths strides scatter confirm word parity energy carry chain stripe peak geometry margin lanes quartet envelope bands middle slab scaled nines adjacent fifth duet powers octets ladders twist couple joined room norms waves prefix sidon sixsum recenter weave tall; do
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
        margin) mode=--margin; series=584 ;;
        lanes) mode=--lanes; series=585 ;;
        quartet) mode=--quartet; series=586 ;;
        envelope) mode=--envelope; series=587 ;;
        bands) mode=--bands; series=588 ;;
        middle) mode=--middle; series=589 ;;
        slab) mode=--slab; series=590 ;;
        scaled) mode=--scaled; series=591 ;;
        nines) mode=--nines; series=592 ;;
        adjacent) mode=--adjacent; series=593 ;;
        fifth) mode=--fifth; series=594 ;;
        duet) mode=--duet; series=595 ;;
        powers) mode=--powers; series=596 ;;
        octets) mode=--octets; series=597 ;;
        ladders) mode=--ladders; series=598 ;;
        twist) mode=--twist; series=599 ;;
        couple) mode=--couple; series=600 ;;
        joined) mode=--joined; series=601 ;;
        room) mode=--room; series=602 ;;
        norms) mode=--norms; series=603 ;;
        waves) mode=--waves; series=604 ;;
        prefix) mode=--prefix; series=605 ;;
        sidon) mode=--sidon; series=606 ;;
        sixsum) mode=--sixsum; series=607 ;;
        recenter) mode=--recenter; series=608 ;;
        weave) mode=--weave; series=609 ;;
        tall) mode=--tall; series=610 ;;
    esac
    if [ "$group" != initial ]; then base="$base/$group"; fi
    printf '%s\n' "$group"
    if [ "$recompute" = 1 ]; then recompute_answers; fi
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
python3 -B tools/simulcheck/settle.py --margin
python3 -B tools/simulcheck/settle.py --lanes
python3 -B tools/simulcheck/settle.py --quartet
python3 -B tools/simulcheck/settle.py --envelope
python3 -B tools/simulcheck/settle.py --bands
python3 -B tools/simulcheck/settle.py --middle
python3 -B tools/simulcheck/settle.py --slab
python3 -B tools/simulcheck/settle.py --scaled
python3 -B tools/simulcheck/settle.py --nines
python3 -B tools/simulcheck/settle.py --adjacent
python3 -B tools/simulcheck/settle.py --fifth
python3 -B tools/simulcheck/settle.py --duet
python3 -B tools/simulcheck/settle.py --powers
python3 -B tools/simulcheck/settle.py --octets
python3 -B tools/simulcheck/settle.py --ladders
python3 -B tools/simulcheck/settle.py --twist
python3 -B tools/simulcheck/settle.py --couple
python3 -B tools/simulcheck/settle.py --joined
python3 -B tools/simulcheck/settle.py --room
python3 -B tools/simulcheck/settle.py --norms
python3 -B tools/simulcheck/settle.py --waves
python3 -B tools/simulcheck/settle.py --prefix
python3 -B tools/simulcheck/settle.py --sidon
python3 -B tools/simulcheck/settle.py --sixsum
python3 -B tools/simulcheck/settle.py --recenter
python3 -B tools/simulcheck/settle.py --weave
python3 -B tools/simulcheck/settle.py --tall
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
python3 -B tools/simulcheck/sensitivity.py --margin --check
python3 -B tools/simulcheck/sensitivity.py --lanes --check
python3 -B tools/simulcheck/sensitivity.py --quartet --check
python3 -B tools/simulcheck/sensitivity.py --envelope --check
python3 -B tools/simulcheck/sensitivity.py --bands --check
python3 -B tools/simulcheck/sensitivity.py --middle --check
python3 -B tools/simulcheck/sensitivity.py --slab --check
python3 -B tools/simulcheck/sensitivity.py --scaled --check
python3 -B tools/simulcheck/sensitivity.py --nines --check
python3 -B tools/simulcheck/sensitivity.py --adjacent --check
python3 -B tools/simulcheck/sensitivity.py --fifth --check
python3 -B tools/simulcheck/sensitivity.py --duet --check
python3 -B tools/simulcheck/sensitivity.py --powers --check
python3 -B tools/simulcheck/sensitivity.py --octets --check
python3 -B tools/simulcheck/sensitivity.py --ladders --check
python3 -B tools/simulcheck/sensitivity.py --twist --check
python3 -B tools/simulcheck/sensitivity.py --couple --check
python3 -B tools/simulcheck/sensitivity.py --joined --check
python3 -B tools/simulcheck/sensitivity.py --room --check
python3 -B tools/simulcheck/sensitivity.py --norms --check
python3 -B tools/simulcheck/sensitivity.py --waves --check
python3 -B tools/simulcheck/sensitivity.py --prefix --check
python3 -B tools/simulcheck/sensitivity.py --sidon --check
python3 -B tools/simulcheck/sensitivity.py --sixsum --check
python3 -B tools/simulcheck/sensitivity.py --recenter --check
python3 -B tools/simulcheck/sensitivity.py --weave --check
python3 -B tools/simulcheck/sensitivity.py --tall --check
