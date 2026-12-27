"""20〜22列の普遍表。全行列挙を避け、色数・小グラフと標本で照合。"""
from itertools import combinations
from math import comb
from random import Random

M = (1 << 48) - 1
J = M // 4095
H = {tuple(map(int, t)) for t in '345 245 015 014 123 023 045 026 046 246 136 156 356'.split()}
COLORS = [c for c in range(7) for _ in range(4 if c == 1 else 3)]


def pack(v):
    return sum(z << (12 * i) for i, z in enumerate(v))


def tau(w, d):
    if d < 0:
        return 0
    return sum(min(comb(w, k), comb(w, d - k)) for k in range(d + 1))


def all_counts(n, w):
    a = n - 1 - 2 * w
    return sum(comb(a, h) * tau(w, min(16 - h, 2 * w - 15 + h)) for h in range(a + 1))


def color_triple(t):
    return len(set(t)) < 3 or tuple(sorted(t)) in H


def split(items, good, size):
    for a in combinations(items, size):
        b = tuple(j for j in items if j not in a)
        if good(a) and good(b):
            return a, b
    raise AssertionError(items)


def color_counts(i=0, left=6, seen=()):
    if i == 7:
        if not left:
            yield seen
        return
    for k in range(min(4 if i == 1 else 3, left) + 1):
        yield from color_counts(i + 1, left - k, seen + (i,) * k)


def check_colors():
    assert len(H) == 13
    for four in combinations(range(7), 4):
        assert any(t in H for t in combinations(four, 3))
    for six in combinations(range(7), 6):
        split(six, H.__contains__, 3)
    count = 0
    for colors in color_counts():
        split(range(6), lambda t: color_triple([colors[j] for j in t]), 3)
        count += 1
    print('22-color patterns OK', count)


def family(n):
    if n == 22:
        return {t for t in combinations(range(22), 3)
                if color_triple([COLORS[i] for i in t])}
    pairs = {(i, j) for i, j in combinations(range(20), 2) if j - i not in (1, 19)}
    assert len(pairs) == 170
    if n == 21:
        pairs |= {t for t in combinations(range(20), 3) if len({j & 1 for j in t}) == 1}
    return pairs


def check_values(n, rng):
    keys = family(n)
    assert len(keys) == {20: 170, 21: 410, 22: 856}[n]
    lo, hi = (-128,) * 4, (127,) * 4
    holes = [tuple(sorted(rng.sample(range(n), n - 16))) for _ in range(250)]
    holes += [tuple(range(n - 16)), tuple(range(16, n))]
    for b in [[lo] * n, [hi] * n, [lo] * (n - 1) + [hi], [hi] * (n - 1) + [lo],
              [tuple(rng.randrange(-128, 128) for _ in range(4)) for _ in range(n)]]:
        pivot = pack(b[-1]) if n == 21 else 0
        x = [pack(v) - pivot for v in b]
        initial = sum(map(pack, b)) - (n - 16) * pivot
        c = initial + 2052 * J
        half = (c + (c & 1) * M) // 2
        tab = {k: (half - sum(x[j] for j in k)) % M for k in keys}
        bit = initial & 1
        twice = initial + (2048 + bit) * J
        assert (twice & 1) == 0
        easy = {k: (twice // 2 - sum(x[j] for j in k)) & M for k in keys}
        for h in holes:
            active = tuple(v for v in h if not (n == 21 and v == 20))
            left, right = split(active, keys.__contains__, 3 if n == 22 else 2)
            z = tab[left] + tab[right]
            y = z + (z >> 48)
            got = tuple(((y >> (12 * i)) & 4095) - 2052 for i in range(4))
            want = tuple(sum(v[c] for j, v in enumerate(b) if j not in h) for c in range(4))
            assert got == want
            raw = easy[left] + easy[right]
            assert tuple(((raw >> (12 * i)) & 4095) - 2048 - bit
                         for i in range(4)) == want
    print('universal OK', n, len(keys), 'entries')


def main():
    checks = [(20, 7, 232), (21, 8, 408), (22, 9, 640), (23, 10, 928),
              (24, 11, 1258), (28, 9, 165190), (32, 11, 878692)]
    for n, w, expected in checks:
        u = all_counts(n, w)
        assert u == expected, (n, w, u, expected)
        print('complete graph', n, w, u, u + (1 << w))
    check_colors()
    rng = Random(717)
    for n in (20, 21, 22):
        check_values(n, rng)


if __name__ == '__main__':
    main()
