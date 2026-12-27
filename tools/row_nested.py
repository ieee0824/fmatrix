"""Keep exact 11 and 12 byte layouts for both larger pair tables."""
from math import comb

from armprobe.report import require

NAMES = ("dense", "direct16", "match-one", "local6", "seven", "seven11", "eight", "eight11")
PAIRS = [(name, ref) for i, name in enumerate(NAMES) if i >= 3 for ref in NAMES[:i]]


def check_plans(refs, plans):
    require(refs.keys() == plans.keys() and len(refs) == 15, "nested roster")
    for name, plan in plans.items():
        r = refs[name]
        m = int(r["m"])
        require(int(r["k"]) == 128 and int(r["degree"]) == 16, "not 16 of 128")
        sizes = {"dense": (128*m, 512), "direct16": (16*m, 0),
                 "match-one": (int(r["left_B"]), int(r["work_B"])),
                 "local6": (12*m, 12600)}
        for method, groups in (("seven", (43, 43, 42)), ("eight", (128,))):
            work = 8*sum(comb(k, 2) for k in groups)
            sizes[method] = 12*m, work
            sizes[method+"11"] = 11*m, work
        require(plan == sizes, f"{name}: expected {sizes} got {plan}")
