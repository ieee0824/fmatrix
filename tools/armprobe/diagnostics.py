"""Check output-free experiments and derive integer count and error tables."""
import argparse
import csv
import io
from fractions import Fraction
from pathlib import Path

if __package__:
    from .report import ROW, counts, require
else:
    from report import ROW, counts, require

ROOT = Path(__file__).resolve().parents[2] / "results"
IDENTITY = "suite case m k n za zb p rank".split()
FIELDS = {
    "visits": ["method", "phase", "arena_B"] + IDENTITY + "h1 h2 u v vw".split(),
    "rank": IDENTITY + "phase arena_B h1 h2 draws optional odd steps".split(),
}
FIELDS["windows"] = ("suite case m k n za zb rank phase arena_B p h1 h2 lower upper "
                     "t1l t1r t2l t2r t3l t3r draws optional odd").split()
FIELDS["strata"] = FIELDS["rank"]
FIELDS["balanced"] = FIELDS["rank"]
TEXT = {"suite", "case", "phase", "method"}


def read(stream, kind):
    reader = csv.DictReader(stream)
    require(reader.fieldnames == FIELDS[kind] + ROW[5:], "wrong columns")
    cases = {}
    for line, row in enumerate(reader, 2):
        require(None not in row and all(row.values()), f"invalid line {line}")
        for field in row.keys()-TEXT:
            raw = row[field]
            require(raw.isascii() and (raw.isdecimal() or field == "vw" and raw == "-1"),
                    f"invalid {field}")
            row[field] = int(raw)
        counts(row)
        require(row["dst_write_B"] == row["dst_read_B"] == 0, "unexpected output access")
        case = cases.setdefault((row["suite"], row["case"]), {})
        key = (row["method"], row["phase"]) if kind == "visits" else row["phase"]
        require(key not in case, f"duplicate phase {key}")
        case[key] = row
    require(cases, "empty input")
    return cases


def identity(rows, extra):
    row = next(iter(rows.values()))
    base = {k: row[k] for k in IDENTITY + extra}
    require(all(all(r[k] == v for k, v in base.items()) for r in rows.values()),
            "inconsistent case")
    m, n, k = [base[k] for k in "mnk"]
    require(0 < min(m, n, k) and max(m, n, k) < 2**31 and
            base["za"] <= m*k and base["zb"] <= n*k, "shape")
    require(base["rank"] <= min(base["za"]*n, base["zb"]*m), "rank upper bound")
    return base


def check_bounds(row):
    a, b = row["h1"], row["h2"]
    require(max(a, b) <= row["rank"] <= a+b <= row["p"], "matching bounds")
    require((row["rank"] == 0) == (row["p"] == 0), "empty intersection graph")


def visits(rows):
    meta = identity(rows, "h1 h2 u v vw".split())
    check_bounds(meta)
    require(max(meta["v"], meta["rank"]) <= meta["u"] <= min(3*meta["p"], 4*meta["rank"]),
            "switch bounds")
    require(meta["vw"] <= meta["v"], "word count grew")
    wanted = {("left", "input"), ("right", "input"), ("incidence", "count")}
    methods = ["walk", "tree"] + (["word-tree"] if meta["vw"] >= 0 else [])
    wanted.update((m, phase) for m in methods for phase in ("prepare", "count"))
    require(wanted == rows.keys(), "missing phase")
    for field in ("insns", "arena_B"):
        require(rows["walk", "prepare"][field] == rows["tree", "prepare"][field], "setup changed")
    out = dict(meta)
    for name in ("incidence", "walk", "tree", "word-tree"):
        tag = name.replace("-", "_")
        count = rows.get((name, "count"))
        prep = rows.get((name, "prepare"))
        out[tag+"_insns"] = count["insns"] if count else ""
        out[tag+"_B"] = count["arena_B"] if count else ""
        out[tag+"_with_setup"] = (count["insns"]+(prep["insns"] if prep else 0)) if count else ""
    yield out


def samples(rows, paired=False, balanced=False):
    meta = identity(rows, [])
    phases = {"left", "right", "incidence", "sample256", "sample4096"}
    if paired:
        phases.update(("strat256", "strat4096"))
    if balanced:
        phases.update(("balanced256", "balanced4096"))
    require(set(rows) == phases, "rank phases")
    fields = ("draws", "optional", "odd", "steps")
    for side in ("left", "right", "incidence"):
        require(all(rows[side][k] == 0 for k in fields), "unexpected sample")
    for side in ("left", "right"):
        require(not rows[side]["h1"] and not rows[side]["h2"], "early counts")
    check_bounds(rows["incidence"])
    prev = rows["incidence"]
    designs = ["sample"] + (["strat"] if paired else []) + (["balanced"] if balanced else [])
    for name in designs:
        for size in (256, 4096):
            row = rows[f"{name}{size}"]
            require(all(row[k] == prev[k] for k in ("h1", "h2")), "changed center count")
            if name == "sample":
                require(all(row[k] >= prev[k] for k in fields), "changed sample prefix")
            prev = row
            n, a, b, w = [row[k] for k in fields]
            h = row["h1"] + row["h2"]
            wanted = min(size, h) if name != "sample" else size if h else 0
            valid = a + b <= n if name == "balanced" else b <= a <= n
            require(n == wanted and valid and w >= b,
                    "invalid sample")
            require(w <= n*2*meta["k"], "oversize walk")
            estimate = Fraction(h*(2*n-a-b), 2*n) if n else Fraction(0)
            rank = meta["rank"]
            if name != "sample" and h <= size:
                require(estimate == rank and w == a, "invalid census")
                if name == "balanced":
                    require(all(row[k] == rows[f"strat{size}"][k] for k in fields),
                            "census disagreement")
            err = (estimate-rank)/rank if rank else Fraction(0)
            extra = dict(design=name) if paired else {}
            yield dict(meta, **extra, h1=row["h1"], h2=row["h2"], requested=size, draws=n,
                       optional=a, odd=b, steps=w, estimate_num=estimate.numerator,
                       estimate_den=estimate.denominator, relative_error=f"{float(err):.9f}",
                       incidence_insns=rows["incidence"]["insns"], sample_insns=row["insns"],
                       sample_B=row["arena_B"], input_and_sample_B=sum(
                           rows[k]["arena_B"] for k in ("left", "right"))+row["arena_B"])


def render(path, kind):
    with path.open(newline="") as f:
        cases = read(f, kind)
    out = io.StringIO()
    writer = None
    fn = visits if kind == "visits" else lambda rows: samples(
        rows, kind in ("strata", "balanced"), kind == "balanced")
    if kind == "windows":
        if __package__:
            from .window_report import summarize
        else:
            from window_report import summarize
        fn = summarize
    for key, rows in sorted(cases.items()):
        try:
            for row in fn(rows):
                if writer is None:
                    writer = csv.DictWriter(out, list(row), lineterminator="\n")
                    writer.writeheader()
                writer.writerow(row)
        except ValueError as err:
            raise ValueError(f"{key} {err}") from err
    return out.getvalue()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("kind", choices=FIELDS)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    root = ROOT / args.kind
    output = render(root / "unified.csv", args.kind)
    if args.check:
        require(output.encode() == (root / "summary.csv").read_bytes(), "stale summary")
    else:
        print(output, end="")


if __name__ == "__main__":
    main()
