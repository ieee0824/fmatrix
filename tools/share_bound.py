"""Exact Share4 cost checks, independent of the Go packer and its search."""

import argparse
from collections import Counter
from functools import lru_cache
from itertools import combinations, permutations


WEIGHTS = ((1, 0), (0, 1), (7, 2))


def local(f, t):
    """Return (capacity, traffic) for each objective. Break ties by going direct."""
    direct = f * t, 3 * f * t
    shared = t + 5 + f, 3 * t + 5 + 5 * f
    return tuple(
        shared if a * shared[0] + b * shared[1] < a * direct[0] + b * direct[1] else direct
        for a, b in WEIGHTS
    )


def check_classes():
    for t in range(1, 257):
        for f in range(1, 513):
            z = f * t
            (cc, ac), (ca, aa), (ch, ah) = local(f, t)
            assert 6 * ac <= 7 * aa and 9 * ca <= 11 * cc
            assert 7 * aa >= 18 * cc and 13 * aa >= 33 * ca
            assert 7 * ah >= 18 * ch and 11 * (7 * ch + 2 * ah) <= 52 * aa
            for c, a in ((cc, ac), (ca, aa), (ch, ah)):
                assert a < 5 * c and 7 * a <= 11 * c + 12 * z
            for width in (max(7, t), 256):
                assert (13 * width - 12) * aa >= (33 * width - 60) * ca + 32 * z
                for c, a in ((cc, aa), (ch, ah)):
                    assert (7 * width - 7) * a >= (18 * width - 35) * c + 17 * z
    assert local(2, 7)[:2] == ((14, 42), (14, 36))
    assert local(11, 2)[:2] == ((18, 66), (22, 66))


def rows(blocks):
    """Return two lists of binary supports, with multiplicities h and 3."""
    patterns = [(1 << i) | (1 << j) for i, j in combinations(range(6), 2)]
    repeat = sum(1 << (6 * i) for i in range(blocks))
    persistent = [x * repeat for x in patterns]
    adjacent = [
        (x | (y << 6)) << (6 * i)
        for i in range(blocks - 1)
        for x, y in permutations(patterns, 2)
    ]
    return persistent, adjacent


def profiles(blocks):
    """Count nonempty supports anew, without incremental class updates."""
    k = 6 * blocks
    persistent, adjacent = rows(blocks)

    @lru_cache(None)
    def interval(i, j):
        mask = (1 << j) - (1 << i)
        left = Counter(row & mask for row in persistent)
        right = Counter(row & mask for row in adjacent)
        counts = Counter(
            (x.bit_count(), left[x], right[x]) for x in left.keys() | right.keys() if x
        )
        return tuple(sorted(counts.items()))

    table = {}
    for j in range(1, k + 1):
        for i in range(j):
            # The optional 252-column example has translation symmetry if
            # both neighboring blocks exist. The 96-column check uses no cache
            # equivalence, even for translations of identical intervals.
            shift = 0
            if blocks > 16 and 6 <= i and j <= k - 6:
                shift = 6 * (i // 6 - 1)
            table[i, j] = interval(i - shift, j - shift)
    return table


def optimize(table, blocks, h):
    @lru_cache(None)
    def interval_cost(profile):
        pairs = [[0, 0] for _ in WEIGHTS]
        for (t, persistent, adjacent), count in profile:
            for pair, (c, a) in zip(pairs, local(h * persistent + 3 * adjacent, t)):
                pair[0] += count * c
                pair[1] += count * a
        return pairs

    result = []
    for mode, (wc, wa) in enumerate(WEIGHTS):
        # Track multiplicity so that a ratio cannot depend on an arbitrary
        # choice among optimal cuts. All reported final optima are unique.
        prefix = [(0, 0, 0, 1, ())]
        for j in range(1, 6 * blocks + 1):
            best = None
            for i in range(j):
                _, c, a, mult, widths = prefix[i]
                dc, da = interval_cost(table[i, j])[mode]
                c, a = c + dc, a + da
                score = wc * c + wa * a
                if best is None or score < best[0]:
                    best = score, c, a, mult, widths + (j - i,)
                elif score == best[0]:
                    best = score, c, a, mult + best[3], widths + (j - i,)
            prefix.append(best)
        _, c, a, mult, widths = prefix[-1]
        assert mult == 1, (blocks, h, mode, mult)
        result.append((c, a, widths))
    return result


def check_examples(blocks):
    table = profiles(blocks)
    # Each tuple contains the three independently optimized (C,A) pairs.
    expected = {
        (16, 10): ((22980, 109140), (38505, 103065), (23150, 108410)),
        (16, 32): ((28260, 135540), (38835, 104715), (28430, 134370)),
        (16, 37): ((29460, 141540), (38910, 105090), (38910, 105090)),
        (16, 78): ((39300, 190740), (39525, 108165), (39525, 108165)),
        (42, 10): ((62370, 296730), (104805, 280125), (62540, 296000)),
        (42, 78): ((105210, 510930), (105825, 285225), (105825, 285225)),
    }
    for (n, h), want in expected.items():
        if n != blocks:
            continue
        plans = optimize(table, blocks, h)
        assert tuple(p[:2] for p in plans) == want, plans
        (cc, ac, pc), (ca, aa, pa), (ch, ah, ph) = plans
        assert pc == (6,) * blocks and pa == (6 * blocks,)
        assert ph == (pa if h >= 37 else (5, 7) + (6,) * (blocks - 4) + (7, 5))
        print(f"k={6*blocks} h={h}  (C,A)={want}  "
              f"A_C/A*={ac/aa:.6f} C_A/C*={ca/cc:.6f} "
              f"C_H/C*={ch/cc:.6f} A_H/A*={ah/aa:.6f}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--extended", action="store_true", help="also check 252 columns")
    args = parser.parse_args()
    if not __debug__:
        parser.error("the checks require Python assertions")
    check_classes()
    check_examples(16)
    if args.extended:
        check_examples(42)
