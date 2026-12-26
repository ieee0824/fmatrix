"""Independent table footprints and work reads for fixed strides and direct ranks."""
from argparse import ArgumentParser

from armprobe.report import require
import row_recovery
import row_rivals
import row_windows
from row_order import output

ROOT = row_windows.ROOT.parent/"offsets"
NEW = ("stride7", "stride9", "stride5", "rank5", "rank5pad")
NAMES = ("dense", "direct16", "shape4", "win6", "carry4", "block8", "fold3", "fold4", "fold5", "rank6", *NEW)
ARM = (*NAMES[2:], "direct16", "dense")
SETUP = NAMES[2:]
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]


def end_counts(k):
    heads = tails = 0
    for a in range(1, k):
        heads += 1 << (a-1)
        tails += (1 << (a-1))*((1 << (k-a))-1)
    return heads, tails


def normal(w):
    # Every nonsingleton, nonempty mask takes one previously stored sum.
    return (1 << w)-w-1


def geometry(method):
    """Number of table entries, construction reads and final reads per row."""
    if method in ("rank5", "rank5pad"):
        total, _, _ = row_rivals.blocks(3)
        reads = 12*normal(9)+2*normal(10)+10*sum(end_counts(6))+4*sum(end_counts(5))
        return total, reads, 3
    width, q, n, tail, extensions, copies = {
        "stride7": (7, 4, 21, 4, 18, 15),
        "stride9": (9, 3, 16, 7, 14, 0),
        "stride5": (5, 5, 30, 3, 26, 0),
    }[method]
    heads, pairs = end_counts(24-(q-1)*width)
    step = (1 << width)+copies+pairs
    # At width five the last 3-bit table is temporary and starts
    # immediately after the final ordinary table, without a gap.
    count = n*step+(1 << tail)-(pairs if width == 5 else 0)
    reads = n*normal(width)+normal(tail)+extensions*(copies+heads+pairs)
    return count, reads, q


def guest_reads(method):
    if method not in NEW:
        return row_rivals.guest_reads(method)
    return geometry(method)[1:]


def costs(r):
    m = int(r["m"])
    previous = row_rivals.costs(r)
    rows = {a: previous[a] for a in NAMES if a not in NEW}
    for method, width in zip(NEW, (4, 4, 4, 5, 6), strict=True):
        rows[method] = (width*m, 8*geometry(method)[0])
    return rows


def validate(refs, actual, setup):
    require(refs.keys() == actual.keys() and len(actual) == 27, "offset roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+k: wanted[k] for k in SETUP}
        require(actual[name] == wanted, name+": wrong offset footprint")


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
    rows = row_recovery.recovery("row-offsets", "row-offset-pack", row_windows.archive(), pairs)
    output(ROOT/"recovery.csv", rows, args.check)
