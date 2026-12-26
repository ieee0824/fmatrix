"""Permutation-independent slot bounds and two exact regular-row witnesses."""

import argparse
from itertools import combinations

from row_groups import SIZES, problems


K = 128


def rank(rows):
    basis = {}
    for x in rows:
        assert x.bit_count() == 16
        v = x ^ rows[0]
        while v:
            i = v.bit_length() - 1
            if i not in basis:
                basis[i] = v
                break
            v ^= basis[i]
    return len(basis)


def supports(p):
    assert p.k == K
    return [sum(1 << j for j in range(K) if p.a[i + j]) for i in range(0, len(p.a), K)]


def witness17():
    # In each 15-column panel use the first two columns. Each edge of
    # the following tree exchanges a selected and an unselected column.
    first = range(0, 120, 15)
    base = sum(3 << j for j in first)
    edges = []
    for j in first:
        edges.extend((j, x) for x in range(j + 2, j + 15))
        edges.extend([(j + 1, j + 2), (j, 120)])
    edges.extend((0, x) for x in range(121, 128))
    return [base] + [base ^ (1 << a) ^ (1 << b) for a, b in edges], [15]*8 + [8]


def witness18():
    # Rows 0..7 partition the columns. Row i takes one point from
    # panels i and i+1, two points from each other panel.
    base = [0] * 8
    owner, panels, edges = [], [], []
    for j in range(9):
        panel = []
        for i in range(8):
            panel.append(len(owner))
            for _ in range(1 if j in (i, i+1) else 2):
                base[i] |= 1 << len(owner)
                owner.append(i)
        panels.append(panel)
        # Join the first position of each row to a spine, and connect
        # any second position to the first position of a different row.
        edges.extend(zip(panel, panel[1:]))
        for i, start in enumerate(panel):
            if j not in (i, i+1):
                edges.append((start+1, panel[(i+1) % 8]))
    for i in range(7):
        edges.append((panels[i+1][i], panels[i][i+1]))
    edges.append((panels[7][7], panels[8][6]))
    rows = base[:]
    for a, b in edges:
        changed = base[:]
        assert owner[a] != owner[b]
        for i in (owner[a], owner[b]):
            changed[i] ^= (1 << a) | (1 << b)
        rows.extend(changed)
    return rows, [15] + [14]*7 + [15]


def check_witnesses():
    for witness, m, target in [(witness17, 128, 17), (witness18, 1024, 18)]:
        rows, widths = witness()
        assert len(rows) == m and sum(widths) == K and max(widths) < 16
        assert all(x.bit_length() <= K for x in rows) and rank(rows) == 127
        if target == 18:
            assert all(sum((x >> j) & 1 for x in rows) == m//8 for j in range(K))
        start = slots = 0
        for w in widths:
            mask = ((1 << w) - 1) << start
            slots += max((x & mask).bit_count() for x in rows)
            start += w
        assert slots == target
        print(f"witness m={m} rank=127 slots={slots}")


def links(rows, t, n=K):
    # Table indexed by a decreasing tuple of t-1 column numbers. Each
    # entry holds all possible extensions that do not cover a t-tuple.
    valid = (1 << n) - 1
    tab = [0] * n
    if t == 3:
        tab = [[0] * a for a in range(n)]
    elif t == 4:
        tab = [[[0] * b for b in range(a)] for a in range(n)]
    for v in rows:
        cols = []
        z = v
        while z:
            a = z.bit_length() - 1
            cols.append(a)
            z ^= 1 << a
        if t == 2:
            for a in cols:
                tab[a] |= v
        elif t == 3:
            for a, b in combinations(cols, 2):
                tab[a][b] |= v
        elif t == 4:
            for a, b, c in combinations(cols, 3):
                tab[a][b][c] |= v

    def convert(level, array, selected):
        if level == 1:
            for i, seen in enumerate(array):
                array[i] = valid ^ (seen | selected | (1 << i))
                yield array[i].bit_count()
        else:
            for i, branch in enumerate(array):
                yield from convert(level - 1, branch, selected | (1 << i))

    sizes = list(convert(t - 1, tab, 0))
    assert sum(sizes) % t == 0
    return tab, max(sizes), sum(sizes) // t


def avoids(tab, t, width):
    # Enumerate in decreasing order. A new point imposes a restriction
    # from each (t-2)-subset already selected. Prune by remaining count.
    def extend(points, available, constraints):
        need = width - len(points)
        if need == 1:
            return bool(available)
        while available.bit_count() >= need:
            x = available.bit_length() - 1
            available ^= 1 << x
            rest = available
            for mask in constraints:
                rest &= mask[x]
            if rest.bit_count() < need - 1:
                continue
            nxt = constraints
            if t == 3:
                nxt = constraints + [tab[x]]
            elif t == 4:
                nxt = constraints + [tab[a][x] for a in points]
            if extend(points + [x], rest, nxt):
                return True
        return False

    return extend([], (1 << len(tab)) - 1, [tab] if t == 2 else [])


def check_search():
    # Independent direct evaluation of all subsets on eight columns.
    for rows in ([0x0f, 0xf0], [0xa5, 0x53, 0x96, 0xf0], [0x07, 0x1c, 0x70, 0xff]):
        for t in (2, 3, 4):
            tab, delta, missing = links(rows, t, 8)
            holes = [x for x in range(256) if all((row & x).bit_count() < t for row in rows)]
            assert missing == sum(x.bit_count() == t for x in holes)
            assert delta == max(sum((x | (1 << i)) in holes and not (x >> i) & 1 for i in range(8))
                                for x in range(256) if x.bit_count() == t-1)
            for width in range(t, 9):
                assert avoids(tab, t, width) == any(x.bit_count() == width for x in holes)


def relax(lower):
    dp = [0]
    for i in range(1, K + 1):
        dp.append(min(dp[i-w] + lower[w] for w in range(1, min(i, 15)+1)))
    return dp[-1]


def check_random(m):
    p = list(problems(m))[-1]
    rows = supports(p)
    assert rank(rows) == 127
    lower = [0] + [1] * 15
    for t in range(2, 5 if m >= 4096 else 4):
        tab, delta, missing = links(rows, t)
        width = min(16, t + delta)
        target = {2: 4, 3: 11 if m == 256 else 7, 4: 8 if m == 4096 else 7}[t]
        if width > target and not avoids(tab, t, target):
            width = target
        for w in range(width, 16):
            lower[w] = t
        print(f"m={m} t={t} missing={missing} delta={delta} width={width}", flush=True)
    bound = relax(lower)
    assert bound == {256: 26, 1024: 27, 4096: 36, 16384: 36, 65536: 36}[m]
    minimum_bytes = 66*9 + 16*((m+31)//32)*bound
    print(f"m={m} lower={bound} extra={bound-16} bytes_lower={minimum_bytes} direct={16*m}", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--witnesses-only", action="store_true")
    parser.add_argument("sizes", nargs="*", type=int, help="subset of the five random row counts")
    args = parser.parse_args()
    check_witnesses()
    check_search()
    if not args.witnesses_only:
        for size in args.sizes or SIZES:
            if size not in SIZES:
                parser.error(f"unsupported row count: {size}")
            check_random(size)
