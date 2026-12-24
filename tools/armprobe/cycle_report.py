"""Validate cyclic probes and separate descriptor, dense and amortized costs."""
import argparse
import csv
import io
from pathlib import Path

if __package__:
    from . import cycle_cases as inputs, cycles
    from .report import ROW, counts, require
else:
    import cycle_cases as inputs
    import cycles
    from report import ROW, counts, require

DEFAULT = Path(__file__).resolve().parents[2] / "results" / "cycles"
KEYS = "suite case m k n flags oracle".split()
FIELDS = KEYS+"method phase fallback retained_B arena_B".split()+ROW[5:]
TEXT = {"suite", "case", "oracle", "method", "phase"}
SUITES = ["cycle-"+s for s in "edge virtual public size width form prime".split()]


def read(stream):
    cases = {}
    reader = csv.DictReader(stream)
    require(reader.fieldnames == FIELDS, "unexpected header")
    for line, row in enumerate(reader, 2):
        require(None not in row and all(row.values()), f"invalid row {line}")
        for field in row.keys()-TEXT:
            x = row[field]
            require(x.isascii() and x.isdecimal(), f"invalid {field} at {line}")
            row[field] = int(x)
        counts(row)
        case = cases.setdefault((row["suite"], row["case"]), {})
        pair = row["method"], row["phase"]
        require(pair not in case, "duplicate result")
        case[pair] = row
    require(cases, "empty experiment")
    return cases


def product_rows(suite, c, raw, detectors=False, shared=False):
    m, k, n = c.m, c.k, c.n
    oracle = ("floors" if c.flags == inputs.DESCRIPTORS else
              "scalar" if m*k*n <= 2**21 else "mask")
    base = dict(suite=suite, case=c.name, m=m, k=k, n=n, flags=c.flags, oracle=oracle)
    require(all(all(v == r[t] for t, v in base.items()) for r in raw.values()), "identity")
    methods = [cycles.METHODS[i] for i in cycles.methods(c.flags, detectors, shared)]
    expected = {(s, "mul") for s in methods} | {(s, "prepare") for s in methods if s != "dense"}
    require(raw.keys() == expected, "unexpected phases")
    rows = []
    size = m+n
    bits = size*(24+4*((k+31)//32))
    out = 8*m*n
    for method in methods:
        mul = raw[method, "mul"]
        prep = raw.get((method, "prepare"))
        allocated = prep["arena_B"] if prep else 0
        retained = mul["retained_B"]
        require(not mul["arena_B"] and retained <= allocated, "arena")
        fallback = int(method in ("auto", "bitmap", "fast") and c.flags == inputs.DENSE)
        require(mul["fallback"] == fallback, "wrong fallback")
        if prep:
            require(prep["fallback"] == fallback and retained == prep["retained_B"] and
                    prep["dst_read_B"] == prep["dst_write_B"] == 0, "preparation")
        if method == "dense":
            require(retained == 0 and mul["dst_write_B"] >= out and
                    mul["dst_read_B"] >= out*k, "missing dense work")
        else:
            require(mul["dst_write_B"] == out and mul["dst_read_B"] == 0, "output")
            if method in {"bits", "words", "csa"} or fallback:
                require(retained == bits, "mask size")
            elif method == "runs":
                require(24*size <= retained <= (24+4*k)*size and retained % 8 == 0, "run size")
            else:
                require(retained == 32*size, "pulse size")
        if method in {"bitmap", "fast"}:
            require(allocated >= retained+4*((k+31)//32+1), "missing scratch")
        stage = "descriptor" if method in ("pulse", "floors") else "dense"
        before = prep["insns"] if prep else 0
        rows.append(dict(base, method=method, start=stage, fallback=fallback, out_B=out,
                         source_B=size*(20 if stage == "descriptor" else 4*k), retained_B=retained,
                         arena_B=allocated, prepare_insns=before, mul_insns=mul["insns"],
                         first_insns=before+mul["insns"], **counts(mul)))
    for r in rows:
        r["best_mul"] = int(r["mul_insns"] == min(x["mul_insns"] for x in rows))
        r["best_first"] = int(r["first_insns"] == min(
            x["first_insns"] for x in rows if x["start"] == r["start"]))
        yield r


def render(path, suites=SUITES, detectors=False, shared=False):
    with path.open(newline="") as f:
        raw = read(f)
    expected = {(s, c.name): c for s in suites if not (detectors or shared) or s != "cycle-virtual" for c in inputs.cases(s)}
    require(raw.keys() == expected.keys(), "missing or unknown cases")
    out = io.StringIO()
    writer = None
    for key, c in expected.items():
        try:
            for r in product_rows(key[0], c, raw[key], detectors, shared):
                if writer is None:
                    writer = csv.DictWriter(out, list(r), lineterminator="\n")
                    writer.writeheader()
                writer.writerow(r)
        except ValueError as e:
            raise ValueError(f"{key}: {e}") from e
    return out.getvalue()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--dir", type=Path, default=DEFAULT)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--detectors", action="store_true")
    mode.add_argument("--shared", action="store_true")
    args = parser.parse_args()
    result = render(args.dir / "unified.csv", detectors=args.detectors, shared=args.shared)
    if args.check:
        require(result.encode() == (args.dir / "summary.csv").read_bytes(), "stale cycle summary")
    else:
        print(result, end="")


if __name__ == "__main__":
    main()
