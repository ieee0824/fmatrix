"""Run the ordinary Go subset kernels on an OS-free 32-bit ARM guest.

The dense Python reference never uses recovered labels or inclusion sums.
Only the explicitly supplied 'stream' method receives (k, r, weights).
"""

from math import comb
import random

import factor_grid as grid

NAMES = ("subset", "degree", "two", "three", "pairs", "pruned", "split",
         "redirect", "dual", "radial", "radial-dual", "radial-pairs",
         "radial-pruned", "radial-split", "stream")


def cases():
    # Each case has a new permutation on each side unless it is ordered.
    # The seed fixes the selection across the two guest runs.
    rng = random.Random(260)
    for label, k, r, q, w, extra, weights, ids in (
        ("edge", 9, 2, 2, 4, (3, 7), (), (0, 1, 2, 3, 9)),
        ("six", 6, 3, 2, 4, (4, 2), (), (0, 4, 5, 6, 7, 8, 9)),
        ("middle", 8, 4, 2, 1, (0, 0), (), (0, 4, 5, 6, 7, 8, 9, 14)),
        ("copies", 8, 4, 2, 4, (2, 11), (), (0, 4, 5, 6, 7, 8, 9)),
        ("odd", 8, 4, 3, 4, (7, 5), (), (0, 4, 5, 6, 8, 9)),
        ("even", 10, 5, 4, 1, (0, 0), (), (0, 4, 5, 6, 8, 9, 14)),
        ("nonmonotone", 8, 4, 0, 4, (3, 8), (19, 4, 11, 6, 3), (9, 10, 11, 12, 13)),
        ("ambiguous", 6, 3, 0, 1, (5, 1), (13, 5, 11, 3), (9, 10, 11, 12, 13)),
        ("off-center", 9, 4, 0, 4, (0, 0), (5, 2, 11, 7, 9), (9, 14)),
        ("large-words", 7, 3, 0, 4, (0, 0), (2**62+57, 1, 2**63-1, 5), (9, 14)),
        ("signed", 10, 5, 0, 4, (0, 0), (-2**63, 0, 0, -2, 3, 7), (14,)),
    ):
        sets = [u for u in range(1 << k) if u.bit_count() == r]
        weights = weights or tuple(q**d for d in range(r+1))
        if 14 in ids:
            rows = cols = [(u, 1) for u in sets]
        else:
            def side(copies, seed):
                group = sets + rng.choices(sets, k=copies)
                rng.shuffle(group)
                return [(u, grid.signed(i+seed)) for i, u in enumerate(group)]
            rows, cols = side(extra[0], 0), side(extra[1], 7)
        a = [s*t*weights[(u & ~v).bit_count()] for u, s in rows for v, t in cols]
        yield (label, (len(rows), len(cols), a), w, sum(1 << i for i in ids),
               (k, r, *weights))


def validate(label, ident, meta, dim, m, n, work, stats):
    k, r = meta[:2]
    order = comb(k, r)
    low = sum(comb(k, j) for j in range(r))
    mult, adds, axes, coeff, index = stats
    if ident in (1, 2, 3):
        expected = order + k
    elif ident in (4, 5, 6, 7, 11, 12, 13):
        expected = 1 << (k-1)
    else:
        expected = low + order
        if ident == 14:
            expected += 2*(r+1) + comb(r+2, 2)
    if expected != work or axes or min(mult, adds, index, coeff) < 0:
        raise AssertionError((label, ident, expected, work, stats))
    if ident in (0, 8, 9, 10, 14):
        count = (2*(k-r)+1)*low + dim-order
        if adds != count:
            raise AssertionError((label, ident, adds, count))
    if label in ("middle", "copies") and ident < 9:
        core = {0: (93, 837), 4: (39, 671), 5: (74, 596), 6: (30, 608),
                7: (30, 608), 8: (0, 837)}
        if (mult-m-n, adds-dim+order) != core[ident]:
            raise AssertionError((label, ident, stats))


if __name__ == "__main__":
    grid.main(layer=True, programs=cases, names=NAMES, validate=validate)
