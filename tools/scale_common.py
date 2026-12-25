"""Verify the signed corpus and both identical quartet representations."""
import argparse
from collections import Counter
import csv

from armprobe import scale
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import joint_common as jc
import raw_common as rc

PATH = cm.RESULTS/"chain-scale"/"controls.csv"
TRIALS = ("modal-min", "joint-exact", "scale-lut", "scale-gpr")


def controls(native=False):
    return rc.controls(native)+("scale-pos", "flex-four", "flex-run")


def comparisons(native=False):
    pairs = [(a, b) for a in TRIALS for b in controls(native)]
    pairs += [("scale-gpr", "scale-lut"), ("joint-exact", "modal-min"),
              ("joint-mode", "scale-pos"), ("modal-four", "scale-pos")]
    for name in ("ones-or-csr", "csr", "right-paired-8")+(("csr3",) if native else ()):
        pairs.append(("scale-pos", name))
    return pairs


def price(row):
    """For a single nonzero value the two-byte singles dominate all three-byte singles."""
    d, h = 0, [1 << 40]*4
    for x, value in enumerate(row):
        if value:
            j, r = divmod(x, 4)
            h[r] = min(h[r], d-4*j)
            d = min(d+2, 8+4*j+min(h[s]-4*(s > r) for s in range(4)))
    return 4+d


def fixtures():
    prior = jc.archive()
    for r in rc.fixtures(True, scale.series, scale.SUITES):
        m, k, z = (int(r[h]) for h in ("m", "k", "nnz"))
        a = (cm.FIXTURES/(r["case"]+".pmm1")).read_bytes()[64:64+m*k]
        rows = [a[i:i+k] for i in range(0, m*k, k)]
        signed = all(len(set(row)-{0}) <= 1 for row in rows)
        ok = int(k <= 16384 and signed)
        g = sum(a[i:i+4] != bytes(4) for i in range(0, m*k, 4))
        cost = 4*m
        if r["case"] in prior:
            ref = prior[r["case"]]
            mode, exact = int(ref["mode_B"]), int(ref["exact_B"])
        else:
            require(signed, "multiple values in a constructed row")
            mode = exact = sum(map(price, rows))
        yield r | dict(eligible=ok, cells=g, pos_B=cost+2*z if ok else r["csr_B"],
                       mask_B=cost+2*g if ok else r["csr_B"], mode_B=mode, exact_B=exact)


def index(rows):
    refs = {r["case"]: r for r in rows}
    require(len(rows) == len(refs) and Counter(r["suite"] for r in rows) == scale.SUITES,
            "signed case count")
    prior = jc.archive()
    for name, r in refs.items():
        if r["suite"] in ("prior6", "heldout", "freshgraph"):
            old = prior[name]
            require(("public" if r["suite"] == "prior6" else r["suite"]) == old["suite"] and
                    all(str(r[k]) == old[k] for k in r if k not in
                        ("suite", "eligible", "cells", "pos_B", "mask_B")), "changed prior case")
        q = {k: int(v) for k, v in r.items() if k not in ("suite", "case", "inputs", "answer")}
        m, k, z, g = (q[v] for v in ("m", "k", "nnz", "cells"))
        h = 4*m
        ok = k <= 16384 and q["common"] == z
        require(q["n"] == 4 and 0 < k <= 65536 and k % 4 == 0 and
                g <= z <= 4*g <= m*k and q["eligible"] == int(ok) and
                q["csr_B"] == h+4*z and q["pos_B"] == (h+2*z if ok else q["csr_B"]) and
                q["mask_B"] == (h+2*g if ok else q["csr_B"]) and
                h <= q["exact_B"] <= q["mode_B"] <= q["bound_B"], "signed cost")
        if q["common"] == z:
            require(q["mode_B"] == q["exact_B"], "price of a unique coefficient")
    for family in ("positive", "negative", "varying"):
        group = [refs[f"pop-{s}-{family}"] for s in range(1, 5)]
        require(len({r["answer"] for r in group}) == 1 and len({r["inputs"] for r in group}) == 4
                and all(int(r["cells"])*i == int(r["nnz"]) == 98304
                        for i, r in enumerate(group, 1)), "occupancy identity")
    return refs


def archive(write=False):
    with PATH.open() as f:
        refs = index(list(csv.DictReader(f)))
    if write and any(not (cm.FIXTURES/(name+".pmm1")).is_file() for name in refs):
        require(csv_text(sorted(fixtures(), key=lambda r: r["case"])) == PATH.read_text(),
                "changed signed input")
    return refs


def check_plan(plan, r):
    rc.check_plan(plan, r, mixed=True)
    for name, tag in (("joint-exact", "exact"), ("joint-mode", "mode"), ("scale-pos", "pos"),
                      ("scale-lut", "mask"), ("scale-gpr", "mask")):
        require(plan[name] == (int(r[tag+"_B"]), 0), "signed layout "+name)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    rows = sorted(fixtures(), key=lambda r: r["case"])
    index(rows)
    text = csv_text(rows)
    if args.check:
        require(PATH.read_text() == text, "signed controls changed")
    else:
        PATH.parent.mkdir(parents=True, exist_ok=True)
        PATH.write_text(text)
    print(len(rows), "products,", sum(4*r["m"] for r in rows), "outputs per method")


if __name__ == "__main__":
    main()
