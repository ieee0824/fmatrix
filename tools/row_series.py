"""Measure a complete conversion and a prefix of distinct right operands."""
from armprobe.report import require
import row_compact
import row_match

HORIZONS = (1, 8, 16, 24, 32, 40, 64)
CORE = ("dense", "direct16", "match-one", "quota6")
NAMES = tuple(f"{name}-{n:02d}" for n in HORIZONS for name in (
    CORE+tuple(s+"-ready" for s in CORE if n == 64 or s == "direct16")))
PAIRS = [(f"quota6-{n:02d}", f"{ref}-{n:02d}") for n in HORIZONS
         for ref in ("dense", "direct16", "match-one", "direct16-ready")]
PAIRS += [("quota6-ready-64", f"{ref}-ready-64") for ref in CORE[:-1]]


def archive(write=False):
    refs = {k: r for k, r in row_match.archive(write).items() if k in ("random-4096", "random-65536")}
    require(len(refs) == 2 and len(NAMES) == 38, "series inventory")
    return refs


def cap(method, r):
    if "-ready-" in method:
        return 0
    base = method.rsplit("-", 1)[0]
    return row_compact.cap("setup-"+{"direct16": "direct8"}.get(base, base), r)


def check_plans(refs, plans):
    require(refs.keys() == plans.keys(), "series comparisons")
    for key, plan in plans.items():
        r = refs[key]
        m = int(r["m"])
        sizes = {"dense": (128*m, 512), "direct16": (16*m, 0), "quota6": (12*m, 12600),
                 "match-one": (int(r["left_B"]), int(r["work_B"]))}
        require(plan == {name: sizes[name.rsplit("-", 1)[0].removesuffix("-ready")] for name in NAMES},
                "unexpected series layout")
