"""Cross-check table sizes from block combinations, independent of emitted ranks."""
from math import comb

from armprobe.report import require
import row_intervals as ri
import row_quota_bound

ROOT = row_quota_bound.ROOT/"triples"
CIRCLE = "circle2"
NEW = ("triple8", "triple7")
NAMES = ("dense", "direct16", "local6", CIRCLE, "free4", "shape4", *NEW)
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]
BLOCKS = {"triple8": (12, 13, 13, 13, 13)*2, "triple7": (22, 21, 21, 21, 21, 22)}


def components(name):
    v = BLOCKS[name]
    next_v = v[1:]+(v[:1] if name == "triple8" else ())
    p = sum(comb(i, 2) for i in v)+sum(a*b for a, b in zip(v, next_v))
    t = sum(comb(i, 3) for i in v)
    require(sum(v) == 128 and t%2 == 0, "invalid blocks")
    return p, t


def size(name, m):
    p, t = components(name)
    require(p+128+t//2 <= 1 << (20-int(name[-1])), "window")
    return 12*m, 8*(p+t+128)


def check(refs, plans, names):
    rows = ri.ledger()
    require(refs.keys() == plans.keys() and len(refs) == 15, "triple roster")
    for key, plan in plans.items():
        costs = ri.sizes(refs[key], rows[key])
        costs.update({s: size(s, int(refs[key]["m"])) for s in NEW})
        costs["circle-go"] = costs[CIRCLE]
        expected = {k: costs[k.split("-", 1)[1] if k.startswith(("setup-", "fill-", "rows-")) else k] for k in names}
        require(plan == expected, key+": triple layout")


def check_plans(refs, actual):
    check(refs, actual, NAMES)


class Pack:
    NAMES = ("setup-circle-go", "setup-circle2", "setup-triple8", "setup-triple7")
    PAIRS = [("setup-"+a, "setup-"+b) for i, a in enumerate(NEW) for b in ("circle-go", CIRCLE, *NEW[:i])]

    @staticmethod
    def check_plans(refs, actual):
        check(refs, actual, Pack.NAMES)


class Parts:
    NAMES = tuple(a+"-"+k for a in ("fill", "rows") for k in (CIRCLE, *NEW))
    PAIRS = [(stage+"-"+a, stage+"-"+b) for stage in ("fill", "rows")
             for i, a in enumerate(NEW) for b in (CIRCLE, *NEW[:i])]

    @staticmethod
    def check_plans(refs, actual):
        check(refs, actual, Parts.NAMES)
