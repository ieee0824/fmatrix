"""Compare two pair graphs at fixed triples and two left widths at fixed graphs."""
from argparse import ArgumentParser
from math import comb

from armprobe.report import require
import row_holdout
import row_intervals
import row_recovery
import row_triples
from row_order import output

ROOT = row_triples.ROOT.parent/"split"
NEW = ("split7", "line11", "split11")
NAMES = ("dense", "direct16", "local6", "circle2", "shape4", "triple8", "triple7", *NEW)
ARM = ("local6", "circle", "shape4", "triple8", "triple7", *NEW, "direct16", "dense")
SETUP = ("circle2", "triple8", "triple7", *NEW)
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]


def components(name):
    if name == "line11":
        return row_triples.components("triple7")
    require(name in NEW, "unknown split method")
    cycle = (10, 22, 11, 21, 21, 21, 22)
    pairs = sum(comb(n, 2) for n in cycle)+sum(x*y for x, y in zip(cycle, cycle[1:]+cycle[:1]))
    triples = sum(comb(n, 3) for n in row_triples.BLOCKS["triple7"])
    require((pairs, triples) == (3449, 8400), "split size")
    return pairs, triples


def size(name, m):
    pairs, triples = components(name)
    require(pairs <= 3584 and pairs+128+triples//2 <= 8192, "rank limits")
    return (11 if name.endswith("11") else 12)*m, 8*(128+pairs+triples)


def validate(refs, plans, labels):
    rows = row_intervals.ledger()
    require(refs.keys() == plans.keys() and len(refs) == 15, "split roster")
    for key, plan in plans.items():
        r = refs[key]
        m = int(r["m"])
        sizes = row_intervals.sizes(r, rows[key])
        sizes.update({t: row_triples.size(t, m) for t in row_triples.NEW})
        sizes.update({t: size(t, m) for t in NEW})
        require(plan == {k: sizes[k.removeprefix("setup-")] for k in labels}, key+": split layout")


def check_plans(refs, actual):
    validate(refs, actual, NAMES)


class Pack:
    NAMES = tuple("setup-"+a for a in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        validate(refs, actual, Pack.NAMES)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    pairs = [(a, b) for a, b in PAIRS if b in SETUP]
    rows = row_recovery.recovery("row-split", "row-split-pack", row_holdout.archive(), pairs)
    output(ROOT/"recovery.csv", rows, args.check)
