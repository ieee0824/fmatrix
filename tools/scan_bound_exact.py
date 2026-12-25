"""Construct both sharp distinct-incidence witnesses at degree cap 65,534."""
from fractions import Fraction

from armprobe.factor_oracle import classify
from armprobe.report import require
from armprobe.rightmost import columns
from scan_bound_witness import optimal, references


H, L = 32642, 255
HIGH, LOW = 2*H-2, 2*L-2
COMMON = HIGH+LOW-65536


def matrix():
    """Alternate 16 large five-row valleys and 15 small three-row valleys."""
    k = 2*HIGH
    cols = [columns(j)[0] for j in range(HIGH)]
    high, low = bytearray(k), bytearray(k)
    for j, col in enumerate(cols):
        high[col] = 1
        if j < LOW:
            # The dedicated low classes occupy high slots at disjoint rows.
            low[col] = 1 if j < COMMON else 2

    a = bytearray()
    for bit in range(16):
        # The middle rows next to each large center encode complementary
        # 16-bit labels on each of the H-1 pairs. The top label bit is 0.
        near = bytearray(k)
        for j in range(H-1):
            near[cols[2*j+((j >> bit) & 1)]] = 1
        center = near.copy()
        center[cols[0]] = 0
        a.extend(high+near+center+near+high)
        if bit == 15:
            break

        # Nonzero labels 1..253 and their complements distinguish the
        # first 253 pairs. One extra row separates the two unused slots.
        if bit == 9:
            chosen = [2*j for j in range(L-3)] + [2*(L-2)]
        else:
            chosen = [2*j+(((j+1) >> bit) & 1) for j in range(L-2)]
        center = bytearray(k)
        for j in chosen:
            center[cols[j]] = low[cols[j]]
        a.extend(low+center+low)
    return a, len(a)//k, k


def check():
    a, m, k = matrix()
    require((m, k) == (125, 130564) and k % 4 == 0 and k <= 131068, "input shape")
    rows = references(a, m, k)
    require(max(r.bit_count() for r in rows) == HIGH, "degree cap")
    classes = (rows[0] | rows[5]).bit_count()
    require(classes == 65536, "unexpected union of the two endpoint sets")
    # Permit all cuts, including intervals crossing the two kinds of valley.
    endpoint, free = optimal(rows), optimal(rows, 0)
    premium = 16*H+15*L
    overhead = 16*9+15*3
    require(free == 3*premium+overhead and endpoint == free+premium, "scan costs")
    ratio = Fraction(endpoint, free)
    require(ratio == Fraction(2104577, 1578480), "unexpected ratio")
    print("m k classes references endpoint_words free_words ratio")
    print(m, k, classes, sum(x.bit_count() for x in rows), endpoint, free, ratio)


def check_surcharge():
    # Use each nonconstant 16-bit signature once. Each bit selects 32767
    # slots. The center omits the slot whose signature has only that bit.
    width = 65534
    k = 2*width
    cols = [columns(j)[0] for j in range(width)]
    end = bytearray(k)
    for j in cols:
        end[j] = 1
    a = bytearray()
    for bit in range(16):
        if bit:
            a.extend(bytearray(k))
        near = bytearray(k)
        for label, j in enumerate(cols, start=1):
            if label & (1 << bit):
                near[j] = 1
        center = near.copy()
        center[cols[(1 << bit)-1]] = 0
        a.extend(end+near+center+near+end)

    # This matrix has two fewer columns of P than the format permits.
    m = len(a)//k
    classes = classify(a, m, k)
    require(m == 95 and len(classes) == width, "changed surcharge witness")
    masks = [bytearray((width+7)//8) for _ in range(m)]
    for j, users in enumerate(classes):
        for i in users:
            masks[i][j//8] |= 1 << (j % 8)
    rows = [int.from_bytes(mask, "little") for mask in masks]
    refs = sum(x.bit_count() for x in rows)
    endpoint = optimal(rows)
    require(refs == 3669888 and endpoint == 2097341, "endpoint cost with empty rows")
    print("m k classes references endpoint_words surcharge unrestricted_words ratio")
    for s in (0, 1, 2, 3, 20, 1000, 32767, 32768, 32769):
        unrestricted = optimal(rows, s)
        require(unrestricted == 1573053+16*min(s, 32768), "surcharge cost")
        print(m, k, len(classes), refs, endpoint, s, unrestricted, Fraction(endpoint, unrestricted))


if __name__ == "__main__":
    check()
    check_surcharge()
