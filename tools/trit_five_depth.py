"""Depth of affine ternary byte projections, with unrestricted fan-out."""
from collections import Counter
from itertools import combinations, product

from trit_carry import linear_codes
from trit_carry_five import affines, check, extend, half, rank, shifts, signed, word


def exceptions(pool):
    """All potentially affine outputs of a halving or right-shift gate."""
    # The pool contains both orientations. Halving a difference therefore
    # needs no separate loop. Equal inputs give a previously available slope.
    out = set()
    for x, y in combinations(pool, 2):
        if all((a+b) % 2 == 0 for a, b in zip(x, y)):
            out.add(tuple((a+b)//2 for a, b in zip(x, y)))
    for u in pool:
        for _, v in shifts(u):
            out.add(v)
    return out


def layers(code):
    """Upper bound with only a depth budget. No bound on gate count."""
    g = frozenset(bytes(m*x & 255 for x in code) for m in range(256))
    first = set(affines(g))
    check(exceptions({code, tuple(-x for x in code), (0,)*5}) <= first, "depth 1")
    stack = [first]
    for depth in range(2, 5):
        add = exceptions(stack[-1])
        stack.append(set(affines(g)) | add)
        if depth < 4:
            for x in add:
                g = extend(g, x)
    return stack


def depth_check():
    counts = Counter()
    for code in linear_codes():
        vals = layers(code)
        counts[tuple(rank(x) for x in vals)] += 1
        if code == (1, 3, 9, 27, 87):
            original_budget(vals)
    check(counts == {(1, 1, 1, 1): 4, (2, 2, 2, 2): 2,
                     (2, 2, 3, 3): 10, (3, 3, 3, 4): 9}, "depth histogram")
    print("ranks at depths 1..4", sorted(counts.items()))


def defect(v):
    """Factor out the 256 multiples of (1,3,9,27,87) at the second coordinate."""
    a, b, c, d, e = v
    check(c == 3*b and d == 9*b, "three middle slopes")
    return bytes(((a-171*b) & 255, (e-29*b) & 255))


def original_budget(vals):
    """The original 87 code needs a fourth non-growing gate for depth five."""
    for layer in vals[:3]:
        for u in layer:
            check(all(rank([u, v]) == 1 for _, v in shifts(u)), "early shift")
    for v in vals[3]:
        check(v[3] == 3*v[2], "fourth slope at depth four")
        check(all(w[3] == 3*w[2] for _, w in shifts(v)), "last shift")
    # With three exceptions in the ancestors of a modular gate at depth 5,
    # every operand of an exception comes from depths <= 3. Admit them all,
    # subject only to the generated subgroup. This is an overestimate.
    pool = {v: defect(v) for v in vals[2]}
    possible = {frozenset([bytes(2)])}
    sizes = [1]
    targets = []
    for b in range(1, 128):
        c, d = signed(3*b), signed(9*b)
        slack = 127-b-abs(c)-abs(d)
        if d != 3*c and slack >= 0:
            targets.append((b, slack))
    check(targets == [(26, 1), (27, 6), (28, 11), (29, 6)], "possible targets")
    for depth in range(4):
        nxt = set()
        for g in possible:
            for u, v in g:
                for b, spare in targets:
                    left, right = signed(171*b+u), signed(29*b+v)
                    check(abs(left)+abs(right) > spare, "independent fifth slope")
            if depth < 3:
                for x in exceptions({u for u, d in pool.items() if d in g}):
                    h = defect(x)
                    if h not in g:
                        nxt.add(extend(g, h))
        possible = nxt
        if depth < 3:
            sizes.append(len(nxt))
    check(sizes == [1, 3, 8, 30], "reachable defect groups")
    print("87: defect groups with 0..3 extensions", sizes)


def middle(p, a, b, tail):
    if tail == 87:
        h = half(p, a)
        r = half(b, -a)
        check(r % 4 == 0, "87 shift")
        l = r >> 2
        g = half(l, h)
        return g, half(a, b)
    h = half(a, b)
    j = half(h, -p)
    check(j % 4 == 0, "84 shift")
    return j >> 2, h


def project(x, tail, fast_c):
    p = sum(a*b for a, b in zip(x, (1, 3, 9, 27, tail), strict=True))
    a, b = signed(-3*p), signed(85*p)
    g, h = middle(p, a, b, tail)
    c = signed(b + (85*(4*g) if fast_c else 83*g))
    d = signed(g+3*a)
    return p, a, b, c, d


def decode(acc, tail, fast_c):
    p, a, b, c, d = acc
    g, h = middle(p, a, b, tail)
    val = (p+3*b, (4*g if fast_c else g)-h-3*c,
           c-(g if fast_c else 0)-3*d, d-g-3*a, a+3*p)
    check(all(v % 256 == 0 for v in val), "numerator")
    return tuple(word(v) >> 8 for v in val)


def verify(tail, fast_c=False):
    codes = set()
    peaks = [0]*5
    mixed = [0]*5
    want = [0]*5
    for index, x in enumerate(product((-1, 0, 1), repeat=5)):
        feat = project(x, tail, fast_c)
        codes.add(feat[0])
        peaks = [max(z, abs(v)) for z, v in zip(peaks, feat)]
        for w in range(-128, 128):
            check(decode(tuple(w*v for v in feat), tail, fast_c) ==
                  tuple(w*v for v in x), "int8")
        for w in (-128, 127):
            for k in (128, 65408, 65535, 65536):
                acc = tuple(word(k*w*v) for v in feat)
                right = tuple(k*w*v for v in x)
                check((decode(acc, tail, fast_c) == right) ==
                      all(-(1 << 23) <= z < (1 << 23) for z in right), "limit")
        weight = (index * 151) % 256 - 128
        for j in range(5):
            mixed[j] += feat[j]*weight
            want[j] += x[j]*weight
    check(len(codes) == 243 and max(peaks) <= 127, "code")
    check(decode(mixed, tail, fast_c) == tuple(want), "mixed products")
    print("code", tail, "C multiplier", 85 if fast_c else 83,
          "states x int8", len(codes)*256, "peaks", peaks)


if __name__ == "__main__":
    depth_check()
    verify(87)
    verify(84)
    verify(84, True)
