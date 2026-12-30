"""Verify grouped searches and compact interpreters in the OS-free ARM guest.

Keep the original merge_grid driver intact, including its six controls.
This measures guest events and checks exact values, not elapsed time.
"""
from math import isqrt

import factor_grid as grid
import merge_grid as base

NAMES = base.NAMES + (
    "tier4", "growth4", "rotate", "design", "rotate-design", "components",
    "components4", "rounded", "binary", "fold", "trim", "first",
    "row-first", "runs", "excess", "row-window2",
)
TRANSPOSE = {20, 23}


def active(rows):
    r = [x for x in rows if sum(map(bool, x)) > 1]
    cols = [j for j, col in enumerate(zip(*r)) if any(col)]
    return [[x[j] for j in cols] for x in r]


def tier(rows, grow=False):
    """Optimize each block by the original independent tuple DP."""
    rows = active(rows)
    cost, span, level = 0, 1, 0
    while rows and len(rows[0]) > 1:
        width = 4
        if grow and level:
            width = isqrt((4*span-1) >> level)+1
        new = [[] for x in rows]
        for i in range(0, len(rows[0]), width):
            block = [tuple(x[i:i+width]) for x in rows]
            cost += base.prices(block)[2][2]
            table = {}
            for out, x in zip(new, block):
                out.append(table.setdefault(x, len(table)+1) if any(x) else 0)
        rows = new
        span *= width
        level += 1
    return cost


def components(rows):
    pairs = []
    for x in rows:
        nz = [(i, a) for i, a in enumerate(x) if a]
        pairs.append(set(zip(nz, nz[1:])))
    out = [0, 0]
    seen = set()
    for i, p in enumerate(pairs):
        if not p or i in seen:
            continue
        group = [i]
        seen.add(i)
        for j in group:
            for k, other in enumerate(pairs):
                if k not in seen and other & pairs[j]:
                    seen.add(k)
                    group.append(k)
        a = active([rows[j] for j in group])
        out[0] += base.prices(a)[2][2]
        out[1] += tier(a)
    return out, len(set().union(*pairs))


def cases():
    def data():
        for label, (m, n, a), w, _, _ in base.cases():
            yield label, [a[i*n:(i+1)*n] for i in range(m)], w
        yield "separate", [[1, 1, 0], [1, 1, 1], [0, 2, 2], [2, 2, 2]], 4
        yield "five", [[int(t) for t in x] for x in
                       ("110110", "110111", "111110", "111111", "111000")], 4
        yield "swap", [[1, j+1] for j in [*range(15), *range(1, 15), 0]], 4
        yield "single", [[0, 0, 0], [0, 1, 0], [0, 1, 0], [0, -9, 0]], 1

    for label, rows, w in data():
        m, n = len(rows), len(rows[0])
        assert m != n
        tr = list(zip(*rows))
        f, b = base.prices(rows), base.prices(tr)
        comp, required = components(rows)
        modes = (1 << len(NAMES)) - (1 << 8) + (1 << 2)
        if f[2][2] > required + 31:
            modes ^= 1 << 22
        expected = {
            2: f[2][2], 8: tier(rows), 9: tier(rows, True),
            13: comp[0], 14: comp[1], 16: f[2][2], 17: f[2][2],
            19: f[2][2], 20: b[2][2], 21: f[2][2], 22: f[2][2], 23: b[2][2],
        }
        yield label, (m, n, sum(rows, [])), w, modes, (f, b, expected, {})


def validate(name, ident, meta, dim, m, n, work, stats):
    mult, add, axes, coeff, size = stats
    tr = ident in TRANSPOSE
    want_mult, delta, (_, _, exact) = meta[int(tr)]
    raw = add - (delta if (dim == m) != tr else 0)
    expected, seen = meta[2:]
    if (mult != want_mult or axes or work < 1 or raw != seen.setdefault(ident, raw) or
            raw != expected.get(ident, raw) or ident not in (13, 14) and raw < exact or
            ident == 12 and raw > seen[11] or ident == 13 and raw > exact or
            ident == 14 and raw < seen[13]):
        raise AssertionError((name, ident, dim, stats, work, meta))


if __name__ == "__main__":
    grid.main(merge=True, programs=cases, names=NAMES, validate=validate)
