"""Compare eight adjacent sums, three ARM64 schedules, and common controls."""
from math import comb

from armprobe.report import require

NAMES = ("dense", "direct16", "match-one", "local6", "eight", "adjacent", "adjacent2", "interleaved")
PAIRS = [(name, ref) for i, name in enumerate(NAMES) if i >= 4 for ref in NAMES[:i]]


def sizes(r):
    m = int(r["m"])
    require(int(r["k"]) == 128 and int(r["degree"]) == 16, "expected 16 of 128")
    return {"dense": (128*m, 512), "direct16": (16*m, 0),
            "match-one": (int(r["left_B"]), int(r["work_B"])), "local6": (12*m, 12600),
            **{k: (12*m, 8*comb(128, 2)) for k in NAMES[4:]}}


def check_plans(refs, plans):
    require(refs.keys() == plans.keys() and len(refs) == 15, "adjacent roster")
    for name, plan in plans.items():
        require(plan == sizes(refs[name]), name+": adjacent storage")
