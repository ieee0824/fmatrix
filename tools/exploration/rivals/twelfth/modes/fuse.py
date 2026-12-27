"""Place a 512-entry S table on top of T, with no extra addressing.

Arguments are the number of orientation trials, and a small exchange limit.
Only the 165 distinct triples of one half enter the local optimization.
"""
from itertools import product, permutations
from random import Random
from math import comb
import sys
from thirteen import C13
from check import choose


TRI = choose(11, 3)
UNIV = set(choose(11, 6))


def local(w, order, dest, side, rng, limit, other=None, blocks=False):
    # S indices use the source set number and 6 bits. The low three of
    # these bits address a destination T group. Each source-to-destination
    # cell offers eight locations in the 512-entry common prefix.
    other = other or w
    caps = [8]*16 + [192-55*len(a)-11*len(b) for a, b in zip(other["one"], other["two"])]
    option = {}
    members = {}
    for s in TRI:
        sources = tuple(u for u in range(4) if s in w['sides'][u])
        members[s] = sources
        if sources in option:
            continue
        pos = [i for i in range(4) if order[i] in sources]
        choices = set()
        if blocks:
            # Alternative 2+2 construction contributed by rival_codec.
            # Singleton A membership goes to the opposite block, and B
            # membership goes to the same block. If both blocks are hit,
            # one representative in each block buys a singleton target.
            for i in pos:
                t = (i & 2) ^ (2 if side == 0 else 0)
                choices.add((dest[t], dest[t+1]))
            to = (0, 2, 3, 1) if side == 0 else (1, 3, 2, 0)
            for u in pos:
                for v in pos:
                    if u < 2 <= v:
                        choices.add((dest[to[2*u+v-2]],))
        else:
            for i in pos:
                t = (i + (2 if side == 0 else -1)) % 4
                choices.add((dest[t], dest[(t+1) % 4]))
                if (i+1) % 4 in pos:
                    choices.add((dest[(t+1) % 4],))
        values = []
        for qs in sorted(choices):
            for rows in product(sources+(4,), repeat=len(qs)):
                if len(qs) > 1 and rows[0] == rows[1] != 4:
                    continue
                values.append(tuple(4*u+q for u, q in zip(rows, qs)))
        option[sources] = values
    opts = [option[members[s]] for s in TRI]
    fills = [0]*20
    placed = [None]*len(TRI)
    buckets = [set() for _ in caps]
    def commit(i, a):
        for x in placed[i] or ():
            fills[x] -= 1
            buckets[x].remove(i)
        placed[i] = a
        for x in a:
            fills[x] += 1
            buckets[x].add(i)
    seq = list(range(len(TRI)))
    rng.shuffle(seq)
    seq.sort(key=lambda i: len(opts[i]))
    for i in seq:
        def load(a):
            return sum((2*fills[x]+1)/caps[x] + 5*(fills[x]>=caps[x])
                       for x in a) + .23*rng.random()
        commit(i, min(opts[i], key=load))
    stamp = [0]*len(TRI)
    low = 999
    for step in range(1, limit+1):
        full = [x for x in range(20) if fills[x] > caps[x]]
        err = sum(fills[x]-caps[x] for x in full)
        low = min(low, err)
        if not full:
            return placed, 0
        src = rng.choice(full)
        # Identical incidence patterns only need one exchange candidate.
        reps = {}
        for i in buckets[src]:
            key = members[TRI[i]], placed[i]
            if key not in reps or stamp[reps[key]] > stamp[i]:
                reps[key] = i
        best = None
        for i in reps.values():
            old = placed[i]
            for a in opts[i]:
                if src in a:
                    continue
                loss = sum(fills[x] >= caps[x] for x in a if x not in old)
                gain = sum(fills[x] > caps[x] for x in old if x not in a)
                score = (loss-gain + 0.7*(stamp[i] >= step)
                         + rng.random()*(1.8 if step % 11 == 0 else .85))
                if best is None or score < best[0]:
                    best = score, i, a
        if best is None:
            break
        _, i, a = best
        commit(i, a)
        stamp[i] = step + 7
    return None, low


def pack(w, placed, rng):
    opp = [set() for _ in range(4)]
    slots = [[[] for q in range(8)] for _ in range(4)]
    left = [set(row) for row in w['sides']]
    for t, a in zip(TRI, placed):
        for n in a:
            u, q = divmod(n, 4)
            opp[q].add(t)
            if u != 4:
                left[u].remove(t)
                slots[u][4+q].append(t)
    # Cover 6+0 by the same-side entries that are still free in the prefix.
    # Each chosen triple is used only once in the current S group.
    missing = set(UNIV)
    while missing:
        m = min(missing, key=lambda m: sum(t & m == t for row in left for t in row))
        cand = []
        for u, row in enumerate(left):
            for t in row:
                if t & m != t:
                    continue
                for q, ss in enumerate(w['sides']):
                    if len(slots[u][q]) < 8 and m ^ t in ss:
                        gain = {s | t for s in ss if not (s & t)} & missing
                        cand.append((len(gain)+rng.random(), u, q, t, gain))
        if not cand:
            return None
        _, u, q, t, gain = max(cand)
        left[u].remove(t)
        slots[u][q].append(t)
        missing -= gain
    for u in range(4):
        for q in range(8):
            while len(slots[u][q]) < 8:
                slots[u][q].append(left[u].pop())
        assert not left[u]
    return slots, opp


def make(w, both):
    table = [None]*2048
    for side, (slots, _) in enumerate(both):
        for u in range(4):
            for q in range(8):
                target = (q+4*side) % 8
                for k, t in enumerate(slots[u][q]):
                    table[(4*side+u)*64 + 8*k + target] = t << (11*side)
    suffix = []
    for g in range(8):
        b, u = divmod(g, 4)
        lo, hi = 11*b, 11*(1-b)
        req = {x << hi for x in both[1-b][1][u]}
        current = w[b] if isinstance(w, (list, tuple)) else w
        for d, palette in enumerate((current['one'], current['two']), 1):
            for x in palette[u]:
                for y in choose(11, 3-d):
                    req.add((x << lo) | (y << hi))
        remain = sorted(req-set(table[g:512:8]))
        suffix.append(len(remain))
        assert len(remain) <= 192
        for j, t in enumerate(remain, 64):
            table[8*j+g] = t
    seen = set()
    for code in range(1 << 17):
        x, y = table[code & 511], table[code >> 6]
        if y is not None and not x & y:
            seen.add(x | y)
    assert len(seen) == comb(22, 6)
    print("verified", len(seen), "suffix", suffix, "cells", len(table),
          "assigned", sum(x is not None for x in table))
    print("prefix", [table[i] >> (11*(i//256)) for i in range(512)])
    print("opposite", [[sorted(row) for row in opp] for _, opp in both])


def main(trials, limit):
    rng = Random(11)
    orders = list(permutations(range(4)))
    both_orders = [(a, b) for a in orders if a[0] == 0 for b in orders]
    rng.shuffle(both_orders)
    for i, (a, b) in enumerate(both_orders[:trials]):
        pair = []
        scores = []
        for side, own, target in ((0, a, b), (1, b, a)):
            placed, score = local(C13, own, target, side, rng, limit)
            scores.append(score)
            pair.append(pack(C13, placed, rng) if placed is not None else None)
        print(i, a, b, "overflow", scores, "ready", [x is not None for x in pair], flush=True)
        if all(pair):
            return make(C13, pair)


if __name__ == "__main__":
    main(int(sys.argv[1]) if len(sys.argv)>1 else 5,
         int(sys.argv[2]) if len(sys.argv)>2 else 160)
