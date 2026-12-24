"""Cost-only oracle and conservative filters for at most two dense ranges.

No Go code or rowspan/patch oracle is called. The offline oracle keeps a
history of improving one-range prefixes and suffixes. The filter itself
needs only running maxima and the original one-range result.
"""
from bisect import bisect_left
from typing import NamedTuple


class Price(NamedTuple):
    primary: int
    secondary: int
    ranges: int
    blocks: int
    exceptions: int


def price(d, e, ranges, small):
    j = int(d != 0 and e != 0)
    k = int(ranges == 2)
    b = 16*d + 4*e + 4*j + 4*k
    t = 54*d + 38*(e//4) + 11*(e % 4) + 12*j + 10*k
    return Price(b, t, ranges, d, e) if small else Price(t, b, ranges, d, e)


def runs(slots):
    """Maximal runs of occupied slots, not positions rounded to a cut."""
    start = None
    for x in slots:
        if start is None:
            start = x
        elif x != end:
            yield start, end
            start = x
        end = x+1
    if start is not None:
        yield start, end


def cuts(slots, occupied, padded, step, compress):
    """Keep both sides of every run boundary, including the table edges."""
    if not compress:
        xs = range(0, padded+1, step)
    else:
        edges = {0, padded}
        for a, b in occupied:
            edges.update((a, b))
        xs = sorted({x for edge in edges
                     for x in range(max(0, edge-7), min(padded, edge+7)+1)
                     if x % step == 0})
    return [(x, bisect_left(slots, x)) for x in xs]


def covers(occupied, step):
    """Number of blocks in the shortest one- and two-range complete covers.

    Report the second only when its total length beats the first. In that
    case the rounded pieces fit disjointly without any placement search.
    """
    if not occupied:
        return 0, None
    lo = occupied[0][0]//step*step
    hi = (occupied[-1][1]+step-1)//step*step
    one = (hi-lo+7)//8
    best = one
    for (_, end), (start, _) in zip(occupied, occupied[1:]):
        left = (end+step-1)//step*step - lo
        right = hi - start//step*step
        best = min(best, (left+7)//8 + (right+7)//8)
    return one, best if best < one else None


def savings(occupied, step, positive, negative):
    """Maximum sum over <=2 disjoint intervals with no length constraint."""
    one = two = end1 = end2 = prev = pending = 0
    for a, b in occupied:
        start = (a+step-1)//step*step
        end = b//step*step
        # A partially occupied two-slot cell contributes at most zero.
        # Accumulate its occupied count for the gap before the next gain.
        if start >= end:
            pending += b-a
            continue
        gap = (start-prev)*negative - (pending+start-a)*(positive+negative)
        gain = (end-start)*positive
        end2 = max(end2-gap, one) + gain
        two = max(two, end2)
        end1 = max(end1-gap, 0) + gain
        one = max(one, end1)
        prev, pending = end, b-end
    return two


def mixed_bound(occupied, r, step, small):
    """Lower bound on (primary, secondary) for two ranges with E > 0."""
    # A filled slot saves 4-2 bytes or 38-27 quarter-units; an empty
    # one costs 2 bytes or 27 quarter-units. Round up to integral costs.
    b = max(44, (4*r - savings(occupied, step, 2, 2) + 8 + 3)//4*4)
    t = max(141, (38*r - savings(occupied, step, 11, 27) + 88 + 3)//4)
    return (b, t) if small else (t, b)


def overlap_bound(forward, r, small):
    """Drop disjointness, keep 8-slot lengths and the joint E remainder.

    Each of the last four prefix representatives is the best linear score
    for its covered-count residue. Their union may double count slots, so
    E in this relaxation can even be negative. Use the mixed formula with
    a constant charge throughout, including at zero.
    """
    singles = {}
    for _, d, c in forward:
        singles[c % 4] = d, c
    best = None
    for d, c in singles.values():
        for h, w in singles.values():
            e = r-c-w
            b = 16*(d+h) + 4*e + 8
            t = 54*(d+h) + 38*(e//4) + 11*(e % 4) + 22
            key = (b, t) if small else (t, b)
            if best is None or key < best:
                best = key
    return best


def events(points, small):
    """Record improvements to best one-range prefix by covered count mod 4.

    Compare linear scores 16D-4C and 216D-38C. The residual depends only
    on total uncovered count mod 4 and is applied once after the join.
    """
    marks = [[None]*4 for _ in range(8)]
    best = [None]*4
    out = []
    for x, p in points:
        g = x//8
        a, b = 16*g-4*p, 216*g-38*p
        if not small:
            a, b = b, a
        starts = marks[x % 8]
        for prev in starts:
            if prev is None:
                continue
            c = p-prev[3]
            key = (a-prev[0], b-prev[1], g-prev[2], c)
            if best[c % 4] is None or key < best[c % 4]:
                best[c % 4] = key
                out.append((x, key[2], c))
        mark = (a, b, g, p)
        if starts[p % 4] is None or mark > starts[p % 4]:
            starts[p % 4] = mark
    return out


def solve(slots, width, step, small, compress=True):
    """Return one-range, full optimum, full-cover shortcut and search flags.

    Always run the full join including the candidates skipped by the filter.
    Only the objective, number of ranges, total blocks and exceptions are
    compared. Start positions have no effect on the reported quantities.
    """
    r = len(slots)
    padded = (width+7)//8*8
    occupied = list(runs(slots))
    d1, d2 = covers(occupied, step)
    points = cuts(slots, occupied, padded, step, compress)
    forward = events(points, small)
    old = price(0, r, 0, small)
    if d1:
        old = min(old, price(d1, 0, 1, small))
    for _, d, c in forward:
        old = min(old, price(d, r-c, 1, small))
    shortcut = old if d2 is None else min(old, price(d2, 0, 2, small))
    # A tie against the exact two-range cover still needs the full search
    # to distinguish total lengths. Ties with fewer ranges can be skipped.
    search = relaxed = False
    if len(occupied) >= 2 and padded >= 24 and r >= (13 if small else 15):
        lower = mixed_bound(occupied, r, step, small)
        relaxed = lower < shortcut[:2] or (lower == shortcut[:2] and shortcut.ranges == 2)
        if relaxed:
            alt = overlap_bound(forward, r, small)
            search = alt is not None and (alt < shortcut[:2] or
                                           (alt == shortcut[:2] and shortcut.ranges == 2))
    best = shortcut
    backward = events(((padded-x, r-p) for x, p in reversed(points)), small)
    right = [None]*4
    index = 0
    for x, d, c in reversed(forward):
        while index < len(backward) and backward[index][0] <= padded-x:
            _, d2, c2 = backward[index]
            right[c2 % 4] = (d2, c2)
            index += 1
        for state in right:
            if state is not None:
                best = min(best, price(d+state[0], r-c-state[1], 2, small))
    if not search and best != shortcut:
        raise AssertionError(("unsafe filter", width, step, small, slots, best, shortcut))
    return old, best, shortcut, search, relaxed
