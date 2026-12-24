"""Account for the cost of input-only decisions and compare to two lower bounds."""
import argparse
import collections
import csv
from fractions import Fraction
from pathlib import Path
from statistics import median

if __package__:
    from . import product, product_report as pr, patch_cases as pc
    from .report import ROW, counts, require
else:
    import product
    import product_report as pr
    import patch_cases as pc
    from report import ROW, counts, require

HEADER = pr.META+["method", "phase", "uses"]+ROW[5:]+list(pr.probe.DETAIL)
DEFAULT = pr.DEFAULT.parent/"product-select"
HORIZONS = product.HORIZONS
SAMPLED = ("dense", "csr", "indexed", "direct", "near1", "near2", "local-ops", "local-bytes", "local-patch")


def selections(stream, groups, candidates=SAMPLED):
    inp = csv.DictReader(stream)
    require(inp.fieldnames == HEADER, "wrong selection header")
    picks = {}
    for i, r in enumerate(inp, 2):
        try:
            require(None not in r and all(r.values()), "missing column")
            for k in r.keys()-pr.STR:
                require(r[k].isascii() and r[k].isdecimal(), "invalid field")
                r[k] = int(r[k])
            key = r["suite"], r["case"]
            require(key in groups, "selection without controls")
            require(r["phase"] == "select" and r["method"] in candidates, "invalid selected format")
            ref = groups[key]["dense"]["fresh"]
            require(all(r[k] == ref[k] for k in pr.META), "selection on different input")
            counts(r)
            require(max(r[k] for k in ("taken", "flips", "model_mispredict")) <= r["bcc"] <= r["insns"],
                    "invalid branch counts")
            require(not any(r[k] for k in ("work_read_B", "arena_read_B", "dst_read_B",
                                           "dst_write_B", "arena_rmiss", "work_rmiss")), "selection touched plan")
            require(r["stack_read_B"] <= r["read_B"] and r["stack_write_B"] == r["write_B"], "selection store")
            k = key, r["uses"]
            require(r["uses"] in HORIZONS and k not in picks, "duplicate or invalid horizon")
            picks[k] = r
        except ValueError as e:
            raise ValueError(f"line {i}: {e}") from e
    require(len(picks) == len(HORIZONS)*len(groups), "missing selection")
    return picks


def rounded(x):
    return f"{float(x):.6f}"


def measure(r, rows, candidates=SAMPLED):
    uses = r["uses"]
    price = {name: q["fresh_insns"]*uses+q["left_insns"] if uses else q["fresh_insns"]
             for name, q in rows.items()}
    name = r["method"]
    # Ties use the order in the measurement protocol.
    control = min(pr.CONTROL, key=price.get)
    best = min(pc.NAMES, key=price.get)
    option = min(candidates, key=price.get)
    chosen = price[name]
    actual = chosen + (r["insns"] if uses else 0)
    return dict(suite=r["suite"], case=r["case"], uses=uses, m=r["m"], k=r["k"], n=r["n"],
                method=name, select_insns=r["insns"], left_insns=rows[name]["left_insns"],
                fresh_insns=rows[name]["fresh_insns"], chosen=chosen, total=actual,
                dense=price["dense"], csr=price["csr"], indexed=price["indexed"],
                best_control=control, control=price[control], best_sampled=option, sampled=price[option],
                best_method=best, lower=price[best], omitted=price[option]-price[best],
                decision=chosen-price[option], overhead=actual-chosen, excess=actual-price[best],
                retained_B=rows[name]["retained_B"], work_B=rows[name]["work_B"],
                vs_control=rounded(Fraction(actual, price[control])), vs_best=rounded(Fraction(actual, price[best])))


def aggregate(rows, uses):
    a = [r for r in rows if r["uses"] == uses]
    def rel(r, key="lower"):
        return Fraction(r["total"], r[key])
    qs = sorted(map(rel, a))
    t = len(a)
    w = max(a, key=rel)
    return dict(uses=uses, cases=t, beats_dense=sum(r["total"] < r["dense"] for r in a),
                beats_csr=sum(r["total"] < r["csr"] for r in a),
                beats_control=sum(r["total"] < r["control"] for r in a),
                picked_dense=sum(r["method"] == "dense" for r in a),
                picked_best=sum(r["chosen"] == r["lower"] for r in a),
                within_10=sum(q <= Fraction(11, 10) for q in qs),
                median_vs_best=rounded(median(qs)), p90_vs_best=rounded(qs[(9*t-1)//10]),
                max_vs_best=rounded(qs[-1]), worst=w["case"],
                median_vs_dense=rounded(median(rel(r, "dense") for r in a)),
                median_vs_csr=rounded(median(rel(r, "csr") for r in a)),
                median_vs_control=rounded(median(rel(r, "control") for r in a)),
                median_select=rounded(median(r["select_insns"] for r in a)),
                median_overhead=rounded(median(Fraction(r["overhead"], r["lower"]) for r in a)),
                median_choice=rounded(median(Fraction(r["chosen"], r["lower"]) for r in a)))


def render(raw, picks, totals=pc.TOTALS, complete=True, overlap=False):
    g = pr.read(raw, totals, pc.NAMES)
    if complete:
        require(collections.Counter(s for s, _ in g) == totals, "wrong counts")
    data = {key: pr.summarize(group, pc.NAMES) for key, group in g.items()}
    candidates = SAMPLED+(("shared",) if overlap else ())
    selected = selections(picks, g, candidates)
    rows = [measure(selected[key, uses], data[key], candidates) for key in sorted(g) for uses in HORIZONS]
    stats = [aggregate(rows, uses) for uses in HORIZONS]
    return dict(zip(("decisions.csv", "performance.csv"),
                    map(pr.panel_cost.csv_report, (rows, stats)), strict=True))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=DEFAULT)
    p.add_argument("--check", action="store_true")
    p.add_argument("--overlap", action="store_true")
    p.add_argument("--holdout", action="store_true")
    args = p.parse_args()
    totals = pc.TOTALS
    if args.holdout:
        if __package__:
            from . import holdout_cases as cases
        else:
            import holdout_cases as cases
        totals = cases.TOTALS
    with (args.dir/"unified.csv").open() as raw, (args.dir/"picks.csv").open() as picks:
        out = render(raw, picks, totals, overlap=args.overlap or args.holdout)
    for name, buf in out.items():
        path = args.dir/name
        if args.check:
            require(path.read_text() == buf, f"stale {path}")
        else:
            path.write_text(buf)


if __name__ == "__main__":
    main()
