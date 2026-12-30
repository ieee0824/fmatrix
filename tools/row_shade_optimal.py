"""Certify the global top-two optimum by a weighted matching and independent cuts."""
from argparse import ArgumentParser
from collections import deque
from hashlib import sha256
from itertools import permutations, product
from random import Random

from armprobe.report import require
from row_compact import read
from row_order import output
import row_shade_sets as lines
from row_shade_inputs import ROOT


def placement(pop, blocks, h=2):
    """Maximum marked mass with h slots per set; fill remaining slots within each table."""
    owner = {k: j for j, group in enumerate(blocks) for k in group}
    groups = blocks+[[k] for k in sorted(set(pop)-set(owner))]
    owner = {k: j for j, group in enumerate(groups) for k in group}
    seats = [{k % 128: k for k in group} for group in groups]
    require(len(owner) == sum(map(len, groups)) and set(owner) == set(pop), "non-partition")
    require(all(len(index) == len(g) for index, g in zip(seats, groups)), "repeated set within table")
    used = [{} for _ in range(128)]
    blocked = set()
    marked = {}

    def add(line):
        group = owner[line]
        queue = deque([group])
        parent, reached = {group: None}, set()
        while queue:
            current = queue.popleft()
            for s in seats[current]:
                if current in used[s] or s in reached:
                    continue
                reached.add(s)
                if len(used[s]) < h:
                    while current != group:
                        prior, old = parent[current]
                        used[s][current] = used[old].pop(current)
                        current, s = prior, old
                    used[s][group] = line
                    return True
                for j in used[s]:
                    if j not in parent:
                        parent[j] = current, s
                        queue.append(j)
        return False

    for k in sorted(pop, key=lambda x: (-pop[x], x)):
        g = owner[k]
        if pop[k] and g not in blocked and not add(k):
            blocked.add(g)
    for s, active in enumerate(used):
        require(len(active) <= h, "too many marked lines")
        for j, k in active.items():
            marked[k] = seats[j][s]
    dest = dict(marked)
    for group in groups:
        # Every occupied slot belongs to the same table. Unmarked
        # lines can always take the remaining slots in this table.
        taken = {dest[x] for x in group if x in dest}
        free = [x for x in group if x not in taken]
        for k in group:
            if k not in dest:
                dest[k] = free.pop()
        require(set(group) == {dest[k] for k in group} and not free, "not a legal permutation")
    value = sum(pop[k] for k in marked)
    require(value == sum(pop.values())-lines.outside({dest[k]: v for k, v in pop.items()}, h), "wrong marked sum")
    return value, dest


def cuts(pop, blocks):
    """Enumerate only subsets of movable tables; price fixed lines per set."""
    # For J, once[J] and twice[J] mark sets reached by >=1 and >=2
    # tables in J. Integers serve as 128-bit incidence vectors.
    size = 1 << len(blocks)
    masks = [sum(1 << (k % 128) for k in group) for group in blocks]
    once, twice = [0]*size, [0]*size
    kmax = min(map(len, blocks), default=0)
    for j in range(1, size):
        index, prev = (j & -j).bit_length()-1, j & (j-1)
        once[j] = once[prev] | masks[index]
        twice[j] = twice[prev] | (once[prev] & masks[index])
        kmax = min(kmax, (once[j].bit_count()+twice[j].bit_count())//j.bit_count())
    owner = {k: j for j, group in enumerate(blocks) for k in group}
    levels = {}
    for k, f in pop.items():
        if f:
            levels.setdefault(f, []).append(k)
    marks, weights = [0]*len(blocks), [0]*size
    lo, hi, value = 0, 0, 0
    for level, next_level in zip(sorted(levels, reverse=True), sorted(levels, reverse=True)[1:]+[0]):
        for k in levels[level]:
            if k in owner:
                marks[owner[k]] += 1
            else:
                mask = 1 << (k % 128)
                hi |= lo & mask
                lo |= mask
        cap, total = 256, sum(marks)
        for j in range(size):
            if j:
                weights[j] = weights[j & (j-1)]+marks[(j & -j).bit_length()-1]
            a = (once[j] | lo).bit_count()
            b = (twice[j] | hi | (once[j] & lo)).bit_count()
            cap = min(cap, total-weights[j]+a+b)
        value += cap*(level-next_level)
    return value, kmax


def toy():
    # Enumerate movable assignments with locked edge lines and
    # multiple groups that can reach the same sets. Include empty tables.
    rng = Random(762)
    for case in range(96):
        blocks = []
        for g in range(4):
            blocks.append(sorted(128*g+x for x in rng.sample(range(5), rng.randrange(4))))
        pop = {k: rng.randrange(9) for group in blocks for k in group}
        for k in range(10):
            pop[(4+k//5)*128+k % 5] = rng.randrange(9)
        best = 0
        for assignment in product(*(permutations(g) for g in blocks)):
            after = pop.copy()
            for group, slots in zip(blocks, assignment):
                for i, j in zip(group, slots):
                    after[j] = pop[i]
            by_set = [sorted((v for k, v in after.items() if k % 128 == s), reverse=True) for s in range(5)]
            best = max(best, sum(sum(v[:2]) for v in by_set))
        require(placement(pop, blocks)[0] == best == cuts(pop, blocks)[0], f"small optimum {case}")


def describe(root):
    plans = {r["case"]: r for r in read(root/"plans.csv")}
    assignments = {r["case"]: r for r in read(root/"assign.csv")}
    for case in read(root/"cases.csv"):
        key = case["case"]
        _, _, data = lines.source(case, plans[key], assignments[key], two_bases=True)
        pop, _, _ = lines.rearrange(data, "rank")
        weights = " ".join(f"{k}={v}" for k, v in sorted(pop.items()))
        blocks = " ".join(f"{group[0]}+{len(group)}" if group else "0+0" for *_, group in data)
        yield dict(case=key, blocks=blocks, weights=weights)


def certify(inputs, totals):
    for r in inputs:
        key = r["case"]
        pop = dict(tuple(map(int, pair.split("="))) for pair in r["weights"].split())
        blocks = [list(range(k, k+n)) for k, n in (map(int, t.split("+")) for t in r["blocks"].split())]
        require(all(v >= 0 for v in pop.values()) and len(blocks) == 9 and
                all(len(b) <= 64 for b in blocks), "bad sizes")
        base = totals[key, "rank"]
        require(sum(pop.values()) == int(base["reads"]) and lines.outside(pop, 2) == int(base["t2"])
                and sum(map(len, blocks)) == int(base["movable"]), "source histogram")
        value, mapping = placement(pop, blocks)
        dual, k = cuts(pop, blocks)
        require(value == dual, "matching/cut mismatch "+key)
        loss = sum(pop.values())-value
        baseline, first, repeat = [int(totals[key, method]["t2"]) for method in ("rank", "top2", "twice")]
        require(loss <= repeat <= first <= baseline, "monotone bounds")
        proof = " ".join(f"{k}={v}" for k, v in sorted(mapping.items()))
        yield dict(case=key, reads=sum(pop.values()), rank=baseline, top2=first, twice=repeat, optimum=loss,
                   gap_one=first-loss, gap_two=repeat-loss, common=k, marked=value, cut=dual,
                   perm_sha256=sha256(proof.encode()).hexdigest())


def main():
    p = ArgumentParser(description=__doc__)
    p.add_argument("--offline", action="store_true")
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    require(not args.offline or args.check, "offline needs check")
    toy()
    path = ROOT/"line_weights.csv"
    totals = {(r["case"], r["method"]): r for r in read(ROOT/"lines.csv")}
    rows = read(path) if args.offline else list(describe(ROOT))
    require([r["case"] for r in rows] == [r["case"] for r in read(ROOT/"cases.csv")], "certificate roster")
    output(path, rows, args.check)
    results = list(certify(rows, totals))
    output(ROOT/"optimal.csv", results, args.check)
    print("certified", len(results), "inputs, optimal on one/two sweeps",
          *(sum(r[key] == 0 for r in results) for key in ("gap_one", "gap_two")))


if __name__ == "__main__":
    main()
