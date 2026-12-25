"""Realize packed scan bounds using only distinct nonempty incidence classes."""
from fractions import Fraction

from armprobe.factor_oracle import classify
from armprobe.report import require
from armprobe.rightmost import columns


def matrix(p):
    """Alternating valleys with distinct membership signatures in each pool."""
    require(3 <= p <= 21846, "unsupported premium")
    d, width = p-2, 2*p-2
    common = max(0, 2*width-65536)
    end = set(range(width))
    steps = list(range(255, p, 255)) if p <= 765 else [1]
    k = 2*width
    a = bytearray()
    for bit in range(d.bit_length()+2):
        # In each of d pairs, select according to that bit of 1..d.
        # A leading zero separates a label from any complement. The
        # extra center distinguishes the two previously unused slots.
        if bit <= d.bit_length():
            core = {2*i + (((i+1) >> bit) & 1) for i in range(d)}
        else:
            core = {2*i for i in range(d-1)} | {2*d}
        outside = sorted(end-core)
        arm = [core | set(outside[:r]) for r in steps] + [end]
        for pool in (0, 1):
            for slots in arm[::-1]+[core]+arm:
                row = bytearray(k)
                for u in slots:
                    j, _ = columns(u)
                    row[j] = 2 if pool and u >= common else 1
                a.extend(row)
    return a, len(a)//k, k


def references(a, m, k):
    """Classify the input matrix and transpose the incidence lists to bitsets."""
    classes = classify(a, m, k)
    require(len(classes) == min(k, 65536), "unexpected coalescing")
    rows = [bytearray((len(classes)+7)//8) for _ in range(m)]
    for j, users in enumerate(classes):
        for i in users:
            rows[i][j//8] |= 1 << (j%8)
    return [int.from_bytes(row, "little") for row in rows]


def optimal(rows, surcharge=None):
    """Try every final interval. None requires endpoint starts."""
    d = [x.bit_count() for x in rows]
    edge = [0]
    for a, b in zip(rows, rows[1:]):
        drop, add = (a & ~b).bit_count(), (b & ~a).bit_count()
        wide = max(drop, add) > 255 or drop == add == 255
        edge.append(edge[-1]+drop+add+2*wide)
    costs = [0]
    for i in range(len(rows)):
        best = inside = float("inf")
        for j in range(i, -1, -1):
            if surcharge is not None and j+1 < i:
                inside = min(inside, d[j+1]+surcharge)
            root = min(d[i], d[j], inside)
            best = min(best, costs[j]+2+(i-j+1)+root+edge[i]-edge[j])
        costs.append(best)
    return costs[-1]


def check(p):
    a, m, k = matrix(p)
    rows = references(a, m, k)
    n = 2*((p-2).bit_length()+2)
    base = 3*p+1+2*min((p+254)//255, 4)
    endpoint, free = optimal(rows), optimal(rows, 0)
    require(endpoint == n*(base+p) and free == n*base, "packed witness mismatch")
    for s in (1, p-1, p, p+1):
        require(optimal(rows, s) == n*(base+min(s, p)), "surcharge mismatch")
    refs = sum(x.bit_count() for x in rows)
    print(p, m, k, min(k, 65536), refs, endpoint, free, Fraction(endpoint, free))


if __name__ == "__main__":
    print("p m k classes references endpoint_words free_words ratio")
    for p in (3, 255, 256, 510, 511, 765, 766, 16385, 16386, 21846):
        check(p)
