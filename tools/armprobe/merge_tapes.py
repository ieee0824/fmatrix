"""Verify compact formats and reverse designs separately from the full merge mask."""
import factor_grid as grid
import merge_search as search

NAMES = ("tree", "stages", "bytes", "rings", "carry", "fixed-reverse",
         "designed-reverse", "row-carry")


def cases():
    for label, shape, w, _, (forward, reverse, _, _) in search.cases():
        yield label, shape, w, (1 << len(NAMES)) - 1, (forward, reverse, {})


def validate(name, ident, meta, dim, m, n, work, stats):
    mult, add, axes, coeff, size = stats
    tr = ident == 7
    want_mult, delta, (_, _, exact) = meta[int(tr)]
    raw = add - (delta if (dim == m) != tr else 0)
    if (mult != want_mult or axes or min(size, coeff) < 0 or work < 1 or
            raw != meta[2].setdefault(ident, raw) or raw < exact or
            ident not in (5, 6) and raw != exact):
        raise AssertionError((name, ident, dim, stats, work, meta))


if __name__ == "__main__":
    grid.main(merge=True, tape=True, programs=cases, names=NAMES, validate=validate)
