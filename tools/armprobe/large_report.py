"""Validate full-coverage streaming runs and account for the checker separately."""
import argparse
import collections
import csv
import io
from pathlib import Path

if __package__:
    from . import large
    from .report import ROW, counts, require
else:
    import large
    from report import ROW, counts, require

DEFAULT = Path(__file__).resolve().parents[2] / "results" / "large"
META = "case m k n outputs last checksum".split()
PHASES = {("left", "input"), ("right", "input")} | {
    (method, phase) for method in large.METHODS.values() for phase in ("prepare", "visit")}


def read(stream):
    reader = csv.DictReader(stream)
    require(reader.fieldnames == META + ROW, "wrong stream columns")
    cases = collections.defaultdict(dict)
    for line, row in enumerate(reader, 2):
        try:
            require(None not in row and all(row.values()), "missing field")
            for k in row.keys() - {"case", "method", "phase"}:
                require(row[k].isascii() and row[k].isdecimal(), f"invalid {k}")
                row[k] = int(row[k])
            case = cases[row["case"]]
            key = row["method"], row["phase"]
            require(key not in case and key in PHASES, "unexpected or duplicate phase")
            require(row["case"] in large.SHAPES and row["dst_read_B"] == row["dst_write_B"] == 0,
                    "unknown case or access to dense output")
            counts(row)
            case[key] = row
        except ValueError as exc:
            raise ValueError(f"line {line} {exc}") from exc
    require(cases, "empty file")
    return cases


def footprint(method, m, n):
    if method == "point":
        return 20*(m+n), 8*n
    r, c = min(m, 48), min(n, 48)
    offsets = 4*sum((x+47)//48 for x in (m, n) if x > 48)
    return 32*(m+n)+offsets, 32*(r+c+2)+4*r*c+8*(n+r)


def price(name, case):
    require(case.keys() == PHASES, "missing phases")
    m, k, n = large.SHAPES[name]
    _, expected = large.encode(name, False)
    metadata = (name, m, k, n, *expected)
    require(all(tuple(row[key] for key in META) == metadata for row in case.values()),
            f"bad dimensions, coverage, last element or checksum in {name}")
    inputs = 0
    for side, size in (("left", m), ("right", n)):
        data = case[side, "input"]
        retained = data["retained_B"]
        require(16*size <= retained < 32*size and retained % 16 == 0 and
                data["arena_B"] == retained+32 and data["work_B"] == 0, "input space")
        inputs += data["insns"]
    for method in large.METHODS.values():
        pre, run = (case[method, phase] for phase in ("prepare", "visit"))
        size, work = footprint(method, m, n)
        require(all((row["retained_B"], row["work_B"]) == (size, work)
                    for row in (pre, run)), "plan or workspace size")
        require(pre["arena_B"] >= size and pre["arena_B"] % 8 == 0 and not run["arena_B"],
                "allocation in visit or invalid preparation")
        require(run["write_B"] >= 8*m*n, "missing streamed writes")
        yield dict(zip(META, metadata)) | dict(
            method=method, dense_inputs_B=4*k*(m+n), marks_B=16*(m+n), dense_out_B=8*m*n,
            retained_B=size, work_B=work, checker_rows_B=8*(n+48),
            prepare_arena_B=pre["arena_B"], input_insns=inputs, prepare_insns=pre["insns"],
            visit_insns=run["insns"], first_insns=inputs+pre["insns"]+run["insns"],
            **counts(run))


def render(stream, complete=False):
    cases = read(stream)
    if complete:
        require(large.SHAPES.keys() == cases.keys(), "missing shape")
    output = io.StringIO()
    writer = None
    for name in large.SHAPES:
        if name in cases:
            for row in price(name, cases[name]):
                if writer is None:
                    writer = csv.DictWriter(output, list(row), lineterminator="\n")
                    writer.writeheader()
                writer.writerow(row)
    return output.getvalue()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", type=Path, default=DEFAULT)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    with (args.dir / "unified.csv").open(newline="") as stream:
        data = render(stream, complete=True)
    result = args.dir / "summary.csv"
    if args.check:
        require(result.read_text() == data, "stale stream summary")
    else:
        result.write_text(data)


if __name__ == "__main__":
    main()
