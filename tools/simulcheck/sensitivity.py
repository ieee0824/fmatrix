"""Aggregate the planned single-product comparisons without dropping held runs.

The last two columns combine extremes across the two orders of the SAME
input as a sensitivity check. They never promote a held primary decision.
"""
import argparse
import product_studies
from collections import Counter, defaultdict
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from sumbench import report as pairs


GROUPS = ("rows", "triple", "storage", "tile", "sequence", "cross", "axis", "columns", "range", "long", "widths", "strides", "scatter", "confirm")
BASE = pairs.ROOT / "results" / "simulcheck"


def extremes(a, b):
    """Candidate a, reference b. Never combine different machines, clocks or inputs."""
    lows, highs = [], []
    for clock in ("wall", "cpu", "thread"):
        candidate = [float(a[clock + suffix]) for suffix in ("1", "2")]
        reference = [float(b[clock + suffix]) for suffix in ("1", "2")]
        pairs.require(min(candidate + reference) > 0, (a, b))
        lows.append(min(reference) / max(candidate))
        highs.append(max(reference) / min(candidate))
    return min(lows), max(highs)


def comparisons(path):
    times = {(x["case"], x["method"]): x for x in pairs.table(path / "product_times.csv")}
    paired = {(x["case"], x["method"], x["reference"]): x
              for x in pairs.table(path / "product_paired.csv")}
    cases = {c for c, _ in times}
    for table in sorted(path.glob("product_*.csv")):
        label = table.stem[len("product_"):]
        if label in {"times", "clocks", "paired", "windows"}:
            continue
        if path.name in ("parity", "energy", "carry", "stripe", "peak", "geometry", "margin", "lanes", "quartet", "envelope", "bands", "middle", "slab", "scaled", "nines", "adjacent", "fifth", "duet", "powers", "octets", "ladders", "twist", "couple", "joined", "room", "norms", "waves", *product_studies.NAMES) and label == "primary":
            # The fastest baseline can change between orders. Bound the
            # fixed comparisons separately in their dedicated rows.
            continue
        rows = pairs.table(table)
        pairs.require(len(cases) == len(rows) and {r["case"] for r in rows} == cases, table)
        grouped = defaultdict(list)
        for r in rows:
            case, method, ref = r["case"], r["method"], r["best1"]
            pairs.require(r["best2"] == ref and r["group"] == path.name, r)
            p = paired[case, method, ref]
            pairs.require(p["result"] == r["result"], (p, r))
            for suffix in ("1", "2"):
                pairs.require(p["wall" + suffix] == r["ratio" + suffix], (p, r))
            bounds = extremes(times[case, method], times[case, ref])
            key = (case.split("-")[0], int(r["m"]), int(r["k"]), int(r["n"]), method, ref)
            grouped[key].append((p, bounds))
        for (family, m, k, n, method, ref), values in sorted(grouped.items()):
            votes = Counter(p["result"] for p, _ in values)
            decision = next(iter(votes)) if len(votes) == 1 else "held"
            observations = [(p, suffix) for p, _ in values for suffix in ("1", "2")]
            ratios = [float(p["wall" + suffix]) for p, suffix in observations]
            yield dict(group=path.name, family=family, comparison=label, m=m, k=k, n=n, method=method,
                       reference=ref, inputs=len(values), faster=votes["faster"],
                       slower=votes["slower"], held=votes["held"], joint=decision,
                       min_pairs=min(int(p["kept" + s]) for p, s in observations),
                       guard_failures=sum(p["guard" + s] != "1" for p, s in observations),
                       window_failures=sum(p["window" + s] != "1" for p, s in observations),
                       paired_wall_min=min(ratios), paired_wall_max=max(ratios),
                       extreme_min=min(lo for _, (lo, _) in values),
                       extreme_max=max(hi for _, (_, hi) in values))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--word", action="store_true", help="report signed table comparisons separately")
    mode.add_argument("--parity", action="store_true", help="report each fixed comparison for odd radices")
    mode.add_argument("--energy", action="store_true", help="report each fixed comparison for digit checks")
    mode.add_argument("--carry", action="store_true", help="report each fixed comparison for carry compression")
    mode.add_argument("--chain", action="store_true", help="report comparisons for linked checks")
    mode.add_argument("--stripe", action="store_true", help="report comparisons for right check columns")
    mode.add_argument("--peak", action="store_true", help="certify packed integer sums after multiplication")
    mode.add_argument("--geometry", action="store_true", help="compare independent and coupled lower digits with global energy checks")
    mode.add_argument("--margin", action="store_true", help="use an a posteriori margin to avoid extra check rows")
    mode.add_argument("--lanes", action="store_true", help="confirm questionable carry bounds using partial supports on either side")
    mode.add_argument("--quartet", action="store_true", help="combine four ternary rows with packed carry words")
    mode.add_argument("--envelope", action="store_true", help="reuse the output for the primary and choose an interval from ternary tails")
    mode.add_argument("--bands", action="store_true", help="sparse checks shared by interleaved right triples")
    mode.add_argument("--middle", action="store_true", help="right triple checks using middle digits only")
    mode.add_argument("--slab", action="store_true", help="four-column products with bounded inner panels")
    mode.add_argument("--scaled", action="store_true", help="turn inexact integer accumulation into detectable overflow")
    mode.add_argument("--nines", action="store_true", help="compare eight and nine triples per check at fixed depth")
    mode.add_argument("--adjacent", action="store_true", help="pack a pair of rows and overlapping right columns")
    mode.add_argument("--fifth", action="store_true", help="recover ten outputs from four products and five-trit bytes")
    mode.add_argument("--duet", action="store_true", help="recover five outputs from two products of a shared column")
    mode.add_argument("--powers", action="store_true", help="compare five-column shifts with exact power-of-two remainders")
    mode.add_argument("--octets", action="store_true", help="recover eight columns from three exact observations at depth 331")
    mode.add_argument("--ladders", action="store_true", help="compare chained projections and selective recovery at larger inner dimensions")
    mode.add_argument("--twist", action="store_true", help="compare two-word accumulation with separate decoding over long inner dimensions")
    mode.add_argument("--couple", action="store_true", help="compare shared checks and local recovery for two rows by three columns")
    mode.add_argument("--joined", action="store_true", help="compare scalar checks placed in the same product as six outputs")
    mode.add_argument("--room", action="store_true", help="compare in-place panel schedules with compressed inputs on each call")
    mode.add_argument("--norms", action="store_true", help="compare two compact sums and a common check across long intervals")
    mode.add_argument("--waves", action="store_true", help="add compressed products in their final destination with depth panels")
    product_studies.register(mode)
    args = parser.parse_args()
    if args.product:
        path = BASE / args.product.name
        pairs.emit(list(comparisons(path)), path / "sensitivity.csv", args.check)
        return
    if args.word or args.parity or args.energy or args.carry or args.chain or args.stripe or args.peak or args.geometry or args.margin or args.lanes or args.quartet or args.envelope or args.bands or args.middle or args.slab or args.scaled or args.nines or args.adjacent or args.fifth or args.duet or args.powers or args.octets or args.ladders or args.twist or args.couple or args.joined or args.room or args.norms or args.waves:
        chosen = next(k for k in ("word", "parity", "energy", "carry", "chain", "stripe", "peak", "geometry", "margin", "lanes", "quartet", "envelope", "bands", "middle", "slab", "scaled", "nines", "adjacent", "fifth", "duet", "powers", "octets", "ladders", "twist", "couple", "joined", "room", "norms", "waves") if getattr(args, k))
        path = BASE / chosen
        pairs.emit(list(comparisons(path)), path / "sensitivity.csv", args.check)
        return
    out = [r for group in GROUPS for r in comparisons(BASE / group)]
    pairs.emit(out, BASE / "sensitivity.csv", args.check)


if __name__ == "__main__":
    main()
