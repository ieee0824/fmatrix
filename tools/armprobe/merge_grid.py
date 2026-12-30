"""Check ordered merge programs on the ARMv6 guest, with no physical SD."""

from functools import lru_cache
from random import Random

import factor_grid as grid

NAMES = ("half", "chain", "tree", "waves", "guard", "band2", "band8", "row-band8")


def prices(rows):
    """Direct interval DP. Count whole restricted vectors."""
    d = len(rows[0])
    mult = sum(len(set(x) - {0, 1}) for x in zip(*rows))
    change = sum(map(any, rows)) - sum(map(any, zip(*rows)))

    @lru_cache(None)
    def node(l, h):
        # Balanced, chain and best ordered counts.
        if h-l <= 1:
            return 0, 0, 0
        seen = {tuple(x[l:h]) for x in rows}
        best = len(rows)*d
        for k in range(l+1, h):
            price = sum(any(v[:k-l]) and any(v[k-l:]) for v in seen)
            a, b = node(l, k), node(k, h)
            if k == (l+h)//2:
                half = a[0] + b[0] + price
            if k == h-1:
                chain = a[1] + price
            best = min(best, a[2]+b[2]+price)
        return half, chain, best

    return mult, change, node(0, d)


def cases():
    def case(label, rows, w):
        m, n = len(rows), len(rows[0])
        assert m != n
        meta = prices(rows), prices(list(zip(*rows)))
        return (label, (m, n, sum(rows, [])), w, 255, meta)

    yield case("three", [[1, 1, 0], [1, 1, 1], [0, 1, 1], [0, 1, 1]], 4)
    yield case("gaps", [[1, 0, 0, 0, 1, 0, 0], [0, 0, 0, 0, 0, 0, 0],
                        [1, 0, 0, 0, 1, 0, 5], [0, 0, -2, 0, 0, 0, 0]], 1)
    rng = Random(9359)
    vals = [1, 1, 1, -1, -(1 << 63), (1 << 63)-1]
    yield case("signed", [[0 if rng.randrange(5) else rng.choice(vals)
                          for _ in range(23)] for _ in range(19)], 4)
    yield case("suffix", [[int(j >= i) for j in range(48)] for i in range(48)]
               + [[int(j < 2) for j in range(48)]], 1)
    yield case("omissions", [[int(i != j) for j in range(32)] for i in range(33)], 4)
    rows = []
    for i in range(28):
        rows.append([int(i <= j <= i+2) for j in range(30)])
        rows.append([int(i < j <= i+2) for j in range(30)])
    yield case("cascade", rows, 4)


def validate(name, ident, meta, dim, m, n, work, stats):
    mult, add, axes, coeff, size = stats
    tr = ident == 7
    want_mult, delta, (half, chain, exact) = meta[int(tr)]
    raw = add - (delta if (dim == m) != tr else 0)
    if (mult != want_mult or raw < exact or axes != 0 or work < 1 or
            ident < 4 and raw != (half, chain, exact, exact)[ident]):
        raise AssertionError((name, ident, dim, stats, work, meta))


if __name__ == "__main__":
    grid.main(merge=True, programs=cases, names=NAMES, validate=validate)
