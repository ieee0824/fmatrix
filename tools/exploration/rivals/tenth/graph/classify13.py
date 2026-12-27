"""7色・13異色型の全分類。標準ライブラリのみ、35個から13個の全選択はしない。

catalogs() は (異色型のタプル, 4点色の同型代表, 自己同型の位数) を順に返す。
異色型の各要素は '012' のような3文字列。色番号は0始まりである。
"""
from itertools import combinations, permutations
from math import factorial


V6 = frozenset(range(6))
V7 = frozenset(range(7))
EDGES = tuple(combinations(range(6), 2))
FACES = tuple(combinations(range(6), 3))
FACES7 = tuple(combinations(range(7), 3))
INDEX = {t: j for j, t in enumerate(FACES7)}
EBIT = {e: 1 << j for j, e in enumerate(EDGES)}
OLD = frozenset('345 245 015 014 123 023 045 026 046 246 136 156 356'.split())


def skeletons():
    # 012 と 345 を最初の相補2型とし、3×3盤で残る5型を指定する。
    # (r,c) の横型は行rの列c以外、縦型は列cの行r以外を覆う。
    shapes = [
        ([(0, 0)], [(0, 1), (0, 2), (1, 0), (2, 0)]),
        ([(0, 0)], [(0, 0), (0, 2), (1, 0), (2, 0)]),
        ([(0, 0), (0, 1)], [(0, 0), (1, 0), (2, 0)]),
        ([(0, 0), (1, 1)], [(0, 1), (1, 0), (2, 0)]),
    ]
    # 横の引数は (行,除く列)、縦の引数は (列,除く行)。
    for (hor, ver), count in zip(shapes, (1, 2, 3, 1)):
        h = {(0, 1, 2), (3, 4, 5)}
        h.update(tuple(i for i in range(3) if i != r)+(3+c,) for r, c in hor)
        h.update((r,)+tuple(3+i for i in range(3) if i != c) for c, r in ver)
        assert len(h) == 7
        assert all(any(set(t) <= set(q) for t in h) for q in combinations(range(6), 4))
        assert sum(tuple(sorted(V6.difference(t))) in h for t in h) == 2*count
        yield frozenset(h)


def conditions(h):
    # 6番色を含む4色集合で、残る3色が既に h にある場合は制約不要。
    req = {sum(EBIT[e] for e in combinations(t, 2)) for t in FACES if t not in h}
    # 6番色を含む6色集合では、除かれた1色以外の5色を辺と h の型に分ける。
    for missing in range(6):
        req.add(sum(EBIT[tuple(sorted(V6.difference(t, (missing,))))]
                    for t in h if missing not in t))
    return tuple(sorted(req))


def candidates():
    edges6 = [sum(1 << i for i in choice) for choice in combinations(range(15), 6)]
    for h in skeletons():
        requirements = conditions(h)
        result = set()
        for mask in edges6:
            if not all(mask & c for c in requirements):
                continue
            ids = tuple(sorted([INDEX[t] for t in h]+[INDEX[e+(6,)] for e in EDGES if mask & EBIT[e]]))
            result.add(ids)
        yield result


def maps():
    for perm in permutations(range(7)):
        yield perm, tuple(INDEX[tuple(sorted(perm[i] for i in t))] for t in FACES7)


def names(ids):
    return tuple(''.join(map(str, FACES7[i])) for i in ids)


def check(ids):
    h = [frozenset(FACES7[i]) for i in ids]
    assert len(h) == len(set(h)) == 13
    assert all(any(t <= q for t in h) for q in map(frozenset, combinations(range(7), 4)))
    assert all(any(not t & u and missing not in t | u for t, u in combinations(h, 2))
               for missing in range(7))
    deg = [sum(i in t for t in h) for i in range(7)]
    assert max(deg) == 6 and deg.count(6) >= 4
    return tuple(deg)


def catalogs(verbose=False):
    batches = list(candidates())
    remaining = set().union(*batches)
    actions = list(maps())
    old = tuple(i for i, t in enumerate(FACES7) if ''.join(map(str, t)) in OLD)
    if verbose:
        print('6色の4形ごとの通過数', [len(b) for b in batches])
    total = pointed = labeled = seen_old = 0
    while remaining:
        seed = min(remaining)
        degree = check(seed)
        aut = []
        has_old = False
        for perm, act in actions:
            image = tuple(sorted(act[i] for i in seed))
            remaining.discard(image)
            if image == seed:
                aut.append(perm)
            if image == old:
                has_old = True
        assert len(aut) > 0 and factorial(7) % len(aut) == 0
        roots = []
        unused = set(range(7))
        while unused:
            root = min(unused)
            orbit = tuple(sorted({p[root] for p in aut}))
            assert set(orbit) <= unused
            unused.difference_update(orbit)
            roots.append(orbit)
        total += 1
        labeled += factorial(7)//len(aut)
        pointed += len(roots)
        seen_old += int(has_old)
        if verbose:
            print(total, ' '.join(names(seed)), '次数', degree, 'Aut', len(aut),
                  '4点色の軌道', roots, '旧型' if has_old else '')
        yield names(seed), tuple(o[0] for o in roots), len(aut)
    assert seen_old == 1
    if verbose:
        print('同型代表、4点色付き代表、名前付き総数', total, pointed, labeled)


if __name__ == '__main__':
    list(catalogs(True))
