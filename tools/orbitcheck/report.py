#!/usr/bin/env python3
"""Validate the full structural roster, without reading weights by default."""
import argparse
import csv
import gzip
import io
import os
from pathlib import Path
from statistics import median
import subprocess

ROOT = Path(__file__).resolve().parents[2]
DATA = ROOT / "results" / "orbit" / "comparisons.csv.gz"
FIELDS = ("set case family rows cols nnz group objective search passes seed candidates "
          "weight price residuals offsets negative roots multiplications additions "
          "plan_B work1_B work4_B verified").split()
GROUPS = {"plain": 0, "sign": 0, "shift": 1, "both": 1, "groups": 4, "wrong": 4}
PRICES = ("arithmetic", "residual")
SEEDS = range(52101, 52105)


def require(truth, info):
    if not truth:
        raise ValueError(info)


def matrices():
    cases = {}

    def record(name, cohort, family, m, n, nnz=None):
        require(name not in cases, name)
        cases[name] = (cohort, family, m, n, nnz)

    def walk(kind, m, n, groups, changes):
        record(f"{kind}-m{m}-k{n}-g{groups}-e{changes}", "synthetic", kind, m, n)

    for d in (64, 128, 256, 512, 1024):
        walk("walk", d, d, 1, 1)
        walk("branch", d, d, 4, 3)
    for d in (128, 512):
        walk("walk", d, d, 1, d)
        for e in (d, 0, d//8):
            walk("branch", d, d, 4, e)
        for tag in ("iid", "sparse", "column", "offset", "duplicate", "triangular"):
            record(f"{tag}-{d}", "synthetic", "control", d, d)
    for m in (384, 4096):
        walk("branch", m, 128, 1, 4)
        walk("walk", m, 128, 4, m//64)
    with (ROOT / "results/row-order/varied/cases.csv").open(newline="") as f:
        for r in csv.DictReader(f):
            record(r["case"], "public", r["band"], int(r["m"]), 128, int(r["nnz"]))
    for k in ("head", "q0", "down0", "q11", "down11", "q23", "down23"):
        record("digits-"+k, "weights", "weights", 384, 128)
    require(len(cases) == 69, "fixture roster")
    return cases


def settings(n):
    for g in GROUPS:
        for obj in PRICES:
            if n <= 256:
                yield g, obj, "all", 1, 0
                yield g, obj, "sparse", 1, 0
            if g in ("both", "groups"):
                if n <= 256:
                    yield g, obj, "chart", 1, 52101
                yield g, obj, "near", 2, 52101
                for seed in SEEDS:
                    for passes in (1, 2, 8):
                        yield g, obj, "refit", passes, seed
            else:
                yield g, obj, "refit", 2, 52101


def counts(r, meta):
    info = (r["case"], r["group"], r["objective"], r["search"], r["passes"], r["seed"])
    cohort, family, m, n, known_nnz = meta
    require((r["set"], r["family"], r["rows"], r["cols"]) == (cohort, family, m, n), info)
    nnz = r["nnz"]
    require(0 <= nnz <= m*n and known_nnz in (None, nnz), info)
    g = GROUPS[r["group"]]
    arithmetic = r["objective"] == "arithmetic"
    w, b, linked = r["residuals"], r["offsets"], n-r["roots"]
    require(0 <= w <= m*n and 0 <= b <= g*n and 0 <= linked < n, info)
    require(0 <= r["negative"] <= linked, info)
    if r["group"] in ("plain", "shift"):
        require(r["negative"] == 0, info)
    require(r["multiplications"] == w+b and r["additions"] == w+b+linked, info)
    price = 2*(w+b)+linked if arithmetic else w
    require(r["price"] == price <= r["weight"], info)
    if arithmetic:
        require(r["weight"] <= 2*nnz, info)
    if r["search"] in ("all", "sparse", "refit"):
        require(r["weight"] == price, info)
    pairs = n*(n+1)//2
    actual = r["candidates"]
    if r["search"] == "sparse":
        require(n <= actual <= pairs, info)
    elif r["search"] == "all":
        require(actual == pairs, info)
    else:
        expected = r["passes"] * (pairs if r["search"] == "chart" else n)
        require(actual == expected + arithmetic*n, info)
    # Native 64-bit plan header. Capacities of all backing arrays
    # are exact. No label table is required for one or zero groups.
    require(r["plan_B"] == 176+16*n+12*(w+b)+(4*m if g > 1 and b else 0), info)
    require(r["work1_B"] == 8*(n+(g if b else 0)), info)
    require(r["work4_B"] == 4*r["work1_B"] and r["verified"] == 5*m, info)


def check(raw):
    cases = matrices()
    roster = {name: set(settings(meta[3])) for name, meta in cases.items()}
    records = {name: {} for name in cases}
    stream = csv.DictReader(io.StringIO(raw.decode("ascii")))
    require(stream.fieldnames == FIELDS, stream.fieldnames)
    for r in stream:
        require(None not in r and None not in r.values(), "shifted columns")
        for k in FIELDS[3:6]+FIELDS[9:]:
            require(r[k].isdigit(), (k, r[k]))
            r[k] = int(r[k])
        name = r["case"]
        key = tuple(r[k] for k in FIELDS[6:11])
        require(name in cases and key in roster[name], (name, key))
        roster[name].remove(key)
        counts(r, cases[name])
        records[name][key] = r
    for name, table in records.items():
        require(not roster[name], (name, len(roster[name])))
        require(len(set(r["nnz"] for r in table.values())) == 1, name)
        for g in ("both", "groups"):
            for obj in PRICES:
                for seed in SEEDS:
                    v = [table[g, obj, "refit", p, seed]["price"] for p in (1, 2, 8)]
                    require(v == sorted(v, reverse=True), (name, v))
        if cases[name][3] > 256:
            continue
        for key, r in table.items():
            g, obj = key[:2]
            p = table[g, obj, "all", 1, 0]["price"]
            require(p <= r["price"], (name, key))
            if r["search"] == "sparse":
                require(p == r["price"], (name, key))
            ar = table[g, "arithmetic", "all", 1, 0]["price"]
            wt = table[g, "residual", "all", 1, 0]["price"]
            require(2*wt <= ar <= r["multiplications"]+r["additions"], (name, key))
            require(wt <= r["residuals"], (name, key))
        # More offsets can increase arithmetic because each nonzero
        # offset is charged. Inclusion is valid for Residual only.
        for obj in PRICES:
            opt = {g: table[g, obj, "all", 1, 0]["price"] for g in GROUPS}
            require(opt["plain"] >= max(opt["sign"], opt["shift"]), opt)
            require(min(opt["sign"], opt["shift"]) >= opt["both"], opt)
            require(opt["sign"] >= max(opt["groups"], opt["wrong"]), opt)
            if obj == "residual":
                require(opt["both"] >= max(opt["groups"], opt["wrong"]), opt)
    require(sum(map(len, records.values())) == 5680, "size")
    return records


def describe(records):
    print("matrices", len(records), "plans", sum(map(len, records.values())),
          "outputs", sum(r["verified"] for t in records.values() for r in t.values()))
    for cohort in ("synthetic", "public", "weights"):
        keep = [t for t in records.values()
                if next(iter(t.values()))["set"] == cohort
                and next(iter(t.values()))["cols"] <= 256]
        for g in ("both", "groups"):
            print(cohort, g, "exact cases", len(keep))
            for obj in PRICES:
                sparse = [t[g, obj, "sparse", 1, 0]["candidates"] /
                          t[g, obj, "all", 1, 0]["candidates"] for t in keep]
                print(obj, "sparse visits/all median", f"{median(sparse):.5f}")
                for p in (1, 2, 8):
                    ratios, missed_zero = [], 0
                    for t in keep:
                        opt = t[g, obj, "all", 1, 0]["price"]
                        for seed in SEEDS:
                            price = t[g, obj, "refit", p, seed]["price"]
                            if opt:
                                ratios.append(price/opt)
                            else:
                                missed_zero += price != 0
                    print("passes", p, "positive opt", len(ratios), "missed zero", missed_zero,
                          "median", f"{median(ratios):.6f}", "max", f"{max(ratios):.6f}")


def main():
    p = argparse.ArgumentParser()
    action = p.add_mutually_exclusive_group()
    action.add_argument("--save", type=Path, help="verify CSV and create a new gzip file")
    action.add_argument("--replay", action="store_true", help="re-run all fixtures and compare byte for byte")
    p.add_argument("--fixtures", type=Path, default=ROOT / "build" / "row-groups-inputs")
    p.add_argument("--file", type=Path, default=DATA)
    args = p.parse_args()
    if args.save:
        raw = args.save.read_bytes()
    else:
        with gzip.open(args.file, "rb") as f:
            raw = f.read()
    records = check(raw)
    if args.save:
        args.file.parent.mkdir(parents=True, exist_ok=True)
        with args.file.open("xb") as f:
            f.write(gzip.compress(raw, mtime=0))
    if args.replay:
        cmd = ["go", "run", "./tools/orbitcheck", "-set", "all", "-fixtures", str(args.fixtures)]
        other = subprocess.check_output(cmd, cwd=ROOT, env=dict(os.environ, GOMAXPROCS="1"))
        require(raw == other, "replay mismatch")
    describe(records)


if __name__ == "__main__":
    main()
