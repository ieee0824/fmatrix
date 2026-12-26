"""Time fixed 48-bit scans against their portable Go counterparts."""
from armprobe.report import require
import row_pivot
import row_union

NEW = tuple(prefix+str(g) for prefix in ("gpr", "inv") for g in (3, 4, 5))
NAMES = ("dense", "direct16", "shape4", "slimdense", *row_pivot.NEW, *NEW)
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]
archive = row_union.archive


def source(method):
    return ("digits" if method.startswith("gpr") else "half")+method[-1]


def costs(r):
    ref = row_pivot.costs(r)
    return {m: ref[source(m) if m in NEW else m] for m in NAMES}


def check_plans(refs, actual):
    require(refs.keys() == actual.keys() and len(actual) == 36, "scalar scan roster")
    for name, r in refs.items():
        require(actual[name] == costs(r), name+": nonmatching 48 bit layout")
