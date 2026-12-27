"""固定511型の2窓探索。先頭引数は試行数、次がシード。外部依存なし。"""
from itertools import combinations_with_replacement
from math import prod, comb
from random import Random
import sys


sizes = (3, 3, 4, 3, 3, 3, 3)
rain = set('345 245 015 014 123 023 045 026 046 246 136 156 356'.split())
S = '''000 111 222 333 444 555 666
015 014 123 045 026 136 156 356
001 002 003 004 005 112 113 116 122 223 224 225
133 334 335 336 144 344 445 155 355 455 166 366 466'''.split()
F = [''.join(t) for t in combinations_with_replacement('0123456', 3)
     if len(set(t)) < 3 or ''.join(t) in rain]
W = {t: prod(comb(sizes[i], t.count(str(i))) for i in range(7)) for t in F}
K = len(F)
assert len(S) == 40 and sum(W[t] for t in S) == 511
assert K == 62 and sum(W.values()) == 856


def get_options():
    di = {}
    for i, s in enumerate(S):
        for j, t in enumerate(F):
            h = ''.join(sorted(s + t))
            if all(h.count(str(l)) <= sizes[l] for l in range(7)):
                di.setdefault(h, []).append((i, j))
    assert len(di) == 749
    return sorted(di.values(), key=len)


opts = get_options()
forced = []
by_s = [[] for _ in S]
for h, choices in enumerate(opts):
    for i, j in choices:
        by_s[i].append((j, 1 << h))
        if len(choices) == 1:
            forced.append((i, j))
cost = [W[t] for t in F] * 2


def split(rng):
    # 255 と 256。255を後半に置く。
    order = list(range(len(S)))
    rng.shuffle(order)
    paths = {0: 0}
    for i in order:
        w = W[S[i]]
        for s, p in tuple(paths.items()):
            if s + w <= 255 and s + w not in paths:
                paths[s+w] = p | 1 << i
        if 255 in paths:
            mask = paths[255]
            return [(mask >> c) & 1 for c in range(len(S))]
    raise AssertionError


def members(color, m):
    return {s for s, side in zip(S, color) if side == m}


def cover(color, rng):
    masks = [0] * (2*K)
    for i, offers in enumerate(by_s):
        start = color[i] * K
        for j, bits in offers:
            masks[start+j] |= bits
    todo, used = (1 << len(opts)) - 1, [0, 0]
    picked = set()

    def add(t):
        nonlocal todo
        if t not in picked:
            used[t // K] += cost[t]
            picked.add(t)
            todo &= ~masks[t]

    for i, j in forced:
        add(color[i] * K + j)
    while todo:
        # 限界を超える購入を許し、最良候補が何件離れたかも返す。
        price = [1.0 + 0.8 * max(0, used[0]-used[1]) / 100,
                 1.0 + 0.8 * max(0, used[1]-used[0]) / 100]
        best, arg = 0, None
        for j, m in enumerate(masks):
            gain = (todo & m).bit_count()
            if not gain:
                continue
            penalty = price[j // K] * (10 if used[j // K]+cost[j] > 512 else 1)
            score = gain * rng.uniform(0.94, 1.06) / (cost[j] * penalty)
            if score > best:
                best, arg = score, j
        assert arg is not None
        add(arg)
    # 冗長な購入を取り消す。
    for j in sorted(picked, key=cost.__getitem__, reverse=True):
        remaining = masks[j]
        for k in picked:
            if j != k:
                remaining &= ~masks[k]
                if not remaining:
                    break
        if not remaining:
            used[j // K] -= cost[j]
            picked.remove(j)
    return used, [{F[j % K] for j in picked if j // K == i} for i in (0, 1)]


def report(color, R):
    for i in (0, 1):
        for what, items in [('S', members(color, i)), ('R', R[i])]:
            print(what + str(i), sum(W[t] for t in items), *sorted(items))
    print('R overlap', sum(W[t] for t in R[0] & R[1]))
    for choices in opts:
        assert any(F[j] in R[color[i]] for i,j in choices)


def main(rounds=150, seed=710):
    rng = Random(seed)
    best, bestarg = 10000, None
    for k in range(rounds):
        color = split(rng)
        used, R = cover(color, rng)
        if max(used) < best:
            best, bestarg = max(used), (color, R)
            print('trial', k, 'used', used, flush=True)
        if best <= 512:
            break
    report(*bestarg)


if __name__ == '__main__':
    main(*map(int, sys.argv[1:]))
