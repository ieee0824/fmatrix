"""Small two-half candidate search for overlapping direct windows.

python3 -B half.py 4 1    # Four groups on either side, 2,560 nominal cells
python3 -B half.py 8 1    # Eight groups on either side, 3,072 nominal cells
The search uses only triples in a set of 11 points. It stops after one bounded
attempt. A success is rechecked by exhaustive enumeration of all 22-point rows.
"""
from itertools import combinations
from random import Random
from math import comb
import sys


def masks(h, n=11):
    return [sum(1 << i for i in entry) for entry in combinations(range(n), h)]


T3, T4, T5, T6 = [masks(i) for i in (3, 4, 5, 6)]
T2 = masks(2)
T1 = masks(1)


def palette(ng, rng, seed):
    # Eight active points and three inactive points. The three cliques
    # have size 4,4,3, hence meet every five-set in at least two edges.
    edges = [[] for _ in range(8)]
    for j, block in enumerate(((0, 1, 2), (3, 4, 5), (6, 7))):
        for k, a in enumerate(block):
            b = block[(k+1) % len(block)]
            edges[a] = [(1 << a) | (1 << (8+j)), (1 << a) | (1 << b)]
    order = [0, 1, 2, 6, 3, 4, 5, 7]
    if seed > 1:
        rng.shuffle(order)
    anchors = [tuple(order[i::ng]) for i in range(ng)]
    one = [[1 << i for i in a] for a in anchors]
    two = [sorted(set(p for i in a for p in edges[i])) for a in anchors]
    return one, two


def constraints(ng, one, two, label):
    """Cover each possible middle support of size 3,4,5."""
    need = []
    for s in T3:
        if ng == 4:
            need.append((s, -1))
        else:
            need.extend(((s, label[s]), (s, (label[s]+1) % 4)))
    need.extend((m, -1) for m in T4+T5)
    key = {x: i for i, x in enumerate(need)}
    candidate, options, sets = [], [[] for _ in need], []
    for g in range(ng):
        for s in T3:
            targets = []
            c = -1 if ng == 4 else g % 4
            if (s, c) in key:
                targets.append(key[s, c])
            for extra in one[g]+two[g]:
                if not s & extra:
                    targets.append(key[s | extra, -1])
            i = len(candidate)
            for v in targets:
                options[v].append(i)
            candidate.append((g, s))
            sets.append(tuple(targets))
    assert all(options)
    return candidate, options, sets


def solve(ng, one, two, label, rng, limit):
    cand, options, sets = constraints(ng, one, two, label)
    size = [len(x) for x in options]
    count, active = [0]*len(options), [False]*len(cand)
    row = [[] for _ in range(ng)]
    missing = set(range(len(options)))
    tabu = [0]*len(cand)

    def put(i):
        g, s = cand[i]
        assert not active[i] and len(row[g]) < 64
        active[i] = True
        row[g].append(i)
        for x in sets[i]:
            missing.discard(x)
            count[x] += 1

    def take(i):
        g, s = cand[i]
        active[i] = False
        row[g].remove(i)
        for x in sets[i]:
            count[x] -= 1
            if count[x] == 0:
                missing.add(x)

    order = list(range(len(options)))
    rng.shuffle(order)
    order.sort(key=lambda x: size[x])
    for v in order:
        if count[v]:
            continue
        avail = [i for i in options[v] if len(row[cand[i][0]]) < 64]
        if not avail:
            continue
        def score(i):
            g = cand[i][0]
            return (sum(1 + 0.35/size[x] for x in sets[i] if not count[x])
                    + rng.random()*0.19 - 0.013*len(row[g]))
        put(max(avail, key=score))
    low = len(missing)
    print("initial", low, "sizes", [len(r) for r in row], flush=True)
    for step in range(1, limit+1):
        if not missing:
            break
        v = rng.choice(tuple(missing))
        # Insert one omitted witness and evict a current witness in the same
        # group, preferring to retain its unique covered supports.
        best = None
        for i in options[v]:
            assert not active[i]
            g = cand[i][0]
            gain = sum(count[x] == 0 for x in sets[i])
            outs = row[g] if len(row[g]) == 64 else (-1,)
            for j in outs:
                cost = (sum(count[x] == 1 and x not in sets[i] for x in sets[j])
                        if j >= 0 else 0)
                raw = cost - gain + (2 if j >= 0 and tabu[j] > step else 0)
                score = raw + rng.random()*(2.2 if step % 19 == 0 else 0.9)
                if best is None or score < best[0]:
                    best = score, i, j
        _, add, drop = best
        if drop >= 0:
            take(drop)
        put(add)
        tabu[add] = step + 9
        low = min(low, len(missing))
    print("steps", step, "remaining", len(missing), "best", low, flush=True)
    if missing:
        return None
    # A few more triples are free within the fixed width. Add those with
    # no anchor, to improve opportunities for the six-point case.
    for g, r in enumerate(row):
        pool = [i for i, (h, s) in enumerate(cand) if h == g and not active[i]]
        rng.shuffle(pool)
        pool.sort(key=lambda i: -len(sets[i]))
        for i in pool[:64-len(r)]:
            put(i)
    return [sorted(cand[i][1] for i in r) for r in row]


def owners(sides):
    """Assign each triple to one group in which it occurs."""
    slots = [g for g in range(4) for _ in range(42 if g == 0 else 41)]
    held = [None]*len(slots)
    def place(s, seen):
        for k, g in enumerate(slots):
            if k in seen or s not in sides[g]:
                continue
            seen.add(k)
            if held[k] is None or place(held[k], seen):
                held[k] = s
                return True
        return False
    for s in sorted(T3, key=lambda x: sum(x in side for side in sides)):
        if not place(s, set()):
            return {v: min((g for g in range(4) if v in sides[g]),
                           key=lambda g: sum(w in sides[g] for w in T3
                                             if sum(w in a for a in sides) == 1))
                    for v in T3}
    return {v: g for v, g in zip(held, slots)}


def finish(ng, sides, one, two, label, rng):
    if ng == 4:
        label = owners(sides)
    cap = 1024//ng
    base = [[] for _ in range(2*ng)]
    for b in (0, 1):
        for g in range(ng):
            t = base[b*ng+g]
            t.extend((m << (11*b)) | (z << (11*(1-b)))
                     for m in one[g] for z in T2)
            t.extend((m << (11*b)) | (z << (11*(1-b)))
                     for m in two[g] for z in T1)
            # For A,B with labels a,b, take S=A if b-a=0,1 else S=B.
            classes = {(g+b) % 4, (g+1+b) % 4} if ng == 4 else {(g+b) % 4}
            t.extend(s << (11*(1-b)) for s in T3 if label[s] in classes)
    available = [cap-max(len(base[g]), len(base[g+ng])) for g in range(ng)]
    if min(available) < 0:
        print("three-color issue", available)
        return
    rank = {m: i for i, m in enumerate(T6)}
    hit = []
    for g in range(ng):
        for t in T3:
            coverage = sum(1 << rank[s|t] for s in sides[g] if not s & t)
            hit.append((g, t, coverage))
    rng.shuffle(hit)
    left = (1 << len(T6)) - 1
    extras = [[] for _ in range(ng)]
    while left:
        candidates = (x for x in hit if len(extras[x[0]]) < available[x[0]])
        pick = max(candidates, key=lambda x: (x[2] & left).bit_count(), default=None)
        if pick is None or not (pick[2] & left):
            print("six-color issue", left.bit_count(), "free", available)
            return
        g, t, covered = pick
        extras[g].append(t)
        left &= ~covered
    out = []
    for b in (0, 1):
        for g in range(ng):
            s = [x << (11*b) for x in sides[g]]
            t = base[b*ng+g] + [x << (11*b) for x in extras[g]]
            out.append((s, t))
    verify(out)
    print("one", one, "two", two, "sides", sides, "label", [label[x] for x in T3],
          "extras", extras, flush=True)


def verify(groups):
    h = len(groups).bit_length()-1
    r = 17-h-6
    seen, count = set(), []
    for g, (s, t) in enumerate(groups):
        assert len(s) <= 64 and len(t) <= 1 << r
        assert len(set(s)) == len(s) and len(set(t)) == len(t)
        assert all(x.bit_count() == 3 and 0 <= x < 1 << 22 for x in s+t)
        count.append((len(s), len(t)))
        for i, p in enumerate(s):
            for j, q in enumerate(t):
                if p & q:
                    continue
                w = (i << (h+r)) | (g << r) | j
                assert w >> r == (i << h) | g
                assert w & ((1 << (h+r))-1) == (g << r) | j
                seen.add(p | q)
    assert len(seen) == comb(22, 6)
    print("verified", len(seen), "sizes", count, "total", len(groups)*(64+(1 << r)))


def main(ng, seed, limit):
    rng = Random(seed)
    one, two = palette(ng, rng, seed)
    ids = list(T3)
    rng.shuffle(ids)
    label = {s: i % 4 for i, s in enumerate(ids)}
    sides = solve(ng, one, two, label, rng, limit)
    if sides:
        finish(ng, sides, one, two, label, rng)


if __name__ == "__main__":
    main(int(sys.argv[1]), int(sys.argv[2]), int(sys.argv[3]) if len(sys.argv) > 3 else 1500)
