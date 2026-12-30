#!/usr/bin/env python3
"""Check every grouping result against its design and the orbit roster."""
import argparse
from collections import defaultdict
import csv
import gzip
import io
import math
import os
from pathlib import Path
import subprocess
from statistics import median
import sys

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools"))
from orbitcheck import report as trees

DATA = ROOT / "results" / "orbit"
HEAD = {
    "tiny": "rows cols alphabet no_signs trees partitions matrices edge_exact row_exact "
            "links_exact links_gain joint_gain links_at_k group_proved group_attained "
            "greedy_attained combined_proved old_combined mark_exact weighted_exact size_basic "
            "size_root size_exact joint_exact mark_at_k weighted_at_k size_at_k joint_at_k "
            "old_gap_at_k joint_gap_at_k old_gap joint_gap",
    "hidden": "size changes groups span series complete found true_pairs found_pairs overlap "
              "matched one given discovered plan_B work_B verified",
    "matrices": "case rows cols complete found one found_refit found_B best_of_two deep "
                "found_exact plain_sign edge_lb group_lb group_ub groups greedy_fixed_lb "
                "greedy_fixed_ub greedy_retree greedy_groups row_lb link_lb mark_lb weighted_lb "
                "size_basic size_root size_lb joint_lb combined_lb "
                "combined_ub proved verified",
}
BOOL = {"no_signs", "complete", "matched", "deep", "proved"}


def require(ok, info):
    if not ok:
        raise ValueError(info)


def parse(study, raw):
    reader = csv.DictReader(io.StringIO(raw.decode("ascii")))
    header = HEAD[study].split()
    require(reader.fieldnames == header, reader.fieldnames)
    records = []
    for r in reader:
        require(None not in r and None not in r.values(), r)
        for j, k in enumerate(header):
            v = r[k]
            if study == "matrices" and 10 <= j < 31 and not r["deep"]:
                require(not v, r)
                r[k] = None
            elif k in BOOL:
                require(v in ("true", "false"), (study, k, v))
                r[k] = v == "true"
            elif k != "case":
                require(v.isdigit(), (study, k, v))
                r[k] = int(v)
        records.append(r)
    return records


def tiny(rows):
    need = {(m, n, a, no) for m, n, a in ((4, 3, 2), (5, 3, 2), (4, 4, 2), (3, 3, 3))
            for no in (False, True)}
    for r in rows:
        m, n, a, no = key = tuple(r[k] for k in ("rows", "cols", "alphabet", "no_signs"))
        need.remove(key)
        z = math.comb(a**n+m-1, m)
        require(r["trees"] == (n+1)**(n-1) and r["partitions"] == {3: 5, 4: 15, 5: 52}[m], r)
        require(r["matrices"] == z and r["links_at_k"] <= z*n, r)
        require(max(r["edge_exact"], r["row_exact"]) <= r["links_exact"] <= z, r)
        require(r["joint_gain"] <= r["links_gain"] <= z-r["edge_exact"], r)
        require(r["edge_exact"] <= r["group_proved"] <= r["group_attained"] <= z, r)
        require(r["group_proved"] <= r["old_combined"] <= r["combined_proved"] <= z, r)
        require(r["links_exact"] <= r["mark_exact"] <= r["weighted_exact"] <= r["joint_exact"] <= z, r)
        require(r["size_basic"] <= r["size_root"] <= r["size_exact"] <= r["joint_exact"], r)
        require(r["links_at_k"] <= r["mark_at_k"] <= r["weighted_at_k"] <= r["joint_at_k"] <= z*n, r)
        require(r["size_at_k"] <= r["joint_at_k"], r)
        for suffix, count in [("", z), ("_at_k", z*n)]:
            old = r["links"+(suffix or "_exact")]
            joint = r["joint"+(suffix or "_exact")]
            gap0, gap1 = r["old_gap"+suffix], r["joint_gap"+suffix]
            require(count-old <= gap0 and count-joint <= gap1 <= gap0, r)
            require((old == count) == (gap0 == 0) and (joint == count) == (gap1 == 0), r)
        if m <= 4:
            require(r["size_at_k"] == z*n and r["size_exact"] == z, r)
        require(r["greedy_attained"] <= z, r)
        if (m, n, a) == (4, 3, 2):
            require((r["edge_exact"], r["links_exact"]) == (132, 279 if no else 267), r)
        print("tiny", key, z, *(r[k] for k in ("edge_exact", "links_exact", "mark_exact",
              "weighted_exact", "size_exact", "joint_exact", "group_proved", "old_combined", "combined_proved")))
    require(not need, need)


def hidden(rows):
    need = {(d, edits, g, span, seed)
            for d in (64, 128, 256, 512)
            for g in (1, 2, 4, 8, 16) if g == 4 or d in (128, 512)
            for edits in ((0, 1, 3, 8, 16, d) if g == 4 else (3,))
            for span in (101, 8*(d+1)+1)
            for seed in range(53201, 53221)}
    require(len(need) == 1280, "hidden roster")
    rates = defaultdict(list)
    for r in rows:
        d, e, g, span, s = key = tuple(r[k] for k in ("size", "changes", "groups", "span", "series"))
        need.remove(key)
        total = math.comb(d, 2)
        i, j, b = (r[k] for k in ("true_pairs", "found_pairs", "overlap"))
        require(i == g*math.comb(d//g, 2), r)
        require(0 <= b <= min(i, j) <= max(i, j) <= total and i+j-b <= total, r)
        require(r["matched"] == (i == b == j), r)
        require(1 <= r["found"] <= 32 and (r["complete"] or r["found"] == 1), r)
        if r["matched"]:
            require(r["given"] == r["discovered"] and r["found"] == g, r)
        if r["found"] == 1:
            require(j == total and r["one"] == r["discovered"], r)
        else:
            require(j < total, r)
        if g == 1:
            require(r["one"] == r["given"], r)
        require(all(0 < r[k] <= 2*d*d for k in ("given", "discovered", "one")), r)
        require(r["plan_B"] > 16*d and r["work_B"] in (8*d, 8*(d+r["found"])), r)
        require(r["verified"] == 15*d, r)
        rates[g, span == 101, e if e < d else "dense"].append(r)
    require(not need, list(need)[:3])
    for k, q in rates.items():
        print("hidden", k, len(q), sum(r["matched"] for r in q),
              "completed", sum(r["complete"] for r in q),
              "ops/given", round(median(r["discovered"]/r["given"] for r in q), 5))


def matrices(rows, archive):
    need = set(archive)
    deep = 0
    for r in rows:
        name = r["case"]
        need.remove(name)
        tab = archive[name]
        old = tab["both", "arithmetic", "refit", 2, 52101]
        m, n = r["rows"], r["cols"]
        require((m, n, r["one"]) == (old["rows"], old["cols"], old["price"]), r)
        require(r["best_of_two"] == min(r["one"], r["found_refit"]), r)
        require(1 <= r["found"] <= 32 and (r["complete"] or r["found"] == 1), r)
        require(r["found_refit"] <= 2*old["nnz"], r)
        if r["found"] == 1:
            require(old["price"] == r["found_refit"] and old["plan_B"] == r["found_B"], r)
        require(r["deep"] == (m <= 512 and n <= 256), r)
        require(r["verified"] == m*(35 if r["deep"] else 10), r)
        if not r["deep"]:
            continue
        deep += 1
        require(r["plain_sign"] == tab["sign", "arithmetic", "all", 1, 0]["price"], r)
        require(r["found_exact"] <= r["found_refit"], r)
        require(r["edge_lb"] <= min(r["group_lb"], r["link_lb"]), r)
        require(r["row_lb"] <= r["link_lb"], r)
        require(r["greedy_fixed_lb"] <= min(r["greedy_fixed_ub"], r["plain_sign"]), r)
        require(r["greedy_retree"] <= r["greedy_fixed_ub"], r)
        require(r["link_lb"] <= r["mark_lb"] <= r["weighted_lb"] <= r["joint_lb"], r)
        require(r["size_basic"] <= r["size_root"] <= r["size_lb"] <= r["joint_lb"], r)
        lo = max(r["group_lb"], r["joint_lb"])
        hi = min(r[k] for k in ("group_ub", "found_exact", "greedy_retree", "plain_sign", "one"))
        require(lo == r["combined_lb"] <= r["combined_ub"] == hi and r["proved"] == (lo == hi), r)
        for x in tab.values():
            require(lo <= x["multiplications"]+x["additions"], (name, lo, x))
        require(1 <= min(r["groups"], r["greedy_groups"]) <= max(r["groups"], r["greedy_groups"]) <= m, r)
    require(not need and deep == 25, (need, deep))
    print("matrices", len(rows), "deep", deep, "proved", sum(r["proved"] or 0 for r in rows))


def main():
    parser = argparse.ArgumentParser()
    flag = parser.add_mutually_exclusive_group()
    flag.add_argument("--save", action="store_true", help="run and save new results")
    flag.add_argument("--replay", action="store_true", help="check a fresh run against stored data")
    parser.add_argument("--dir", type=Path, default=DATA)
    args = parser.parse_args()
    with gzip.open(args.dir / "comparisons.csv.gz", "rb") as f:
        archive = trees.check(f.read())
    output = {}
    for study in HEAD:
        file = args.dir / (study+".csv.gz")
        if args.save:
            require(not file.exists(), file)
        else:
            with gzip.open(file, "rb") as f:
                raw = f.read()
        if args.replay or args.save:
            cmd = ["go", "run", "./tools/groupcheck", "-study", study, "-set", "all"]
            fresh = subprocess.check_output(cmd, cwd=ROOT, env=dict(os.environ, GOMAXPROCS="1"))
            if args.replay:
                require(fresh == raw, (study, "replay mismatch"))
            raw = fresh
        rows = parse(study, raw)
        if study == "matrices":
            matrices(rows, archive)
        else:
            {"tiny": tiny, "hidden": hidden}[study](rows)
        if args.save:
            output[file] = gzip.compress(raw, mtime=0)
    for path, data in output.items():
        with path.open("xb") as f:
            f.write(data)


if __name__ == "__main__":
    main()
