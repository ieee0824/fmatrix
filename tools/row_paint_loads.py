"""Compare ARM1176 table reloads from two checked smoke probes."""
from argparse import ArgumentParser
from pathlib import Path

from armprobe.report import require
from row_compact import read
from row_order import output
from row_paint_arm import ROOT, SMOKE, family

METHODS = ("plus16", "plus12", "paint16", "paint12")
COLUMNS = ("insns", "loads", "stores", "read_B", "write_B", "work_read_B", "work_write_B",
           "dst_read_B", "dst_write_B")


def extract(folder):
    result = {}
    for method in METHODS:
        variant = family.NAMES.index(method)
        for order in ("forward", "reverse"):
            cases = SMOKE if order == "forward" else SMOKE[::-1]
            stream = read(folder / f"{order}-{variant}.csv")
            require(len(stream) == 3 + 2*len(cases), "incomplete smoke probes")
            for i, name in enumerate(cases):
                row = stream[4+2*i]  # three calibrations, then setup, product
                values = {key: int(row[key]) for key in COLUMNS}
                require(result.setdefault((name, method), values) == values, "probe ordering")
    return result


def compare(before, after):
    for (name, method), old in before.items():
        m = int(name.rsplit("-", 1)[1])
        new = after[name, method]
        yield dict(case=name, method=method, m=m,
                   **{f"{prefix}_{k}": v[k] for k in COLUMNS
                      for prefix, v in (("old", old), ("new", new))})


def verify(rows):
    refs = family.archive()
    expected = {(n, m) for n in SMOKE for m in METHODS}
    for row in rows:
        name, method = row["case"], row["method"]
        expected.remove((name, method))
        case = refs[name]
        m, rank, root = (int(case[k]) for k in ("m", "rank", "root_edges"))
        require(int(row["m"]) == m, "shape")
        reads, writes = 0, family.costs(case)[method][1]
        if method.startswith("paint"):
            reads, writes = 8*(3*rank-root), 8*(120+2*rank)
        for step, width in (("old", 32), ("new", 16)):
            q = {key: int(row[step+"_"+key]) for key in COLUMNS}
            require((q["dst_read_B"], q["dst_write_B"]) == (0, 16*m), "answer")
            require((q["work_read_B"], q["work_write_B"]) == (width*m+reads, writes), "workspace")
        for key, per_row in (("insns", 4), ("loads", 4), ("stores", 0), ("read_B", 16),
                             ("write_B", 0), ("work_read_B", 16)):
            require(int(row["old_"+key])-int(row["new_"+key]) == per_row*m, "difference in "+key)
    require(not expected, "incomplete ablation")


if __name__ == "__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--probes", nargs=2, type=Path, metavar=("OLD", "NEW"),
                    help="the two armprobe output directories for row_paint_arm.py --smoke")
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    path = ROOT / "loads.csv"
    if args.probes:
        rows = list(compare(*(extract(p) for p in args.probes)))
        verify(rows)
        output(path, rows, args.check)
    else:
        require(args.check, "supply --probes or --check")
        verify(read(path))
    print("checked", len(METHODS)*len(SMOKE), "ARM1176 table-load differences")
