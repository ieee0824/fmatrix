"""Small exact checks for address sharing and refinement in docs/ADDRESS_SPLITS.md."""

import argparse
from itertools import combinations, product
from math import gcd


MOD = 1 << 16


def observation_matrix(sizes, rows):
    """Flatten symbols group by group, including any symbols absent from rows."""
    if not sizes or min(sizes) < 1 or not rows:
        raise ValueError("expected positive group sizes and a nonempty observation set")
    matrix = []
    for row in rows:
        if len(row) != len(sizes) or any(not 0 <= x < q for x, q in zip(row, sizes)):
            raise ValueError("invalid observation")
        matrix.append(tuple(int(x == j) for x, q in zip(row, sizes) for j in range(q)))
    return tuple(matrix)


def _diagonal(matrix, track=False):
    """Unimodular row/column reduction. No divisibility order is required."""
    a = [list(row) for row in matrix]
    h, n = len(a), len(a[0])
    # If requested, apply the same column operations to a copy of I.
    if track:
        a.extend([int(i == j) for j in range(n)] for i in range(n))
    d = [0] * n

    def swap_cols(j, k):
        for row in a:
            row[j], row[k] = row[k], row[j]

    for k in range(min(h, n)):
        pos = next(((i, j) for i in range(k, h) for j in range(k, n) if a[i][j]), None)
        if pos is None:
            break
        i, j = pos
        a[k], a[i] = a[i], a[k]
        swap_cols(k, j)
        # Every exchange after division strictly decreases the pivot magnitude.
        while True:
            for i in range(k+1, h):
                if a[i][k]:
                    q = a[i][k] // a[k][k]
                    a[i] = [x - q*y for x, y in zip(a[i], a[k])]
                    if a[i][k]:
                        a[k], a[i] = a[i], a[k]
                        break
            else:
                for j in range(k+1, n):
                    if a[k][j]:
                        q = a[k][j] // a[k][k]
                        for row in a:
                            row[j] -= q * row[k]
                        if a[k][j]:
                            swap_cols(j, k)
                            break
                else:
                    break
        d[k] = abs(a[k][k])
    return d, a[h:]


def _potentials(matrix, mod16):
    # Columns of W generate ker M over Z, or its *image mod 2* for Z/65536.
    d, v = _diagonal(matrix, track=True)
    free = [j for j, x in enumerate(d) if (x % MOD if mod16 else x) == 0]
    return [tuple(row[j] for j in free) for row in v]


def _bits(row):
    return sum((x & 1) << j for j, x in enumerate(row))


def _extend(basis, x):
    while x:
        pivot = x.bit_length() - 1
        if pivot not in basis:
            return {**basis, pivot: x}
        x ^= basis[pivot]
    return None


def _best_edges(edges, mod16):
    """Maximum simultaneous equalities. Integer search is for small instances."""
    greedy = []
    basis = {}
    for edge in edges:
        new = _extend(basis, _bits(edge[2]))
        if new is not None:
            basis = new
            greedy.append(edge)
    if mod16:
        return greedy

    # Every integer surjection survives reduction mod 2, so this cap is safe.
    cap = len(greedy)
    chosen, best = [], []

    def visit(start, pivots):
        if len(chosen) > len(best):
            best[:] = chosen
        for pos in range(start, len(edges)):
            if len(best) == cap or len(chosen) + len(edges) - pos <= len(best):
                break
            edge = edges[pos]
            new = _extend(pivots, _bits(edge[2]))
            if new is None:
                continue
            chosen.append(edge)
            d, _ = _diagonal([e[2] for e in chosen])
            if all(x == 1 for x in d[:len(chosen)]):
                visit(pos+1, new)
            chosen.pop()

    visit(0, {})
    return best


def _labels(n, pairs):
    labels = list(range(n))
    for i, j in pairs:
        x, y = labels[i], labels[j]
        labels = [x if z == y else z for z in labels]
    index = {}
    return tuple(index.setdefault(z, len(index)) for z in labels)


def minimum_layout(matrix, old=None, mod16=False):
    """Return one optimal partition. None allows arbitrary new addresses."""
    n = len(matrix[0])
    if old is None:
        old = (0,) * n
    if len(old) != n:
        raise ValueError("one old address required per symbol")
    w = _potentials(matrix, mod16)
    edges = [(i, j, tuple(x-y for x, y in zip(w[i], w[j])))
             for i, j in combinations(range(n), 2) if old[i] == old[j]]
    forest = _best_edges(edges, mod16)
    return _labels(n, [(i, j) for i, j, _ in forest])


def _image_test(matrix, layout, mod16):
    """Independent check. Test each column of M for membership in span(MP)."""
    m = len(matrix)
    columns = list(zip(*matrix))
    generators = [[sum(row[j] for j, z in enumerate(layout) if z == key)
                   for row in matrix] for key in sorted(set(layout))]
    if mod16:
        generators.extend([MOD * int(i == j) for j in range(m)] for i in range(m))

    # Triangularize the lattice using Euclidean operations on generators only.
    basis = []
    for i in range(m):
        pivot = next((v for v in generators if v[i]), None)
        if pivot is None:
            continue
        generators.remove(pivot)
        for j, v in enumerate(generators):
            while v[i]:
                q = pivot[i] // v[i]
                pivot, v = v, [x - q*y for x, y in zip(pivot, v)]
            generators[j] = v
        basis.append((i, pivot))
    for col in columns:
        for i, v in basis:
            q, r = divmod(col[i], v[i])
            if r:
                return False
            col = [x - q*y for x, y in zip(col, v)]
        if any(col):
            return False
    return True


def _partitions(n):
    def grow(labels):
        if len(labels) == n:
            yield labels
        else:
            for x in range(max(labels) + 2):
                yield from grow(labels + (x,))
    yield from grow((0,))


def _refines(layout, old):
    return len(set(zip(layout, old))) == len(set(layout))


def _constants_only(sizes, layout, mod16):
    group = [i for i, size in enumerate(sizes) for _ in range(size)]
    pairs = [(group[i], group[j]) for i, j in combinations(range(len(group)), 2)
             if layout[i] == layout[j]]
    components = _labels(len(sizes), pairs)
    delta = gcd(*(components.count(j) for j in set(components)))
    obstruction = (delta % 2 == 0) if mod16 else (delta > 1)
    return len(group) - len(sizes) + len(set(components)) + int(obstruction)


def _compare(sizes, rows, layouts, full):
    matrix = observation_matrix(sizes, rows)
    d, _ = _diagonal(matrix)
    g, n = len(sizes), sum(sizes)
    checked = 0
    for mod16 in (False, True):
        good = [p for p in layouts if _image_test(matrix, p, mod16)]
        for old in layouts:
            witness = minimum_layout(matrix, old, mod16)
            best = min(len(set(p)) for p in good if _refines(p, old))
            if witness not in good or not _refines(witness, old) or len(set(witness)) != best:
                raise AssertionError(("split", sizes, rows, old, mod16, witness, best))
            if full and best != _constants_only(sizes, old, mod16):
                raise AssertionError(("constants", old, mod16, best))
            checked += 1
        minimum = min(len(set(p)) for p in good)
        if mod16:
            expected = sum(x % MOD != 0 for x in d) + int(g % 2 == 0)
            if minimum != expected:
                raise AssertionError(("modular minimum", sizes, rows, expected, minimum))
        else:
            rank = sum(x != 0 for x in d)
            if not rank + int(g > 1) <= minimum <= n-g+min(2, g):
                raise AssertionError(("integer bounds", sizes, rows, minimum))
    return checked


def _example():
    rows = ("0000", "1100", "1010", "2110", "0120", "2220", "0001")
    obs = [tuple(map(int, s)) for s in rows]
    sizes = (3, 3, 3, 2)
    matrix = observation_matrix(sizes, obs)
    old = (0, 1, 2, 0, 1, 2, 3, 4, 5, 6, 7)
    free = (0, 0, 1, 0, 2, 3, 0, 4, 5, 6, 7)
    for i, j in combinations(range(4), 2):
        edges = [(x[i], sizes[i] + x[j]) for x in obs]
        if len(set(_labels(sizes[i] + sizes[j], edges))) != 1:
            raise AssertionError(("disconnected projection", i, j))
    for mod16 in (False, True):
        if not _image_test(matrix, free, mod16):
            raise AssertionError(("seven rows, free layout", mod16))
        unrestricted = minimum_layout(matrix, mod16=mod16)
        if len(set(unrestricted)) != 8 or not _image_test(matrix, unrestricted, mod16):
            raise AssertionError(("seven rows, unrestricted", mod16, unrestricted))
        witness = minimum_layout(matrix, old, mod16)
        need = 9 if mod16 else 10
        if (len(set(witness)) != need or not _refines(witness, old)
                or not _image_test(matrix, witness, mod16)):
            raise AssertionError(("seven rows", mod16, witness))
        for mask in range(8):
            layout = list(old)
            for i in range(3):
                if mask & (1 << i):
                    layout[i] = 8+i
            expected = len(set(layout)) >= need and not (mod16 and mask == 4)
            if _image_test(matrix, layout, mod16) != expected:
                raise AssertionError(("seven rows, direct", mod16, mask))


def _lifting():
    # Reduction mod 2 alone, reduction after solving mod 65536, and
    # reduction of the integer kernel give three different tests.
    for depth in (1, 15, 16):
        obs = [(0, 0, 0, 0), (0, 0, 0, 1)]
        for i in range(1, depth+1):
            obs.extend(((i, i, 0, 0), (i, 0, i, 0),
                        (i+1 if i < depth else 0, i, i, 0)))
        q = depth + 1
        matrix = observation_matrix((q, q, q, 2), obs)
        layout = _labels(3*q+2, [(1, q), (2*q, 3*q)])
        for mod16 in (False, True):
            expected = mod16 and depth >= 16
            direct = _image_test(matrix, layout, mod16)
            split = minimum_layout(matrix, layout, mod16)
            if direct != expected or (len(set(split)) == len(set(layout))) != expected:
                raise AssertionError(("lifting", depth, mod16))


def check():
    count = 0
    binary = tuple(product(range(2), repeat=2))
    layouts = list(_partitions(4))
    for mask in range(1, 1 << len(binary)):
        rows = [row for i, row in enumerate(binary) if mask & (1 << i)]
        count += _compare((2, 2), rows, layouts, len(rows) == len(binary))
    for sizes in ((2, 2, 2), (3, 2, 1), (2, 2, 1, 1)):
        layouts = list(_partitions(sum(sizes)))
        rows = list(product(*(range(q) for q in sizes)))
        count += _compare(sizes, rows, layouts, True)
        count += _compare(sizes, [rows[0], rows[-1]], layouts, False)
    _example()
    _lifting()
    print(f"checked {count} old layouts with rings counted separately")
    print("seven rows: 8 old slots, 10 over Z, 9 modulo 65536, 8 if rearranged")
    print("lifting: powers 1, 15, 16 verified")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true", required=True)
    cli.parse_args()
    check()
