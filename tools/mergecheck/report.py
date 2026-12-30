#!/usr/bin/env python3
"""Replay or cross-check the structural experiments. No stopwatch is involved."""
import argparse
import csv
from collections import defaultdict
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[2]
DATA = ROOT / "results" / "mergebench"
SPECS = {
    "budgets": ("budget", 140),
    "million": ("budget -curve 1000000", 17),
    "price_interval": ("priceinterval", 1),
    "transfers": ("transfers", 8),
    "frontier": ("frontier -max 256", 84),
    "wide": ("wide -max 256 -big", 9),
    "reclass": ("reclass -sweep -probes", 140),
    "offsets": ("offsets -audit", 1),
    "offset_families": ("offsets -n 32", 240),
    "recoverbasis": ("recoverbasis -max 256 -seed 91", 24),
    "fragile": ("fragile", 136),
    "fragile1024": ("fragile -r=32 -family=pooled -seed=4723", 34),
}


def require(ok, info):
    if not ok:
        raise ValueError(info)


def table(name):
    with (DATA / (name + ".csv")).open(newline="") as file:
        rows = list(csv.DictReader(file))
    require(rows and all(None not in r and None not in r.values() for r in rows), name)
    return rows


def groups(rows, keys, label="method"):
    g = defaultdict(dict)
    for r in rows:
        k = tuple(r[s] for s in keys.split())
        require(r[label] not in g[k], (k, r[label]))
        g[k][r[label]] = r
    return g


def budgets(ts):
    ref = {(r["active"], r["budget"]): r for r in table("designs") if r["scale"] == "1"}
    require(len(ref) == len(ts["budgets"]), "previous roster")
    for r in ts["budgets"]:
        old = ref.pop((r["active"], r["budget"]))
        require(all(r["level_"+x] == old["reverse_"+x] for x in ("cover", "splits")), r)
        require(int(r["degree"]) <= int(r["maxdegree"]) and int(r["splits"]) <= int(r["budget"]), r)
        require(r["lower"] == r["cover"] and r["split_exact"] == "true", r)
        require(int(r["price_lower"]) <= int(r["split_lower"]) == int(r["attained"]), r)
        require(int(r["cover"]) <= int(r["level_cover"]), r)
    q = {int(r["target"]): r for r in ts["million"]}
    require(set(q) == set(range(3, 20)), "million series")
    last = None
    for k in sorted(q):
        r = q[k]
        require(r["active"] == "1000000" and r["exact"] == "true" and r["lower"] == r["splits"], r)
        require(int(r["cover"]) == k and (last is None or last > int(r["splits"])), r)
        last = int(r["splits"])
    p, = ts["price_interval"]
    require(int(p["checked"]) == int(p["last_d"])-int(p["first_d"])+1
            == sum(int(p["extra"+str(i)]) for i in range(4)), p)
    require(p["splits_at_million"] == q[int(p["w"])]["splits"], p)
    for r in ts["budgets"]:
        if r["active"] == "1000000":
            b = int(r["budget"])
            require(min(k for k in q if int(q[k]["splits"]) <= b) == int(r["cover"]), r)
    for methods in groups(ts["transfers"], "case").values():
        require(int(methods["flow"]["weighted_transfers"]) <=
                int(methods["greedy"]["weighted_transfers"]), methods)


def products(ts):
    for r in ts["frontier"]:
        require(int(r["selected"]) <= int(r["operations"]), r)
        if not r["work"]:
            continue
        terms = ("meets products base_products base_adds differences restores shift_setup "
                 "shift_adds shift_products center_adds recenters output_adds").split()
        require(sum(int(r[k]) for k in terms) == int(r["operations"]), r)
        require(int(r["cancelled"]) <= int(r["meets"]) <= int(r["transfers"])//2, r)
    for r in ts["wide"]:
        for k in ("affine", "center", "combined", "left", "right"):
            require(sum(int(r[k+"_"+z]) for z in ("adds", "muls", "setup")) == int(r[k+"_ops"]), r)
    for r in ts["reclass"]:
        require(int(r["value_selected"]) + int(r["value_discarded"]) == int(r["value_paid"]), r)
        r["width"] = r["m"] if r["direction"] == "BtAt" else r["w"]
    for d in groups(ts["reclass"], "case seed width", "direction").values():
        require(set(d) == {"AB", "BtAt"}, d)
        x, y = d["AB"], d["BtAt"]
        require((x["m"], x["d"], x["w"]) == (y["w"], y["d"], y["m"]), d)
    for r in ts["recoverbasis"]:
        require(int(r["verified_outputs"]) == int(r["n"])**2, r)
    a, = ts["offsets"]
    require(int(a["cases"]) == 512*64 and int(a["balanced_optimal"]) >= int(a["optimal_results"]), a)
    for d in groups(ts["offset_families"], "family source").values():
        require(int(d["balanced"]["weight"]) <= int(d["choose"]["weight"]) <= int(d["keep"]["weight"]), d)


def fragile(rows):
    for group in groups(rows, "family seed n case direction").values():
        s, g, e = [group[k] for k in ("static", "guarded", "immediate")]
        for method, r in group.items():
            require(int(r["verified_cells"]) == int(r["n"])**2, r)
            require((r["sum"], r["abs_sum"]) == (s["sum"], s["abs_sum"]), r)
            require(int(r["operations"]) == sum(int(r[k]) for k in ("products", "adds", "negations")), r)
            if method in ("primitive", "majority", "dense", "static"):
                continue
            for k in ("adds", "products", "edges", "pairs", "cancelled"):
                require(r[k] == g[k], (k, r))
            if method in ("positive", "ready"):
                require(int(r["negations"]) <= int(e["negations"]), r)
            if method != "deferred":
                require(int(r["operations"]) <= int(s["operations"]), r)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--replay", action="store_true", help="also regenerate all CSVs and compare bytes")
    args = ap.parse_args()
    ts = {}
    for name, (command, count) in SPECS.items():
        if args.replay:
            cmd = ["go", "run"] + ("./tools/mergecheck/" + command).split()
            out = subprocess.check_output(cmd, cwd=ROOT)
            require(out == (DATA / (name+".csv")).read_bytes(), command)
        ts[name] = table(name)
        require(len(ts[name]) == count, name)
    budgets(ts)
    products(ts)
    fragile(ts["fragile"] + ts["fragile1024"])
    print("checked", sum(map(len, ts.values())), "records from", len(ts), "structural tables")


if __name__ == "__main__":
    main()
