"""For identical six-pair sets, compare three-word, ranked and order encodings."""
from armprobe.report import require

NAMES = ("dense", "direct16", "match-one", "local6", "eleven", "order11")
PAIRS = [(name, ref) for i, name in enumerate(NAMES) if i >= 3 for ref in NAMES[:i]]


def check_plans(refs, plans):
    require(refs.keys() == plans.keys() and len(refs) == 15, "narrow roster")
    for name, plan in plans.items():
        r = refs[name]
        m = int(r["m"])
        require(int(r["k"]) == 128 and int(r["degree"]) == 16, "wrong problem")
        sizes = {"dense": (128*m, 512), "direct16": (16*m, 0),
                 "match-one": (int(r["left_B"]), int(r["work_B"])),
                 "local6": (12*m, 12600), "eleven": (11*m+1320, 12600),
                 "order11": (11*m, 12600)}
        require(plan == sizes, f"{name}: expected {sizes} got {plan}")
