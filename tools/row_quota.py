"""Independent byte accounting for three-word row plans and controls."""
from armprobe.report import require

NAMES = ("dense", "direct8", "direct16", "match-one", "quota5", "quota6",
         "setup-dense", "setup-direct8", "setup-matched", "setup-quota5", "setup-quota6")
PAIRS = ([(method, ref) for method in ("quota5", "quota6") for ref in NAMES[:4]]
         + [("quota6", "quota5"), ("direct16", "direct8"), ("direct16", "dense"),
            ("match-one", "dense"), ("match-one", "direct8"), ("match-one", "direct16")]
         + [(method, ref) for method in NAMES[-2:] for ref in NAMES[6:9]])


def check_plans(refs, plans):
    require(refs.keys() == plans.keys(), "quota comparisons")
    for name, plan in plans.items():
        r = refs[name]
        m = int(r["m"])
        require(int(r["k"]) == 128 and int(r["degree"]) == 16, "wrong problem")
        sizes = {"dense": (128*m, 512), "direct8": (16*m, 0), "direct16": (16*m, 0),
                 "match-one": (int(r["left_B"]), int(r["work_B"]))}
        for pairs in (5, 6):
            groups = 17-2*pairs
            w, rem = divmod(128, groups)
            entries = groups*w*(w-1)//2 + rem*w
            sizes[f"quota{pairs}"] = (12*m, 8*entries)
        for method in NAMES[6:]:
            target = "match-one" if method == "setup-matched" else method[6:]
            sizes[method] = sizes[target]
        require(plan == sizes, f"{name}: expected {sizes} got {plan}")
