"""Predict the 32-byte work-line stream from the input, independently of Go."""
from argparse import ArgumentParser
from array import array
from collections import Counter

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
import row_peel_arm as peel
import row_relay_arm as relay
import row_shade_arm as shade
from row_states_arm import trace_digest


ORDERS = "auto rank top1 top2 top3 top4 raw2 cycle rank-cycle twice".split()
HEIGHT = {"top1": 1, "top2": 2, "top3": 3, "top4": 4, "raw2": 2, "twice": 2}
RANKED = set(ORDERS)-{"auto", "raw2", "cycle"}


def nums(s):
    return list(map(int, s.split()))


def source(case, plan, assignment, *, two_bases):
    name = case["case"]
    words = peel.sf.raw_words(case, (FIXTURES/(name+".pmm1")).read_bytes())
    books, codes = relay.classify(words, plan)
    q = list(map(len, books))
    d = int(assignment["drop"])
    groups = [j for j in range(len(q)) if j != d]
    sizes = q.copy()
    todo = {i for i, code in enumerate(codes[d]) if books[d][code]} if d >= 0 else set()
    require(len(todo) == int(assignment["nonzero"]), "donor")
    for j in sorted(groups, key=q.__getitem__):
        pairs = {i: (codes[j][i], codes[d][i]) for i in todo}
        freq = Counter(pairs.values())
        keys = sorted((p for p in freq if freq[p] >= 2), key=lambda x: (-freq[x], x))[:256-q[j]]
        added = {pair: k+q[j] for k, pair in enumerate(keys)}
        sizes[j] += len(added)
        before = len(todo)
        for i, pair in pairs.items():
            if pair in added:
                codes[j][i] = added[pair]
                todo.remove(i)
        require(before-len(todo) == nums(assignment["covered"])[j] and
                len(added) == nums(assignment["added"])[j], "extra terms")
    require(len(todo) == int(assignment["events"]), "events")
    end, step, perm = peel.sf.placement([sizes[j] for j in groups], "weave")
    middle = two_bases and step == 256
    pad = 32*max((x+7)//8 for x in nums(plan["widths"]))
    result, cursor = [], 0
    for i, j in enumerate(perm):
        h = groups[j]
        start = max(cursor, i*step)
        cursor = start+sizes[h]
        pos = start+(pad if not middle or i >= 5 else 0)
        lines = list(range((pos+3)//4, (pos+q[h])//4))
        result.append((pos, q[h], sizes[h], codes[h], Counter(codes[h]), lines))
    require(cursor == end and (not two_bases or len(groups) == 9), "placement")
    return step, middle, result


def outside(pop, h):
    costs = [[] for _ in range(128)]
    for line, count in pop.items():
        costs[line % 128].append(count)
    return sum(sum(sorted(a, reverse=True)[h:]) for a in costs)


def rearrange(groups, method):
    pop, maps, bins = Counter(), [], [set() for _ in range(128)]
    for start, q, n, _, freq, lines in groups:
        ids = list(range(q))
        if method in RANKED:
            ids.sort(key=lambda k: -freq[k])
        addr = [None]*n
        for pos, term in enumerate(ids+list(range(q, n))):
            line = (start+pos)//4
            addr[term] = line
            pop[line] += freq[term]
            bins[line % 128].add(line)
        maps.append(addr)
    perm = {k: k for k in pop}
    h = HEIGHT.get(method)
    initial = outside(pop, h) if h else 0
    for _ in range(2 if method == "twice" else 1):
        for j, (*_, lines) in enumerate(groups):
            if not lines:
                continue
            if method in ("cycle", "rank-cycle"):
                shift = j*len(lines)//len(groups)
                change = dict(zip(lines, lines[shift:]+lines[:shift], strict=True))
            elif h:
                price = {k: sorted([pop[i] for i in bins[k % 128] if i != k]+[0]*h,
                                   reverse=True)[h-1] for k in lines}
                src = sorted(lines, key=lambda k: -pop[k])
                dst = sorted(lines, key=price.__getitem__)
                change = dict(zip(src, dst, strict=True))
                if sum(min(pop[k], price[k])-min(pop[k], price[change[k]]) for k in lines) <= 0:
                    continue
            else:
                continue
            moved = {b: pop[a] for a, b in change.items()}
            for k in lines:
                perm[k] = change[perm[k]]
            for k, count in moved.items():
                pop[k] = count
    require(set(perm.values()) == set(pop) and (not h or outside(pop, h) <= initial), "bijection")
    return pop, perm, maps


def predict(case, source_data, method):
    step, middle, groups = source_data
    pop, perm, maps = rearrange(groups, method)
    g, m = len(groups), int(case["m"])
    rows = array("I", [0])*(m*g)
    for j, (_, _, _, ids, _, lines) in enumerate(groups):
        table = [perm[k] for k in maps[j]]
        rows[j::g] = array("I", (table[x] for x in ids))
    require(Counter(rows) == pop, "line histogram")
    return dict(case=case["case"], method=method, groups=g, step=step, middle=int(middle),
                reads=m*g, distinct=len(set(rows)), movable=sum(len(t[-1]) for t in groups),
                moved=sum(k != v for k, v in perm.items()), t1=outside(pop, 1), t2=outside(pop, 2),
                t3=outside(pop, 3), t4=outside(pop, 4), sha256=trace_digest(rows))


def generate(root, two_bases, orders):
    plans = {r["case"]: r for r in read(root/"plans.csv")}
    assignments = {r["case"]: r for r in read(root/"assign.csv") if r["method"] == "profit"}
    for case in read(root/"cases.csv"):
        c = case["case"]
        data = source(case, plans[c], assignments[c], two_bases=two_bases)
        for method in orders:
            yield predict(case, data, method)


def verify(root, orders, check, offline, *, two_bases):
    path = root/"lines.csv"
    rows = read(path) if offline else list(generate(root, two_bases, orders))
    cases = read(root/"cases.csv")
    pairs = {(r["case"], r["method"]): r for r in rows}
    require(len(rows) == len(pairs) == len(cases)*len(orders), "line table")
    for c in cases:
        key = c["case"]
        for method in orders:
            r = pairs[key, method]
            total = int(r["groups"])*int(c["m"])
            losses = [int(r["t"+str(i)]) for i in range(1, 5)]
            require(total == int(r["reads"]) and [total]+losses+[0] == sorted([total]+losses+[0], reverse=True)
                    and 0 <= int(r["moved"]) <= int(r["movable"]) and len(r["sha256"]) == 64, "line counts")
            if method in HEIGHT:
                ref = {"raw2": orders[0], "twice": "top2"}.get(method, "rank")
                col = "t"+str(HEIGHT[method])
                require(int(r[col]) <= int(pairs[key, ref][col]), "loss "+key+" "+method)
    output(path, rows, check)
    print(len(rows), "predicted streams,", sum(int(r["reads"]) for r in rows), "lookups")


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--check", action="store_true")
    opts = ap.parse_args()
    require(not opts.offline or opts.check, "offline needs check")
    verify(shade.ROOT, ORDERS, opts.check, opts.offline, two_bases=True)


if __name__ == "__main__":
    main()
