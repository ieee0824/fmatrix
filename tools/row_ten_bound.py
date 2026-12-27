"""Independent enumeration of the two spill layouts for the high six digits."""
import argparse
from itertools import combinations_with_replacement
from math import comb

from armprobe.report import require
import row_order
from row_quota_bound import ROOT

FOLDER = ROOT/"ten"


def ordered(top, k):
    # The colex order used by the codec. Generate reference tuples without
    # binomial ranking and order by the reversed tuple.
    return sorted(combinations_with_replacement(range(top+1), k), key=lambda t: t[::-1])


def check(shift, flex):
    left = ordered(11, 3)
    right = ordered(24, 2)
    size = 1 << shift
    blocks, count = [], 0
    seen = bytearray(1 << 19)
    for s in range(25):
        l, r = comb(min(s, 11)+3, 3), comb(26-s, 2)
        a, b = (l-1).bit_length(), (r-1).bit_length()
        flip = flex and l << b < r << a
        width = b if flip else a
        start = len(blocks)
        length = (l if flip else r) << width
        pages = (length+size-1)//size
        for j in range(pages):
            blocks.append((s, j, width, flip))
        for x, xyz in enumerate(left[:l]):
            require(xyz[2] <= s, "left order")
            for y, uv in enumerate(right[:r]):
                want = (*xyz, s, 24-uv[1], 24-uv[0])
                require(want[3] <= want[4] <= want[5], "right order")
                z = (x << width | y) if flip else (y << width | x)
                code = (start << shift)+z
                require(code < 1 << 19 and not seen[code], "not injective")
                seen[code] = 1
                mid, off, w, other = blocks[code >> shift]
                rem = (off << shift) | (code & (size-1))
                i, j = divmod(rem, 1 << w)
                if not other:
                    i, j = j, i
                got = (*left[i], mid, 24-right[j][1], 24-right[j][0])
                require(got == want, "bad inverse")
                count += 1
        yield dict(flexible=int(flex), block=size, digit=s, left=l, right=r, shift=width,
                   swap=int(flip), first=start, pages=pages, count=l*r, unused=pages*size-l*r)
    # Independent count by number of high digits at most 11.
    expected = sum(comb(11+k, k)*comb(12+6-k, 6-k) for k in range(3, 7))
    require(count == expected == 358995 and len(blocks) == (126 if flex else 508), "wrong partition")
    require(max(x[1] for x in blocks) < (16 if flex else 64), "metadata block overflow")
    require(max(x[2] for x in blocks) < 16 and len(blocks)*size <= 1 << 19, "metadata range")
    print("flexible", flex, "tuples", count, "blocks", len(blocks), "max local", max(x[1] for x in blocks))


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    row_order.output(FOLDER/"codes.csv", [*check(10, False), *check(12, True)], args.check)
