"""Replay the independent reference warmups before a full comparison."""
import argparse
import product_studies
import csv
import gzip
from itertools import groupby
from pathlib import Path


def require(test, message):
    if not test:
        raise ValueError(message)


def audit(base, seed, count):
    with gzip.open(base / f"product-{seed}.csv.gz", "rt") as f:
        order = list(dict.fromkeys(r["case"] for r in csv.DictReader(f)))
    seen = []
    attempts = 0
    capped = 0
    with gzip.open(base / f"settle-{seed}.csv.gz", "rt") as f:
        for case, rows in groupby(csv.DictReader(f), key=lambda r: r["case"]):
            seen.append(case)
            passed = steps = 0
            for step, items in groupby(rows, key=lambda r: r["step"]):
                chunk = list(items)
                require(steps == int(step) < 16 and passed < 2, (case, step))
                require([int(r["index"]) for r in chunk] == list(range(32)), (case, step))
                require(all(int(r["series"]) == seed and int(r["reps"]) == int(chunk[0]["reps"]) > 0
                            for r in chunk), (case, step))
                v = sorted(int(r["wall_ns"]) for r in chunk)
                require(v[0] > 0, (case, step))
                passed = passed + 1 if 10*v[28] <= 11*v[3] else 0
                steps += 1
            require(passed == 2 or steps == 16, (case, steps))
            capped += passed != 2
            attempts += steps
    require(seen == order and len(seen) == count, seed)
    print(seed, len(seen), "jobs", attempts, "warmup windows", capped, "unsettled at cap")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--confirm", action="store_true")
    mode.add_argument("--word", action="store_true")
    mode.add_argument("--parity", action="store_true")
    mode.add_argument("--energy", action="store_true")
    mode.add_argument("--carry", action="store_true")
    mode.add_argument("--chain", action="store_true")
    mode.add_argument("--stripe", action="store_true")
    mode.add_argument("--peak", action="store_true")
    mode.add_argument("--geometry", action="store_true")
    mode.add_argument("--margin", action="store_true")
    mode.add_argument("--lanes", action="store_true")
    mode.add_argument("--quartet", action="store_true")
    mode.add_argument("--envelope", action="store_true")
    mode.add_argument("--bands", action="store_true")
    mode.add_argument("--middle", action="store_true")
    mode.add_argument("--slab", action="store_true")
    mode.add_argument("--scaled", action="store_true")
    mode.add_argument("--nines", action="store_true")
    mode.add_argument("--adjacent", action="store_true")
    mode.add_argument("--fifth", action="store_true")
    mode.add_argument("--duet", action="store_true")
    mode.add_argument("--powers", action="store_true")
    mode.add_argument("--octets", action="store_true")
    mode.add_argument("--ladders", action="store_true")
    mode.add_argument("--twist", action="store_true")
    mode.add_argument("--couple", action="store_true")
    mode.add_argument("--joined", action="store_true")
    mode.add_argument("--room", action="store_true")
    mode.add_argument("--norms", action="store_true")
    mode.add_argument("--waves", action="store_true")
    product_studies.register(mode)
    selection = parser.parse_args()
    group, series, n = ("confirm", 57500, 9) if selection.confirm else ("scatter", 57400, 18)
    if selection.word:
        group, series, n = "word", 57600, 6
    if selection.parity:
        group, series, n = "parity", 57700, 18
    if selection.energy:
        group, series, n = "energy", 57800, 18
    if selection.carry:
        group, series, n = "carry", 57900, 18
    if selection.chain:
        group, series, n = "chain", 58000, 6
    if selection.stripe:
        group, series, n = "stripe", 58100, 18
    if selection.peak:
        group, series, n = "peak", 58200, 12
    if selection.geometry:
        group, series, n = "geometry", 58300, 9
    if selection.margin:
        group, series, n = "margin", 58400, 18
    if selection.lanes:
        group, series, n = "lanes", 58500, 12
    if selection.quartet:
        group, series, n = "quartet", 58600, 12
    if selection.envelope:
        group, series, n = "envelope", 58700, 18
    if selection.bands:
        group, series, n = "bands", 58800, 12
    if selection.middle:
        group, series, n = "middle", 58900, 12
    if selection.slab:
        group, series, n = "slab", 59000, 12
    if selection.scaled:
        group, series, n = "scaled", 59100, 12
    if selection.nines:
        group, series, n = "nines", 59200, 12
    if selection.adjacent:
        group, series, n = "adjacent", 59300, 12
    if selection.fifth:
        group, series, n = "fifth", 59400, 12
    if selection.duet:
        group, series, n = "duet", 59500, 12
    if selection.powers:
        group, series, n = "powers", 59600, 12
    if selection.octets:
        group, series, n = "octets", 59700, 12
    if selection.ladders:
        group, series, n = "ladders", 59800, 12
    if selection.twist:
        group, series, n = "twist", 59900, 12
    if selection.couple:
        group, series, n = "couple", 60000, 15
    if selection.joined:
        group, series, n = "joined", 60100, 12
    if selection.room:
        group, series, n = "room", 60200, 12
    if selection.norms:
        group, series, n = "norms", 60300, 9
    if selection.waves:
        group, series, n = "waves", 60400, 12
    if selection.product:
        plan = selection.product
        group, series, n = plan.name, plan.series * 100, len(plan.jobs())
    for s in (series + 1, series + 2):
        audit(Path(__file__).resolve().parents[2] / "results/simulcheck" / group / "raw", s, n)
