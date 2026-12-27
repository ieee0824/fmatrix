"""Reprice 27 fixed local matrices, including descriptor space and duplicate zeros."""
from argparse import ArgumentParser
from math import comb

from armprobe.report import require
import row_recovery
import row_windows
from row_order import output

ROOT = row_windows.ROOT.parent/"rivals"
NEW = ("block8", "zip4", "carry4", "fold3", "fold4", "fold5", "rank6")
NAMES = ("dense", "direct16", "radius", "shape4", "win8", "win6", "win4", *NEW)
ARM = (*NAMES[2:], "direct16", "dense")
SETUP = NAMES[2:]
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]


def blocks(q):
    # Independently count the physical prefix regions and nonempty
    # pairs of outside masks whose span is <=24.
    n = {3: 14, 4: 19, 5: 24}[q]
    widths = [128*(i+1)//n-128*i//n for i in range(n)]
    total = extra = desc = 0
    for i, w in enumerate(widths):
        middle = sum((widths*2)[i+1:i+q])
        k = 24-middle
        require(2 <= k <= 6 and min(w, widths[(i+q) % n]) >= k-1, "fold geometry")
        ends = sum((1 << (a-1))*((1 << (k-a))-1) for a in range(1, k))
        total += (1 << w)+ends
        extra += ends
        s = {3: 18, 4: 20, 5: 21}[q]
        require(middle in (s, s+1), "middle mask width")
        unit = 1 << (25-s)
        desc += (((1 << w)+ends-2)//unit+1) << (middle-s)
    require((total, extra, desc) == {3: (9678, 1486, 98), 4: (2387, 275, 97),
                                   5: (1112, 88, 96)}[q], "fold and descriptor size")
    return total, extra, desc


def guest_reads(method):
    """Return 8-byte reads from work for construction and per row."""
    if method in ("zip4", "carry4", *row_windows.NEW):
        return 24+4*63, 5
    if method == "block8":
        return 16*(256-1-8), 4
    if method in ("radius", "shape4"):
        return 0, 8
    q = 4 if method == "rank6" else int(method[-1])
    n = {3: 14, 4: 19, 5: 24}[q]
    total, _, _ = blocks(q)
    heads = sum((1 << (23-(128*(i+q)//n-128*(i+1)//n)))-1 for i in range(n))
    return total-n-128+heads, q


def costs(r):
    m = int(r["m"])
    previous = row_windows.costs(r)
    rows = {a: previous[a] for a in NAMES if a not in NEW}
    rows.update(block8=(4*m, 16*256*8), zip4=(4*m+8*(comb(11, 8)+1), 16384),
                carry4=(4*m+8*(comb(12, 8)+2), 16384), rank6=(6*m, 8*blocks(4)[0]))
    for q in range(3, 6):
        rows["fold"+str(q)] = (4*m+1024, 8*blocks(q)[0])
    return rows


def validate(refs, actual, setup):
    require(refs.keys() == actual.keys() and len(actual) == 27, "rival roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+k: wanted[k] for k in SETUP}
        require(actual[name] == wanted, name+": wrong rival footprint")


def check_plans(refs, actual):
    validate(refs, actual, False)


class Pack:
    NAMES = tuple("setup-"+a for a in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        validate(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    pairs = [(a, b) for a, b in PAIRS if b in SETUP]
    rows = row_recovery.recovery("row-rivals", "row-rival-pack", row_windows.archive(), pairs)
    output(ROOT/"recovery.csv", rows, args.check)
