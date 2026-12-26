"""Compare a constant-degree pivot, packed 48-bit entries and signed complement sharing."""
from argparse import ArgumentParser

from armprobe.report import require
from row_order import output
import row_recovery
import row_union

ROOT = row_union.ROOT.parent/"pivot"
NEW = tuple(prefix+str(g) for prefix in ("pivot", "digits", "half") for g in (3, 4, 5))
NAMES = (*row_union.NAMES, *NEW)
SETUP = NAMES[2:]
ARM = (*SETUP, "direct16", "dense")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]
archive = row_union.archive


def capacity(n, method):
    # Balance the groups independently of the Go table offsets. A pivot
    # saves half a largest group, signing saves half of every other group.
    g = int(method[-1])
    width = (n+g-1)//g
    full = row_union.entries(n, g)
    slots = full//2 if method.startswith("half") else full-(1 << (width-1))
    return slots, 8 if method.startswith("pivot") else 6


def costs(r):
    result = row_union.costs(r)
    m, n = int(r["m"]), int(r["live"])
    for a in NEW:
        slots, width = capacity(n, a)
        result[a] = 4*m+n, slots*width
    return result


def guest_reads(method, r):
    # The native difference loop reads the zero-mask seed once per
    # input column. Every table entry but the seed costs a prefix read.
    # With packed entries the first two are written without a read.
    g = int(method[-1])
    slots, width = capacity(int(r["live"]), method)
    return width*(slots-(1 if width == 8 else 2)*g), 8*g


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 36, "pivot roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+k: wanted[k] for k in SETUP}
        require(actual[name] == wanted, f"{name}: {actual[name]} vs {wanted}")


class Pack:
    NAMES = tuple("setup-"+a for a in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    pairs = [(a, b) for a, b in PAIRS if b in SETUP]
    output(ROOT/"recovery.csv", row_recovery.recovery("row-pivot", "row-pivot-pack", archive(), pairs), args.check)
