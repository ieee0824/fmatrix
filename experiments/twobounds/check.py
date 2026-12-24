"""Exhaustive interval oracle for validating the cost-only filter."""
import itertools
import random
from bounds import solve


def brute(slots, width, step):
    """Compare all disjoint pairs of legal ranges with direct coverage masks."""
    padded = (width+7)//8*8
    used = sum(1 << x for x in slots)
    candidates = [(0, 0, 0)]
    intervals = []
    for x in range(0, padded, step):
        for y in range(x+8, padded+1, 8):
            mask = ((1 << (y-x))-1) << x
            intervals.append((x, y, mask))
            candidates.append((1, (y-x)//8, mask))
    for (_, y, a), (z, _, b) in itertools.combinations(intervals, 2):
        if y <= z:
            candidates.append((2, (a | b).bit_count()//8, a | b))
    one = [None, None]
    full = [None, None]
    cover = [None, None]
    for k, d, mask in candidates:
        e = (used & ~mask).bit_count()
        b = d*16 + e*4
        groups, tail = divmod(e, 4)
        t = d*54 + 38*groups + 11*tail
        if d and e:
            b += 4
            t += 12
        if k == 2:
            b += 4
            t += 10
        for i, order in enumerate(((t, b), (b, t))):
            key = order+(k, d, e)
            if k < 2 and (one[i] is None or key < one[i]):
                one[i] = key
            if (k < 2 or not e) and (cover[i] is None or key < cover[i]):
                cover[i] = key
            if full[i] is None or key < full[i]:
                full[i] = key
    for i in range(2):
        got = solve(slots, width, step, i)
        if got[:3] != (one[i], full[i], cover[i]):
            raise AssertionError((slots, width, step, i, got, one[i], full[i], cover[i]))


def main():
    rng = random.Random(23095)
    # E=0 beats the sparse form with only 13 slots. The mixed minima
    # R=15 (loops) and R=13 (bytes) are attained, not strict cutoffs.
    cases = [
        ((*range(6), *range(16, 23)), False, (118, 36, 2, 2, 0), False),
        ((*range(7), *range(16, 23), 32), False, (141, 44, 2, 2, 1), True),
        ((*range(6), *range(16, 22), 32), True, (44, 141, 2, 2, 1), True),
    ]
    for slots, small, expected, search in cases:
        got = solve(slots, slots[-1]+1, 2, small)
        if got[1] != expected or got[3] != search:
            raise AssertionError((slots, got, expected))
    checked = 0
    # Each symbol expands to two adjacent slots of equal occupancy. This
    # includes masks with separated intervals and non-8-aligned gaps.
    for width in (24, 32):
        for bits in range(1 << (width//2)):
            slots = tuple(x for x in range(width) if bits >> (x//2) & 1)
            for step in (1, 2):
                brute(slots, width, step)
                checked += 2
    for width in (1, 8, 16, 17, 23, 24, 27, 32, 39, 48, 55, 64):
        for _ in range(100):
            p = rng.random()
            slots = tuple(x for x in range(width) if rng.random() < p)
            for step in (1, 2):
                brute(slots, width, step)
                checked += 2
    print(f"Brute force: {checked} comparisons")
    count = 0
    for width in (65, 128, 4095, 4096):
        for _ in range(12):
            edges = sorted(rng.sample(range(width+1), rng.randrange(1, 8)*2))
            slots = tuple(x for a, b in zip(edges[::2], edges[1::2]) for x in range(a, b))
            for step in (1, 2):
                for small in (False, True):
                    if solve(slots, width, step, small) != solve(slots, width, step, small, False):
                        raise AssertionError((width, step, small, edges))
                    count += 1
    print(f"All cuts vs run edges: {count} comparisons")


if __name__ == "__main__":
    main()
