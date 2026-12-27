"""8色を巡回させる別案。6色各3点、2色各2点。純色Uを両側に緩和する。"""
from itertools import combinations, combinations_with_replacement, product
from math import comb, prod


def shift(t, j):
    return tuple(sorted((i+j) % 8 for i in t))


def orbit(t):
    return min(shift(t, -x) for x in t)


def main():
    # 最初の7軌道が3色、次の7軌道が同色2点、最後の1軌道は同色3点。
    triples = sorted({orbit(t) for t in combinations_with_replacement(range(8), 3)},
                     key=lambda x: (-len(set(x)), x))
    assert len(triples) == 15
    typed = {shift(t, j): i for i, t in enumerate(triples) for j in range(8)}
    rows = sorted({orbit(t) for t in combinations_with_replacement(range(8), 6)
                   if max(t.count(i) for i in set(t)) <= 3})
    pair = [[0]*15 for _ in triples]
    for i, row in enumerate(rows):
        for a, b in combinations(range(1, 6), 2):
            u = typed[(row[0], row[a], row[b])]
            v = typed[tuple(row[j] for j in range(1, 6) if j not in (a, b))]
            pair[u][v] |= 1 << i
            pair[v][u] |= 1 << i
    costs = []
    for distance in range(1, 5):
        sizes = tuple(2 if i in (0, distance) else 3 for i in range(8))
        cost = [0]*15
        for t, i in typed.items():
            cost[i] += prod(comb(sizes[j], t.count(j)) for j in set(t))
        costs.append(cost)
    full = (1 << len(rows))-1
    for left_x, right_x in ((2, 1), (2, 2)):
        sides = lambda m: [a+b+(14,) for a, b in product(
            combinations(range(7), m), combinations(range(7, 14), 3 if m == 2 else 6))]
        lefts, rights = sides(left_x), sides(right_x)
        success = 0
        for i, left in enumerate(lefts):
            total = [0]*15
            for u in left:
                for j in range(15):
                    total[j] |= pair[u][j]
            for right in rights[i if left_x == right_x else 0:]:
                mask = 0
                for v in right:
                    mask |= total[v]
                if mask != full:
                    continue
                success += 1
                for d, cost in enumerate(costs, 1):
                    s1, s2 = sum(cost[j] for j in left), sum(cost[j] for j in right)
                    if max(s1, s2) <= 512:
                        print('解', d, s1, s2, [triples[j] for j in left], [triples[j] for j in right])
                        return
        print('8色', len(rows), left_x, right_x, '純色の費用を無視した通過', success)


if __name__ == '__main__':
    main()
