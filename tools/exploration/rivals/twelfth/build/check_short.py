"""Independent deletion checks plus 64-row, degree-16 examples. Python 3.10+."""
from itertools import combinations, combinations_with_replacement

from short_core import P, core, span


def kernel(rows, n):
    """Reference Gaussian elimination, right to left, no core helpers."""
    mat = [list(v) for v in rows]
    piv = []
    for j in range(n - 1, -1, -1):
        r = len(piv)
        k = next((i for i in range(r, len(mat)) if mat[i][j] % P), None)
        if k is None:
            continue
        mat[k], mat[r] = mat[r], mat[k]
        inv = pow(mat[r][j], P - 2, P)
        mat[r] = [a * inv % P for a in mat[r]]
        for i, v in enumerate(mat):
            if i != r and v[j] % P:
                mat[i] = [(x - v[j] * y) % P for x, y in zip(v, mat[r])]
        piv.append(j)
    out = []
    for j in range(n):
        if j not in piv:
            row = [0] * n
            row[j] = 1
            for i, pivot in enumerate(piv):
                row[pivot] = -mat[i][j] % P
            out.append(tuple(row))
    return out


def check_small(window):
    w, n = len(window), len(window[0])
    for b in (1, 2, 3):
        orth = []
        for lost in combinations(range(w), min(b, w)):
            kept = [a for i, a in enumerate(window) if i not in lost]
            orth.extend(kernel(kept, n))
        truth = kernel(orth, n)
        got = core(window, b)
        assert len(got.basis) == len(truth)
        assert n - len(kernel(got.basis, n)) == len(truth)
        assert n - len(kernel(list(got.basis) + truth, n)) == len(truth)
        outside = sum(1 << i for i, a in enumerate(window)
                      if any(sum(x * y for x, y in zip(a, h)) % P for h in orth))
        assert got.outside == outside
        if outside.bit_count() <= b:
            assert span(a for i, a in enumerate(window) if not (outside >> i) & 1) == span(truth)


def small():
    tested = 0
    for w in range(1, 7):
        for vals in combinations_with_replacement(range(4), w):
            check_small(tuple((x & 1, x >> 1, 1) for x in vals))
            tested += 1
    assert tested == 209
    direct = tuple(tuple(map(int, s)) + (1,) for s in ("00", "10", "01", "11", "11"))
    same = tuple(tuple(map(int, s)) + (1,) for s in ("000", "100", "010", "001", "111", "110", "110"))
    assert core(direct).direct > 0
    assert core(same).same_lead > 0
    for win in (direct, same, same[::-1], direct[::-1]):
        check_small(win)
    for k in range(24):
        w, d = 5 + k % 5, 2 + k % 4
        win = tuple(tuple(((i + 3) * (k + j + 2) + (j + 1) * i * i) % (3 + (k % 3))
                          for j in range(d)) + (1,) for i in range(w))
        check_small(win)
    print("small", tested, "binary multisets,", 4, "special,", 24, "nonbinary")


def grouped(q):
    # In each group the allowed moves are the edges of a tree between
    # initially selected and initially unselected positions.
    groups, width, degree = {25: (5, 6, 2), 32: (4, 9, 4)}[q]
    anchor = frozenset(j for j in range(36) if j >= groups * width or j % width < degree)
    moves = [(0, j) for j in range(degree, width)] + [(i, degree) for i in range(1, degree)]

    def changed(selected):
        row = set(anchor)
        for group, offset in selected:
            take, give = moves[offset]
            row.remove(group * width + take)
            row.add(group * width + give)
        return frozenset(row)

    clean = [anchor]
    for a in range(groups):
        clean.extend(changed([(a, j)]) for j in range(width - 1))
    for slope in (0, 1, 2):
        for j in range(width - 1):
            clean.append(changed([(a, (j + slope * a) % (width - 1)) for a in range(groups)]))
    clean.extend([anchor] * (61 - len(clean)))
    assert len(clean) == 61 and clean.count(anchor) >= 4
    # Each dirtied row moves 0 from group 0 to group 'target'.
    base = [anchor, changed([(2, 0)]), changed([(2, 1)])]
    fixtures = {}
    for delta, targets in [(1, (1, 1, 1)), (2, (1, 1, 2)), (3, (1, 2, 3))]:
        dirty = []
        originals = base[:3] if delta == 1 else [base[0], base[1], base[0]]
        if delta == 3:
            originals = [anchor] * 3
        for src, target in zip(originals, targets):
            new = target * width + degree
            assert 0 in src and new not in src
            dirty.append((src - {0}) | {new})
        fixtures[delta] = (originals, dirty, targets)
    return clean, fixtures, width, degree


def lift(row):
    return tuple(int(j in row) for j in range(36)) + (1,)


def check_64(q):
    clean, fixtures, width, degree = grouped(q)
    target = span(lift(row) for row in clean)
    assert len(target) == q + 1
    rhs = [[(53 * j + 79 * h) % 256 - 128 for h in range(4)] for j in range(36)]
    for delta, (originals, dirty, targets) in fixtures.items():
        assert all(len(row) == 16 for row in clean + dirty)
        for src, row, group in zip(originals, dirty, targets):
            new = group * width + degree
            for h in range(4):
                value = sum(rhs[j][h] for j in src) + rhs[new][h] - rhs[0][h]
                assert value == sum(rhs[j][h] for j in row)
        for where in ((0, 1, 2), (0, 5, 52), (61, 62, 63)):
            rows = list(clean)
            for pos, row in zip(where, dirty):
                rows.insert(pos, row)
            window = tuple(lift(row) for row in rows)
            assert len(window) == 64
            got = core(window, 3)
            assert len(got.pivots) == q + 1 + delta
            assert got.lost == delta
            assert got.outside == sum(1 << i for i in where)
            assert span(got.basis) == target
            assert got.comparisons <= 666
            assert got.zero.bit_count() == {1: 0, 2: 1, 3: 3}[delta]
            assert len(got.parallel) == int(delta == 2)
            assert got.three_rank == int(delta == 1)
            if delta == 1:
                assert core(window, 2).lost == 0
                assert len(set(where).intersection(got.pivots)) == (3 if where[2] == 2 else
                                                                  1 if where[0] == 61 else 2)
            print("q", q, "extra", delta, "positions", where, "pairs", got.comparisons,
                  "relation rank", got.three_rank)


if __name__ == "__main__":
    small()
    check_64(25)
    check_64(32)
    print("OK")
