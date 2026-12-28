"""Short obstructions to five low-byte projections of a ternary quintuple.

Independent finite checks for docs/TRIT_PARITY.md.  All grid coordinates
are unsigned representatives.  Add 128 to signed biases when converting.
Only integer arithmetic and exact fractions are used.
"""

from collections import Counter, defaultdict
from fractions import Fraction
from itertools import combinations, product
from math import gcd


def require(test, where):
    if not test:
        raise ValueError(where)


def coefficients(p=(), sums=1):
    """Bit t of sums marks one attained ternary sum (digits 0,1,2)."""
    if len(p) == 5:
        require(sums.bit_count() == 243 and sums.bit_length() <= 255, p)
        yield p
        return
    n = 5 - len(p)
    hi = (127 - sum(p) - n * (n - 1) // 2) // n
    for x in range(p[-1] + 1 if p else 1, hi + 1):
        u = sums | sums << x | sums << (2 * x)
        if u.bit_count() == 3 * sums.bit_count():
            yield from coefficients(p + (x,), u)


def slope_check():
    groups = Counter()
    multipliers = defaultdict(set)
    for p in coefficients():
        i = 2 if p[3] == 27 else 1
        require(p[3] in (27, 28, 29) and p[i:i+2] == ((9, 27) if i == 2 else (3, 9)), p)
        groups[i] += 1
        for m in range(256):
            v = tuple((m * x + 128) % 256 - 128 for x in p)
            if sum(map(abs, v)) <= 127:
                require(3 * v[i] == v[i+1], (p, m, v))
                multipliers[i].add(min(m, 256 - m))
    require(groups == {2: 20, 1: 5}, groups)
    require(multipliers == {2: {0, 1, 3, 57, 85}, 1: {0, 1, 3, 9}}, multipliers)
    return [(i + 1, i + 2, groups[i], sorted(multipliers[i])) for i in (2, 1)]


def corner_check():
    """All nontrivial cuts of the 4-cube, modulo swapping the two parts."""
    v = [sum(t * 3**i for i, t in enumerate(a))
         for a in product(range(2), repeat=4)]
    full = sum(1 << x for x in v)
    least = 81
    for mask in range(1, (1 << 16) - 1, 2):
        a = [x for i, x in enumerate(v) if mask >> i & 1]
        b = full ^ sum(1 << x for x in a)
        ab = 0
        for x in a:
            ab |= b << x
        least = min(least, ab.bit_count())
    require(least == 15 and 243 + least > 256, least)
    return least


def direction_check():
    """Check the matching bound, both face templates, and diameter two."""
    unmatched = 243 - 2 * (243 - 128)
    require(3**(5 - 2) > unmatched, unmatched)
    # Fix any one vertex at the origin by XOR. All others have weight <= 2.
    ball = [v for v in range(1, 32) if v.bit_count() <= 2]

    def extend(rest):
        yield 1
        for i, v in enumerate(rest):
            nxt = [w for w in rest[i+1:] if (v ^ w).bit_count() <= 2]
            for size in extend(nxt):
                yield size + 1

    diameter = max(extend(ball))
    require(diameter == 6, diameter)
    # Fix the other three coordinates. Sum of coefficients zero cancels them.
    square = list(product((-1, 1), repeat=2))
    for n in (3, 4):
        for face in combinations(square, n):
            for s in product((-1, 0, 1), repeat=2):
                require(any(sum(c) == 0 and sum(t != 0 for t in c) <= 6 - n
                            and all(sum(x * v[j] for x, v in zip(c, face)) == 2 * s[j]
                                    for j in range(2))
                            for c in product(range(-2, 3), repeat=n)), (face, s))
    return unmatched, diameter


def lift_check():
    """Exhaust the possible high bits with zero or one fixed lift."""
    frequency = {}
    for e in (None, 0, 1):
        counts = []
        for t in (-1, 0, 1):
            twice = [t + a + b - c - d for a, b, c, d in product(range(2), repeat=4)
                     if (a == e or e is None) and (t + a + b - c - d) % 2 == 0]
            require(set(twice) <= {-2, 0, 2}, twice)
            require(len(twice) == (8 if e is None else 4), twice)
            counts.append(sum(x != 0 for x in twice))
        frequency[e] = counts
    require(frequency == {None: [4, 2, 4], 0: [3, 1, 1], 1: [1, 1, 3]}, frequency)
    # g is the low residue of the fixed point. The low parts c,d are
    # independent before restricting to the fully paired symbols.
    sums = Counter(c + d for c, d in product(range(128), repeat=2))
    worst = 0
    for g in range(128):
        hist = Counter()
        for cd, multiplicity in sums.items():
            b = (cd - g) % 128
            t = (g + b - cd) // 128
            hist[t] += multiplicity
        require(hist[1] == g * (g + 1) // 2, (g, hist))
        require(hist[-1] == (127 - g) * (128 - g) // 2, (g, hist))
        worst = max(worst, hist[1], hist[-1])
    pairs = 115 * (2 * 115 - 128)
    upper = 5 * (Fraction(1, 4) + Fraction(worst, 2 * pairs))
    require(worst == 8128 and upper == Fraction(13993, 4692) < 3, upper)
    return frequency, worst, upper


def sub(a, b):
    return tuple(x - y for x, y in zip(a, b))


def linear_test(points, extra=None):
    """An upper bound on the dimension of real-valued functions preserving sums.

    One bit per symbol represents a mod-2 equation. Nine bits per coordinate
    in the sum key prevent integer carries between adjacent byte fields.
    If supplied, extra is separately tested as an integer-valued solution.
    """
    seen, pivots = {}, {}
    keys = [sum(x << (9 * i) for i, x in enumerate(p)) for p in points]
    for i, x in enumerate(keys):
        for j in range(i + 1):
            key = x + keys[j]
            pair = (1 << i) ^ (1 << j)
            val = extra[i] + extra[j] if extra is not None else 0
            if key not in seen:
                seen[key] = pair, val
                continue
            prev, old = seen[key]
            require(val == old, (i, j, "not an integer solution"))
            row = pair ^ prev
            while row:
                pos = row.bit_length()
                if pos not in pivots:
                    pivots[pos] = row
                    break
                row ^= pivots[pos]
    return len(keys) - len(pivots)


def trim(weights):
    """Maximum decrease of a ternary sum's width after deleting 13 points."""
    small = [0]
    for x in weights:
        small = sorted(y + z for y in small for z in (0, x, 2 * x))[:14]
    return max(a + b for a, b in zip(small, reversed(small)))


def partial_codes(p=(), sums=1):
    """Necessary conditions when 230 of the 243 trits have affine projections."""
    remaining = 5 - len(p)
    # Prefix sums are still attained when all suffix digits are zero.
    bound = (255 + trim(p)) // 2 if len(p) >= 3 else 5 * 127
    if not remaining:
        if sum(p) <= bound:
            yield p
        return
    hi = (bound - sum(p) - remaining * (remaining - 1) // 2) // remaining
    for x in range(p[-1] + 1 if p else 1, min(127, hi) + 1):
        mask = sums | sums << x | sums << (2 * x)
        mask = (mask & ((1 << 256) - 1)) | (mask >> 256)
        if mask.bit_count() * 3**(remaining - 1) >= 230:
            yield from partial_codes(p + (x,), mask)


def partial_rows(p):
    # m=0 never helps separate projected differences. Reversing a row's
    # sign does not affect widths or proportionality. m=128 has a -128.
    for m in range(1, 128):
        row = tuple((m * z + 128) % 256 - 128 for z in p)
        a = tuple(map(abs, row))
        if max(a) <= 127 and (sum(a) <= 127 or 2 * sum(a) - trim(a) <= 255):
            yield row


def proportional(rows):
    """Find a collision witnessed by at most two edges, weights 1, 2 or 3."""
    seen = {}
    for d in product((-1, 0, 1), repeat=5):
        if next((x for x in d if x), 0) != 1:
            continue
        y = tuple(sum(a * b for a, b in zip(r, d)) for r in rows)
        scale = gcd(*y)
        if not scale:
            return True
        if next(x for x in y if x) < 0:
            scale = -scale
        key = tuple(x // scale for x in y)
        for prev in seen.get(key, ()):
            if max(abs(prev), abs(scale)) // gcd(prev, scale) <= 3:
                # Different normalized ternary directions are never parallel.
                return True
        seen.setdefault(key, []).append(scale)
    return False


def deletable(rows):
    """Can <=13 deletions remove all first-axis and width conflicts?"""
    points = [tuple(sum(a * b for a, b in zip(r, x)) for r in rows)
              for x in product(range(3), repeat=5)]
    adj = [0] * len(points)
    for i, p in enumerate(points):
        for j in range(i):
            q = points[j]
            if (p[0] - q[0]) % 256 == 0 or any(abs(a - b) > 255 for a, b in zip(p, q)):
                adj[i] |= 1 << j
                adj[j] |= 1 << i

    def cover(active, budget):
        if budget < 0:
            return False
        degree, i = max(((active & g).bit_count(), i) for i, g in enumerate(adj)
                        if active >> i & 1)
        if degree == 0:
            return True
        return (cover(active ^ (1 << i), budget - 1)
                or cover(active & ~adj[i], budget - degree))

    return cover((1 << len(points)) - 1, 13)


def partial_check():
    counts = Counter()
    for p in partial_codes():
        rows = list(partial_rows(p))
        require(rows[0] == p, p)
        if any(p[j] // gcd(p[i], p[j]) <= 3 and all(r[i] * p[j] == r[j] * p[i] for r in rows)
               for i, j in combinations(range(5), 2)):
            counts["axes"] += 1
        elif proportional(rows):
            counts["directions"] += 1
        else:
            require(len(rows) == 5, p)
            for i in range(1, 5):
                require(proportional(rows[:i] + rows[i+1:]), (p, i))
            require(not deletable(rows), p)
            counts["cover"] += 1
    require(counts == {"axes": 934, "directions": 204, "cover": 11}, counts)
    return dict(counts)


def independent_columns(rows):
    """Exact rank lower bound using a nonzero minor mod 257."""
    basis = {}
    for row in rows:
        for i in range(len(row)):
            a = row[i] % 257
            if a == 0:
                continue
            if i not in basis:
                basis[i] = tuple(x * pow(a, -1, 257) % 257 for x in row)
                break
            row = tuple((x - a * y) % 257 for x, y in zip(row, basis[i]))
    return len(basis)


def geometry(m, bias, holes):
    """Check sufficient obstructions without knowing the trit assignment.

    A returned None for a test means that test gives no certificate.
    Per-coordinate input is (m*q + bias) % 256, unsigned.
    """
    require(len(m) == len(bias) == 5, "shape")
    used = set(range(256)) - set(holes)
    require(len(used) == 243, "need 243 codes")
    full = [tuple((a * q + b) % 256 for a, b in zip(m, bias)) for q in range(256)]
    axis = next((j for j in range(5) if m[j] % 2), None)
    if axis is None:
        return {"half": 1}
    # Re-index the grid by one odd coordinate, with identity slope there.
    inv = pow(m[axis], -1, 256)
    slope = [x * inv % 256 for x in m]
    offset = [(b - a * bias[axis]) % 256 for a, b in zip(slope, bias)]
    classes = defaultdict(list)
    for q in used:
        f = full[q]
        p = f[axis]
        label = (p % 2,) + tuple(((a * p + b) // 256) % 2
                                  for j, (a, b) in enumerate(zip(slope, offset)) if j != axis)
        classes[label].append(f)
    pairs = [sub(full[q+128], full[q]) for q in range(128) if {q, q+128} <= used]
    dirs = {tuple((x if d[axis] > 0 else -x) // 128 for x in d) for d in pairs}
    require(len(pairs) >= 115 and all(abs(t) <= 1 for d in dirs for t in d), pairs)
    observed = {full[q] for q in used}
    grid = set(full)
    diffs = {sub(a, b) for a in observed for b in observed}
    reachable = observed | {p for p in grid - observed
                            if any(sub(p, q) in diffs for q in observed)}
    edges = []
    good = set()
    for group in classes.values():
        for a, b in combinations(group, 2):
            mid = tuple((x + y) // 2 for x, y in zip(a, b))
            require(mid in grid and sub(a, mid) == sub(mid, b), (a, b, mid))
            short = sub(a, mid) in diffs
            if short:
                good.add(mid)
            edges.append((a, b, mid, short))

    def components(limit):
        root = {p: p for p in observed}

        def find(p):
            while root[p] != p:
                p = root[p]
            return p

        for x, y, mid, short in edges:
            if short or (limit >= 2 and mid in good) or (limit >= 3 and mid in reachable):
                root[find(x)] = find(y)
        sizes = Counter(find(p) for p in observed)
        return len(sizes), sum(v % 2 for v in sizes.values())

    (n0, _), (n2, odd), (n3, _) = (components(k) for k in (1, 2, 3))
    w = len(dirs)
    half = 2 if w <= 2 else None
    if all(x % 2 for x in m) and w >= 9:
        half = 4 if w >= 13 else 5
    return dict(half=half, directions=w, classes=len(classes), components=(n0, n2, n3),
                odd=odd, nullity=linear_test(sorted(observed)),
                parity=2 if n2 == len(classes) else 3 if n3 == len(classes) else None,
                mod3=len({tuple(x % 3 for x in p) for p in observed}))


def examples():
    # Even, one odd, and two odd. These tests require no label information.
    b = (0,) * 5
    for i in (0, 1, 2):
        m = tuple(2 * j + int(j < i) for j in range(5))
        z = geometry(m, b, range(13))
        require(z["half"] == (1 if i == 0 else 2), (m, z))
    perfect = geometry((1, 3, 9, 27, 81), b,
                       (0, 19, 38, 57, 76, 98, 117, 136, 155, 177, 196, 215, 234))
    require(perfect["mod3"] == 243 and perfect["parity"] == 2, perfect)
    # A missing midpoint can obstruct the K=2 graph even with 243 symbols.
    m = (117, 119, 121, 101, 113)
    bias = (10, 3, 7, 21, 16)
    holes = {1, 4, 6, 8, 10, 125, 127, 130, 132, 248, 250, 252, 254}
    split = geometry(m, bias, holes)
    require(split["components"] == (33, 32, 32) and split["parity"] == 2, split)
    f = [tuple((a * q + c) % 256 for a, c in zip(m, bias)) for q in range(256)]
    require(sub(f[2], f[1]) == sub(f[1], f[0]) == m, "gap")
    require(sub(f[5], f[3]) == sub(f[3], f[1]) == sub(f[1], f[255]), "repair")
    require(not holes.intersection({0, 2, 3, 5, 255}), "used")
    require(all({q, (q + 1) % 256} & holes for q in range(256)
                if sub(f[(q + 1) % 256], f[q]) == m), "half gap absent")
    # Even the equal-midpoint shortcut has a limit. In this case both
    # component arithmetic and the linear test still rule out K=2.
    m = (1, 123, 115, 106, 124)
    bias = (1, 5, 7, 22, 2)
    holes = {1, 3, 6, 10, 25, 32, 34, 50, 65, 68, 223, 232, 252}
    cut = geometry(m, bias, holes)
    require(cut["components"] == (33, 33, 32) and cut["odd"] == 15, cut)
    require(cut["odd"] > 1 + 2 * (cut["components"][1] - 32), cut)
    require(all(g["nullity"] == 6 for g in (perfect, split, cut)), "nullity")
    f = [tuple((a * q + c) % 256 for a, c in zip(m, bias)) for q in range(256)]
    require(sub(f[1], f[4]) == sub(f[5], f[8]), "three selected points")
    # Nullity 7 really occurs even over Q. A seventh independent solution
    # is the indicator of symbol 127, checked on all the integer equations.
    m = (1, 2, 2, 1, 3)
    bias = (0, 0, 2, 18, 21)
    holes = set(range(114, 127))
    free = geometry(m, bias, holes)
    s = sorted(set(range(256)) - holes)
    points = [tuple((a * q + c) % 256 for a, c in zip(m, bias)) for q in s]
    extra = [int(q == 127) for q in s]
    require(free["nullity"] == linear_test(points, extra) == 7, free)
    require(linear_test([p for p, z in zip(points, extra) if not z]) == 6,
            "delete symbol 127")
    require(independent_columns([(1,) + p + (z,) for p, z in zip(points, extra)]) == 7,
            "independent solutions")
    require(free["parity"] == 2 and free["classes"] == 14, free)
    return perfect, split, cut, free


def main():
    print("corner split minimum", corner_check())
    print("axes, cases, abs multipliers", slope_check())
    print("unmatched bound, diameter-2 maximum", direction_check())
    print("lift counts, exceptional pairs, support bound", lift_check())
    for result in examples():
        print("geometry", result)
    print("230-symbol obstructions", partial_check())


if __name__ == "__main__":
    main()
