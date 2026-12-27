"""Exact checks for ordinary matrix products with register-limited right-row reads.

Run with Python 3.10+ and no third-party packages. These are finite arithmetic
checks, not speed measurements. No files are read or written.
"""
from collections import deque
from fractions import Fraction as Q
from itertools import combinations, permutations, product
from math import comb, prod
from random import Random


def rank(rows):
    """Exact row rank, including when there are no rows or no columns."""
    pivots = {}
    for raw in rows:
        v = list(map(Q, raw))
        for j in range(len(v)):
            x = v[j]
            if not x:
                continue
            if j in pivots:
                v = [a - x * b for a, b in zip(v, pivots[j])]
            else:
                pivots[j] = [a / x for a in v]
                break
    return len(pivots)


def live_rank(A, S):
    return rank([a[j] for j in S] for a in A if any(x and j not in S for j, x in enumerate(a)))


def one_pass_checks():
    # Every subset of the 7 possible nonempty binary rows at k=3.
    rows = list(product([0, 1], repeat=3))[1:]
    subsets = [frozenset(j for j in range(3) if a >> j & 1) for a in range(8)]
    count = 0
    cases = [[row for j, row in enumerate(rows) if a >> j & 1] for a in range(128)]
    rng = Random(4)
    cases.extend([[tuple(rng.randrange(-2, 3) for _ in range(3)) for _ in range(5)] for _ in range(100)])
    for A in cases:
        rho = {S: live_rank(A, S) for S in subsets}
        for T, S in product(subsets, repeat=2):
            assert rho[S] + rho[T] >= rho[S | T] + rho[S & T]
            count += 1
        for order in permutations(range(3)):
            # Keep a basis of the restrictions of rows that have not finished.
            basis = []
            for j in range(3):
                prev = [row + [0] for row in basis] + [[0] * j + [1]]
                done = []
                future = []
                for a in A:
                    t = max((i for i, p in enumerate(order) if a[p]), default=-1)
                    prefix = [a[i] for i in order[:j + 1]]
                    if t == j:
                        done.append(prefix)
                    elif t > j:
                        future.append(prefix)
                assert rank(prev) == rank(prev + done + future)
                basis = []
                for row in future:
                    if rank(basis + [row]) > len(basis):
                        basis.append(row)
                assert len(basis) == rho[frozenset(order[:j + 1])]
    print("one pass:", len(cases), "matrices,", count, "submodularity inequalities,", len(cases) * 6, "orders")


def best_scale(a, b, skipped=(), mod=None):
    """Return distance and an optimal multiplier, over Q or the field of three elements."""
    ids = [p for p in range(len(a)) if p not in skipped]
    if mod:
        choices = range(mod)
    else:
        choices = {Q(0)} | {Q(b[p], a[p]) for p in ids if a[p]}
    return min((sum(bool((b[p] - z * a[p]) % mod if mod else b[p] - z * a[p]) for p in ids), z)
               for z in choices)


def step(a, b, j, ell, mod=None):
    h, z = best_scale(a, b, (j, ell), mod)
    return (0 if j == ell and h == 0 else h + 1), z


def optimal(rows, mod=None):
    """Minimum loads in fixed output order. Each row must include two or more terms."""
    assert all(sum(x != 0 for x in row) >= 2 for row in rows)
    k = len(rows[0])
    a = rows[0]
    cost = [1 + sum(bool(x) for p, x in enumerate(a) if p != j) for j in range(k)]
    back = []
    for a, b in zip(rows, rows[1:]):
        parents = []
        for ell in range(k):
            parents.append(min((cost[j] + step(a, b, j, ell, mod)[0], j) for j in range(k)))
        cost = [item[0] for item in parents]
        back.append([item[1] for item in parents])
    best, t = min((value, j) for j, value in enumerate(cost))
    labels = [t]
    for parent in reversed(back):
        labels.append(parent[labels[-1]])
    return best, labels[::-1]


def check_plan(rows, B):
    """Execute the computed plan using exact coefficients and all columns of B."""
    L, labels = optimal(rows)
    w = len(B[0])

    def axpy(s, x, z):
        return tuple(a + z * b for a, b in zip(s, x))

    def target(a):
        return tuple(sum(x * row[c] for x, row in zip(a, B)) for c in range(w))

    j = labels[0]
    a = rows[0]
    t, state = 0, (0,) * w
    for p, x in enumerate(a):
        if p != j and x:
            t += 1
            state = axpy(state, B[p], x)
    current = B[j]
    t += 1
    y = axpy(state, current, a[j])
    assert y == target(a)
    for b, ell in zip(rows[1:], labels[1:]):
        inc, z = step(a, b, j, ell)
        delta = [x - z * u for u, x in zip(a, b)]
        # At the old output event y and current generate the same space as
        # the previous retained row and current. The new retained row is one vector.
        state = axpy(tuple(z * u for u in y), current, delta[j])
        for p, x in enumerate(delta):
            if p not in (j, ell) and x:
                t += 1
                state = axpy(state, B[p], x)
        if inc:
            current = B[ell]
            t += 1
        y = state if j == ell else axpy(state, current, delta[ell])
        assert y == target(b)
        a, j = b, ell
    assert t == L
    return L


def brute_all_states(k, p):
    """Independent breadth-first search oracle. No transition-cost formula is used."""
    vectors = list(product(range(p), repeat=k))
    zero = vectors[0]

    def normalize(v):
        x = next((x for x in v if x), 1)
        return tuple((u * pow(x, -1, p)) % p for u in v)

    states = sorted(set(map(normalize, vectors)))
    outputs = [s for s in states if sum(bool(x) for x in s) >= 2]
    options = {}
    for s in states:
        opt = []
        for j in range(k):
            plane = frozenset(normalize(tuple((z * x + b * (i == j)) % p for i, x in enumerate(s)))
                              for z, b in product(range(p), repeat=2))
            opt.append(plane)
        options[s] = opt

    def oracle(rows):
        # An event has access to the full plane and may emit any contiguous
        # prefix of remaining requested outputs. Emitting the longest prefix
        # dominates shorter prefixes because the whole plane remains available.
        todo = deque([(0, zero, 0)])
        visited = {(0, zero)}
        while todo:
            i, s, n = todo.popleft()
            for plane in options[s]:
                end = i
                while end < len(rows) and rows[end] in plane:
                    end += 1
                if end == len(rows):
                    return n + 1
                for u in plane:
                    if (end, u) not in visited:
                        visited.add((end, u))
                        todo.append((end, u, n + 1))
        raise AssertionError("unreachable")
    return outputs, oracle


def one_register_checks():
    n = 0
    for k, p, size in [(4, 2, 3), (3, 3, 3)]:
        outputs, oracle = brute_all_states(k, p)
        for rows in product(outputs, repeat=size):
            assert optimal(rows, p)[0] == oracle(rows)
            n += 1
    rng = Random(13)
    checks = 0
    for _ in range(80):
        A = []
        while len(A) < 5:
            row = tuple(rng.randrange(-2, 3) for _ in range(5))
            if sum(x != 0 for x in row) >= 2:
                A.append(row)
        B = [[rng.randrange(-128, 128) for _ in range(4)] for _ in range(5)]
        L = check_plan(A, B)
        W = sum(bool(x) for x in A[0]) + sum(best_scale(a, b)[0] for a, b in zip(A, A[1:]))
        assert W - (len(A) - 1) <= L <= W
        checks += 1
    # A sharp d=16 example and a case with a simultaneous output.
    star = [tuple(int(j < 15 or j == 15 + i) for j in range(20)) for i in range(5)]
    assert check_plan(star, [[i, -i, i * i, 2 * i] for i in range(20)]) == 20
    assert optimal([(1, 1, i) for i in range(1, 12)])[0] == 3
    print("one register:", n, "independent BFS cases,", checks, "rational plans with four right columns, 2 witnesses")


def features(a, d):
    return tuple(prod(a[i] for i in S) for S in combinations(range(len(a)), d))


def cap(L, r, d):
    return sum(min(comb(t, d - 1), comb(r + d - 2, d - 1)) for t in range(L))


def mixed_checks():
    rng = Random(42)
    count = 0
    for _ in range(40):
        k = rng.choice([4, 5, 6])
        r = rng.choice([1, 2, 3])
        rows = []
        registers = []
        trace = []
        for _ in range(k + 1):
            j = rng.randrange(k)
            trace.append(j)
            space = registers + [tuple(int(i == j) for i in range(k))]

            def mix():
                a = [rng.randrange(-2, 3) for _ in space]
                return tuple(sum(x * y for x, y in zip(a, v)) for v in zip(*space))
            rows.extend(mix() for _ in range(3))
            registers = [mix() for _ in range(r)]
        for d in range(2, min(4, k) + 1):
            for U in (range(k), range(0, k, 2), range(1, k)):
                projected = [tuple(row[j] for j in U) for row in rows]
                H = rank(features(row, d) for row in projected)
                assert H <= cap(sum(j in U for j in trace), r, d)
                count += 1
    print("degree bounds:", count, "full and restricted signed checks")


def null_vector(S, q):
    # For d-1 distinct nodes this vector annihilates degrees 0,...,d-3.
    v = [Q(0)] * q
    for i in S:
        v[i] = Q(1, prod(i - j for j in S if i != j))
    for degree in range(len(S) - 1):
        assert sum(v[i] * i ** degree for i in S) == 0
    return v


def sharpness_checks():
    total = 0
    for r, d in product(range(1, 5), range(2, 7)):
        q = r + d - 2
        k = q + 3
        tail = tuple(range(r, q))
        basis = []
        for i in range(r):
            v = null_vector((i,) + tail, q)
            basis.append([x / v[i] for x in v])
        B = [tuple((j + 1) ** c for c in range(4)) for j in range(k)]
        registers = [[Q(0)] * 4 for _ in range(r)]
        seen = set()
        for y in range(k):
            for S in combinations(range(min(y, q)), d - 1):
                v = null_vector(S, q)
                for j in range(q):
                    assert v[j] == sum(v[i] * basis[i][j] for i in range(r))
                for c in range(4):
                    direct = B[y][c] + sum(v[j] * B[j][c] for j in S)
                    generated = B[y][c] + sum(v[i] * registers[i][c] for i in range(r))
                    assert generated == direct
                seen.add(S + (y,))
            if y < q:
                for i in range(r):
                    for c in range(4):
                        registers[i][c] += basis[i][y] * B[y][c]
            assert len(seen) == cap(y + 1, r, d)
            total += 1
    print("finite equality:", total, "prefixes, r=1..4, d=2..6, four right columns")



def trail_count(supports):
    """Exact minimum for the given edge order. Ends of each edge must differ."""
    old = {None: 0}
    for S in supports:
        old = {y: min(cost + (x not in S or x == y) for x, cost in old.items()) for y in S}
    return min(old.values())


def trail_checks():
    rng = Random(234)
    count = 0
    for d in (4, 5, 6):
        for _ in range(12):
            k = 4 * d
            sups = []
            while len(sups) < 3:
                S = set(rng.sample(range(k), d))
                if all(2 * len(S & T) <= d - 2 for T in sups):
                    sups.append(S)
            A = [tuple(rng.choice([-2, -1, 1, 2]) if i in S else 0 for i in range(k)) for S in sups]
            for order in ((0, 1, 2), (1, 0, 2)):
                value, _ = optimal([A[i] for i in order])
                assert value == 3 * (d - 1) + trail_count([sups[i] for i in order])
                count += 1
    print("trail equality:", count, "signed fixed-order cases")


def expected_bounds():
    k, d = 128, 16
    w = sum(Q((2 * h - d) * comb(d, h) * comb(k - d, d - h), comb(k, d))
            for h in range(d // 2 + 1, d + 1))
    for m in (257, 4096, 65536):
        lo = (d - 1) * m + 1 - comb(m, 2) * w
        hi = (d - 1) * m + min(m, k // 2)
        print(f"uniform {m}: {float(lo):.6f} <= E[L] <= {hi}, "
              f"per output [{float(lo / m):.6f}, {hi / m:.6f}] (nearest)")


if __name__ == "__main__":
    one_pass_checks()
    one_register_checks()
    mixed_checks()
    sharpness_checks()
    trail_checks()
    expected_bounds()
