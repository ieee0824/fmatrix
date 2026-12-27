"""Construct gap-free layouts for six signed arms. See docs/SIGNED_SIX.md."""
import argparse
from itertools import combinations, combinations_with_replacement, permutations
from random import Random
from typing import NamedTuple


class Layout(NamedTuple):
    first: int
    pitch: int
    # Both tuples are in the order (-0, +0, -1, +1, -2, +2) of the three bases.
    ids: tuple
    slots: tuple


def guaranteed_total(d):
    """Largest sum through which every sextuple in [0,d]^6 fits without holes."""
    if d < 1:
        raise ValueError("positive displacement bound required")
    if d <= 3:
        return 6*d
    return 20 if d == 6 else 2*d + 6


def _equal_pairs(q, ids):
    for i, j, k, last in combinations(ids, 4):
        if q[i] + q[last] != q[j] + q[k]:
            continue
        x, y = (z for z in ids if z not in (i, j, k, last))
        order = (x, i, last, j, k, y)
        start = 0
        slots = []
        for arm, z in enumerate(order):
            slots.append(tuple(range(start, start + q[z])))
            start += q[z] + int(arm % 2 == 0)
        return Layout(q[x], q[i] + q[last] + 1, order, tuple(slots))
    return None


def _side(q, ids, d, p, inside):
    """Local coordinates of one side, viewed from its outermost base at zero."""
    x, y, z = ids  # descending by length
    outside = q[x] + q[y] + q[z] - inside
    if not q[x] <= outside <= d:
        return None
    # Reserve inside positions from the near gap first, then the far one.
    gaps = tuple(range(1, p)) + tuple(range(p + 1, 2*p))
    rest = tuple(range(q[x] - outside, 0)) + gaps[:inside]
    middle, far = (y, z) if inside < p else (z, y)
    cells = (tuple(range(-outside, q[x] - outside)),
             rest[:q[middle]], rest[q[middle]:])
    # Also check the cases 3p > d used by the finite part of the proof.
    for i, positions in enumerate(cells):
        if positions and (positions[0] < i*p-d or positions[-1] >= i*p):
            return None
    return outside, (x, middle, far), cells


def _combine(left, right, p):
    first = left[0]
    order, slots = [], []
    for i in range(3):
        order.extend((left[1][i], right[1][2-i]))
        slots.append(tuple(first + x for x in left[2][i]))
        slots.append(tuple(first + 2*p - x for x in reversed(right[2][2-i])))
    return Layout(first, p, tuple(order), tuple(slots))


def _small_search(q, d):
    """Finite fallback for d <= 6. Try the intervals in increasing deadline order."""
    width = 3 + sum(q)
    for p in range(1, (width-1)//2 + 1):
        for first in range(width - 2*p):
            bases = (first, first+p, first+2*p)
            spans = [(lo, hi) for b in bases for lo, hi in ((b-d, b-1), (b+1, b+d))]
            by_end = sorted(range(6), key=lambda i: spans[i][1])
            unused = [x for x in range(width) if x not in bases]
            for ids in permutations(range(6)):
                free = unused.copy()
                slots = [()] * 6
                for i in by_end:
                    lo, hi = spans[i]
                    need = q[ids[i]]
                    take = tuple(x for x in free if lo <= x <= hi)[:need]
                    if len(take) != need:
                        break
                    slots[i] = take
                    for x in take:
                        free.remove(x)
                else:
                    return Layout(first, p, ids, tuple(slots))
    return None


def place_six(q, d):
    """Return a witness in the guaranteed range. Larger sums are not classified."""
    if len(q) != 6 or min(q) < 0 or max(q) > d or sum(q) > guaranteed_total(d):
        raise ValueError("expected six lengths in the guaranteed range")
    ids = sorted(range(6), key=q.__getitem__)
    layout = _equal_pairs(q, ids)
    if layout is not None:
        return layout
    left = (ids[5], ids[2], ids[0])
    right = (ids[4], ids[3], ids[1])
    u, v = (sum(q[i] for i in side) for side in (left, right))
    a, b = max(0, u-d), max(0, v-d)
    start = 1 + (a+b+1)//2
    # For d >= 18 only the minimum pitch and the two roundings can be needed.
    stop = start if d >= 18 else d
    for p in range(start, stop+1):
        for i in range(a, 2*(p-1)-b+1):
            j = 2*(p-1)-i
            minus = _side(q, left, d, p, i)
            plus = _side(q, right, d, p, j)
            if minus is not None and plus is not None:
                return _combine(minus, plus, p)
    if d <= 6:
        layout = _small_search(q, d)
        if layout is not None:
            return layout
    raise AssertionError(("construction failed", q, d))


def verify(q, d, layout):
    """Check the original displacement and occupancy requirements directly."""
    first, p, ids, slots = layout
    if p < 1 or sorted(ids) != list(range(6)) or len(slots) != 6:
        raise AssertionError(("invalid order", q, d, layout))
    used = {first, first+p, first+2*p}
    for i, positions in enumerate(slots):
        base = first + (i//2)*p
        sign = 1 if i % 2 else -1
        if len(positions) != q[ids[i]]:
            raise AssertionError(("arm length", q, d, layout))
        for x in positions:
            if x in used or not 1 <= sign*(x-base) <= d:
                raise AssertionError(("overlap or displacement", q, d, layout))
            used.add(x)
    if used != set(range(3+sum(q))):
        raise AssertionError(("occupied addresses", q, d, layout))


def check():
    small = 0
    for d in range(1, 18):
        limit = guaranteed_total(d)
        for q in combinations_with_replacement(range(d+1), 6):
            if sum(q) <= limit:
                verify(q, d, place_six(q, d))
                small += 1

    # Independently exclude the three small obstructions by interval assignment.
    for d, q in ((4, (0, 1, 2, 4, 4, 4)), (5, (0, 2, 3, 4, 4, 4)),
                 (6, (0, 1, 2, 6, 6, 6))):
        if sum(q) != guaranteed_total(d)+1 or _small_search(q, d) is not None:
            raise AssertionError(("small obstruction", q, d))

    rng = Random(20261229)
    random_count = 0
    for d in (18, 19, 20, 31, 32, 255):
        for trial in range(60):
            limit = guaranteed_total(d)
            total = limit if trial % 2 else rng.randrange(limit+1)
            q = []
            for remaining in reversed(range(6)):
                q.append(rng.randint(max(0, total-remaining*d), min(total, d)))
                total -= q[-1]
            rng.shuffle(q)
            verify(q, d, place_six(q, d))
            random_count += 1
    print(f"verified {small} multisets, 3 obstructions and {random_count} random cases")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true", required=True)
    cli.parse_args()
    check()
