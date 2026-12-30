#!/usr/bin/env python3
"""Check the hierarchy and retained-plus-work experiments against the original rows."""
import argparse
import csv
import io
import itertools
from fractions import Fraction
from statistics import median

from search_report import BASE, fmt, load, read, require

CAPS = (2, 3, 4, 8, 0)
CONNECTORS = ("flat", "ends", "balanced", "left", "minimax")
FORMS = ("bytes", "runs", "one", "four")


def rows(source, cases, limits, methods, ref):
    out = {}
    for r in read(BASE / (source + ".csv")):
        c = r["case"]
        key = (c, r["limit"], r["method"])
        require(key not in out and c in cases, key)
        old = ref[c, "growth"]
        require(all(r[k] == old[k] for k in ("m", "k", "nnz", "group", "active", "exact")), r)
        out[key] = r
    require(set(out) == set(itertools.product(cases, limits, methods)), source)
    return out


def audit(tables, cases):
    ref = tables["reverse"]
    h = rows("hierarchy", cases, CAPS, ("design", "priced") + CONNECTORS, ref)
    f = rows("footprint", cases, (2, 4, 0), FORMS, ref)
    for (c, limit, name), r in h.items():
        ctrl = ref[c, "growth"]
        priced = h[c, limit, "priced"]
        fits = r["width"] <= (limit or max(2, r["active"])) and r["splits"] <= r["budget"]
        require((r["fits"] == "true") == fits and (fits or name in ("ends", "flat")), r)
        require(r["initial_lower"] <= r["initial_cover"] <= r["initial_lower"]+1, r)
        require(r["price_lower"] <= r["split_lower"] <= r["attained"], r)
        require((r["certified"] == "true") == (r["split_lower"] == r["attained"]), r)
        require(r["initial_lower"] <= r["lower"] <= priced["cover"] <= r["initial_cover"], r)
        require(r["lower"] == r["initial_lower"] + (r["split_lower"] > r["budget"]), r)
        require(not fits or r["cover"] >= r["lower"], r)
        require(r["budget"] == ctrl["budget"] and r["opt_reverse"] == ctrl["opt_reverse"], r)
        require(r["muls"] == ctrl["muls"] and r["rows"] <= r["nnz"] and r["symbols"] <= 2*r["nnz"], r)
        require(r["reverse_adds"] - r["opt_reverse"] == r["adds"] - r["exact"] >= 0, r)
        require(r["reverse_adds"] <= r["cover"]*r["opt_reverse"], r)
        if name in CONNECTORS:
            require(r["cover"] <= priced["cover"] and r["pieces"] == priced["pieces"], r)
            require(r["adds"] >= h[c, limit, "flat"]["adds"], r)
        if name in ("minimax", "balanced", "left"):
            require(r["splits"] <= priced["splits"] and r["height"] >= h[c, limit, "minimax"]["height"], r)
        if not limit:
            require(r["lower"] <= ref[c, "reverse"]["cover"], r)
    for (c, limit, name), r in f.items():
        require(0 <= r["index_B"] <= r["payload_B"] <= r["retained_B"], r)
        require(r["work1_B"]*4 == r["work4_B"], r)
        for width, method in ((1, "one"), (4, "four")):
            target = "total%d_B" % width
            require(r[target] == r["retained_B"] + r["work%d_B" % width], r)
            require(r[target] >= f[c, limit, method][target], r)
            if name == method:
                require(r[target] == r["lower_B"], r)
        if name == "bytes" and not limit:
            require(all(r[k] == tables["encoding"][c, "bytes"][k]
                        for k in ("refs", "runs", "index_B", "retained_B", "work1_B", "work4_B")), r)
        if name == "runs":
            require(all(r[k] == tables["runs"][c, limit, 4][k]
                        for k in ("refs", "runs", "retained_B", "work1_B", "work4_B")), r)
    return h, f


def comparison(group, cap, name, control, metric, pairs):
    v = [(a[metric], b[metric]) for a, b in pairs]
    q = [Fraction(x, y) for x, y in v if y]
    return [group, cap, name, control, metric, len(v),
            sum(x < y for x, y in v), sum(x == y for x, y in v), sum(x > y for x, y in v),
            len(q), fmt(min(q)) if q else "", fmt(median(q)) if q else "", fmt(max(q)) if q else ""]


def compare(groups, ref, h, f):
    for group, cases in groups.items():
        for cap in CAPS:
            for name in ("design", "priced") + CONNECTORS:
                for control in ("forward", "reverse", "growth", "priced", "left"):
                    if name == control:
                        continue
                    local = control in ("priced", "left")
                    rows = [(h[c, cap, name], h[c, cap, control] if local else ref[c, control])
                            for c in cases if h[c, cap, name]["fits"] == "true"]
                    seen = ("splits", "cover", "adds", "reverse_adds", "retained_B", "work_B")
                    for metric in seen + (("height",) if local else ()):
                        yield comparison(group, cap, name, control, metric, rows)
        for cap in (2, 4, 0):
            for name in ("one", "four"):
                for control in ("runs", "bytes"):
                    rows = [(f[c, cap, name], f[c, cap, control]) for c in cases]
                    for metric in ("retained_B", "work1_B", "total1_B", "total4_B"):
                        yield comparison(group, cap, name, control, metric, rows)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    groups, tables = load(BASE)
    cases = sorted(itertools.chain.from_iterable(groups.values()))
    h, f = audit(tables, cases)
    print("verified", len(h), "hierarchies and", len(f), "run tapes")
    buf = io.StringIO(newline="")
    w = csv.writer(buf, lineterminator="\n")
    w.writerow("set limit method baseline metric total less equal greater ratios min median max".split())
    w.writerows(compare(groups, tables["reverse"], h, f))
    path = BASE / "hierarchy_summary.csv"
    data = buf.getvalue().encode()
    if args.check:
        require(path.read_bytes() == data, path)
    else:
        path.write_bytes(data)


if __name__ == "__main__":
    main()
