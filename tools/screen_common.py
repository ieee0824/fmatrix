"""Validate pruned and certificate plans against the precomputed price tables."""
from collections import Counter

from armprobe import screen
from armprobe.report import require
import price_common as pc
import share_certificate as sc

REFERENCE = dict(screen.PAIRS)
TRIALS = screen.PAIRS+(("share-cert", "prune-choice"), ("share-cert", "share-choice"))


def archive():
    entries = sc.archive()
    refs = {k: r | {"cert": entries[k]} for k, r in pc.archive().items() if r["suite"] in screen.SUITES}
    require(Counter(r["suite"] for r in refs.values()) == screen.SUITES, "screen suite sizes")
    return refs


def check_plan(plan, ref):
    for new, old in screen.PAIRS:
        require(plan[new] == plan[old] == pc.memory(ref, old), "different packing "+old)
    require(plan["share-cert"] == sc.memory(ref["cert"]), "certificate packing")


def check_traffic(r, ref):
    if r["method"] == "share-cert":
        cert = ref["cert"]
        pc.sh.check_arrays(r, ref, *(int(cert[k]) for k in ("sets", "terms", "refs", "direct")))
        if r["phase"] == "fresh":
            require(r["insns"] == pc.FIXED+int(cert["steps"]), "certificate prediction")
    else:
        pc.check_traffic(r | dict(method=REFERENCE.get(r["method"], r["method"])), ref)
