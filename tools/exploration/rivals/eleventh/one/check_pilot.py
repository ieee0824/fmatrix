"""Compare proposals to direct deletion enumeration. Python 3.10+, no packages."""
from itertools import combinations, combinations_with_replacement

from pilot import P, core, dependent, dual, joint, span, sparse_planes


def nullspace(rows, width):
    # Independent reference. Eliminate in reverse column order on whole arrays.
    mat = [list(row) for row in rows]
    pivots = []
    for j in reversed(range(width)):
        a = len(pivots)
        i = next((i for i in range(a, len(mat)) if mat[i][j] % P), None)
        if i is None:
            continue
        mat[a], mat[i] = mat[i], mat[a]
        inv = pow(mat[a][j], P - 2, P)
        mat[a] = [(x * inv) % P for x in mat[a]]
        for i in range(len(mat)):
            if a != i and mat[i][j]:
                scale = mat[i][j]
                mat[i] = [(x - scale * y) % P for x, y in zip(mat[i], mat[a])]
        pivots.append(j)
    out = []
    for j in range(width):
        if j in pivots:
            continue
        row = [0] * width
        row[j] = 1
        for i, p in enumerate(pivots):
            row[p] = -mat[i][j] % P
        out.append(tuple(row))
    return out


def rank(rows, width):
    return width - len(nullspace(rows, width))


def intersection(spaces, width):
    normals = [v for rows in spaces for v in nullspace(rows, width)]
    return nullspace(normals, width)


def test_one(window):
    n, width = len(window), len(window[0])
    rr = rank(window, width)
    pivots, free, signatures = dual(window)
    greedy = []
    for i in range(n):
        if rank([window[j] for j in greedy] + [window[i]], width) > len(greedy):
            greedy.append(i)
    assert tuple(greedy) == pivots
    assert len(pivots) == rr and len(free) == n - rr
    for t in range(n - rr):
        for h in range(width):
            assert sum(signatures[i][t] * window[i][h] for i in range(n)) % P == 0
    for b in (1, 2):
        spaces = [[a for j, a in enumerate(window) if j not in lost]
                  for lost in combinations(range(n), min(b, n))]
        truth = intersection(spaces, width)
        result = core(window, b)
        assert len(truth) == len(result.basis)
        assert rank(truth + list(result.basis), width) == len(truth)
    # Exhaustively list codimension-one spans with <=2 excluded basis rows.
    expected = set()
    for cost in range(1, n + 1):
        for lost in combinations(range(n), cost):
            if len(set(lost).intersection(pivots)) > 2:
                continue
            kept = [row for j, row in enumerate(window) if j not in lost]
            if rank(kept, width) != rr - 1:
                continue
            if all(rank(kept + [window[j]], width) == rr for j in lost):
                expected.add(lost)
    got = list(sparse_planes(window, n))
    assert len(got) == len(set(got))
    assert set(got) == expected, (window, got, expected)
    assert set(sparse_planes(window, 2)) == {s for s in expected if len(s) <= 2}


def lift(mask, k=36):
    return tuple(int(j in mask) for j in range(k)) + (1,)


def small():
    count = 0
    for n in range(1, 7):
        for labels in combinations_with_replacement(range(4), n):
            test_one(tuple((x & 1, x >> 1, 1) for x in labels))
            count += 1
    # Six weight-2 masks form the three pairs of opposite octahedron vertices.
    octa = tuple(lift(pair, 4) for pair in combinations(range(4), 2))
    test_one(octa)
    ans = core(octa, 2)
    assert len(ans.pairs) == 3 and len(ans.basis) == 1
    assert ans.basis == span([(1, 1, 1, 1, 2)])
    assert all(span([x]) != ans.basis for x in octa)
    # Same one-dimensional excess in every window. Discarding *all* chosen
    # basis rows can make the active span too small, even after pooling.
    clean = tuple((x & 1, x >> 1, 0, 1) for x in range(4))
    window = ((0, 0, 1, 1),) + clean
    test_one(window)
    assert len(span(dependent(window) * 8)) == 1
    assert joint([window] * 8) == span(clean)
    return count


def grouped(q):
    # 5 groups of 6 with two chosen and 6 fixed ones, or 4 groups of 9
    # with four chosen. Every row has degree 16, every active column appears.
    g, width, d = {25: (5, 6, 2), 32: (4, 9, 4)}[q]
    base = frozenset(j for j in range(36) if j >= g * width or j % width < d)
    moves = [(0, j) for j in range(d, width)] + [(j, d) for j in range(1, d)]

    def changed(pairs):
        row = set(base)
        for group, offset in pairs:
            a, b = moves[offset]
            row.remove(group * width + a)
            row.add(group * width + b)
        return frozenset(row)

    clean = [base]
    for a in range(g):
        for j in range(width - 1):
            clean.append(changed([(a, j)]))
    # Two batches cover every move; the two batch indices identify the move.
    for slope in (0, 1):
        for j in range(width - 1):
            clean.append(changed([(a, (j + slope * a) % (width - 1))
                                  for a in range(g)]))
    originals = [base] + [changed([(2, j)]) for j in range(width - 1)]
    # All changed rows have exactly the same additional direction.
    dirty = [(row - {0}) | {width + d} for row in originals]
    return clean, dirty


def grid():
    # Row and column counts are both 3,3,3,3,2,2. Each pair of masks
    # realizes one rectangle with corners (i,j), (i,5), (5,j), (5,5).
    template = ("014", "012", "023", "135", "24", "35")
    base = frozenset(6 * i + int(j) for i, line in enumerate(template) for j in line)

    def swap(x, a, b):
        return b if x == a else (a if x == b else x)

    clean = []
    for i in range(5):
        for j in range(5):
            a = 0 if i < 4 else 4
            b = (0 if i < 4 else 2) if j < 4 else 4
            row = frozenset(6 * swap(x // 6, i, a) + swap(x % 6, j, b)
                            for x in base)
            remove, add = {6 * i + j, 35}, {6 * i + 5, 30 + j}
            assert remove <= row and not row.intersection(add)
            clean.extend([row, (row - remove) | add])
    clean = list(dict.fromkeys(clean))
    assert len(clean) <= 48
    for row in clean:
        for offset in (lambda x: x // 6, lambda x: x % 6):
            assert [sum(offset(x) == j for x in row) for j in range(6)] == [3]*4 + [2]*2
    return clean, [(base - {0}) | {5}]


def add4(row, rhs):
    return tuple(sum(rhs[(37 * j + 11) % 128][h] for j in row) for h in range(4))


def fixture(name, q, clean, dirty, b):
    # Same non-overlapping window starts as the 1027-row experiment.
    m = 1027
    allrows = [clean[i % len(clean)] for i in range(m)]
    windows = []
    faults = {}
    for block in range(8):
        start = block * (m - 64) // 7
        rows = clean.copy()
        if name == "grid":
            # Every normal mask occurs >= b+1 times in at least one window.
            rows += clean[block::8] * b
        assert len(rows) <= 64 - b
        rows.extend([clean[0]] * (64 - b - len(rows)))
        for j in range(b):
            where = (block * 9 + 17 * j) % len(rows)
            rows.insert(where, dirty[j % len(dirty)])
        assert len(rows) == 64
        for offset, row in enumerate(rows):
            if row not in clean:
                faults[start + offset] = row
        allrows[start:start + 64] = rows
        windows.append(tuple(lift(row) for row in rows))
    assert all(len(row) == 16 for row in allrows)
    assert set.union(*(set(row) for row in clean)) == set(range(36))
    assert len(faults) == 8 * b
    normal = span(lift(row) for row in clean)
    assert len(normal) == q + 1
    old = intersection(windows, 37)
    assert len(old) == q + 2
    proposal = joint(windows, b)
    assert proposal == normal
    if name != "grid":
        for w in windows:
            ans = core(w, b)
            assert ans.lost == 1
            if b == 2:
                assert not ans.zero and len(ans.pairs) == 1 and len(ans.pairs[0]) == 2
                assert len(core(w, 1).basis) == q + 2
            else:
                assert len(ans.zero) == 1
    # Compare corrections over an independently defined exact integer model.
    if name == "grid":
        def valid(x):
            margins = (3, 3, 3, 3, 2, 2)
            return all(sum(j // 6 == i for j in x) == n and
                       sum(j % 6 == i for j in x) == n for i, n in enumerate(margins))
    else:
        groups, width, degree = {25: (5, 6, 2), 32: (4, 9, 4)}[q]

        def valid(x):
            return all(sum(j // width == i for j in x) == degree for i in range(groups))

    rhs = [[((71 * j + 89 * h) % 256) - 128 for h in range(4)] for j in range(128)]
    checked = 0
    for i, row in enumerate(allrows):
        assert valid(row) == (i not in faults)
        if i not in faults:
            continue
        a, bcol = next((a, c) for a in sorted(row) for c in range(36)
                       if c not in row and valid((row - {a}) | {c}))
        surrogate = (row - {a}) | {bcol}
        value = add4(surrogate, rhs)
        plus, minus = add4([a], rhs), add4([bcol], rhs)
        assert tuple(s + x - y for s, x, y in zip(value, plus, minus)) == add4(row, rhs)
        checked += 1
    print(f"{name} t={b} old-q={len(old)-1} new-q={len(proposal)-1} corrected={checked}")


def repeated():
    clean, dirty = grouped(32)
    for in_basis in (1, 2, 3):
        for count in (4, 8):
            rows = dirty[:in_basis] + clean + [clean[0]] * (64 - count - len(clean))
            rows.extend([dirty[0]] * (count - in_basis))
            window = tuple(lift(x) for x in rows)
            true = tuple(i for i, x in enumerate(rows) if x in dirty)
            pivots, _, _ = dual(window)
            assert len(set(true).intersection(pivots)) == in_basis
            found = set(sparse_planes(window, count))
            assert (true in found) == (in_basis <= 2)
            assert len(core(window, 2).basis) == 34


def main():
    tested = small()
    for b in (1, 2):
        fixture("grid", 25, *grid(), b)
        for q in (25, 32):
            fixture(f"group{q}", q, *grouped(q), b)
    repeated()
    print(f"OK: {tested} multiset windows, synthetic fixtures and boundary cases")


if __name__ == "__main__":
    main()
