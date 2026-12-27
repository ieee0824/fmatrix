"""Reproduce the four-table / two-table separation in docs/LINEAR_SPLIT_EXAMPLE.md."""

import argparse
from itertools import combinations, product


ALL32 = (1 << 32) - 1
ALL128 = (1 << 128) - 1
FOUR = ((177, 35), (242, 189), (135, 24), (214, 87))


def _stream(seed):
    while True:
        seed ^= (seed << 13) & ALL32
        seed ^= seed >> 17
        seed ^= (seed << 5) & ALL32
        yield seed


def _labels(stream):
    labels = []
    while len(labels) < 32:
        x = next(stream) & 255
        if x and x not in labels:
            labels.append(x)
    return labels


def _dot(x, y):
    return (x & y).bit_count() & 1


def _rank16(vectors):
    basis = [0] * 16
    rank = 0
    for v in vectors:
        while v:
            p = v.bit_length() - 1
            if basis[p]:
                v ^= basis[p]
            else:
                basis[p] = v
                rank += 1
                if rank == 16:
                    return rank
                break
    return rank


def _check_differences(columns):
    # d runs through all differences of the two coordinate subspaces.
    for d in range(1, 1 << 16):
        rank = _rank16(v for v in columns if (d & v).bit_count() & 1)
        if rank != 16:
            raise AssertionError(("disjoint supports", d, rank))


def _neighbors(mask):
    # Each left vertex i meets i, i+1, i+2, i+3 modulo 32.
    wide = mask | (mask << 1) | (mask << 2) | (mask << 3)
    return (wide | (wide >> 32)) & ALL32


def _planes(labels):
    return [sum(1 << i for i, x in enumerate(labels) if not _dot(a, x))
            for a in range(1, 256)]


def _check_three(left, right, edges):
    lp, rp = _planes(left), _planes(right)
    outside = [ALL32 ^ v for v in lp]
    gap = max(_neighbors(u).bit_count() - 3*u.bit_count() for u in outside)
    if gap >= 0:
        raise AssertionError(("H and two opposite stars", gap))

    # The third right plane must contain all neighbors of the left vertices
    # missed by both of the first two planes. Test only compatible triples.
    forced = {}
    later = [set() for _ in lp]
    for i, j in combinations(range(255), 2):
        need = _neighbors(outside[i] & outside[j])
        options = [b for b, cover in enumerate(rp) if not (need & ~cover)]
        if options:
            forced[i, j] = options
            later[i].add(j)

    le = [sum(1 << k for k, (i, _) in enumerate(edges) if mask >> i & 1)
          for mask in lp]
    re = [sum(1 << k for k, (_, j) in enumerate(edges) if mask >> j & 1)
          for mask in rp]
    triples = attempts = 0
    for i, j in forced:
        for k in later[i] & later[j]:
            if lp[i] | lp[j] | lp[k] != ALL32:
                continue
            triples += 1
            for a, b, c in product(forced[j, k], forced[i, k], forced[i, j]):
                attempts += 1
                seen = (le[i] & re[a]) | (le[j] & re[b]) | (le[k] & re[c])
                if seen == ALL128:
                    raise AssertionError(("three H cover", i, j, k, a, b, c))
    counts = gap, len(forced), triples, attempts
    if counts != (-3, 198, 10, 446):
        raise AssertionError(("three-table check", counts))
    return counts


def _check_four(columns, rows):
    # A column covered by multiple rectangles goes to the first.
    groups = [0] * len(FOUR)
    for j, v in enumerate(columns):
        for k, (a, b) in enumerate(FOUR):
            if not _dot(a, v & 255) and not _dot(b, v >> 8):
                groups[k] |= 1 << j
                break
        else:
            raise AssertionError(("uncovered column", j))
    counts = [(mask.bit_count(), len({row & mask for row in rows})) for mask in groups]
    if counts != [(63, 255), (33, 255), (21, 191), (11, 184)]:
        raise AssertionError(("four groups", counts))
    return counts


def _coordinates(patterns):
    """Use an independent row basis as a new set of eight bit coordinates."""
    pivots = {}
    coords = []
    for x in patterns:
        value = 0
        while x:
            k = x.bit_length() - 1
            if k not in pivots:
                pivots[k] = x, 1 << len(pivots)
            direction, unit = pivots[k]
            x ^= direction
            value ^= unit
        coords.append(value)
    labels = [sum(unit for x, unit in pivots.values() if x >> j & 1)
              for j in range(32)]
    if len(pivots) != 8 or len(set(coords)) != 256 or len(set(labels)) != 32:
        raise AssertionError("expected 256 states and 32 distinct labels")
    return labels, coords


def _recover(rows):
    """Reconstruct the factorization from the binary matrix alone."""
    columns = [sum(((row >> j) & 1) << i for i, row in enumerate(rows))
               for j in range(128)]
    adjacent = [sum(1 << j for j, b in enumerate(columns) if (a & b).bit_count() == 192)
                for a in columns]
    stars = set()
    for i, j in combinations(range(128), 2):
        if adjacent[i] >> j & 1:
            stars.add((1 << i) | (1 << j) | (adjacent[i] & adjacent[j]))
    if len(stars) != 64 or any(s.bit_count() != 4 for s in stars):
        raise AssertionError("expected 64 four-edge stars")
    color = {min(stars): 0}
    todo = list(color)
    while todo:
        x = todo.pop()
        for y in stars:
            if x != y and x & y:
                if y not in color:
                    color[y] = 1-color[x]
                    todo.append(y)
                if color[y] == color[x]:
                    raise AssertionError("not bipartite")
    sides = [sorted(x for x in stars if color[x] == c) for c in (0, 1)]
    if any(len(side) != 32 or sum(side) != ALL128 for side in sides):
        raise AssertionError("not a partition into 32 stars on each side")
    ends = [[next(i for i, x in enumerate(side) if x >> j & 1) for j in range(128)]
            for side in sides]
    edges = list(zip(*ends))
    patterns = [[], []]
    for row in rows:
        for side, masks in enumerate(sides):
            if all(row & x in (0, x) for x in masks):
                pattern = sum(1 << i for i, x in enumerate(masks) if row & x)
                patterns[side].append(pattern)
                patterns[1-side].append(0)
                break
        else:
            raise AssertionError("row is not a union of stars on one side")
    left, first = _coordinates(patterns[0])
    right, second = _coordinates(patterns[1])
    return left, right, edges, [x | (y << 8) for x, y in zip(first, second)]


def _i16(x):
    if not -32768 <= x <= 32767:
        raise AssertionError(("signed 16-bit range", x))
    return x


def _table(labels, sums):
    """Walsh transform of four lanes, followed by exact division by two."""
    lanes = []
    for values in zip(*sums):
        h = [0] * 256
        for label, value in zip(labels, values):
            h[label] = _i16(value)
        width = 1
        while width < 256:
            for start in range(0, 256, 2*width):
                for i in range(start, start+width):
                    u, v = h[i], h[i+width]
                    h[i], h[i+width] = _i16(u+v), _i16(u-v)
            width *= 2
        diff = [_i16(h[0] - v) for v in h]
        if any(v & 1 for v in diff):
            raise AssertionError("odd Walsh numerator")
        lanes.append([v // 2 for v in diff])
    return list(zip(*lanes))


def _projected(left, right, edges, states, rhs):
    sums = [[[0] * 4 for _ in range(32)] for _ in range(2)]
    for edge, b in zip(edges, rhs):
        for side, z in enumerate(edge):
            accum = sums[side][z]
            for c in range(4):
                accum[c] = _i16(accum[c] + b[c])
    first = _table(left, sums[0])
    second = _table(right, sums[1])
    return [tuple(_i16(a+b) for a, b in zip(first[s & 255], second[s >> 8]))
            for s in states]


def _products(left, right, edges, states, rows):
    # Use all 128 coordinate inputs, four at once.
    for base in range(0, 128, 4):
        rhs = [tuple(int(k == base+c) for c in range(4)) for k in range(128)]
        expected = [tuple(row >> (base+c) & 1 for c in range(4)) for row in rows]
        if _projected(left, right, edges, states, rhs) != expected:
            raise AssertionError(("basis", base))

    bits = _stream(20261228)
    cases = [[(-128, 127, -128 if k & 1 else 127, 127 if k & 1 else -128)
              for k in range(128)]]
    for _ in range(4):
        cases.append([tuple((next(bits) & 255)-128 for _ in range(4))
                      for _ in range(128)])
    for case, rhs in enumerate(cases):
        expected = [tuple(sum(b[c] for k, b in enumerate(rhs) if row >> k & 1)
                          for c in range(4)) for row in rows]
        if _projected(left, right, edges, states, rhs) != expected:
            raise AssertionError(("direct product", case))
    return len(cases)


def check():
    stream = _stream(9)
    left, right = _labels(stream), _labels(stream)
    edges = [(i, (i+j) % 32) for i in range(32) for j in range(4)]
    columns = [left[i] | (right[j] << 8) for i, j in edges]
    states = list(range(256)) + [y << 8 for y in range(1, 256)]
    rows = [sum(_dot(s, v) << k for k, v in enumerate(columns)) for s in states]
    if len(set(rows)) != 511 or len(set(columns)) != 128 or not all(columns):
        raise AssertionError("distinctness")
    _check_differences(columns)
    gap, pairs, triples, attempts = _check_three(left, right, edges)
    groups = _check_four(columns, rows)
    # The multiplication receives no generated labels, row states or edge list.
    products = _products(*_recover(rows), rows)
    print("511 rows, 128 columns, rank 16 for all 65535 differences")
    print(f"max gap {gap}, {pairs} plane pairs, {triples} triples, {attempts} tests")
    print(f"minimum 4 raw tables: {groups}")
    print(f"recovered 2 projected tables: 128 basis inputs, {products} signed four-lane products")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true", required=True)
    cli.parse_args()
    check()
