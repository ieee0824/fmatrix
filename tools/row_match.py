"""Independent reverse-order assignments for the fixed 27-bucket dictionaries."""
import argparse
from array import array
from collections import Counter

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_compact
import row_groups
import row_order

ROOT = row_groups.ROOT/"match"
FIXTURES = row_groups.FIXTURES
NAMES = ("dense", "direct8", "panel-four", "narrow", "matched", "match-cols", "match-one",
         "setup-dense", "setup-direct8", "setup-matched")
PAIRS = ([(x, y) for x in NAMES[4:7] for y in NAMES[:4]]
         + [("match-cols", "matched"), ("match-one", "match-cols"), ("match-one", "matched"),
            ("setup-matched", "setup-direct8"), ("setup-matched", "setup-dense")])
TRAPPED = (1, 2, 9, 10, 37, 38, 45, 46, 54, 74, 82, 83, 90, 110, 118, 119)
WORST = "trapped-256"


def routes():
    # Build by reversing the permutation in each bank.
    table = [[] for _ in range(128)]
    for slot in range(27):
        bank, loc = divmod(slot, 9)
        for q in range(15):
            j = 9*q+(loc-bank*q-(q//9 if bank == 2 else 0))%9
            if j < 128:
                table[j].append(slot)
    require(all(len(choices)==3 for choices in table) and len(set(map(tuple, table)))==128,
            "dictionary collisions")
    return table


def count(raw, m):
    choices = routes()
    # Recursive augmentations in descending order. The independent greedy
    # control takes the first free slot in ascending order without repairs.
    owner = [0]*27
    seen = [-1]*27

    def insert(col, stamp):
        for slot in reversed(choices[col]):
            if seen[slot] == stamp:
                continue
            seen[slot] = stamp
            if owner[slot] < 0 or insert(owner[slot], stamp):
                owner[slot] = col
                return True
        return False

    hist, greedy = Counter(), Counter()
    for i in range(m):
        row = raw[64+128*i:64+128*(i+1)]
        require(len(row)==128 and row.count(1)==16 and row.count(0)==112, "not binary regular")
        active = [j for j, x in enumerate(row) if x]
        taken = set()
        for j in active:
            for dest in choices[j]:
                if dest not in taken:
                    taken.add(dest)
                    break
        greedy[16-len(taken)] += 1
        owner[:] = [-1]*27
        spills = sum(not insert(col, i*128+col) for col in reversed(active))
        require(spills <= min(5, 16-len(taken)), "invalid maximum matching")
        hist[spills] += 1
    return dict(greedy_spills=sum(k*v for k,v in greedy.items()), greedy_rows=m-greedy[0],
                spills=sum(k*v for k,v in hist.items()), spill_rows=m-hist[0], max_spills=max(hist))


def worst():
    a = array("b", (int(j in TRAPPED) for j in range(128)))*256
    b = array("b", (int((j*73+17)%256)-128 for j in range(512)))
    raw, inputs, answer = row_groups.raw_input(Problem(WORST, 256, 128, 4, a, b))
    return raw, dict(case=WORST, suite="trapped", m=256, k=128, n=4, inputs=inputs, answer=answer)


def layout(m, spills):
    return (432*((m+31)//32)+486+4*spills, 1728)


def generate():
    refs = row_groups.archive(True)
    special, spec = worst()
    (FIXTURES/(WORST+".pmm1")).write_bytes(special)
    for name, r in [*refs.items(), (WORST, spec)]:
        raw = (FIXTURES/(name+".pmm1")).read_bytes()
        factor_inputs.check(raw, r)
        m = int(r["m"])
        c = count(raw, m)
        left, work = layout(m, c["spills"])
        yield dict(suite=r["suite"], case=name, m=m, k=128, n=4, degree=16, inputs=r["inputs"],
                   answer=r["answer"], **c, left_B=left, work_B=work, total_B=left+work, direct_B=16*m)


def archive(write=False, *, include_worst=False):
    refs = row_groups.archive(write)
    raw, bad = worst()
    refs[WORST] = bad
    rows = row_compact.read(ROOT/"plans.csv")
    require([r["case"] for r in rows]==list(refs), "different choice inputs")
    ans = {}
    for r in rows:
        name = r["case"]
        require(all(str(refs[name][k])==r[k] for k in ("case", "suite", "m", "k", "n", "inputs", "answer"))
                and int(r["degree"])==16, name+": changed operand")
        m, e, z, mx = (int(r[k]) for k in ("m", "spills", "spill_rows", "max_spills"))
        left, work = layout(m, e)
        g, h = int(r["greedy_spills"]), int(r["greedy_rows"])
        require(0<=z<=h<=m and 0<=mx<=5 and z<=e<=z*mx and e<=g<=16*h and h<=g
                and (mx==0)==(z==0) and e>=mx and
                (left,work,left+work,16*m)==tuple(int(r[k]) for k in ("left_B","work_B","total_B","direct_B")),
                name+": sizes or spills")
        if name==WORST:
            require(e==5*m, "worst spills")
            if write:
                (FIXTURES/(WORST+".pmm1")).write_bytes(raw)
            if not include_worst:
                continue
        ans[name] = r
    return ans


def check_plans(refs, plans):
    require(refs.keys()==plans.keys(), "match comparisons")
    spread = row_compact.archive(spread=True)
    for name, plan in plans.items():
        r = refs[name]
        other = spread[name]
        require(other["inputs"]==r["inputs"] and other["answer"]==r["answer"], "wrong compact plan")
        old = row_compact.expected(other)
        sizes = {k:old[k] for k in ("dense","direct8","panel-four","setup-dense","setup-direct8")}
        sizes["narrow"] = old["compact"]
        for key in ("matched","match-cols","match-one","setup-matched"):
            sizes[key] = (int(r["left_B"]),int(r["work_B"]))
        require(plan==sizes, f"{name}: expected {sizes} got {plan}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    row_order.output(ROOT/"plans.csv", generate(), args.check)
    rows = list(archive(include_worst=True).values())
    print("Verified independent assignments", len(rows), "matrices", sum(int(r["m"]) for r in rows), "rows")
