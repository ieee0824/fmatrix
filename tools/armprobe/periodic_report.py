"""Rebuild the run-product table and check ARM counts and representations."""
import argparse
from collections import Counter, defaultdict
import csv
import io
from math import gcd
from pathlib import Path
import re
from statistics import median

if __package__:
    from . import periodic as run, periodic_cases as cases
    from .report import counts, require
else:
    import periodic as run
    import periodic_cases as cases
    from report import counts, require

DEFAULT = Path(__file__).resolve().parents[2] / "results" / "periodic"
TOTALS = dict(zip(cases.SUITES, (17, 6, 11, 14, 10, 10, 15, 17), strict=True))
WALK = DEFAULT.parent / "periodic-walk"
WALK_TOTALS = dict(TOTALS, directions=15, weights=10, splits=14)
SELECT = DEFAULT.parent / "periodic-select"
SELECT_TOTALS = dict.fromkeys(cases.SELECT_SUITES, 24)
BUDGET = DEFAULT.parent / "periodic-budget"
BUDGET_TOTALS = dict.fromkeys(cases.BUDGET_SUITES, 24)


def cuts(v):
    g = gcd(v.p, v.step)
    level, lo, n = None, 0, 0
    for hi, x in v.runs:
        first = lo + (v.offset-lo) % g
        if first < hi:
            n += level is not None and level != x
            level = x
        lo = hi
    return n


def memory(p, verify):
    m, n = len(p.x), len(p.y)
    sizes = {"wide": (4*p.k*(m+n), 0, 0)}
    if verify and "rle" in p.methods:
        changes = 0
        for t in p.x+p.y:
            vals = t.expand(p.k)
            changes += 1+sum(x != y for x, y in zip(vals, vals[1:]))
        data = 8*changes+4*(m+n+2)
        sizes["rle"] = data, data+4*(m % 2 == 0)+4*(n % 2 == 0), 0
    a, b = [cuts(t) for t in p.x], [cuts(t) for t in p.y]
    data = 32*(m+n)+8*(sum(a)+sum(b))
    work = 32*(1+max(a)+max(b)) if max(a) and max(b) else 0
    for name in ("pairs", "ordered", "sweep", "walk", "choose", "zero", "original"):
        sizes[name] = data, data+96, work if name in ("sweep", "choose") else 0
    return sizes


def common_order(p):
    """Check the traversal score by trying every potentially improving
    step, without the continued-fraction algorithm used in the guest.
    """
    def normalized(v):
        count, g = cuts(v), gcd(v.p, v.step)
        return (v.p//g if count else 1, v.step//g, 1+count)
    pairs = split = score = cycles = 0
    left = right = ""
    for d, u, x in map(normalized, p.x):
        for q, v, y in map(normalized, p.y):
            if d <= 1 or q != d:
                continue
            pairs += 1
            a = v*pow(u, -1, d) % d
            best, c = (x+y)*d, 1
            while c < d and c*x < best:
                e = a*c % d
                if e > d-e:
                    e -= d
                candidate = x*c + y*abs(e)
                if candidate < best:
                    best, left, right = candidate, c, e
                c += 1
            score += best
            g = gcd(left, d)
            cycles += g
            split += g > 1
    if pairs != 1:
        left = right = ""
    return dict(eligible=pairs, split=split, cycles=cycles, boundary_cost=score,
                left_step=left, right_step=right)


def validate(r):
    m, k, n = r["m"], r["k"], r["n"]
    require(0 < m <= 65536 and 0 < n <= 65536 and 0 < r["min_d"] <= r["max_d"] <= k <= cases.MAX,
            "dimensions")
    require(r["dst_write_B"] == 8*m*n and not r["dst_read_B"], "output coverage")
    for prefix in ("prep_", ""):
        data = {key: r[prefix+key] for key in run.COUNTERS}
        if prefix:
            require(not data["dst_read_B"] and not data["dst_write_B"], "output access during setup")
            if r["method"] == "wide":
                require(not any(data.values()), "setup for dense rows")
                continue
        counts(data)
        require(data["bcc"] <= data["insns"] and
                max(data[z] for z in ("taken", "flips", "model_mispredict")) <= data["bcc"],
                "branch counts")
        require(data["arena_read_B"]+data["work_read_B"]+data["stack_read_B"] <= data["read_B"]
                and data["arena_rmiss"]+data["work_rmiss"] <= data["l1_rmiss"], "regional reads")
    if r["method"] == "wide":
        # 4 pairs of LDMs and 16 signed MACs per loop.
        a, b = divmod(k, 16)
        require(r["insns"] == 46+26*m+(61+26*a+5*b)*m*n and
                r["bcc"] == 2+4*m+(7+a+b)*m*n, "dense ARM dispatch")
    if r["method"] == "rle":
        require(not r["work_B"] and r["arena_B"] == r["retained_B"]+4*(m % 2 == 0)+4*(n % 2 == 0)
                and 8*(m+n) <= r["retained_B"]-4*(m+n+2) <= 8*(m+n)*k, "run arrays")
    if not r["work_B"]:
        require(not r["work_read_B"], "unexpected scratch reads")


def read(stream, walk=False, select=False, budget=False):
    totals = BUDGET_TOTALS if budget else SELECT_TOTALS if select else WALK_TOTALS if walk else TOTALS
    groups = defaultdict(dict)
    inp = csv.DictReader(stream)
    require(inp.fieldnames == run.META+run.DETAIL, "wrong run table")
    for line, r in enumerate(inp, 2):
        try:
            require(None not in r and all(r.values()), "missing field")
            for field in r.keys()-{"suite", "case", "inputs", "answers", "method"}:
                require(r[field].isascii() and r[field].isdecimal(), "expected integer")
                r[field] = int(r[field])
            require(r["suite"] in totals and r["method"] in cases.METHODS, "unknown job")
            require(all(re.fullmatch("[0-9a-f]{64}", r[z]) for z in ("inputs", "answers")), "digest")
            validate(r)
            group = groups[r["suite"], r["case"]]
            require(r["method"] not in group, "duplicate method")
            group[r["method"]] = r
        except ValueError as err:
            raise ValueError(f"line {line}: {err}") from err
    require(groups, "empty experiment")
    return groups


def render(stream, complete=False, verify_inputs=False, walk=False, select=False, budget=False):
    groups = read(stream, walk, select, budget)
    totals = BUDGET_TOTALS if budget else SELECT_TOTALS if select else WALK_TOTALS if walk else TOTALS
    if complete:
        require(Counter(s for s, _ in groups) == totals, "missing inputs")
    examples = (cases.budget_examples if budget else cases.selection_examples if select else
                cases.walk_examples if walk else cases.examples)
    expected = {(s, p.name): p for s in totals for p in examples(s)}
    out = io.StringIO()
    writer = None
    for key, group in sorted(groups.items()):
        p = expected.get(key)
        require(p and group.keys() == set(p.methods), f"wrong methods for {key}")
        ref = group["sweep"]
        meta = {z: ref[z] for z in run.META}
        require(all(r[z] == v for r in group.values() for z, v in meta.items()), "method input changed")
        if verify_inputs:
            require(run.encode(key[0], p)[1] == meta, f"replay failed for {key}")
        sizes = memory(p, verify_inputs)
        require((meta["m"], meta["n"], meta["k"]) == (len(p.x), len(p.y), p.k), "problem size")
        if walk or select or budget:
            meta.update(common_order(p))
        for method in p.methods:
            r = group[method]
            if method in sizes:
                require((r["retained_B"], r["arena_B"], r["work_B"]) == sizes[method], "storage")
            if method not in ("wide", "rle"):
                require(all(v == ref[z] for z, v in r.items() if z.startswith("prep_")), "prep changed")
            data = dict(meta, method=method, retained_B=r["retained_B"], work_B=r["work_B"],
                        prepare=r["prep_insns"], mul=r["insns"], first=r["prep_insns"]+r["insns"],
                        bcc=r["bcc"], cold_B=counts(r)["cold_B"])
            if select or budget:
                for label, options in (("best", ("pairs", "sweep", "walk")), ("best_zero", ("pairs", "walk"))):
                    value, name = min((group[o]["insns"], o) for o in options)
                    data[label] = name
                    data["mul_over_"+label] = f"{r['insns']/value:.8f}"
            for baseline in (("wide", "rle", "pairs", "sweep") if walk or select or budget else ("wide", "rle", "pairs")):
                if baseline in group:
                    v = group[baseline]
                    data[baseline+"_over_mul"] = f"{v['insns']/r['insns']:.6f}"
                    data[baseline+"_over_first"] = f"{(v['prep_insns']+v['insns'])/data['first']:.6f}"
                else:
                    data[baseline+"_over_mul"] = data[baseline+"_over_first"] = ""
            if writer is None:
                writer = csv.DictWriter(out, list(data), lineterminator="\n")
                writer.writeheader()
            writer.writerow(data)
    return out.getvalue()


def distribution(summary, budget=False):
    groups = defaultdict(dict)
    for row in csv.DictReader(io.StringIO(summary)):
        groups[row["suite"], row["case"]][row["method"]] = row
    out, writer = io.StringIO(), None
    for sample in (("replay", "test") if budget else ("initial",)):
        subset = {k: v for k, v in groups.items() if k[0].startswith("test-") == (sample == "test")}
        for series in ["all", *sorted({k[0] for k in subset})]:
            data = [v for k, v in subset.items() if series in ("all", k[0])]
            if not data:
                continue
            for method in (("choose", "zero", "original") if budget else ("choose", "zero")):
                label = "best" if method == "choose" else "best_zero"
                ratios = sorted((int(g[method]["mul"])/int(g[g[method][label]]["mul"]),
                                 g[method]["case"]) for g in data)
                wide = [g for g in data if "wide" in g]
                size = len(data)
                row = dict(sample=sample, suite=series, method=method, inputs=size,
                           instructions=sum(int(g[method]["mul"]) for g in data),
                           work_limit_B=max(int(g[method]["work_B"]) for g in data),
                           median=f"{median(u for u, _ in ratios):.6f}",
                           p90=f"{ratios[(9*size-1)//10][0]:.6f}",
                           maximum=f"{ratios[-1][0]:.6f}", worst=ratios[-1][1],
                           below_fixed=sum(u < 1 for u, _ in ratios), wide_inputs=len(wide),
                           below_wide=sum(int(g[method]["mul"]) < int(g["wide"]["mul"]) for g in wide),
                           first_below_wide=sum(int(g[method]["first"]) < int(g["wide"]["first"]) for g in wide))
                if writer is None:
                    writer = csv.DictWriter(out, list(row), lineterminator="\n")
                    writer.writeheader()
                writer.writerow(row)
    return out.getvalue()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path)
    mode = p.add_mutually_exclusive_group()
    mode.add_argument("--walk", action="store_true")
    mode.add_argument("--select", action="store_true")
    mode.add_argument("--budget", action="store_true")
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    a = p.parse_args()
    if a.dir is None:
        a.dir = BUDGET if a.budget else SELECT if a.select else WALK if a.walk else DEFAULT
    with (a.dir / "unified.csv").open(newline="") as f:
        result = render(f, complete=True, verify_inputs=a.verify_inputs, walk=a.walk,
                        select=a.select, budget=a.budget)
    artifacts = {"summary.csv": result}
    if a.select or a.budget:
        artifacts["distribution.csv"] = distribution(result, a.budget)
    for name, text in artifacts.items():
        dst = a.dir / name
        if a.check:
            require(dst.read_text() == text, f"stale report {name}")
        else:
            dst.write_text(text)


if __name__ == "__main__":
    main()
