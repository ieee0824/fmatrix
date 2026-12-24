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


def memory(row):
    m, k, n, span, r = (row[z] for z in ("m", "k", "nnz", "span", "max_radius"))
    sparse = row["layout"].endswith("sparse")
    size = 4*(n+m) if sparse else m*k
    output = 24*(r+1)
    if row["layout"].startswith("repeat"):
        return size, output
    gaps = min(span-1, r)
    nodes = min(n if sparse else m*k, span+gaps)
    extra = 80+16*nodes+8*((gaps+2)//2)
    return size, output+extra


def read(stream):
    inp = csv.DictReader(stream)
    require(inp.fieldnames == radius.META+radius.DETAIL, "wrong profile header")
    groups = defaultdict(dict)
    for line, row in enumerate(inp, 2):
        try:
            require(None not in row and all(row.values()), "missing entry")
            for name in row.keys()-{"case", "suite", "inputs", "counts", "layout"}:
                require(row[name].isascii() and row[name].isdecimal(), "invalid numeric value")
                row[name] = int(row[name])
            require(row["suite"] in TOTALS and row["layout"] in radius.METHODS, "unknown job")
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


def render(stream, complete=False, verify_inputs=False):
    groups = read(stream)
    if complete:
        require(Counter(s for s, _ in groups) == TOTALS, "missing series")
    if verify_inputs:
        for suite in radius.SUITES:
            _, tests = radius.series(suite)
            for meta, _ in tests:
                key = suite, meta["case"]
                require(key in groups and all(next(iter(groups[key].values()))[z] == v
                        for z, v in meta.items()), f"input replay {key}")
    out = io.StringIO()
    writer = None
    fixed = defaultdict(set)
    for key, cases in sorted(groups.items()):
        require(cases.keys() == set(radius.METHODS), "missing method")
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
            if not writer:
                writer = csv.DictWriter(out, list(data), lineterminator="\n")
                writer.writeheader()
            writer.writerow(data)
    require(all(len(s) == 1 for s in fixed.values()), "fixed input changed")
    return out.getvalue()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=DEFAULT)
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    with (args.dir / "unified.csv").open(newline="") as stream:
        result = render(stream, complete=True, verify_inputs=args.verify_inputs)
    dest = args.dir / "summary.csv"
    if args.check:
        require(dest.read_text() == result, "stale summary")
    else:
        dest.write_text(result)


if __name__ == "__main__":
    main()
