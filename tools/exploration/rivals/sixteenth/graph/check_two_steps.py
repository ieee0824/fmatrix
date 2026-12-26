"""TWO_STEPS.md の小さい等号候補を幅優先探索で照合する。標準は r=3 のみ。"""
from argparse import ArgumentParser
from collections import deque
from itertools import combinations
from math import comb


def radius(n, r, edges):
    graph = [0]*n
    for x, y in edges:
        graph[x] |= 1 << y
        graph[y] |= 1 << x
    first = (1 << r)-1
    dist = {first: 0}
    todo = deque([first])
    while todo:
        z = todo.popleft()
        positions = z
        while positions:
            x = positions & -positions
            positions ^= x
            available = graph[x.bit_length()-1] & ~z
            while available:
                y = available & -available
                available ^= y
                new = z ^ x ^ y
                if new not in dist:
                    dist[new] = dist[z]+1
                    todo.append(new)
    return max(dist.values()) if len(dist) == comb(n, r) else float('inf')


def family(r, missing, doubles):
    # 単独類 X_i に相手根 j を添字とする固有の1点を用意。
    # ij が根辺ならその単独点は通常の外葉、欠くなら ij の代表外辺の端となる。
    single = {(i, j): r+z for z, (i, j) in enumerate(
        (i, j) for i in range(r) for j in range(r) if i != j)}
    edges = [(i, x) for (i, j), x in single.items()]
    for i, j in combinations(range(r), 2):
        if (i, j) in missing:
            edges.append((single[i, j], single[j, i]))
        else:
            edges.append((i, j))
    for x, (i, j) in enumerate(sorted(doubles), r*r):
        edges.extend(((i, x), (j, x)))
    n = r*r+len(doubles)
    assert len(edges) == 2*(n-r)-comb(r, 2)
    return n, edges


def subsets(items):
    for n in range(len(items)+1):
        for t in combinations(items, n):
            yield set(t)


def classified(r, missing, doubles):
    if all(sum(i in p for p in missing) <= 1 for i in range(r)):
        return True
    return r == 3 and len(missing) == 2 and missing == doubles


def test(r):
    pairs = list(combinations(range(r), 2))
    total = passed = 0
    for missing in subsets(pairs):
        for doubles in (subsets(pairs) if r == 3 else [set()]):
            n, edges = family(r, missing, doubles)
            dist = radius(n, r, edges)
            good = dist <= 2*r-2
            assert good == classified(r, missing, doubles), (r, missing, doubles, dist)
            total += 1
            passed += int(good)
    assert (total, passed) == ((64, 35) if r == 3 else (64, 10))
    print('根数、候補数、達成数', r, total, passed)


if __name__ == '__main__':
    parser = ArgumentParser()
    parser.add_argument('--four', action='store_true')
    args = parser.parse_args()
    test(3)
    if args.four:
        test(4)
