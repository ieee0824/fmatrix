"""Rebuild the run-product table and check ARM counts and representations."""
import argparse
from collections import Counter, defaultdict
import csv
import io
from math import gcd
from pathlib import Path
import re

if __package__:
    from . import periodic as run, periodic_cases as cases
    from .report import counts, require
else:
    import periodic as run
    import periodic_cases as cases
    from report import counts, require

DEFAULT = Path(__file__).resolve().parents[2] / "results" / "periodic"
TOTALS = dict(zip(cases.SUITES, (17, 6, 11, 14, 10, 10, 15, 17), strict=True))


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
    for name in ("pairs", "ordered", "sweep"):
        sizes[name] = data, data+96, work if name == "sweep" else 0
    return sizes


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


def read(stream):
    groups = defaultdict(dict)
    inp = csv.DictReader(stream)
    require(inp.fieldnames == run.META+run.DETAIL, "wrong run table")
    for line, r in enumerate(inp, 2):
        try:
            require(None not in r and all(r.values()), "missing field")
            for field in r.keys()-{"suite", "case", "inputs", "answers", "method"}:
                require(r[field].isascii() and r[field].isdecimal(), "expected integer")
                r[field] = int(r[field])
            require(r["suite"] in TOTALS and r["method"] in cases.METHODS, "unknown job")
            require(all(re.fullmatch("[0-9a-f]{64}", r[z]) for z in ("inputs", "answers")), "digest")
            validate(r)
            group = groups[r["suite"], r["case"]]
            require(r["method"] not in group, "duplicate method")
            group[r["method"]] = r
        except ValueError as err:
            raise ValueError(f"line {line}: {err}") from err
    require(groups, "empty experiment")
    return groups


def render(stream, complete=False, verify_inputs=False):
    groups = read(stream)
    if complete:
        require(Counter(s for s, _ in groups) == TOTALS, "missing inputs")
    expected = {(s, p.name): p for s in TOTALS for p in cases.examples(s)}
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
        for method in p.methods:
            r = group[method]
            if method in sizes:
                require((r["retained_B"], r["arena_B"], r["work_B"]) == sizes[method], "storage")
            if method not in ("wide", "rle"):
                require(all(v == ref[z] for z, v in r.items() if z.startswith("prep_")), "prep changed")
            data = dict(meta, method=method, retained_B=r["retained_B"], work_B=r["work_B"],
                        prepare=r["prep_insns"], mul=r["insns"], first=r["prep_insns"]+r["insns"],
                        bcc=r["bcc"], cold_B=counts(r)["cold_B"])
            for baseline in ("wide", "rle", "pairs"):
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


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=DEFAULT)
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    a = p.parse_args()
    with (a.dir / "unified.csv").open(newline="") as f:
        result = render(f, complete=True, verify_inputs=a.verify_inputs)
    dst = a.dir / "summary.csv"
    if a.check:
        require(dst.read_text() == result, "stale report")
    else:
        dst.write_text(result)


if __name__ == "__main__":
    main()
