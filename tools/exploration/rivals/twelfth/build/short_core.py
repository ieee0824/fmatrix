"""Intersections of row spans after up to 1, 2 or 3 deletions.

Rows include a final homogeneous coordinate. The field is for proposal
generation only. Verify the final integer formula on every input row.
"""
from dataclasses import dataclass

P = 8191


def normal(v):
    scale = next((x for x in v if x), 0)
    if not scale:
        return 0, ()
    inverse = pow(scale, -1, P)
    return scale, tuple(x * inverse % P for x in v)


def subtract(x, scale, y):
    return tuple((a - scale * b) % P for a, b in zip(x, y))


def insert(basis, row):
    v = tuple(a % P for a in row)
    for i, b in basis.items():
        if v[i]:
            v = subtract(v, v[i], b)
    scale, v = normal(v)
    if scale:
        j = v.index(1)
        for i, b in basis.items():
            if b[j]:
                basis[i] = subtract(b, b[j], v)
        basis[j] = v


def reduce_rows(rows):
    basis = {}
    for v in rows:
        insert(basis, v)
    return basis


def span(rows):
    basis = reduce_rows(rows)
    return tuple(basis[j] for j in sorted(basis))


def combine(rows, entries):
    """The iterable consists of (row index, coefficient) pairs."""
    entries = tuple(entries)
    return tuple(sum(c * rows[i][j] for i, c in entries) % P for j in range(len(rows[0])))


@dataclass(frozen=True)
class Core:
    # basis need not be in RREF. It is independent.
    basis: tuple
    pivots: tuple
    zero: int
    parallel: tuple
    outside: int
    comparisons: int
    relations: int
    three_rank: int
    direct: int
    same_lead: int

    @property
    def lost(self):
        return len(self.pivots) - len(self.basis)


def core(window, budget=3):
    """Use the same transposed RREF for all budgets, returning T and masks."""
    w = len(window)
    if not 1 <= w <= 64 or budget not in (1, 2, 3):
        raise ValueError("Use a 1..64 row window and budget 1, 2 or 3")
    if not all(len(r) == len(window[0]) for r in window):
        raise ValueError("Ragged window")
    trans = reduce_rows(zip(*window))
    pivots = tuple(sorted(trans))
    free = tuple(i for i in range(w) if i not in trans)
    f = len(free)
    zero = 0
    members = {}
    units = set()
    if budget >= 2:
        for p, i in enumerate(free):
            v = tuple(int(p == t) for t in range(f))
            units.add(v)
            members[v] = [(i, 1)]
    for i in pivots:
        col = tuple((-trans[i][j]) % P for j in free)
        if not any(col):
            zero |= 1 << i
        elif budget >= 2:
            scale, v = normal(col)
            members.setdefault(v, []).append((i, scale))
    if budget == 1:
        out = tuple(window[i] for i in pivots if not (zero >> i) & 1)
        return Core(out, pivots, zero, (), zero, 0, 0, 0, 0, 0)
    masks = {v: sum(1 << i for i, _ in entries) for v, entries in members.items()}
    parallel = tuple(m for m in masks.values() if m.bit_count() > 1)
    outside = zero
    for m in parallel:
        outside |= m
    nonunit = {v: i for i, v in enumerate(v for v in members if v not in units)}
    g = len(nonunit)
    assert g == len(pivots) - zero.bit_count() - sum(m.bit_count() - 1 for m in parallel)
    rows = tuple(combine(window, members[v]) for v in nonunit)
    if budget == 2:
        return Core(rows, pivots, zero, parallel, outside, 0, 0, 0, 0, 0)
    equations = {}
    direct = same = comparisons = 0

    def add_relation(terms):
        nonlocal outside
        row = [0] * g
        for key, coeff in terms:
            assert coeff % P
            outside |= masks[key]
            if key in nonunit:
                row[nonunit[key]] = coeff % P
        insert(equations, row)

    buckets = [[] for _ in range(f)]
    for v in members:
        buckets[v.index(1)].append(v)
    for bucket in buckets:
        for pos, a in enumerate(bucket):
            first = {}
            for b in bucket[pos + 1:]:
                comparisons += 1
                lam, d = normal(subtract(b, 1, a))
                assert lam
                if d in members:
                    # b - a = lam d. Covers all triples on this line.
                    add_relation(((b, 1), (a, -1), (d, -lam)))
                    direct += 1
                elif d in first:
                    c, mu = first[d]
                    # mu (b - a) = lam (c - a).
                    add_relation(((b, mu), (c, -lam), (a, lam - mu)))
                    same += 1
                else:
                    first[d] = (b, lam)
    assert comparisons <= g * (g + 1) // 2
    # Each free variable gives one independent vector in the coefficient
    # nullspace. Map it back with the weighted, nonunit group sums.
    answer = []
    for j in range(g):
        if j not in equations:
            coeffs = [(j, 1)] + [(i, -r[j]) for i, r in equations.items() if r[j]]
            answer.append(combine(rows, coeffs))
    return Core(tuple(answer), pivots, zero, parallel, outside, comparisons,
                direct + same, len(equations), direct, same)
