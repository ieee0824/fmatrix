"""EQUALITY の小さい範囲をトークンの直接移動で照合する。標準ライブラリのみ。"""

from collections import Counter
from functools import lru_cache
from itertools import combinations
from math import comb
from sys import argv


def grow(tree):
    """子の木を辞書順に並べたタプルで根付き木を表す。"""
    yield tuple(sorted(tree + ((),)))
    for i, child in enumerate(tree):
        for larger in grow(child):
            yield tuple(sorted(tree[:i] + (larger,) + tree[i + 1:]))


@lru_cache(None)
def trees(n):
    if n == 1:
        return {()}
    return {t for old in trees(n - 1) for t in grow(old)}


def graphs(n, q):
    """木と単閉路を網羅する。根の選択などによる重複は許す。"""
    assert q in (0, 1)
    for tree in trees(n):
        adj = []

        def visit(t):
            x = len(adj)
            adj.append(set())
            for child in t:
                y = visit(child)
                adj[x].add(y)
                adj[y].add(x)
            return x

        visit(tree)
        if q == 0:
            yield adj
            continue
        # 単閉路から辺を外し、その端点を木の根にすると必ずこの形。
        for y in range(1, n):
            if y not in adj[0]:
                adj[0].add(y)
                adj[y].add(0)
                yield adj
                adj[y].remove(0)
                adj[0].remove(y)


def classify(adj, red, blue, q, extended):
    """射影後の直径条件だけで対象を選ぶ。予想される合格形の名前も返す。"""
    h0 = {i: adj[i] & red for i in red}
    h1 = {i: h0[i].copy() for i in red}
    owner = {}
    for x in blue:
        parents = adj[x] & red
        if len(parents) == 1:
            owner[x] = next(iter(parents))
    for x, i in owner.items():
        for y in adj[x]:
            if y in owner and owner[y] != i:
                h1[i].add(owner[y])
    e = len(red) - 1 + q
    if any(j not in h1[i] and not (h1[i] & h1[j])
           for i, j in combinations(red, 2)):
        # 第10,11節では直径条件が破れたとき m>=2e を全て除外する。
        if extended and len(blue) >= 2 * e:
            if (all(len(adj[x] & red) <= 1 for x in blue) or
                    all(adj[x] <= red and len(adj[x]) <= 2 for x in blue)):
                return "reject"
        return None
    count = Counter(owner.values())
    if len(blue) == 2 * e - 1:
        # 奇数の等号では必要条件だけを試す。通れば合格とは限らない。
        special = blue - owner.keys()
        if len(special) > 1 or any(len(adj[x]) != 2 or not adj[x] <= red for x in special):
            return "reject"
        deficit = sorted(len(h1[i]) - count[i] for i in red)
        if deficit != [0] * (len(red) - 1) + [1 - len(special)]:
            return "reject"
        return "odd-candidate"
    if len(blue) != 2 * e or len(owner) != len(blue):
        return "reject"

    links = [(owner[x], owner[y]) for x in blue for y in adj[x] & blue if x < y]
    deg = {i: len(h0[i]) for i in red}
    if not links and count == deg:
        if q == 0 and max(deg.values()) == len(red) - 1:
            return "star"
        if q == 1 and set(deg.values()) == {2}:
            return "cycle"
    if q == 1 and len(red) == 3 and len(links) == 1:
        a, b = links[0]
        if a != b and deg[a] == deg[b] == 1 and all(count[i] == 2 for i in red):
            return "path-with-blue-link"
    return "reject"


def passes(adj, red):
    """r 点の占有マスクを直接たどる。半径以内なら最短手数の最大も返す。"""
    start = sum(1 << i for i in red)
    seen = {start}
    frontier = [start]
    total = comb(len(adj), len(red))
    for step in range(1, 2 * len(red) - 1):
        new = []
        for state in frontier:
            remaining = state
            while remaining:
                bit = remaining & -remaining
                remaining -= bit
                for y in adj[bit.bit_length() - 1]:
                    dest = 1 << y
                    if not state & dest:
                        nxt = state ^ bit ^ dest
                        if nxt not in seen:
                            seen.add(nxt)
                            new.append(nxt)
        if len(seen) == total:
            return step
        frontier = new
    return None


def run(r, m, q, extended):
    n = r + m
    vertices = set(range(n))
    counts = Counter()
    for adj in graphs(n, q):
        for subset in combinations(vertices, r):
            red = set(subset)
            predicted = classify(adj, red, vertices - red, q, extended)
            if predicted is None:
                continue
            actual = passes(adj, red)
            if predicted == "odd-candidate":
                counts["odd-pass" if actual is not None else "reject"] += 1
                continue
            expected = None if predicted == "reject" else 2 * r - 2
            if actual != expected:
                raise AssertionError((r, m, q, red, adj, predicted, actual))
            counts[predicted] += 1
    print(f"r={r} m={m} q={q} checked={sum(counts.values())}", dict(sorted(counts.items())))
    return counts


def examples():
    """小範囲を越える青辺の例と、第 8.4 節の対を試す。"""
    def check(n, r, edges, radius):
        adj = [set() for _ in range(n)]
        for i, j in edges:
            adj[i].add(j)
            adj[j].add(i)
        actual = passes(adj, set(range(r)))
        if actual != radius:
            raise AssertionError((adj, actual, radius))

    # P4 の両端に付けた青同士を結ぶ。赤の両端を w にも結ぶと合格する。
    path = [(0, 1), (1, 2), (2, 3), (4, 10)] + [(i, 4 + 2*i + j) for i in range(4) for j in range(2)]
    check(12, 4, path, None)
    check(13, 4, path + [(0, 12), (3, 12)], 6)

    # K_{2,3} の 2 点側を新しい青 2 個を通る長さ 3 の道で結ぶ。
    bip = [(i, j) for i in (0, 1) for j in (2, 3, 4)]
    leaves = [(v, 5 + 2*t + k) for t, edge in enumerate(bip) for k, v in enumerate(edge)]
    check(19, 5, bip + leaves + [(0, 17), (17, 18), (18, 1)], 8)

    # K4 から互いに素な 2 辺を青の道に変える。共有する 2 辺との違いも見る。
    clique = list(combinations(range(4), 2))
    leaves = [(i, 4 + 3*i + j) for i in range(4) for j in range(3)]
    for missing, links, radius in [
        ([(0, 1), (2, 3)], [(4, 7), (10, 13)], 6),
        ([(0, 1), (0, 2)], [(4, 7), (5, 10)], None),
        ([(0, 1), (0, 2)], [(4, 7), (4, 10)], None),
    ]:
        check(16, 4, [e for e in clique if e not in missing] + leaves + links, radius)

    # 第10.3節と第12節。どちらも射影後の赤同士には辺がない。
    check(9, 4, [(i, i + 4) for i in range(4)] + [(i + 4, 8) for i in range(4)], 6)
    check(7, 3, [(i, i + 3) for i in range(3)] + [(i, 6) for i in range(3)], 4)


if __name__ == "__main__":
    if argv[1:] not in ([], ["--extended"]):
        raise SystemExit("usage: python3 -B check_equality.py [--extended]")
    # r>=3, n<=9, m>=2e-1 を満たす全条件と、赤4・青6の木。
    total = Counter()
    for r in (3, 4):
        for m in range(2*r - 3, 7):
            for q in range((m - 2*r + 3)//2 + 1):
                total.update(run(r, m, q, "--extended" in argv))
    if set(total) != {"star", "cycle", "path-with-blue-link", "odd-pass", "reject"}:
        raise AssertionError(total)
    examples()
    print("OK", sum(total.values()), "and 8 examples")
