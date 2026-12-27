"""Fixed radius witnesses and small incidence-table checks. No search."""
from itertools import combinations, product
from fixed2048 import table


def mask(points):
    return sum(1 << j for j in points)


def distances(universe, root, pairs):
    root = mask(root)
    assert root in universe
    edges = list(map(mask, pairs))
    assert len(set(edges)) == len(edges)
    assert all(e.bit_count() == 2 for e in edges)
    depths = {root: 0}
    queue = [root]
    for x in queue:
        for e in edges:
            y = x ^ e
            if y in universe and y not in depths:
                depths[y] = 1+depths[x]
                queue.append(y)
    return depths


def graph31(root, classes):
    outside = set(range(22))-set(root)
    edges = list(combinations(root, 2))
    for c, items in zip(root, classes):
        edges.extend((c, x) for x in items)
        outside.difference_update(items)
    edges.extend((c, x) for c in root[1:] for x in outside)
    assert len(edges) == 31
    return edges


def graph49(root, classes):
    links = [(root[0], root[1]), (root[0], root[2])]
    links += [(c, x) for c, exclude in zip(root, classes)
              for x in range(22) if x not in root and x not in exclude]
    assert len(links) == 49
    return links


def direct_family():
    blocks = ((0, 3, 8), (1, 4, 9), (2, 5, 10), (6, 7))
    designated = {pair for b in blocks for pair in combinations(b, 2)}
    assert len(designated) == 10
    out = set()
    for base in (0, 11):
        out.update(mask(tri) for tri in combinations(range(base, base+11), 3))
        for a in range(11):
            for x, y in combinations(range(11), 2):
                if a < 8 or (x, y) in designated:
                    out.add(mask((base+a, 11-base+x, 11-base+y)))
    return out


def demand():
    shapes = ((4, 3, 3), (4, 3, 2), (3, 3, 3),
              (4, 3, 1), (4, 2, 2), (3, 3, 2))
    counts = {i: [(a, i-a) for a in range(3) if 0 <= i-a <= 2] for i in range(1, 5)}
    for shape in shapes:
        for sizes in product(*(counts[i] for i in shape)):
            def w(i, k):
                j = 3-i-k
                return sum((sizes[i][side]//2)*(sizes[j][side] > 0) for side in (0, 1))
            ds = sorted([w(i, k)+w(k, i) for i, k in combinations(range(3), 2)], reverse=True)
            total = 0
            for side in (0, 1):
                m = sum(row[side] > 0 for row in sizes)
                u = sum(row[side] == 2 for row in sizes)
                assert u*(m-1) - 2*(m+u) + 6 == (3-m)*(2-u) >= 0
                total += u*(m-1)
            assert sum(ds) == total >= 2*sum(shape)-12
            if shape == (4, 3, 3):
                assert ds == [3, 3, 2]
            else:
                assert ds[0] <= 3 and ds[1] <= 2


def check():
    demand()
    family = set(table())-{0}
    all_triples = list(combinations(range(22), 3))
    assert family == direct_family() and len(family) == 1270
    root = (6, 7, 17)
    classes = ((8, 9, 19, 20), (0, 1, 21), (11, 12, 10))
    assert not any(mask(t) in family for c in classes for t in combinations(c, 3))
    for k, r, edges, limit in (
        (21, (0, 3, 8), [(0, i) for i in range(1, 22)], 5),
        (31, root, graph31(root, classes), 4),
        (49, root, graph49(root, classes), 3),
    ):
        levels = distances(family, r, edges)
        assert len(levels) == 1270 and max(levels.values()) == limit
        print(k, "edges", [sum(v == i for v in levels.values()) for i in range(limit+1)])
    wrong = (0, 1, 2)
    altered = (classes[0], (3, 4, 21), classes[2])
    links = graph31(wrong, altered)
    target = mask((19, 20, 21))
    strict = distances(family, wrong, links)
    free = distances(set(map(mask, all_triples)), wrong, links)
    assert max(free[x] for x in family) == 4
    assert strict.get(target, 999) > 4
    print("counterexample", free[target], strict.get(target))


if __name__ == "__main__":
    check()
