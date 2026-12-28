#!/usr/bin/env python3
"""Finite checks for the thirteen-position result. Integer arithmetic only."""
from collections import Counter
from itertools import combinations, combinations_with_replacement, product


def trees():
    # A four-edge tree with each direction used once. Each partial tree
    # lies in a face constant along every unused direction.
    found = {}

    def grow(points, degrees, available):
        if not available:
            mask = sum(1 << x for x in points)
            valid = sum(1 << x for x, v in zip(points, degrees) if v <= 3)
            found[mask] = found.get(mask, 0) | valid
            return
        for d in available:
            for k, x in enumerate(points):
                ds = list(degrees)
                ds[k] += 1
                grow(points + [x ^ d], ds + [1], available - {d})

    for x in range(16):
        grow([x], [0], {1, 2, 4, 8})
    uncovered = [0]*7
    for a in range(1 << 16):
        if a.bit_count() < 10:
            continue
        ok = 0
        for mask, valid in found.items():
            if a & mask == mask:
                ok |= valid
        j = a.bit_count() - 10
        uncovered[j] = max(uncovered[j], (a ^ ok).bit_count())
    assert len(found) == 400 and uncovered == [2, 1, 1, 0, 0, 0, 0]
    print('four-axis trees and maximum uncovered sizes', len(found), uncovered)


def shattered():
    # Rows of V^-1 for the last three triangle steps and one unit step.
    # With the first three independent pivots, the upper part of
    # each full inverse row is -v C for an arbitrary binary 4x3 C.
    best = size = 0
    for bits in product((0, 1), repeat=6):
        rows, i = [], 0
        for k in range(4):
            row = [int(k == j) for j in range(4)]
            for r in rows:
                row = [x-bits[i]*y for x, y in zip(row, r)]
                i += 1
            rows.append(row)
        centre = [sum(col) for col in zip(*rows[:3])]
        for row, base in [(r, 0) for r in rows] + [(centre, 1)]:
            upper = max(abs(base - sum(x*y for x, y in zip(row, b)))
                        for b in product((0, 1), repeat=4))
            a = sorted([upper]*3 + list(map(abs, row)) + [0], reverse=True)
            size = max(size, sum(a))
            for n in range(5):
                best = max(best, 2*((8-n)*sum(a[:n]) + n*sum(a[n:])))
    assert (size, best) == (14, 120)
    print('shattered triple: l1, alternating bound', size, best)


def supports(slopes):
    # If x is in our subset, each linear form has to take one of two
    # consecutive values. Record every pair of intervals covering >=38.
    freq = Counter()
    for x in product((0, 1), repeat=6):
        a, b = (sum(t*u for t, u in zip(x, v)) for v in zip(*slopes))
        freq.update(product((a-1, a), (b-1, b)))
    return {count for count in freq.values() if count >= 38}


def volume(gen):
    # Max of the 3x3 determinant in a sum of symmetric segments.
    pts = {(0, 0, 0)}
    for a, b, c in gen:
        pts = {(x+s*a, y+s*b, z+s*c) for x, y, z in pts for s in (-1, 1)}
    pts = {p for p in pts if p > (0, 0, 0)}
    top = 0
    for (a, b, c), (d, e, f) in combinations(pts, 2):
        r, s, t = b*f-c*e, c*d-a*f, a*e-b*d
        top = max(top, sum(abs(x*r+y*s+z*t) for x, y, z in gen))
    return top

def graph():
    zero, horiz, vert, pos, neg = directions = ((0, 0), (1, 0), (0, 1), (1, 1), (1, -1))
    counts = Counter()
    caps = Counter()
    seen = set()
    for slopes in combinations_with_replacement(directions, 6):
        if slopes.count(horiz) < slopes.count(vert) or slopes.count(pos) < slopes.count(neg):
            continue
        for size in supports(slopes):
            counts[size] += 1
            weight = [sum(map(abs, col)) for col in zip(*slopes)]
            if size == 64:
                assert max(weight) <= 1
                continue
            # A bit not used by either nontrivial constraint is free.
            assert any(all(not x or k <= 1 for x, k in zip(row, weight)) for row in slopes)
            degree = {40: 4, 48: 5}[size]
            for f in product((-1, 0, 1), repeat=6):
                if sum(map(abs, f)) > degree:
                    continue
                gen = [(r, x, y) for r, (x, y) in zip(f, slopes)]
                # Opposite generators are interchangeable. Sorting
                # reflects permutation of the first six coordinates.
                key = tuple(sorted(max((r, x, y), (-r, -x, -y)) for r, x, y in gen))
                if (size, key) in seen:
                    continue
                seen.add((size, key))
                caps[size] = max(caps[size], volume(key + ((0, 1, 0), (0, 0, 1))))
    print('six-axis graph types', sorted(counts.items()))
    print('star bounds', sorted(caps.items()), 'cases', len(seen))
    assert counts == {40: 11, 48: 8, 64: 4}
    assert len(seen) == 957 and caps == {40: 128, 48: 112}


if __name__ == '__main__':
    trees()
    shattered()
    graph()
