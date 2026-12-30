#!/usr/bin/env python3
"""Check structural experiments and summarize paired per-matrix quantities.

A ratio below one means less of the measured quantity. It is not a
speedup. Empty denominators are counted, and omitted from ratios.
"""
import argparse
import csv
import io
import itertools as it
from fractions import Fraction
from pathlib import Path
from statistics import median

BASE = Path(__file__).resolve().parents[2] / "results" / "mergebench"
ROSTERS = {
    "tiers": ("request", [(x,) for x in (2, 3, 4, 5, 8, 16, 32, 64)]),
    "rotations": ("seed request max_passes", it.product(("balanced", "guard", "prefix"), (1, 3, 7), (1, 3))),
    "schedules": ("base method", it.product((3, 4, 6, 8), ("growth", "integer", "refined", "optimal"))),
    "excess": ("allowance", [(x,) for x in (0, 1, 3, 7, 15, 31)]),
    "components": ("request", [(x,) for x in (0, 2, 4, 8, 16, 32)]),
    "rounded": ("P Q", ((1, 1), (1, 4), (4, 1), (4, 4), (4, 16), (16, 16))),
    "tapes": ("method", [(x,) for x in ("tree", "binary", "fold", "trim", "first")]),
    "runs": ("limit price", it.product((2, 4, 0), (0, 1, 2, 4, 8, 32))),
    "stages": ("limit shared_price", it.product((3, 4, 0), (0, 1, 3, 6, 12))),
    "reverse": ("method", [(x,) for x in ("fixed", "binary", "growth", "forward", "reverse")]),
    "encoding": ("method", [(x,) for x in ("binary", "fold", "runs", "bytes", "rings", "carry")]),
    "capacity": ("", [()]),
    "live": ("radius", [(x,) for x in range(5)]),
}
ROSTERS = {k: (f.split(), list(v)) for k, (f, v) in ROSTERS.items()}


def require(ok, msg):
    if not ok:
        raise ValueError(msg)


def read(path):
    with path.open(newline="", encoding="utf8") as f:
        for row in csv.DictReader(f):
            require(None not in row and None not in row.values(), row)
            yield {k: int(x) if x.isdigit() else x for k, x in row.items()}


def load(base):
    tree = {}
    old = {}
    for r in read(base / "counts.csv"):
        c = r["case"]
        name = r["method"]
        require((c, name) not in old, r)
        old[c, name] = r
        if name == "tree":
            tree[c] = r
    names = {r["case"] for r in read(base.parent / "row-order/varied/cases.csv")}
    null = {"null-" + c for c in names}
    require(len(tree) == 80 and len(names) == 28 and (names | null) <= tree.keys(), "case roster")
    groups = {"public": sorted(names), "null": sorted(null), "generated": sorted(tree.keys() - names - null)}
    active = {}
    tables = {}
    for source, (fields, keys) in ROSTERS.items():
        rows = {}
        for r in read(base / (source + ".csv")):
            c = r["case"]
            tag = (c,) + tuple(r[k] for k in fields)
            require(tag not in rows and c in tree, tag)
            require(all(r[k] == tree[c][k] for k in ("m", "k", "nnz", "group")), r)
            require(r["exact"] == tree[c]["adds"] and r["active"] == active.setdefault(c, r["active"]), r)
            if "muls" in r:
                require(r["muls"] == tree[c]["muls"], r)
            if "adds" in r and source != "components":
                require(r["adds"] >= r["exact"], r)
            if "payload_B" in r:
                require(0 <= r["payload_B"] <= r["retained_B"], r)
            rows[tag] = r
        require(set(rows) == {(c,) + k for c in tree for k in keys}, source + " row key mismatch")
        tables[source] = rows
    audit(tables, tree, old)
    return groups, tables


def audit(tables, tree, old):
    for c, p in tree.items():
        m, n, d = p["m"], p["k"], p["adds"]
        active = tables["tiers"][c, 2]["active"]
        for k, in ROSTERS["tiers"][1]:
            r = tables["tiers"][c, k]
            require(r["adds"] == r["bottom"] + r["other"] <= d*r["factor"] and
                    (k < active or r["adds"] == d) and r["symbols"] <= 2*p["nnz"], r)
        for seed, k, passes in ROSTERS["rotations"][1]:
            r = tables["rotations"][c, seed, k, passes]
            method = {"balanced": "half", "guard": "guard", "prefix": "chain"}[seed]
            # Removing empty inputs can change the midpoint of a balanced tree.
            if seed != "balanced":
                require(r["initial"] == old[c, method]["adds"], r)
            require(d <= r["adds"] <= tables["rotations"][c, seed, k, 1]["adds"] <= r["initial"], r)
        for b, method in ROSTERS["schedules"][1]:
            r = tables["schedules"][c, b, method]
            best = tables["schedules"][c, b, "optimal"]
            near = tables["schedules"][c, b, "refined"]
            price = lambda row: Fraction(row["num"], row["den"])
            lo = Fraction(r["lower_num"], r["lower_den"])
            require(r["budget"] == best["budget"] >= r["splits"] and
                    lo <= price(best) <= price(near) < lo + Fraction(1, 4) and
                    price(best) <= price(r) and d <= r["adds"] <= r["initial"] <= price(r)*d, r)
        for a, in ROSTERS["excess"][1]:
            r = tables["excess"][c, a]
            require(r["mandatory"] == old[c, "guard"]["mandatory"] <= r["lower"] <= d and
                    r["solved"] == int(r["mandatory"] + a >= d) and
                    (r["lower"] == d if r["solved"] else r["lower"] > r["mandatory"] + a), r)
        for k, in ROSTERS["components"][1]:
            r = tables["components"][c, k]
            v = tables["components"][c, 0]["adds"]
            require(r["component_exact"] == v <= d and v <= r["adds"] <= v*r["factor"]
                    and r["pairs"] == old[c, "guard"]["mandatory"], r)
        for a, b in ROSTERS["rounded"][1]:
            r = tables["rounded"][c, a, b]
            mult = Fraction(b+1, b)**max(0, active.bit_length()-1)
            if r["dense"] == "false":
                mult *= Fraction(a+1, a)
            require(r["lower"] <= d <= r["adds"] <= mult*r["lower"], r)
        t = tables["tapes"]
        root, binary, fold, trim, first = [t[c, k] for k in ("tree", "binary", "fold", "trim", "first")]
        require(all(root[k] == p[k] for k in ("payload_B", "retained_B", "work1_B")), root)
        require(binary["refs"] == 2*d+m and fold["refs"] == trim["refs"] and
                fold["headers"] == trim["headers"] + trim["extra"] and
                d+trim["extra"] == trim["adds"] and 2*trim["upper"] <= 3*trim["extra"], trim)
        rev = tables["reverse"]
        for name, in ROSTERS["reverse"][1]:
            r = rev[c, name]
            require(r["adds"] - d == r["reverse_adds"] - r["opt_reverse"] >= 0 and
                    r["opt_reverse"] == rev[c, "fixed"]["opt_reverse"] and
                    r["reverse_adds"] <= r["opt_reverse"] * r["cover"] and
                    r["adds"] * r["den"] <= r["num"] * d and r["splits"] <= r["budget"], r)
            if name != "fixed":
                require(r["cover"] >= rev[c, "reverse"]["cover"], r)
        require(rev[c, "fixed"]["cover"] == max(1, (active+1).bit_length()-1), c)
        require(rev[c, "binary"]["adds"] == tables["tiers"][c, 2]["adds"], c)
        for name, k in (("growth", "growth"), ("forward", "optimal")):
            r = rev[c, name]
            z = tables["schedules"][c, 4, k]
            require(r["adds"] == z["initial"] and r["degrees"] == z["degrees"] and
                    r["splits"] == z["splits"] and r["budget"] == z["budget"], r)
        enc = tables["encoding"]
        for name, in ROSTERS["encoding"][1]:
            r = enc[c, name]
            require(r["adds"] == d and r["index_B"] <= r["payload_B"] and
                    r["index_bits"] in (16, 32) and r["work4_B"] == 4*r["work1_B"], r)
            if name in ("binary", "fold", "runs"):
                y = t[c, name] if name != "runs" else tables["runs"][c, 0, 4]
                require(all(r[k] == y[k] for k in
                            ("refs", "index_bits", "payload_B", "retained_B", "work1_B", "work4_B")), r)
        byte = enc[c, "bytes"]
        require(0 <= byte["index_B"] - byte["lower_B"] <= 20 and
                byte["lower_B"] <= enc[c, "runs"]["index_B"], byte)
        require(enc[c, "carry"]["index_B"] <= min(enc[c, name]["index_B"] for name in ("fold", "runs")), c)
        v = tables["capacity"][c,]
        require(first["work1_B"] == 8*v["first"] and v["early"] <= v["first"] and
                v["early_area"] <= v["first_area"] and v["shared"] == fold["named"] and
                d <= v["lower4"] <= v["lower2"] <= v["one"] <= v["no_reuse"] and
                v["lower4"] <= v["upper4"] and v["lower2"] <= v["upper2"], v)
        for k in range(5):
            r = tables["live"][c, k]
            require(r["before"] == v["first"] and r["before_area"] == v["first_area"] and
                    r["work_B"] == 8*r["after"] and r["travel"] <= m*k, r)
            prev = tables["live"][c, max(0, k-1)]
            require((r["after"], r["area"], r["travel"]) <= (prev["after"], prev["area"], prev["travel"]), r)

        for key in ("runs", "stages"):
            for mode in ROSTERS[key][1]:
                r = tables[key][(c,) + mode]
                j = r.get("groups", 0)
                check_price = r["refs"] + r["price"]*r["runs"] + r.get("shared_price", 0)*j
                require(r["cost"] == check_price and r["refs"] <= 2*d+m and
                        r["index_bits"] in (16, 32) and r["work4_B"] == r["work1_B"]*4, r)
                count = binary["named"] - r["expanded"] - r.get("out_expanded", 0)
                require(r["work1_B"] == 8*(1+n+p["muls"]+count), r)
                flags = 8*((p["muls"] + r["refs"]+63)//64)
                variable = r["refs"] * (r["index_bits"]//8) + r["runs"]*8 + j*12 + flags
                fixed = binary["payload_B"] - binary["refs"]*(binary["index_bits"]//8)
                fixed -= 8*((p["muls"]+binary["refs"]+63)//64)
                require(r["payload_B"] == fixed + variable, r)
                if key == "stages":
                    require(r["cost"] <= r["base_cost"] and r["price"] == 4 and
                            r["trials"] + r["out_trials"] <= d + 2*m, r)
                    if r["limit"] in (0, 4):
                        require(r["base_cost"] == tables["runs"][c, r["limit"], 4]["cost"], r)


def comparisons(source, r, tapes):
    def cmp(a, b):
        return a, b, r[a], r[b]

    if source in {"tiers", "rotations", "schedules", "components", "rounded"}:
        yield cmp("adds", "exact")
    if source in {"rotations", "schedules"}:
        yield cmp("adds", "initial")
    if source in {"excess", "rounded"}:
        yield cmp("lower", "exact")
    if source == "components":
        yield cmp("adds", "component_exact")
    if source == "schedules":
        yield cmp("splits", "budget")
    if source == "reverse":
        yield cmp("adds", "exact")
        yield cmp("reverse_adds", "opt_reverse")
    if source in {"tapes", "runs", "stages", "encoding"}:
        for metric in ("payload_B", "retained_B", "work1_B", "work4_B"):
            for base in ("tree", "binary"):
                yield metric, base, r[metric], tapes[r["case"], base][metric]
    if source == "stages":
        yield cmp("cost", "base_cost")
    if source == "live":
        yield cmp("after", "before")
        yield cmp("area", "before_area")
    if source == "capacity":
        yield cmp("early", "first")
        yield cmp("early_area", "first_area")
        for k in ("exact", "one", "lower2", "upper2", "lower4", "upper4"):
            yield cmp(k, "no_reuse")


def fmt(value):
    return f"{float(value):.8f}"


def summary(groups, tables):
    for group, cases in groups.items():
        for source, rows in tables.items():
            for key in ROSTERS[source][1]:
                terms = [comparisons(source, rows[(c,) + key], tables["tapes"]) for c in cases]
                for choice in zip(*terms, strict=True):
                    metric, base = choice[0][:2]
                    a = [x for _, _, x, _ in choice]
                    b = [y for _, _, _, y in choice]
                    z = [Fraction(x, y) for x, y in zip(a, b) if y]
                    yield [group, source, "/".join(map(str, key)), metric, base, len(a),
                           sum(x < y for x, y in zip(a, b)), sum(x == y for x, y in zip(a, b)),
                           sum(x > y for x, y in zip(a, b)), len(z), fmt(min(z)) if z else "",
                           fmt(median(z)) if z else "", fmt(max(z)) if z else ""]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--base", type=Path, default=BASE)
    args = parser.parse_args()
    groups, tables = load(args.base)
    print("checked", sum(map(len, tables.values())), "rows")
    buf = io.StringIO(newline="")
    w = csv.writer(buf, lineterminator="\n")
    w.writerow("set experiment parameters metric baseline total less equal greater ratios min median max".split())
    w.writerows(summary(groups, tables))
    path = args.base / "search_summary.csv"
    data = buf.getvalue().encode()
    if args.check:
        require(path.read_bytes() == data, path)
    else:
        path.write_bytes(data)


if __name__ == "__main__":
    main()
