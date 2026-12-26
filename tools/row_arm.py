"""Verify minimum A32 row costs, then replay both exact objectives on ARM1176."""
import argparse
from collections import defaultdict
import csv
import json
from pathlib import Path
import struct

from armprobe import probe
from armprobe.report import require
import factor_inputs
import row_certify as cert
import row_order as bench

REPORT = cert.REPORT/"arm-optimum"


def start(d):
    if not d:
        return 15
    return 6+9*d+(d == 1)+5*(d >= 32768)


def change(x, y):
    wide = x >= 128 or y >= 256 or (x == 127 and y >= 254)
    return 15+9*(x+y)+wide*(5+(y == 0))


def options(a, b, reads):
    x, y = len(a-b), len(b-a)
    first = start(len(b)), len(b)
    follow = change(x, y), x+y
    if reads:
        restart = first[::-1] <= follow[::-1]
    else:
        restart = first <= follow
    return restart, first if restart else follow


def expand(rows, seq):
    groups = cert.index(rows)
    require(len(seq) == len(groups) and all(type(v) is int for v in seq)
            and sorted(seq) == list(range(len(groups))), "invalid group permutation")
    ids = defaultdict(list)
    for i, row in enumerate(rows):
        ids[tuple(row)].append(i)
    return ids[()] + [k for i in seq for k in ids[groups[i]]]


def evaluate(rows, order, reads=False):
    require(sorted(order) == list(range(len(rows))), "lost a row")
    plan = dict(Visits=[], Reads=0)
    prior = set()
    loop = 0
    for i in order:
        b = set(rows[i])
        opened, (cost, ref) = options(prior, b, reads)
        if not plan["Visits"]:
            opened, cost, ref = True, start(len(b)), len(b)
        plan["Visits"].append(dict(Row=i, Start=opened))
        plan["Reads"] += ref
        loop += cost
        prior = b
    stream, counts = bench.visits(list(map(set, rows)), plan)
    require(loop == counts[3], "A32 recount")
    return stream, counts


def directed(rows):
    """Exact subset DP on the original rows. Include every wide, directional charge."""
    n = len(rows)
    require(0 < n <= 16, "small-case limit")
    s = list(map(set, rows))
    step = [[options(a, b, False)[1] for b in s] for a in s]
    dp = [{} for _ in range(1 << n)]
    for i, a in enumerate(s):
        dp[1 << i][i] = (start(len(a)), len(a), -1)
    for mask in range(1, len(dp)):
        for i in range(n):
            bit = 1 << i
            if mask & bit and mask != bit:
                dp[mask][i] = min((c+step[j][i][0], r+step[j][i][1], j)
                                  for j, (c, r, _) in dp[mask-bit].items())
    mask = len(dp)-1
    last = min(dp[mask], key=dp[mask].get)
    cost = dp[mask][last][0]
    order = []
    while mask:
        order.append(last)
        last, mask = dp[mask][last][2], mask-(1 << last)
    return cost, order[::-1]


def reduced(groups):
    degrees = [len(g)-1 for g in groups]
    pairs = [(i, j, d) for i, j, d in cert.edges(groups) if degrees[j] > d]
    return degrees, pairs


def record_for(r, folder, edges, count):
    if not edges:
        return dict(price=[0]*count, seq=list(range(count)))
    record = json.loads((folder/(r["case"]+".json")).read_text())
    require((record["inputs"], record["case"]) == (r["inputs"], r["case"]), "wrong witness")
    return record


def exact(r, rows, folder):
    groups = cert.index(rows)
    if max(map(len, groups)) > 257:
        cost, order = directed(rows)
        how, leaves, depth = "subset", 0, 0
    else:
        degrees, pairs = reduced(groups)
        value = record_for(r, folder, pairs, len(groups))
        low = cert.lower_bound(degrees, pairs, value["price"], value.get("odd", ()))
        how, leaves, depth = ("tree" if pairs else "no-edge"), 0, 0
        if "branches" in value:
            how = "split"
            branch, leaves, depth = cert.branch_bound(degrees, pairs, value["branches"])
            low = max(low, branch)
        unit = cert.lattice(degrees, pairs)
        base = cert.round_up(low, sum(degrees), unit)
        cost = 15*len(rows)+degrees.count(0)+9*base
        order = expand(rows, value["seq"])
    stream, summary = evaluate(rows, order)
    require(cost == summary[3], f'{r["case"]}: lower {cost}, upper {summary[3]}')
    return stream, summary, how, leaves, depth


def prepare(folder, selected=()):
    def table(name, key):
        with (cert.REPORT/name).open() as f:
            return {key(r): r for r in csv.DictReader(f)}

    qemu = table("qemu.csv", lambda r: (r["case"], r["method"], r["phase"]))
    plans = table("plans.csv", lambda r: r["case"])
    proven = table("bounds.csv", lambda r: r["case"])
    expected = set()
    for r, rows, partial, answer in cert.cases():
        name = r["case"]
        if selected and name not in selected:
            continue
        m, k = int(r["m"]), int(r["k"])
        groups = cert.index(rows)
        witness = record_for(r, cert.PROOFS, int(plans[name]["edges"]), len(groups))
        ref, rc = evaluate(rows, expand(rows, witness["seq"]), reads=True)
        require(rc[0] == int(proven[name]["lower"]) == int(proven[name]["upper"]), "reference optimum")
        arm, ac, how, leaves, depth = exact(r, rows, folder)
        if how in ("tree", "split"):
            expected.add(name)
        old = plans[name]
        require(ac[3] <= min(rc[3], int(old["tuned"])) and rc[0] <= ac[0], name+": dominance")
        for plan in (ref, arm):
            z = [0]*4
            prior = set()
            for h in plan:
                i = h & 65535
                if h >> 16:
                    prior, z = set(), [0]*4
                b = set(rows[i])
                for sign, change_ids in ((1, b-prior), (-1, prior-b)):
                    for j in change_ids:
                        for lane in range(4):
                            z[lane] += sign*partial[4*j+lane]
                require(z == answer[4*i:4*i+4], name+": plan output")
                prior = b
        info = dict(suite=r["suite"], case=name, m=m, k=k, how=how, leaves=leaves, depth=depth,
                    tuned=int(old["tuned"]), min_refs=rc[0], ref_starts=rc[1], ref_bytes=rc[2],
                    ref_insns=rc[3], arm_refs=ac[0], arm_starts=ac[1], arm_bytes=ac[2],
                    min_insns=ac[3], extra_refs=ac[0]-rc[0], fewer_insns=int(old["tuned"])-ac[3])
        raw = (factor_inputs.DIRECTORY/(name+".pmm1")).read_bytes()
        data = bytearray(32)+raw[64:]+struct.pack(f"<{2*m}I", *ref, *arm)
        data.extend(bytes(-len(data) % 32))
        struct.pack_into("<7I", data, 0, len(data)//4, m, k, rc[0], ac[0], int(r["classes"]), int(r["references"]))
        natural = qemu[name, "natural", "restore"]
        nc = tuple(int(natural[t]) for t in ("reads", "starts", "ref_B"))+(int(old["natural"]),)
        span = tuple(int(r["both_"+x]) for x in ("reads", "spans", "B"))
        check = dict(span=span, fixed=rc, free=ac, natural=nc, min_loop=ac[3])
        yield info, data, check
    if not selected:
        require(expected == {p.stem for p in folder.glob("*.json")}, "unexpected ARM proof set")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--case", action="append", default=[])
    parser.add_argument("--plans-only", action="store_true")
    parser.add_argument("--dir", type=Path, default=REPORT)
    args = parser.parse_args()
    jobs = list(prepare(args.dir/"certificates", args.case))
    require(len(jobs) == (len(set(args.case)) or 90), "missing case")
    print(len(jobs), "validated optima", flush=True)
    if not args.plans_only:
        out, markers = probe.build()
        a = bench.run(out, markers, jobs, False)
        b = bench.run(out, markers, jobs, True)
        require(a == b, "different QEMU orders")
        results = []
        for info, _, _ in jobs:
            name = info["case"]
            for key, title, field in (("fixed", "min-refs", "ref_insns"), ("free", "min-a32", "min_insns")):
                require(a[name, key, "restore"]["insns"] == info[field]+72, name+": prologue")
                for phase in ("restore", "full"):
                    results.append(dict(a[name, key, phase], method=title))
        if not args.case:
            bench.output(args.dir/"qemu.csv", results, args.check)
    if not args.case:
        bench.output(args.dir/"plans.csv", (t[0] for t in jobs), args.check)


if __name__ == "__main__":
    main()
