"""Independent integer checks for section 7 and the two rounding rules.

The affine RESPONSE argument and the no-double-charge argument in the text
are proofs. This checks the arithmetic they feed, not every dictionary.
"""
from itertools import combinations_with_replacement
from math import comb

# n, k, h, optimum widths, strict (no/free stage constant), rounded (same)
CASES = (
    (28, 0, 0, (9, 9, 9), (1534, 1533), (1024, 768)),
    (32, 0, 0, (10, 10, 11), (4094, 4093), (2560, 2048)),
    (28, 4, 4, (7, 8, 8), (638, 637), (384, 320)),
    (32, 4, 2, (9, 9, 9), (1534, 1533), (1024, 768)),
    (28, 6, 5, (7, 7, 7), (382, 381), (256, 192)),
    (32, 7, 4, (8, 8, 8), (766, 765), (512, 384)),
)


def check(n, k, h, widths, strict, rounded):
    f, t = n - k - 1, 16 - h
    q = min(t, f - t + 1)

    # A local support with j ones can be extended through the other
    # columns and one pivot iff 0 <= t-j <= f-w+1.
    masks = [sum(comb(w, j) for j in range(w+1) if 0 <= t-j <= f-w+1)
             for w in range(f+1)]
    assert all(c == 1 << w for w, c in enumerate(masks[:q+1]))
    assert min(masks[q+1:]) >= (1 << q) > strict[0]+1

    choices = [p for p in combinations_with_replacement(range(q+1), 3)
               if sum(p) == f]
    raw, best = min((sum(masks[w] for w in p), p) for p in choices)
    assert best == widths and (raw-2, raw-3) == strict
    # Full-table construction when p_i may convert negation to NOT.
    # General lower bounds for this case are checked separately in bound.py.
    costs = [sum(1 << (w-1) for w in p) for p in choices if min(p) > 0]
    mixed = [sum(1 << (w-1) for w in p) + (1 << (p[0]-1))
             for p in choices if min(p) > 0]
    assert (min(mixed), min(costs)) == rounded
    print(n, k, h, best, strict, rounded)


if __name__ == "__main__":
    for case in CASES:
        check(*case)
    # Round the group total down once. Complement lookup must correct
    # the parity of that total, including on negative odd totals.
    for total in range(-4096, 4097):
        for selected in (-2048, -1, 0, 1, 2032):
            centered = selected-total//2
            complement = total-selected-total//2
            assert complement == -centered+(total & 1)
            difference = selected-(total+1)//2
            other = total-selected-(total+1)//2
            assert other == (~difference if total & 1 else -difference)
            assert other+(total+1)//2 == total-selected
