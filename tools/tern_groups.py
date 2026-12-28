"""Fixed shape strata for the routing and full-K fringe experiments."""
import argparse
import csv
from collections import Counter, defaultdict
from statistics import median

from tern_product import ROOT, edge_reader, require, save


def read(family, file, root=ROOT):
    for s in (family, family+"4"):
        with (root/s/(file+".csv")).open() as source:
            yield from csv.DictReader(source)


def bands(family, m, k, n):
    yield "all"
    r = m % 18
    if family == "together":
        if r == 0:
            yield "bulk-only"
        elif r <= 4:
            yield "single"
        else:
            yield "shared"
            if k >= 2048:
                yield "long-shared"
                yield "long-side" if m < 18 else "long-bulk"
            if n == 2 and (r == 11 or r > 12):
                yield "split"
            yield "block2" if r <= 8 else "block3" if r <= 12 else "block4+"
        if k == 65408:
            yield "longest"
        if k <= 512:
            yield "short"
    elif family == "edgerule":
        yield "selected" if edge_reader(m, k, n) == "cover" else "other"
        if r >= 16:
            yield "r16-17"
        elif 8 <= r:
            yield "r8-15"
    else:
        if k >= 2048 and 1 <= r <= 3:
            yield "long1-3"
            yield "long1-3-side" if m < 18 else "long1-3-bulk"
        if r == 0 or k == 128:
            yield "same"
        if m <= 4:
            yield "side"
        if 36 <= m <= 53:
            yield "first"
        if m >= 720:
            yield "large"
        if k == 65408:
            yield "longest"
        if k <= 256:
            yield "short"


def summarize(groups):
    for (phase, band, n, a, b), rows in sorted(groups.items()):
        def center(key, sample):
            return "%.6f" % median(float(q[key]) for q in sample) if sample else ""
        clean = [q for q in rows if q["series"]]
        counts = {}
        for key in ("series", "local", "common"):
            c = Counter(q[key+"_result"] for q in rows)
            for label in ("faster", "slower", "held", "insufficient"):
                counts[key+"_"+label] = c[label]
        yield dict(phase=phase, band=band, n=n or "all", method=a, reference=b, cases=len(rows),
                   raw=center("raw", rows), matched=center("raw", clean), clean=center("series", clean),
                   **counts)


def strata(family, root=ROOT):
    expected = {"edgerule": 432, "fringe": 357, "together": 426}[family]
    shapes = {q["case"]: tuple(int(q[k]) for k in ("m", "k", "n"))
              for q in read(family, "paired", root)}
    require(len(shapes) == len(set(shapes.values())) == expected, "duplicate shape")
    index = {}
    groups = defaultdict(list)
    for q in read(family, "stability", root):
        case = q["case"]
        m, k, n = shapes[case]
        require(n == int(q["n"]), "wrong width")
        old = "nine18" if n == 4 else "nine36"
        int8ref = "best8" if n == 4 else "all8"
        def label(method):
            return "old" if method == old else "int8" if method == int8ref else method
        a, b = label(q["method"]), label(q["reference"])
        if a == "nine18" or b in ("nine18", "dense", "row8", "vec8", "pinned", "tile8", "best8"):
            continue
        key = case, q["phase"], a, b
        require(key not in index, "duplicate contrast")
        index[key] = q
        for band in bands(family, m, k, n):
            for width in (0, n):
                groups[q["phase"], band, width, a, b].append(q)
    candidate = "route" if family == "edgerule" else family
    required = {"edgerule": {"all": 432, "selected": 153, "other": 279},
                "fringe": {"all": 357, "long1-3": 63, "long1-3-side": 27, "long1-3-bulk": 36},
                "together": {"all": 426, "long-shared": 243, "long-side": 117, "long-bulk": 126,
                             "shared": 321, "single": 93, "bulk-only": 12}}
    for phase in ("mul", "pack"):
        for band, size in required[family].items():
            for a, b in [(candidate, "old"), (candidate, "int8"), ("cover", "old"),
                         ("alias", "auto"), ("copycover", "cover") if family == "edgerule"
                         else ("fringe", "fringe128") if family == "fringe" else ("together", "apart")]:
                require(len(groups[phase,band,0,a,b]) == size, "wrong stratum or missing pair")
    return groups, shapes, index


def report(family, check):
    groups, shapes, index = strata(family)
    save(ROOT/(family+"-groups.csv"), list(summarize(groups)), check)
    if family == "edgerule":
        rows = []
        for case, (m, k, n) in sorted(shapes.items(), key=lambda x: x[1]):
            branch = edge_reader(m, k, n)
            row = dict(case=case, m=m, k=k, n=n, r=m%18, branch=branch)
            for name, a, b in (("cover", "cover", "old"), ("route", "route", "old"),
                               ("cost", "route", "cover" if branch == "cover" else "old")):
                q = index[case, "mul", a, b]
                row[name] = q["raw"]
                row[name+"_result"] = q["series_result"]
                row[name+"_local"] = q["local_result"]
            rows.append(row)
        save(ROOT/"edgerule-choices.csv", rows, check)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("family", choices=("edgerule", "fringe", "together"))
    cli.add_argument("--check", action="store_true")
    args = cli.parse_args()
    report(args.family, args.check)
