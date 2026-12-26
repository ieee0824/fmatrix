"""Compare unrolled mask loads at 32 bits with their 27/31-bit unpadded alternatives."""
from argparse import ArgumentParser
from armprobe.report import require
from row_order import output
import row_pivot
import row_recovery
import row_union

ROOT = row_union.ROOT.parent/"bitstream"
NEW = tuple(prefix+str(g) for prefix in ("word", "bits") for g in (3, 4, 5))
NAMES = ("dense", "direct16", "shape4", "slimdense", "pivot3", "pivot4", "pivot5", *NEW)
SETUP = NAMES[2:]
ARM = (*SETUP, "direct16", "dense")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]
archive = row_union.archive


def source(method):
    return 'pivot'+method[-1] if method in NEW else method


def footprint(r, method):
    n, m = int(r["live"]), int(r["m"])
    width = n-1 if method.startswith("bits") else 32
    table = row_pivot.costs(r)["pivot"+method[-1]][1]
    return (n+(m*width+7)//8, table)


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 36, "mask stream roster")
    for name, r in refs.items():
        prior = row_pivot.costs(r)
        wanted = {a: footprint(r, a) if a in NEW else prior[a] for a in NAMES}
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
    output(ROOT/"recovery.csv", row_recovery.recovery("row-bitstream", "row-bitstream-pack", archive(), pairs), args.check)
