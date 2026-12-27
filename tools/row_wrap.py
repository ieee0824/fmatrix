"""Compare two end-around carry builders with the existing complemented tables."""
from armprobe.report import require
import row_gpr
import row_union


def methods(*prefixes):
    return tuple(prefix+str(g) for prefix in prefixes for g in (3, 4, 5))


NEW = methods("wrap", "center")
NAMES = ("dense", "direct16", "shape4", "slimdense", *methods("pivot", "half", "inv"), *NEW)
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]
archive = row_union.archive


def costs(r):
    ref = row_gpr.costs(r)
    return {m: ref["half"+m[-1] if m in NEW else m] for m in NAMES}


def check_plans(refs, actual):
    require(refs.keys() == actual.keys() and len(actual) == 36, "odd modulus roster")
    for name, r in refs.items():
        require(actual[name] == costs(r), name+": changed 48 bit layout")
