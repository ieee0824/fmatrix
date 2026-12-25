"""Reprice every mixed coefficient group from its histogram and the chosen data streams."""
import argparse
from collections import Counter
import csv
from functools import cache

from armprobe import mixbag
from armprobe.report import require
import bag_common as bg
import bag_partial as bp
from chain_native import csv_text
import contest_common as cm
import cut_common as cc
import offer_common as oc
import raw_common as rc


PATH = cm.RESULTS/"chain-mixbag"/"controls.csv"
TRIALS = mixbag.MIX
ADDED = ("cut-dp256", "prune-choice")
FIELDS = ("inline", "words", "runs", "both", "retained", "steps")
FIXED = 91


def controls(native=False):
    return mixbag.NAMES[:-len(TRIALS)]+(ADDED+rc.EXTRA if native else ())


def comparisons(native=False):
    return ([(a, b) for a in TRIALS for b in controls(native)]
            + [(a, b) for i, a in enumerate(TRIALS) for b in TRIALS[:i]])


def histogram(a, k):
    groups = Counter()
    for i in range(0, len(a), k):
        counts = Counter(a[i:i+k])
        counts.pop(0, None)
        groups[tuple(sorted(counts.items()))] += 1
    return groups


def options(h, f):
    # This oracle constructs the actual coefficient allocations and
    # totals them, independently of the Go closed-form differences.
    n = sum(h)
    if n <= 247 and len(h) == 1:
        extra = min((n-1) % 4+1, 3)
        row = 12+4*n+2*((n-1)//4)
        return [(18+2*extra+f*row, 4, 0)]*len(TRIALS)
    words, runs, _, _, tail = bp.choices(h)
    direct = (21+f*words.steps, words.size, 1)
    repeat = (23+f*runs.steps, runs.size, 2)
    endpoints = [repeat]+([direct] if n <= 1280 else [])
    single = min(endpoints)
    literal = direct if n <= 1280 else repeat
    if n > 1280:
        require(repeat[0] < direct[0] and repeat[1] < direct[1], "bad literal escape")
    split = single
    if tail.mixed:
        split = min(split, (27+f*(tail.steps+1), tail.size, 3))
    # Taking a completed 256-term chunk always saves space. In the
    # final chunk take even equal-price pairs. Leave only singletons.
    small = bp.score(h, tuple(c-int(c % 256 == 1) for c in h))
    smallest = min(endpoints, key=lambda v: (v[1], v[2]))
    if small.size < smallest[1]:
        require(small.mixed, "cheaper endpoint omitted")
        smallest = (27+f*(small.steps+1), small.size, 3)
    return repeat, literal, single, split, smallest


def predict(a, m, k):
    groups = histogram(a, k)
    e = groups.pop((), 0)
    common = 2*(m+len(a)-a.count(0))
    base = FIXED+6*e+4*(e > 0)
    stats = [[0, 0, 0, 0, common, base] for _ in TRIALS]
    for key, f in groups.items():
        for totals, (steps, width, which) in zip(stats, options(tuple(c for _, c in key), f), strict=True):
            totals[which] += 1
            totals[4] += width
            totals[5] += steps
    return {t+"_"+field: n for t, totals in zip(TRIALS, stats)
            for field, n in zip(FIELDS, totals, strict=True)}


def fixtures():
    refs = bg.fixtures()
    more = cc.add_fixtures({}, mixbag.series, ("mixedges", "ucifeat"))
    for name, r in (refs | more).items():
        m, k = r["m"], r["k"]
        a = (cm.FIXTURES/(name+".pmm1")).read_bytes()[64:64+m*k]
        if name in more:
            r.update(bg.predict(a, m, k))
        r.update(predict(a, m, k))
    return refs | more


def cost(r, name):
    return tuple(int(r[name+"_"+field]) for field in FIELDS)


def index(rows):
    refs = {r["case"]: r for r in rows}
    require(len(refs) == len(rows) and Counter(r["suite"] for r in rows) == mixbag.SUITES,
            "incomplete mixed corpus")
    for name, r in bg.archive().items():
        require(all(str(refs[name][k]) == r[k] for k in r), "changed operand or baseline")
    for r in rows:
        m, k, z = (int(r[f]) for f in ("m", "k", "nnz"))
        require(0 < m <= 65536 and 0 < k <= 65536 and k % 4 == 0 and 0 < z <= m*k and
                int(r["n"]) == 4, "bad shape")
        outcomes = dict(zip(TRIALS, [cost(r, t) for t in TRIALS]))
        for t, (u, w, d, h, b, s) in outcomes.items():
            require(min(u, w, d, h) >= 0 and u+w+d+h == int(r["canonical"]) and
                    u == outcomes["mix-inline"][0] and b >= 2*(m+z)+4*(u+w+d+h) and s > 4*z,
                    "mixed class count")
            require(t in ("mix-bytes", "mix-split") or not h, "unexpected split")
            require(outcomes["mix-split"][-1] <= s and outcomes["mix-bytes"][-2] <= b,
                    "missed stream optimum")
        require(outcomes["mix-steps"][-1] <= min(outcomes[t][-1] for t in TRIALS[:2]) and
                outcomes["mix-bytes"][-2] <= min(bg.item(r, t)[0] for t in ("bag-sorted", "bag-runs")),
                "did not dominate fixed classes")
    for label, (m, k, _) in mixbag.digit_sources.SHAPES.items():
        a, b = refs["uci-"+label], refs["uci-"+label+"-t"]
        require((int(a["m"]), int(a["k"]), int(b["m"]), int(b["k"])) == (m, k, k, (m+3) & ~3)
                and a["nnz"] == b["nnz"] and a["inputs"] != b["inputs"], "feature orientation")
    return refs


def archive(write=False):
    with PATH.open() as f:
        refs = index(list(csv.DictReader(f)))
    if write and any(not (cm.FIXTURES/(name+".pmm1")).is_file() for name in refs):
        require(csv_text(sorted(fixtures().values(), key=lambda r: r["case"])) == PATH.read_text(),
                "different mixed corpus")
    return refs


@cache
def previous():
    return oc.archive()


def check_plan(plan, r):
    bg.check_plan(plan, r, ("bag-sorted", "bag-runs"))
    for t in TRIALS:
        require(plan[t] == (cost(r, t)[-2], 0), "wrong plan "+t)
    if "csr3" in plan:
        old = previous().get(r["case"])
        if old is not None:
            require(plan["cut-dp256"] == cc.memory(old, "cut-dp256") and
                    plan["prune-choice"] == oc.memory(old, "prune-choice"), "changed prior dictionary")
        for t in ADDED:
            left, work = plan[t]
            require(4*int(r["m"]) <= left and 0 <= work <= 8*65536 and work % 8 == 0,
                    "invalid extra native baseline")


def check_traffic(r, ref):
    if r["method"] in ("bag-sorted", "bag-runs"):
        bg.check_traffic(r, ref)
        return
    rc.check_traffic(r)
    if r["phase"] == "fresh":
        steps = cost(ref, r["method"])[-1]
        require(r["insns"] == steps, f"different stream loops: {r['insns']} vs {steps}")
        require(r["read_B"] >= 2*r["m"]+6*r["nnz"], "missing raw operands")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    rows = sorted(fixtures().values(), key=lambda r: r["case"])
    index(rows)
    text = csv_text(rows)
    if args.check:
        require(text == PATH.read_text(), "changed mixed plans")
    else:
        PATH.parent.mkdir(parents=True, exist_ok=True)
        PATH.write_text(text)
    print(len(rows), "inputs,", sum(4*r["m"] for r in rows), "outputs per method")


if __name__ == "__main__":
    main()
