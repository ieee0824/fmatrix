"""Check the one-origin bound with distinguished *physical* coefficient slots.

The projected families below are needed only to prune tiny test cases.
All positive construction checks and the final tests of roles use actual
initial/ordinary supports. No solvers, external inputs or timing.
"""
from collections import Counter
from itertools import combinations_with_replacement, product
from math import comb


def require(ok, message):
    if not ok:
        raise ValueError(message)


def bits(mask):
    while mask:
        point = mask & -mask
        yield point
        mask -= point


def avoiding(n):
    """At position x in avoid[d] is a one exactly when x and d are disjoint."""
    size = 1 << n
    return [sum(1 << x for x in range(size) if not x & d) for d in range(size)]


def add(words, options, avoid):
    # x+d equals the union x|d after the disjointness test.
    result = 0
    for d in options:
        result |= (words & avoid[d]) << d
    return result


def generate(ordinary, origins, q, avoid):
    words = 1  # bit zero is the empty set
    for _ in range(q-1):
        words |= add(words, ordinary, avoid)
    return add(words, origins, avoid)


def roles(supports, base):
    """Enumerate the possible roles for a fixed multiset of main supports."""
    options = [(0,1) if h & base != base or h == base else (0,) for h in supports]
    for role in product(*options):
        origins = {0}
        ordinary = set()
        for tag, h in zip(role, supports):
            if tag:
                origins.add(h)
            else:
                ordinary.add(h)
                if not h & base:
                    origins.add(h | base)
        yield ordinary, origins


def tiny():
    n, q = 5, 2
    cols = (1 << n)-1
    avoid = avoiding(n)
    need = sum(1 << y for y in range(1 << n) if y.bit_count() == q+1)
    contained = [sum(1 << y for y in range(1 << n) if y & h == h) & need
                 for h in range(1 << n)]
    counts = Counter()
    for extra in combinations_with_replacement(range(1, cols+1), q+2):
        counts["families"] += 1
        seen = 0
        for h in extra:
            seen |= contained[h]
        if seen != need:
            continue
        counts["no_free_set"] += 1
        primary = tuple(bits(cols)) + extra
        covered = generate(primary, (0, *primary), q, avoid)
        possible = sum(b for b in bits(cols) if not (avoid[b] & ~covered))
        for size in range(1,n+1):
            # The universe was fully enumerated. Relabel the flipped points
            # as the first size columns, preserving all possible supports.
            base = (1 << size)-1
            if base & ~possible:
                continue
            counts["projected"] += 1
            for ordinary, origins in roles(primary, base):
                counts["role_tests"] += 1
                require(generate(ordinary,origins,q,avoid) != avoid[0],
                        (primary, base, ordinary, origins))
    require(counts["families"] == comb(cols+q+1, q+2), "incomplete enumeration")
    return counts


def shapes(q):
    """All star and triangle intersection types, up to relabeling.

    No point is in more than two members. Construct points according to
    their incidence: one of the fixed edges, an isolated membership or
    no membership. Extra points can also repeat a prescribed edge.
    """
    n, g = 2*q+1, q+2
    models = [[(0,j) for j in range(1,r+1)] for r in range(1,g)]
    models.append([(0,1),(1,2),(0,2)])
    for edges in models:
        touched = {i for e in edges for i in e}
        singles = [(i,) for i in range(g)]
        must = list(edges) + [(i,) for i in range(g) if i not in touched]
        options = edges + singles + [()]
        for rest in combinations_with_replacement(options, n-len(must)):
            row = [0]*g
            for col, incidence in enumerate([*must,*rest]):
                for v in incidence:
                    row[v] |= 1 << col
            if sum(mask.bit_count() == 1 for mask in row) <= 2:
                yield tuple(row)


def reduced(q):
    n = 2*q+1
    cols = (1 << n)-1
    avoid = avoiding(n)
    counts = Counter()
    for extra in shapes(q):
        counts["shapes"] += 1
        primary = tuple(bits(cols)) + extra
        covered = generate(primary,(0,*primary),q,avoid)
        possible = sum(b for b in bits(cols) if not (avoid[b] & ~covered))
        if possible:
            counts["nonempty"] += 1
            counts["bases"] += (1 << possible.bit_count())-1
            base = possible
            while base:
                for ordinary, origins in roles(primary,base):
                    counts["role_tests"] += 1
                    require(generate(ordinary,origins,q,avoid) != avoid[0],
                            (primary, base, ordinary, origins))
                base = (base-1) & possible
    return counts


def supports(original):
    mask = original
    while mask:
        yield mask
        mask = (mask-1) & original


def construction(n,q):
    k = min(n,q)
    widths = [(n+i)//k for i in range(k)]
    blocks, p = [], 0
    for length in widths:
        blocks.append(((1 << length)-1) << p)
        p += length
    origins = {0, *supports(blocks[0])}
    ordinary = {d for h in blocks[1:] for d in supports(h)}
    count = 1 + max(n,2*n-q,4*n-5*q)
    require(p == n and len(origins)+len(ordinary) == count, "partition")
    if n <= 7:
        avoid = avoiding(n)
        require(generate(ordinary,origins,q,avoid) == avoid[0], "coverage")
        for b in range(1 << n):
            physical = {(s,0) for s in ordinary}
            physical.update((d & ~b,b & ~d) for d in origins)
            require(len(physical) == count, "physical cost")
    return count


if __name__ == "__main__":
    print("n=5 all extra supports", dict(tiny()))
    print("n=7 after incidence reduction", dict(reduced(3)))
    for n in range(1,8):
        for q in range((n+2)//3,n+2):
            construction(n,q)
    for q in (51,52):
        print("n=128 q",q,"slots",construction(128,q))
