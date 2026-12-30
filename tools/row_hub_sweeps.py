"""Compare the affordable supporting-slope sweep against conditional exact assignments."""
from argparse import ArgumentParser
from hashlib import sha256

from armprobe.report import require
from row_compact import read
from row_order import output
import row_hub_assignment as hub
import row_random_bound as bound
import row_shade_sets as lines
from row_varied_arm import ROOT


def describe():
    plans = {r["case"]: r for r in read(ROOT/"plans.csv")}
    assigned = {r["case"]: r for r in read(ROOT/"assign.csv") if r["method"] == "profit"}
    for case in read(ROOT/"cases.csv"):
        key = case["case"]
        _, _, groups = lines.source(case, plans[key], assigned[key], two_bases=False)
        row = dict(case=key, blocks=" ".join(f"{b[0]}+{len(b)}" if b else "0+0" for *_, b in groups))
        for mode in ("rank", "top2"):
            pop, _, _ = lines.rearrange(groups, mode)
            row[mode] = " ".join(f"{k}={v}" for k, v in sorted(pop.items()))
        yield row


def unpack(row, mode, ref):
    pop = dict(tuple(map(int, p.split("="))) for p in row[mode].split())
    blocks = [list(range(k, k+n)) for k, n in (map(int, t.split("+")) for t in row["blocks"].split())]
    require(len(blocks) == int(ref["groups"]) and sum(pop.values()) == int(ref["reads"]), "mass")
    require(all(int(ref["t"+str(i)]) == lines.outside(pop, i) for i in range(1, 5)), "tail")
    require(all(len(b) <= 64 for b in blocks) and all(v >= 0 for v in pop.values()), "line sizes")
    require(len(set().union(*blocks)) == sum(map(len, blocks)), "overlap")
    return pop, blocks


def buckets(pop):
    sets = [[] for _ in range(128)]
    for line in pop:
        sets[line % 128].append(line)
    return sets


def estimate(pop, external):
    caps = [bound.bounds([pop[k] for k in group], external) for group in buckets(pop)]
    hs = [v.index(min(v)) for v in caps]
    return sum(map(min, caps)), " ".join(str(hs.count(i)) for i in range(5))


def sweep(before, blocks, u, *, exact):
    pop, sets = dict(before), buckets(before)
    score, _ = estimate(pop, u)
    stats = dict(unchanged=0, sorted_opt=0, gap=0, rescued=0, gain=0)
    witness = []
    for block in blocks:
        if not block:
            stats["unchanged"] += 1
            continue
        f = [pop[k] for k in block]
        others = [[pop[j] for j in sets[k % 128] if j != k] for k in block]
        a, b = hub.curves(f, others, [u]*len(f))
        identity = list(range(len(f)))
        old = hub.objective(a, b, identity)
        q = hub.linearize(f, b)
        lite = hub.objective(a, b, q)
        require(lite <= old, "supporting slopes")
        if lite == old:
            q = identity
        best = q
        pi = hub.certificate(a, b, q)
        if pi is None:
            best, opt, pi = hub.exact(a, b)
            require(opt < lite, "residual improvement")
            stats["gap"] += lite-opt
            stats["rescued"] += int(lite == old)
            if exact:
                q = best
        elif lite < old:
            stats["sorted_opt"] += 1
        else:
            stats["unchanged"] += 1
        witness.append(" ".join(map(str, best))+" / "+" ".join(map(str, pi)))
        stats["gain"] += old-hub.objective(a, b, q)
        for i, j in enumerate(q):
            pop[block[j]] = f[i]
    final, marks = estimate(pop, u)
    require(final+stats["gain"] == score, "sum of per-table gains")
    return dict(start=score, final=final, marks=marks, outside2=lines.outside(pop, 2),
                **stats, proof_sha256=sha256("\n".join(witness).encode()).hexdigest())


def evaluate(inputs):
    totals = {(r["case"], r["method"]): r for r in read(ROOT/"lines.csv")}
    for row in inputs:
        key = row["case"]
        for mode in ("rank", "top2"):
            pop, blocks = unpack(row, mode, totals[key, mode])
            # Isolated tables, a stream sampled once per line, then eight or
            # 32 touches per line. These are sensitivity settings, not measured U.
            for touches in (0, 1, 8, 32):
                u = touches*((sum(pop.values())+4095)//4096)
                for exact in (False, True):
                    yield dict(case=key, mode=mode, touches=touches, external=u, tables=len(blocks),
                               sweep="exact" if exact else "lite", **sweep(pop, blocks, u, exact=exact))
        print(key, "sensitivity checked", flush=True)


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    require(not args.offline or args.check, "offline needs check")
    data = ROOT/"hub_weights.csv"
    rows = read(data) if args.offline else list(describe())
    require([r["case"] for r in read(ROOT/"cases.csv")] == [r["case"] for r in rows], "roster")
    trials = list(evaluate(rows))
    output(data, rows, args.check)
    output(ROOT/"hub_sweeps.csv", trials, args.check)
    print(len(trials), "sweeps,", sum(r["tables"] for r in trials), "table optimizations")


if __name__ == "__main__":
    main()
