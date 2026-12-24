"""Audit radius scans. Ratios use only scans with the same starting representation."""
import argparse
from collections import Counter, defaultdict
import csv
import io
from pathlib import Path
import re

if __package__:
    from . import radius
    from .report import counts, require
else:
    import radius
    from report import counts, require

DEFAULT = Path(__file__).resolve().parents[2] / "results" / "profile"
TOTALS = dict(zip(radius.SUITES, (9, 3, 8, 8, 5, 10), strict=True))
COMPACT = DEFAULT.parent / "profile-stack"
ALL_TOTALS = dict(TOTALS, scales=9)


def memory(row):
    m, k, n, span, r = (row[z] for z in ("m", "k", "nnz", "span", "max_radius"))
    sparse = row["layout"].endswith("sparse")
    size = 4*(n+m) if sparse else m*k
    output = 24*(r+1)
    if row["layout"].startswith("repeat"):
        return size, output
    gaps = min(span-1, r)
    limit = n if sparse else m*k
    if row["layout"].startswith("stack"):
        extra = 96+16*min(limit//2, 2*gaps)+8*min(limit, gaps)+8*((gaps+2)//2)
    else:
        extra = 80+16*min(limit, span+gaps)+8*((gaps+2)//2)
    return size, output+extra


def read(stream, compact=False):
    allowed = ALL_TOTALS if compact else TOTALS
    methods = radius.EXTENDED if compact else radius.METHODS
    inp = csv.DictReader(stream)
    require(inp.fieldnames == radius.META+radius.DETAIL, "wrong profile header")
    groups = defaultdict(dict)
    for line, row in enumerate(inp, 2):
        try:
            require(None not in row and all(row.values()), "missing entry")
            for name in row.keys()-{"case", "suite", "inputs", "counts", "layout"}:
                require(row[name].isascii() and row[name].isdecimal(), "invalid numeric value")
                row[name] = int(row[name])
            require(row["suite"] in allowed and row["layout"] in methods, "unknown job")
            require(all(re.fullmatch("[0-9a-f]{64}", row[z]) for z in ("inputs", "counts")), "bad digest")
            m, k, n, span, r = (row[z] for z in ("m", "k", "nnz", "span", "max_radius"))
            require(m > 0 and 0 < span <= k <= 131071 and n <= m*k and r <= 16384 and
                    row["segments"] == m*((k+span-1)//span) and
                    row["occupied"] <= min(row["segments"], n) and n <= row["occupied"]*span,
                    "bad dimensions")
            require((row["input_B"], row["arena_B"]) == memory(row), "allocation")
            counts(row)
            require(row["bcc"] <= row["insns"] and
                    max(row[z] for z in ("taken", "flips", "model_mispredict")) <= row["bcc"],
                    "branch counter")
            require(not row["dst_read_B"] and not row["dst_write_B"] and
                    row["arena_read_B"]+row["work_read_B"]+row["stack_read_B"] <= row["read_B"]
                    and row["arena_rmiss"]+row["work_rmiss"] <= row["l1_rmiss"], "regional counts")
            sparse = row["layout"].endswith("sparse")
            require(row["work_read_B"] >= row["input_B"] if sparse else not row["work_read_B"],
                    "wrong input region")
            data = groups[row["suite"], row["case"]]
            require(row["layout"] not in data, "duplicate")
            data[row["layout"]] = row
        except ValueError as exc:
            raise ValueError(f"line {line}: {exc}") from exc
    require(groups, "empty profile")
    return groups


def render(stream, complete=False, verify_inputs=False, compact=False):
    groups = read(stream, compact)
    totals = ALL_TOTALS if compact else TOTALS
    methods = radius.EXTENDED if compact else radius.METHODS
    if complete:
        require(Counter(s for s, _ in groups) == totals, "missing series")
    if verify_inputs:
        for suite in totals:
            _, tests = radius.series(suite)
            for meta, _ in tests:
                key = suite, meta["case"]
                require(key in groups and all(next(iter(groups[key].values()))[z] == v
                        for z, v in meta.items()), f"input replay {key}")
    out = io.StringIO()
    writer = None
    fixed = defaultdict(set)
    for key, cases in sorted(groups.items()):
        require(cases.keys() == set(methods), "missing method")
        meta = {z: cases["repeat-dense"][z] for z in radius.META}
        require(all(r[z] == meta[z] for z in meta for r in cases.values()), "profile changed")
        if key[0] in ("radii", "pieces"):
            fixed[key[0]].add((meta["inputs"], meta["nnz"]))
        for kind in ("dense", "sparse"):
            a, b = (cases[method+"-"+kind] for method in ("repeat", "sweep"))
            data = dict(meta, layout=kind, input_B=a["input_B"], repeat_B=a["arena_B"],
                        sweep_B=b["arena_B"], repeat_insns=a["insns"], sweep_insns=b["insns"],
                        repeat_bcc=a["bcc"], sweep_bcc=b["bcc"], repeat_cold_B=counts(a)["cold_B"],
                        sweep_cold_B=counts(b)["cold_B"], factor=f"{a['insns']/b['insns']:.6f}")
            if compact:
                c = cases["stack-"+kind]
                data.update(stack_B=c["arena_B"], stack_insns=c["insns"], stack_bcc=c["bcc"],
                            stack_cold_B=counts(c)["cold_B"], stack_factor=f"{a['insns']/c['insns']:.6f}")
            if not writer:
                writer = csv.DictWriter(out, list(data), lineterminator="\n")
                writer.writeheader()
            writer.writerow(data)
    require(all(len(s) == 1 for s in fixed.values()), "fixed input changed")
    return out.getvalue()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path)
    p.add_argument("--compact", action="store_true")
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if args.dir is None:
        args.dir = COMPACT if args.compact else DEFAULT
    with (args.dir / "unified.csv").open(newline="") as stream:
        result = render(stream, complete=True, verify_inputs=args.verify_inputs, compact=args.compact)
    dest = args.dir / "summary.csv"
    if args.check:
        require(dest.read_text() == result, "stale summary")
    else:
        dest.write_text(result)


if __name__ == "__main__":
    main()
