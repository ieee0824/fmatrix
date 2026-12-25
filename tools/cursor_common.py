"""Verify two A32 counter paths with the same Share4 plans and index widths."""
import argparse
from collections import Counter
import csv

from armprobe import cursor
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import cut_common as cc
import guard_common as gd
import price_common as pc
import raw_common as rc


PATH = cm.RESULTS/"chain-cursor"/"controls.csv"
TRIALS = ("cursor-merge",)
GUEST_TRIALS = TRIALS+("cursor-reg",)
FIELDS = pc.FIELDS+["raw_large", "raw_mixed", "selected_large", "selected_mixed"]
MATCHED = ("share-direct", "prune-choice", "cursor-merge", "cursor-reg", "cursor-reg-raw")


def controls(native=False):
    return cursor.COMMON[:-1]+(rc.EXTRA if native else ())


def comparisons(native=False):
    if native:
        return [(TRIALS[0], b) for b in controls(True)]
    return [(m, b) for m in GUEST_TRIALS for b in controls()]+[
        ("cursor-reg", "cursor-merge"), ("cursor-reg-raw", "share-direct")]


def fixtures():
    return cc.add_fixtures({}, cursor.series, cursor.SUITES)


def resolve(r, method):
    require(method in MATCHED, "unsupported cursor method")
    return "share-direct" if method in ("share-direct", "cursor-reg-raw") else pc.choice(r)


def automatic(r):
    direct = pc.detail(r, pc.choice(r))[6]
    if 7*int(r["selected_large"]) <= 1+int(r["slots"])+2*direct:
        return "cursor-reg"
    return "cursor-merge"


def auto_pairs(r, plans, trials):
    selected = automatic(r)
    require(set(plans.values()) == {pc.memory(r, pc.choice(r))}, "cursor size")
    require(trials["cursor-auto"]["left"]["arena_B"] == trials[selected]["left"]["arena_B"],
            "unexpected allocation in selector")
    return [("cursor-auto", selected)]


def counters(r, method, adapter=False):
    name = resolve(r, method)
    result = pc.fresh_counters(r, name)
    if method in ("share-direct", "prune-choice"):
        return result
    hr, hd = pc.detail(r, name)[5:7]
    # One fewer pointer argument and no stack round trip per reference header.
    result["insns"] -= 4+2*hr
    result["read_B"] -= 8+4*hr
    result["stack_read_B"] -= 4+4*hr
    for field in ("write_B", "stack_write_B"):
        result[field] -= 8+4*hr
    if method in ("cursor-reg", "cursor-reg-raw"):
        h = int(r["slots"])
        long = int(r["raw_large" if method == "cursor-reg-raw" else "selected_large"])
        # Short loops lose two instructions. Long loops add five.
        result["insns"] += -1-h-2*hd+7*long
        for field in ("read_B", "stack_read_B"):
            result[field] += 4*(long-h)
        for field in ("write_B", "stack_write_B"):
            result[field] += 4*(long-1)
        # Initial replay only. Its delegating Go frame copies all three slices.
        if adapter:
            result["insns"] += 30
            result["read_B"] += 56
            result["stack_read_B"] += 52
            result["write_B"] += 52
            result["stack_write_B"] += 52
    return result


def validate(r):
    pc.validate(r)
    for mode, method in (("raw", "share-direct"), ("selected", pc.choice(r))):
        _, _, _, u, _, v, h, j, *_ = pc.detail(r, method)
        long, mixed = (int(r[mode+"_"+k]) for k in ("large", "mixed"))
        require(0 <= long <= h and 256*long+h-long <= u <= 4094*long+255*(h-long)
                and h <= j <= h+15*long, "long header count")
        require(0 <= mixed <= min(v, h) and v+h-mixed <= int(r["slots"]), "mixed header count")


def index(rows):
    refs = {r["case"]: r for r in rows}
    require(len(rows) == len(refs) and Counter(r["suite"] for r in rows) == cursor.SUITES, "case set")
    prior = {name: r for name, r in gd.archive().items() if r["suite"] in cursor.SUITES}
    require(len(prior) == 19, "prior cases")
    for name, r in prior.items():
        require(name in refs and all(str(refs[name][k]) == r[k] for k in list(pc.META)+pc.FIELDS),
                "different prior operand or old policy")
    for r in rows:
        validate(r)
    for name, large in [("tail", 5), ("long", 8), ("endpoint", 16)]:
        require(int(refs["cursor-"+name]["raw_large"]) == large, "direct boundary")
    r = refs["cursor-alternating"]
    v, h = pc.detail(r, pc.choice(r))[5:7]
    require(0 < int(r["selected_mixed"]) < min(v, h), "missing one of three header types")
    require(int(refs["cursor-mixed"]["selected_large"]) > 0, "no long selected path")
    return refs


def archive(write=False):
    with PATH.open() as f:
        refs = index(list(csv.DictReader(f)))
    if write and any(not (cm.FIXTURES/(name+".pmm1")).is_file() for name in refs):
        for name, r in fixtures().items():
            require(all(str(r[k]) == refs[name][k] for k in pc.META), "different fixture")
    return refs


def check_plan(plan, r):
    m, k, z = (int(r[f]) for f in ("m", "k", "nnz"))
    work = (4 if "csr3" in plan else 8)*((k+15) & ~15)
    require(plan["dense"] == (m*((k+15) & ~15), work) and plan["csr"] == (4*(m+z), 0)
            and plan["ones-or-csr"] == (int(r["unit_B"]), 0)
            and plan["scale-pos"] == (int(r["pos_B"]), 0), "direct controls")
    require(plan["right-paired-8"][1] == (work if z else 0), "scratch")
    if "csr3" in plan:
        require(plan["csr3"] == (4*m+3*z, 0), "packed CSR")
    for method in MATCHED:
        if method in plan:
            require(plan[method] == pc.memory(r, resolve(r, method)), "cursor storage "+method)


def check_traffic(r, ref, *, adapter=False):
    name = resolve(ref, r["method"])
    pc.sh.check_arrays(r, ref, *pc.detail(ref, name)[:4])
    if r["phase"] == "fresh":
        pc.check_counters(r, counters(ref, r["method"], adapter))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if args.verify_inputs:
        text = csv_text(pc.run_archive(fixtures(), "Cursor", FIELDS, index))
        if args.check:
            require(PATH.read_text() == text, "cursor plans changed")
        else:
            PATH.parent.mkdir(parents=True, exist_ok=True)
            PATH.write_text(text)
    archive()


if __name__ == "__main__":
    main()
