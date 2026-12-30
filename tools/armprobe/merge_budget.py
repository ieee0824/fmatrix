"""Check arbitrary hierarchies and direct integer repairs on the ARMv6 guest."""
import factor_grid as grid
import merge_search as search

NAMES = ("tree", "degree4", "budget8", "price", "minimax", "flat",
         "minimax-footprint", "byrow-footprint", "exact-footprint", "ends", "left")


def cases():
    for label, shape, w, _, (forward, reverse, _, _) in search.cases():
        yield label, shape, w, (1 << len(NAMES)) - 1, (forward, reverse, {})
    # One full row and two interval rows. The direct product oracle
    # also checks the larger covers, without a cubic reference search.
    for n in (39, 95, 174, 573, 778):
        m = 3
        a = [1]*n + [int(0 < j < n - 1) for j in range(n)]
        a += [int(n//3 <= j < n//2) for j in range(n)]
        mask = sum(1 << j for j in (3, 4, 5, 6, 9, 10))
        # The two intervals are nested. Both can be shared in the
        # full row tree at the exact cost of that one row.
        meta = (0, m-n, (0, 0, n-1))
        yield f"budget{n}", (m, n, a), 4, mask, (meta, None, {})


def validate(name, ident, meta, dim, m, n, work, stats):
    mult, add, axes, coeff, size = stats
    tr = ident == 7
    expected, delta, (_, _, exact) = meta[int(tr)]
    raw = add - (delta if (dim == m) != tr else 0)
    seen = meta[2]
    if (mult != expected or axes or min(size, coeff) < 0 or work < 1 or
            raw != seen.setdefault(ident, raw) or raw < exact or
            ident in (0, 8) and raw != exact or
            ident == 6 and raw != seen[4] or
            ident in (6, 9, 10) and raw < seen[5]):
        raise AssertionError((name, ident, dim, stats, work, meta))


if __name__ == "__main__":
    grid.main(merge=True, tape=True, budget=True, programs=cases, names=NAMES, validate=validate)
