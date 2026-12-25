"""Check bounded sharing against independent suffix optima and directly priced plans."""
import argparse
from collections import Counter
import csv

from armprobe import guard
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import cut_common as cc
import price_common as pc
import raw_common as rc


PATH = cm.RESULTS/"chain-guard"/"controls.csv"
TRIALS = ("share-guard", "guard-choice")
MENU = guard.price.MENU+("share-guard",)
SAFE = ("share-direct", "share-guard", "share-a32")
FIELDS = pc.FIELDS[:-1]+["share-guard_"+f for f in pc.DETAIL]+["chosen", "guarded"]


def controls(native=False):
    return guard.NAMES[:-len(TRIALS)]+(rc.EXTRA if native else ())


def comparisons(native=False):
    return [(a, b) for a in TRIALS for b in controls(native)]+[("guard-choice", "share-guard")]


def fixtures():
    return cc.add_fixtures({}, guard.series, guard.SUITES)


def resolve(r, method):
    if method == "prune-choice":
        return pc.choice(r)
    if method == "guard-choice":
        return MENU[int(r["guarded"])]
    return method


def validate(r):
    pc.validate(r)
    pc.validate_detail(r, "share-guard", 12)
    z = int(r["nnz"])
    for method in SAFE:
        c, a = pc.scores(r, method)[:2]
        require(c <= z and a <= 3*z, "direct budget exceeded")
    c, a, h, _ = pc.scores(r, "share-guard")
    opt = tuple(min(pc.scores(r, m)[j] for m in MENU) for j in range(4))
    require(all(opt[j] == pc.scores(r, MENU[j+1])[j] for j in range(4)), "old optimum changed")
    require(241*h <= 260*opt[2] and h <= min(pc.scores(r, m)[2] for m in SAFE),
            "guarded price bound")
    require(1273*c <= 1781*opt[0] and 23839*a <= 33110*opt[1], "width 256 bound")
    require(0 <= int(r["guarded"]) < len(MENU), "out of range")
    best = min(SAFE, key=lambda m: (pc.detail(r, m)[-1], sum(pc.memory(r, m))))
    require(resolve(r, "guard-choice") == best and pc.detail(r, best)[-1] >= pc.lower_bound(r),
            "invalid guarded choice")


def index(rows):
    refs = {r["case"]: r for r in rows}
    require(len(rows) == len(refs) and Counter(r["suite"] for r in rows) == guard.SUITES, "case set")
    prior = {name: r for name, r in pc.archive().items() if r["suite"] in guard.SUITES}
    require(len(prior) == 13, "prior cases")
    for name, r in prior.items():
        require(name in refs and all(str(refs[name][k]) == v for k, v in r.items()), "changed input or plan")
    for r in rows:
        validate(r)
    for copies, shapes in ((1, guard.EDGES), (128, guard.BLOCKS)):
        for f, t in shapes:
            r = refs[f"guard-{copies}-{f}x{t}"]
            ok = f+t+5 <= f*t and 5*f+3*t+5 <= 3*f*t
            want = (1, t, f, 0) if ok else (0, 0, 0, f*t)
            require(pc.detail(r, "share-guard")[:4] == tuple(copies*v for v in want), "boundary plan")
        r = refs[f"guard-{copies}-recut"]
        require(pc.scores(r, "share-balanced")[:3] == (21*copies, 73*copies, 293*copies)
                and pc.scores(r, "share-guard")[:3] == (24*copies, 70*copies, 308*copies), "recut")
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
    require(plan["words-8"][1] == plan["right-paired-8"][1] == (work if z else 0), "scratch")
    if "csr3" in plan:
        require(plan["csr3"] == (4*m+3*z, 0), "packed CSR")
    for method in MENU+("prune-choice", "guard-choice"):
        require(plan[method] == pc.memory(r, resolve(r, method)), "share storage "+method)


def check_traffic(r, ref):
    method = resolve(ref, r["method"])
    d, t, v, u, *_, steps = pc.detail(ref, method)
    pc.sh.check_arrays(r, ref, d, t, v, u)
    if r["phase"] == "fresh":
        require(r["insns"] == pc.FIXED+steps, "different instruction prediction")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    if args.verify_inputs:
        text = csv_text(pc.run_archive(fixtures(), "Guard", FIELDS, index))
        if args.check:
            require(PATH.read_text() == text, "guarded plans changed")
        else:
            PATH.parent.mkdir(parents=True, exist_ok=True)
            PATH.write_text(text)
    archive()


if __name__ == "__main__":
    main()
