"""Independent small-instance oracle and affine-output checks for dual.py."""
from fractions import Fraction
from functools import lru_cache
from itertools import combinations, combinations_with_replacement

from dual import basis, coordinates, fit, inverse_table, thin


@lru_cache(maxsize=None)
def rank_distinct(k, distinct):
    # The reference eliminates columns in reverse bit order, intercept last.
    # Unlike the solver, use fractions and no pivot subsequence of the input.
    mat = [[Fraction((x >> j) & 1) for x in distinct]
           for j in reversed(range(k))]
    mat.append([Fraction(1)] * len(distinct))
    rank = 0
    for j in range(len(distinct)):
        p = next((i for i in range(rank, len(mat)) if mat[i][j]), None)
        if p is None:
            continue
        mat[rank], mat[p] = mat[p], mat[rank]
        for i in range(rank + 1, len(mat)):
            if mat[i][j]:
                a = mat[i][j] / mat[rank][j]
                mat[i] = [s - a * t for s, t in zip(mat[i], mat[rank])]
        rank += 1
    return rank


def ref_rank(k, rows):
    return rank_distinct(k, tuple(sorted(set(rows))))


def all_min(rows, k, target):
    n = len(rows)
    for cost in range(n):
        answers = []
        for gone in combinations(range(n), cost):
            if ref_rank(k, (rows[i] for i in range(n) if i not in gone)) <= target + 1:
                answers.append(gone)
        if answers:
            return answers
    raise AssertionError("a one-row fit must exist")


def check_coordinates(rows, k):
    ids, pivots = basis(rows, k, range(len(rows)))
    assert len(ids) == ref_rank(k, rows)
    assert pivots[0] == 0
    den, inv = inverse_table(rows, ids, pivots)
    for x in rows:
        y = coordinates(x, pivots, inv)
        assert sum(y) == den
        for j in range(k):
            got = sum(c * ((rows[i] >> j) & 1) for i, c in zip(ids, y))
            assert got == den * ((x >> j) & 1), (rows, x, j, y)


def check_thin(rows, k, q, e):
    ids, _ = basis(rows, k, range(len(rows)))
    r = q + 1
    if not 0 < len(ids) - r <= e:
        return
    reduced = thin(rows, k, ids, r, e)
    if reduced is None:
        assert len(all_min(rows, k, q)[0]) > e
        return
    mutable, frozen = reduced
    assert len(mutable) <= (1 + e - (len(ids) - r)) * len(ids)
    assert not set(mutable).intersection(frozen)
    for t in range(e + 1):
        for removed in combinations(range(len(rows)), t):
            full = ref_rank(k, (x for i, x in enumerate(rows) if i not in removed))
            ids_left = [i for i in mutable if i not in removed] + frozen
            compressed = ref_rank(k, (rows[i] for i in ids_left))
            assert (full <= r) == (compressed <= r), (rows, q, e, removed)
            if full <= r or set(removed) <= set(mutable):
                assert full == compressed, (rows, q, e, removed, full, compressed)


def check_case(rows, k, target, test_thin=False):
    answers = all_min(rows, k, target)
    cost = len(answers[0])
    for e in {max(0, cost - 1), cost, len(rows) - 1}:
        got = fit(rows, k, target, e)
        if e < cost:
            assert got is None, (rows, k, target, e, got)
        else:
            assert got is not None, (rows, k, target, e)
            assert got.deleted == answers[0], (rows, k, target, e, answers, got)
            assert got.choices == len(answers), (rows, k, target, e, answers, got)
            assert got.delta == max(0, ref_rank(k, rows) - target - 1)
        if test_thin:
            check_thin(rows, k, target, e)


def check_output(rows, k, deleted):
    # Independent of the uint16 chart. A rational projection is evaluated even
    # on outliers, and their values are overwritten from their original masks.
    rhs = [[((71 * j + 89 * h) % 256) - 128 for h in range(4)]
           for j in range(k)]
    expected = [tuple(sum(rhs[j][h] for j in range(k) if x >> j & 1)
                      for h in range(4)) for x in rows]
    ids, pivots = basis(rows, k, (i for i in range(len(rows)) if i not in deleted))
    den, inv = inverse_table(rows, ids, pivots)
    for i, x in enumerate(rows):
        y = coordinates(x, pivots, inv)
        projected = tuple(Fraction(sum(b * expected[j][h] for b, j in zip(y, ids)),
                                   den) for h in range(4))
        if i in deleted:
            projected = tuple(sum(rhs[j][h] for j in range(k) if (x >> j) & 1)
                              for h in range(4))
        assert projected == expected[i], (i, projected, expected[i])


def boundary():
    data = (0, 1, 0, 1)
    assert fit(data, 1, 0, 1) is None
    check_thin(data, 1, 0, 1)
    assert fit((0, 1, 1), 1, 0, 1).deleted == (0,)
    assert fit((0, 0, 1 << 255), 256, 0, 1).deleted == (2,)
    assert fit((0, 1, 2, 3), 2, 1, 2).choices == 6
    assert ref_rank(3, (0, 3, 5, 6)) == 4
    assert fit((0, 3, 5, 6), 3, 2, 1).choices == 4
    for rows, k, q in [
        ((0, 0), 0, 0),
        ((1, 2, 4, 8, 16, 32), 6, 2),
        ((0, 1, 2, 3, 4), 3, 1),
        ((0, 1, 2, 3, 4, 5, 6, 7), 3, 2),
        ((0, 1, 0, 1, 0, 1, 0, 1), 1, 0),
        ((0, 1, 2, 0, 1, 2, 0, 1, 2), 2, 0),
        ((6, 5, 3, 0, 6, 5, 3), 3, 1),
    ]:
        check_case(rows, k, q, True)
        check_coordinates(rows, k)
        check_output(rows, k, fit(rows, k, q, len(rows)).deleted)
    rotations = [sum(1 << ((j + i) % 33) for i in range(16)) for j in range(33)]
    bad = (rotations[0] ^ 1) | (1 << 33)
    for t in (1, 2, 3):
        source = [bad] * t + rotations * (t + 1)
        for rows in [source, list(reversed(source)), source[1::2] + source[::2]]:
            assert all(x.bit_count() == 16 for x in rows)
            assert fit(rows, 34, 32, t - 1) is None
            got = fit(rows, 34, 32, t)
            assert got is not None and got.choices == 1 and got.delta == 1
            assert got.deleted == tuple(i for i, x in enumerate(rows) if x == bad)
            check_output(rows, 34, got.deleted)
    assert fit(rotations + [bad], 34, 32, 1).choices == 34
    two_bad = [bad, (rotations[0] ^ 1) | (1 << 34)] + rotations * 3
    result = fit(two_bad, 35, 32, 2)
    assert result.deleted == (0, 1) and result.delta == 2 and result.choices == 1


def main():
    boundary()
    tested = 0
    for k, sizes in [(2, range(1, 7)), (3, (4, 5))]:
        for m in sizes:
            for rows in combinations_with_replacement(range(1 << k), m):
                check_coordinates(rows, k)
                for target in range(k + 1):
                    check_case(rows, k, target, test_thin=(k == 2))
                    tested += 1
    print(f"OK: {tested} multiset/target cases and boundary cases")


if __name__ == "__main__":
    main()
