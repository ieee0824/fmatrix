"""Independent coefficient counts, class costs and ARMv6 instruction predictions."""
import argparse
from collections import Counter
import csv

from armprobe import bag
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import cut_common as cc
import offer_common as oc
import raw_common as rc


PATH = cm.RESULTS/"chain-bag"/"controls.csv"
TRIALS = bag.BAGS


def controls(native=False):
    return bag.NAMES[:-len(TRIALS)]+(rc.EXTRA if native else ())


def comparisons(native=False):
    return ([(a, b) for a in TRIALS for b in controls(native)]
            + [(a, b) for j, a in enumerate(TRIALS) for b in TRIALS[:j]])


def loop(n):
    return 2*(n//4+n%4)


def predict(a, m, k):
    seq, bags = set(), {}
    slots = blank = z = chunks = run_tail = tail = 0
    for start in range(0, m*k, k):
        w = a[start:start+k].replace(b"\0", b"")
        if not w:
            blank += 1
            slots += 1
            continue
        n = len(w)
        seq.add(w)
        h = tuple(sorted(Counter(w).items()))
        s = sum((c+255)//256 for v, c in h)
        slots += sum((c+4093)//4094 for v, c in h)
        bags[h] = n, s
        chunks += s
        tail += loop(n)
        run_tail += sum(loop(c) for v, c in h)
        z += n
    u = m-blank
    require(u and len(a) == m*k, "predictions require a nonzero")
    # 256 is divisible by four. Splitting long counts changes the
    # number of run starts but not the number of four-way loop backs.
    base = 4*int(blank > 0)+6*blank
    return dict(blank=blank, slots=slots, ordered=len(seq), canonical=len(bags),
                word_bytes=sum(map(len, seq)), sorted_bytes=sum(n for n, s in bags.values()),
                run_bytes=2*sum(s for n, s in bags.values()), run_visits=chunks,
                literal_steps=89+base+16*u+9*z+tail,
                run_steps=90+base+12*u+16*chunks+4*z+run_tail)


def fixtures():
    refs = cc.add_fixtures({}, bag.series, bag.SUITES)
    for name, r in refs.items():
        m, k = r["m"], r["k"]
        a = (cm.FIXTURES/(name+".pmm1")).read_bytes()[64:64+m*k]
        r.update(predict(a, m, k))
    return refs


def item(r, method):
    m, z, e = (int(r[x]) for x in ("m", "nnz", "blank"))
    classes, width = m-e, z
    if method == "bag-sequence":
        classes, width = int(r["ordered"]), int(r["word_bytes"])
    if method in ("bag-sorted", "bag-runs"):
        classes = int(r["canonical"])
        width = int(r["run_bytes" if method == "bag-runs" else "sorted_bytes"])
    steps = int(r["run_steps" if method == "bag-runs" else "literal_steps"])+13*classes
    return 2*(m+z)+4*classes+width, steps


def index(rows):
    refs = {r["case"]: r for r in rows}
    require(len(refs) == len(rows) and Counter(r["suite"] for r in rows) == bag.SUITES, "bad corpus")
    for name, old in oc.archive().items():
        require(all(str(refs[name][k]) == old[k] for k in (*bag.c.BASE, "slots", "unit_B", "pos_B")),
                "changed projection "+name)
    for r in rows:
        m, k, z, blank, d, g, w, s, run, v = (int(r[f]) for f in
            ("m", "k", "nnz", "blank", "ordered", "canonical", "word_bytes", "sorted_bytes",
             "run_bytes", "run_visits"))
        require(1 <= m <= 65536 and 1 <= k <= 65536 and k % 4 == 0 and int(r["n"]) == 4 and
                0 <= blank < m and 1 <= g <= d <= m-blank <= z and g <= s <= w <= z and
                d <= w and s <= 128*run and run % 2 == 0 and 2*g <= run <= min(2*s, 2*v) and
                m-blank <= v <= z, "class count")
        require(item(r, "bag-sorted") <= item(r, "bag-sequence") <=
                item(r, "bag-degree") == item(r, "bag-input"), "coarsening increased cost")
    require(int(refs["bag-max-m"]["canonical"]) == 1 and
            int(refs["bag-max-k"]["sorted_bytes"]) == 131072 and
            int(refs["bag-remainders"]["canonical"]) == 520, "endpoints")
    for n in (4, 40):
        a, b = (refs[f"bag-{n}-"+f] for f in ("ordered", "permuted"))
        require(int(a["ordered"]) == int(b["canonical"]) == 1 < int(b["ordered"]) and
                item(a, "bag-sorted") == item(b, "bag-sorted"), "wrong permutation control")
    return refs


def archive(write=False):
    with PATH.open() as f:
        refs = index(list(csv.DictReader(f)))
    if write and any(not (cm.FIXTURES/(name+".pmm1")).is_file() for name in refs):
        require(csv_text(sorted(fixtures().values(), key=lambda r: r["case"])) == PATH.read_text(),
                "different bag corpus")
    return refs


def check_plan(plan, r, methods=TRIALS):
    m, k, z = (int(r[f]) for f in ("m", "k", "nnz"))
    work = (4 if "csr3" in plan else 8)*((k+15) & ~15)
    require(plan["dense"] == (m*((k+15) & ~15), work) and plan["csr"] == (4*(m+z), 0)
            and plan["ones-or-csr"] == (int(r["unit_B"]), 0) and plan["scale-pos"] == (int(r["pos_B"]), 0)
            and plan["words-8"][1] == plan["right-paired-8"][1] == work and
            plan["modal-min"] == (int(r["modal_B"]), 0) and
            plan["share-direct"] == (4*int(r["slots"])+2*z, 0), "base storage "+r["case"])
    if "csr3" in plan:
        require(plan["csr3"] == (4*m+3*z, 0), "packed CSR storage")
    for method in methods:
        require(plan[method] == (item(r, method)[0], 0), "wrong class storage "+method)


def check_traffic(r, ref):
    rc.check_traffic(r)
    if r["phase"] == "fresh":
        require(r["insns"] == item(ref, r["method"])[1], "different coefficient-class loop")
        payload = r["nnz"] if r["method"] != "bag-runs" else 2*int(ref["run_visits"])
        require(r["read_B"] >= 2*r["m"]+6*r["nnz"]+payload, "missing position or value reads")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    rows = sorted(fixtures().values(), key=lambda r: r["case"])
    index(rows)
    text = csv_text(rows)
    if args.check:
        require(text == PATH.read_text(), "different class predictions")
    else:
        PATH.parent.mkdir(parents=True, exist_ok=True)
        PATH.write_text(text)
    print(len(rows), "products,", sum(4*r["m"] for r in rows), "outputs per method")


if __name__ == "__main__":
    main()
