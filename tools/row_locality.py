"""Matched-address reductions, packing, and full variable-right sequences."""
from armprobe.report import require
import row_compact
import row_series

HORIZONS = (1, 4, 8, 16, 24, 32)
CORE = ("dense", "direct16", "quota6", "local6", "vector6")
BASE = ("quota6", "local6", "setup-quota6", "setup-local6", "setup-vector6")
NAMES = BASE+tuple(f"{name}-{n:02d}" for n in HORIZONS for name in CORE if n == 24 or name != "local6")
PAIRS = [("local6", "quota6"), ("setup-local6", "setup-quota6"),
         ("setup-vector6", "setup-quota6"), ("setup-vector6", "setup-local6")]
PAIRS += [(f"vector6-{n:02d}", f"{ref}-{n:02d}") for n in HORIZONS for ref in ("dense", "direct16", "quota6")]
PAIRS += [("local6-24", x+"-24") for x in ("dense", "quota6", "direct16")]
PAIRS += [("vector6-24", "local6-24"), ("quota6-24", "dense-24")]


def meta(method, r):
    if method in BASE:
        return row_compact.cap(method, r), 1
    return row_series.cap(method, r), int(method.rsplit("-", 1)[1])


def check_plans(refs, plans):
    require(refs.keys() == plans.keys() and len(refs) == 15 and len(NAMES) == 30, "locality inventory")
    for key, plan in plans.items():
        m = int(refs[key]["m"])
        expected = {name: ((128*m, 512) if name.startswith("dense-") else
                           (16*m, 0) if name.startswith("direct16-") else (12*m, 12600))
                    for name in NAMES}
        require(plan == expected, key+": locality storage")
