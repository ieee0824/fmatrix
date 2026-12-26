"""13異色型の10代表での点別欠損弧の上限。標準ライブラリのみ。"""
from functools import lru_cache
from itertools import combinations
from math import comb


# tenth/graph/CLASSIFICATION.md 第2節の順。4点色は全7通りを試す。
PALETTES = (
    "012 016 024 026 034 035 123 126 136 145 236 345 456",
    "012 016 024 026 034 035 123 126 145 345 346 356 456",
    "012 016 024 034 035 056 123 136 145 156 236 246 345",
    "012 016 024 034 035 123 126 136 145 236 256 345 456",
    "012 016 026 034 035 045 123 124 126 136 236 345 456",
    "012 016 026 034 035 045 123 124 126 156 256 345 346",
    "012 016 026 034 035 045 123 124 126 345 346 356 456",
    "012 016 026 034 035 046 123 126 145 245 345 346 356",
    "012 016 026 034 035 123 126 136 145 236 245 345 456",
    "012 016 034 035 046 123 145 146 236 245 256 345 356",
)
V = range(7)


def mask(indices):
    return sum(1 << i for i in indices)


def triples(s):
    return {mask(map(int, t)) for t in s.split()}


def constraints(D):
    # bad[i] は同時に欠かせない i 行の列集合。
    # clash[i][k] は i 行・k 行で同時に欠かせない列のマスク。
    bad = [set() for _ in V]
    clash = [[0] * 7 for _ in V]
    pure = set()
    forced = set()
    for S in combinations(V, 4):
        s = mask(S)
        J = [j for j in S if (s ^ (1 << j)) in D]
        assert J
        if len(J) == 1:
            pure.add(J[0])
            forced.add(s ^ (1 << J[0]))
        for i in V:
            if i in S:
                continue
            # 2i+S で i を両側に分けられなければ、iij のどれかが必要。
            if not any(((1 << i) | mask(P)) in D and
                       ((1 << i) | (s ^ mask(P))) in D for P in combinations(S, 2)):
                bad[i].add(mask(J))
    for S in combinations(V, 6):
        s = mask(S)
        pieces = {t for t in D if t & s == t and (s ^ t) in D}
        assert len(pieces) >= 2
        if len(pieces) == 2:
            forced |= pieces
    assert forced == D
    for i, k in combinations(V, 2):
        for j, l in combinations([t for t in V if t not in (i, k)], 2):
            if (mask((i, j, l)) in D or mask((k, j, l)) in D or
                (mask((i, k, j)) in D and mask((i, k, l)) in D)):
                continue
            # 2i+2k+j+l では、残る2×2に完全マッチングが必要。
            jl = mask((j, l))
            bad[i].add(jl)
            bad[k].add(jl)
            clash[i][k] |= jl
            clash[k][i] |= jl
    options = [[m for m in range(128) if not m & (1 << i) and
                not any((m & f) == f for f in bad[i])] for i in V]
    return pure, options, clash


def max_missing(n, options, clash, visit=None, floor=0):
    order = sorted(V, key=lambda i: len(options[i]))
    weight = [[comb(n[i], 2) * sum(n[j] for j in V if m & (1 << j))
               for m in range(128)] for i in V]

    @lru_cache(None)
    def go(bans):
        if not bans:
            return 0
        i = order[-len(bans)]
        tail = order[len(order) - len(bans) + 1:]
        best = 0
        for m in options[i]:
            if m & bans[0]:
                continue
            next_bans = tuple(ban | (m & clash[i][k]) for k, ban in zip(tail, bans[1:]))
            best = max(best, weight[i][m] + go(next_bans))
        return best

    def enumerate_near(bans, chosen, score):
        if score + go(bans) < floor:
            return
        if not bans:
            visit(tuple(chosen), score)
            return
        i = order[-len(bans)]
        tail = order[len(order) - len(bans) + 1:]
        for m in options[i]:
            if m & bans[0]:
                continue
            chosen[i] = m
            next_bans = tuple(ban | (m & clash[i][k]) for k, ban in zip(tail, bans[1:]))
            enumerate_near(next_bans, chosen, score + weight[i][m])

    best = go((0,) * 7)
    if visit is not None:
        enumerate_near((0,) * 7, [0] * 7, 0)
    go.cache_clear()
    return best


def bounds(D):
    pure, options, clash = constraints(D)
    for h in V:
        n = [3 + (i == h) for i in V]
        full = 460 + 27 * len(D) + 9 * sum(bool(t & (1 << h)) for t in D)
        omitted_pure = sum(comb(n[i], 3) for i in V if i not in pure)
        yield full - omitted_pure - max_missing(n, options, clash)


if __name__ == "__main__":
    print("palette | H=0 1 2 3 4 5 6 | minimum")
    for no, string in enumerate(PALETTES, 1):
        D = triples(string)
        assert len(D) == 13
        row = list(bounds(D))
        if no == 5:
            assert min(row) >= 773
        print(no, *row, "|", min(row), flush=True)
