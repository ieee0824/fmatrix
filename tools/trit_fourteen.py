#!/usr/bin/env python3
"""Small certificates for the 14-position ternary pair bound.

No floating point, no generated tables. For the proof linking the three
certificates to dot products see docs/TRIT_FOURTEEN.md.
"""
from itertools import combinations, combinations_with_replacement, permutations, product


def trees():
    # Count all sets of size 5 in the 3-cube, testing every path and star.
    counts = [0] * 4
    for p in combinations(range(8), 5):
        star = any(all(i ^ j in p for j in (1, 2, 4)) for i in p)
        path = any(i ^ a in p and i ^ a ^ b in p and i ^ 7 in p
                   for i in p for a, b, _ in permutations((1, 2, 4)))
        counts[star + 2 * path] += 1
    assert counts == [0, 8, 24, 24]
    print("no tree / only star / only path / both:", counts)


def star_bound():
    # Three labels relative to the centre. The other triple of unit
    # edges is connected so cannot use only diagonals of both slopes.
    labels = list(product((0, 1), repeat=2))
    axes = [(1, 0), (0, 1), (1, 1), (1, -1)]
    cap = cases = 0
    for head in combinations_with_replacement(labels, 3):
        for tail in combinations_with_replacement(axes, 3):
            if set(tail) == set(axes[2:]):
                continue
            cases += 1
            gen = [(1, x, y) for x, y in head]
            gen += [(0, x, y) for x, y in tail + tuple(axes[:2])]
            pts = {(0, 0, 0)}
            for a, b, c in gen:
                pts = {(x+s*a, y+s*b, z+s*c) for x, y, z in pts for s in (-1, 1)}
            # Keep one representative per opposite pair.
            pts = {p for p in pts if p > (0, 0, 0)}
            for (a, b, c), (d, e, f) in combinations(pts, 2):
                r, s, t = b*f-c*e, c*d-a*f, a*e-b*d
                # Max over the third column is the support function.
                cap = max(cap, sum(abs(x*r+y*s+z*t) for x, y, z in gen))
    assert (cases, cap) == (360, 128)
    print("degree-three families, coefficient bound:", cases, cap)


def triangle_bound():
    # All rows of inverses of unit lower triangular 0-1 matrices of
    # order <= 6 occur as last rows, padded on the left with zeroes.
    best = [0] * 5
    l1 = 0
    for bits in product((0, 1), repeat=15):
        # Solve r T = e6 from the last column to the first.
        r, i = [0]*5 + [1], 0
        for k in reversed(range(5)):
            r[k] = -sum(t*b for t, b in zip(r[k+1:], bits[i:i+5-k]))
            i += 5-k
        v = sorted(map(abs, r), reverse=True)
        l1 = max(l1, sum(v))
        for n in range(5):
            best[n] = max(best[n], 2*((8-n)*sum(v[:n]) + n*sum(v[n:])))
    assert (l1, best) == (13, [0, 86, 116, 118, 104])
    print("triangular l1, alternating bounds:", l1, best)


def gram():
    # G has diagonal 9. Translate the rational eigenvalue bound
    # to an integer bound on the determinant of a binary 8-simplex.
    assert 72*6**2 < 104*5**2
    assert (45+8*6)*(45-6)**8 < 5**9 * (63*256)**2
    # No large pair, or exactly one with value -3.
    assert 65**2 < 17*8**8 // 256**2 < 66**2
    assert 17*8**8 % 256**2 == 0
    assert 12*8**6*(6*15-2*7) < (63*256)**2
    print("binary 8-simplex upper bound: 62")


if __name__ == "__main__":
    assert 37*511**2 < 5**10 <= 38*511**2
    trees()
    star_bound()
    triangle_bound()
    gram()
