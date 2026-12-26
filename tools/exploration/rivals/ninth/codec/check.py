"""Manual follow-up: run with python3 -B check.py. No project dependencies."""

from fractions import Fraction
from itertools import product
from math import comb


MOD = 65536


def width(count):
    assert count >= 1
    return (count - 1).bit_length()


def low(size):
    return (1 << size) - 1


def mask(picks):
    return sum(1 << i for i in picks)


def chosen(word):
    while word:
        bit = word & -word
        yield bit.bit_length() - 1
        word -= bit


def rank(word):
    return sum(comb(i, j) for j, i in enumerate(chosen(word), 1))


def unrank(n, h, code):
    assert 0 <= h <= n and 0 <= code < comb(n, h)
    word, pos = 0, n - 1
    for j in range(h, 0, -1):
        while comb(pos, j) > code:
            pos -= 1
        word |= 1 << pos
        code -= comb(pos, j)
        pos -= 1
    assert code == 0
    return word


def position_plans(m, e):
    """The choices depend on m,e only. The first minimum breaks ties."""
    assert 0 <= e <= m and m >= 1
    z = min(e, m - e)
    if z == 0:
        return [(0, 'none', 0)]
    d = width(m)
    return ([(m, 'mask', 0), (z * d, 'raw', d)] +
            [(z * (ell + 1) + ((m - 1) >> ell), 'split', ell)
             for ell in range(d + 1)])


def positions(m, e):
    return min(position_plans(m, e), key=lambda item: item[0])


def encode_positions(m, flags, plan):
    e = flags.bit_count()
    flipped = e * 2 > m
    indexes = list(chosen(flags ^ (low(m) if flipped else 0)))
    bits, mode, ell = plan
    if mode == 'mask':
        code = mask(indexes)
    elif mode == 'none':
        code = 0
    else:
        code = sum((x & low(ell)) << (j * ell) for j, x in enumerate(indexes))
        if mode == 'split':
            code |= mask((x >> ell) + j for j, x in enumerate(indexes)) << (ell * len(indexes))
    assert code.bit_length() <= bits
    return code


def decode_positions(m, e, plan, code):
    _, mode, ell = plan
    z = min(e, m - e)
    if mode in ('mask', 'none'):
        flags = code
    else:
        highs = (chosen(code >> (z * ell)) if mode == 'split' else range(z))
        flags = mask(((p - j) << ell) | ((code >> (j * ell)) & low(ell))
                     for j, p in enumerate(highs))
    assert flags.bit_count() == z
    return flags ^ (low(m) if e * 2 > m else 0)


def verify_positions():
    cases = 0
    for m in range(1, 11):
        for flags in range(1 << m):
            e = flags.bit_count()
            assert positions(m, e)[0] >= width(comb(m, e))
            for plan in position_plans(m, e):
                code = encode_positions(m, flags, plan)
                assert decode_positions(m, e, plan, code) == flags
                cases += 1
    for m, e in [(4096, 16), (4096, 4080), (257, 1), (257, 256)]:
        flags = low(e)
        plan = positions(m, e)
        assert decode_positions(m, e, plan, encode_positions(m, flags, plan)) == flags
    assert positions(4096, 16)[0] == 159
    return cases


def verify_whole_rows():
    cases = 0
    for n in range(1, 11):
        for word in range(1 << n):
            w = word.bit_count()
            total = comb(n, w)
            r = rank(word)
            for q in range(n + 1):
                main, extra = r & low(q), r >> q
                assert extra.bit_length() <= max(0, width(total) - q)
                assert unrank(n, w, main | (extra << q)) == word
                cases += 1
    assert width(comb(28, 16)) == 25
    assert width(comb(32, 16)) == 30
    return cases


def subsets_at(mask_positions, subset):
    return mask(j for i, j in enumerate(mask_positions) if subset >> i & 1)


def local_mask(mask_positions, word):
    return mask(i for i, j in enumerate(mask_positions) if word >> j & 1)


def parts(p):
    """A, Z, O: forced invalid predictions and predictions 0, 1."""
    return tuple([i for i, x in enumerate(p) if (x if x in (0, 1) else 2) == v]
                 for v in (2, 0, 1))


def buckets(groups, h, r):
    a, z, o = map(len, groups)
    flips = r - a
    for b in range(a + 1):
        if (flips + h - o - b) % 2:
            continue
        plus = (flips + h - o - b) // 2
        minus = flips - plus
        if 0 <= plus <= z and 0 <= minus <= o:
            yield (b, plus, minus), (comb(a, b), comb(z, plus), comb(o, minus))


def encode_support(groups, word, h, r):
    a, z, o = groups
    sub = (local_mask(a, word), local_mask(z, word), low(len(o)) ^ local_mask(o, word))
    counts = tuple(s.bit_count() for s in sub)
    base = 0
    for target, (na, nz, no) in buckets(groups, h, r):
        if target == counts:
            ra, rz, ro = map(rank, sub)
            return base + ((ra * nz + rz) * no + ro)
        base += na * nz * no
    raise AssertionError((groups, word, h, r))


def decode_support(groups, h, r, code):
    a, z, o = groups
    for (b, plus, minus), (na, nz, no) in buckets(groups, h, r):
        if code < na * nz * no:
            left, ro = divmod(code, no)
            ra, rz = divmod(left, nz)
            return (subsets_at(a, unrank(len(a), b, ra)) |
                    subsets_at(z, unrank(len(z), plus, rz)) |
                    subsets_at(o, low(len(o)) ^ unrank(len(o), minus, ro)))
        code -= na * nz * no
    raise AssertionError((groups, h, r, code))


def verify_conditional():
    cases = 0
    for d in range(6):
        # All non-binary predictions have the same two choices at the bit level.
        for p in product((0, 1, 2), repeat=d):
            groups = parts(p)
            forced, zeros, ones = groups
            by_hr, by_h = {}, {}
            for word in range(1 << d):
                h = word.bit_count()
                r = sum(((word >> i) & 1) != v for i, v in enumerate(p))
                if not r:
                    continue
                raw = rank(word)
                skip = rank(mask(ones)) if not forced and len(ones) == h else None
                raw -= int(skip is not None and raw > skip)
                restored = raw + int(skip is not None and raw >= skip)
                assert unrank(d, h, restored) == word
                by_h.setdefault(h, set()).add(raw)
                code = encode_support(groups, word, h, r)
                assert decode_support(groups, h, r, code) == word
                by_hr.setdefault((h, r), set()).add(code)
                cases += 1
            for h in range(d + 1):
                count = comb(d, h) - int(not forced and len(ones) == h)
                assert by_h.get(h, set()) == set(range(count))
                for r in range(1, d + 1):
                    size = sum(na * nz * no for _, (na, nz, no) in buckets(groups, h, r))
                    assert by_hr.get((h, r), set()) == set(range(size))
    return cases


def reduce16(x):
    x = Fraction(x)
    return x.numerator * pow(x.denominator, -1, MOD) % MOD


def residual(x, z, h, mod):
    row = tuple(a - sum(zi * hi[j] for zi, hi in zip(z, h)) for j, a in enumerate(x))
    return tuple(map(reduce16, row)) if mod else row


def verify_proxy():
    cases = 0
    # J is the leading identity block. The examples use zero constant c.
    for q, d, multiplier in ((0, 2, 0), (2, 3, 1), (4, 1, Fraction(1, 3))):
        h = [tuple(int(i == j) for j in range(q)) + (multiplier,) * d for i in range(q)]
        for mod in (False, True):
            by_patch = {}
            for x in product((0, 1), repeat=q + d):
                y = x[:q]
                canonical = residual(x, y, h, mod)
                for z in product((0, 1), repeat=q):
                    patch = residual(x, z, h, mod)
                    assert residual(patch, patch[:q], h, mod) == canonical
                    assert by_patch.setdefault(patch, canonical) == canonical
                    cases += 1
    h = [(1, 0, 1, 1, 1), (0, 1, 1, 1, 1)]
    a, b = (1, 0, 0, 0, 0), (0, 1, 0, 0, 0)
    assert residual(a, a[:2], h, False) == residual(b, b[:2], h, False) == (0, 0, -1, -1, -1)
    candidates = []
    for x in (a, b):
        options = [residual(x, z, h, False) for z in product((0, 1), repeat=2)]
        candidates.append({p for p in options if sum(v != 0 for v in p) == 1})
    assert candidates == [{a}, {b}]
    return cases


def verify_counterexamples():
    # Equal projected bits, same nonzero index and sign, two different residuals.
    assert [x - (1 + 1) for x in (0, 1)] == [-2, -1]
    assert [reduce16(x - Fraction(1, 3)) for x in (0, 1)] == [21845, 21846]
    # A rational violation which is identically zero as a 16-bit correction.
    coeff = [1]
    for j in range(1, 25):
        other = [i for i in range(j) if (i ^ j) & 1]
        coeff.append(-sum(coeff[i] for i in other))
        assert coeff[j] + sum(coeff[i] for i in other) == 0
    positive = mask(i for i, v in enumerate(coeff) if v > 0)
    assert sum(coeff[i] for i in chosen(positive)) == 75025
    y = positive ^ mask((20, 18, 11, 9, 7, 4, 2))
    prediction = sum(coeff[i] for i in chosen(y))
    assert prediction == MOD and reduce16(-prediction) == 0
    # Early sign extension before correction causes a 65536 discrepancy.
    signed16 = lambda t: (t + 32768) % MOD - 32768
    partial = (2 + 2 * 254) * -128
    correction = 254 * 128
    assert signed16(partial) + correction == 32768
    assert signed16(partial + correction) == -32768


def bounded_unrank(n, maximum, code):
    for j in range(maximum + 1):
        total = comb(n, j)
        if code < total:
            return unrank(n, j, code)
        code -= total
    raise ValueError('out of range')


def bounded_rank(n, word):
    return sum(comb(n, j) for j in range(word.bit_count())) + rank(word)


def encode32(x):
    assert x.bit_count() == 16
    t = (x >> 1) & 1
    rest = x >> 2
    if (x & 1) == t:
        middle = bounded_unrank(29, 13, rank(rest))
    else:
        middle = rest & low(29)
    return t | (middle << 1)


def decode32(code):
    t = code & 1
    middle = code >> 1
    j = middle.bit_count()
    if j in (14, 15):
        return (1 - t) | (t << 1) | (middle << 2) | ((15 - j) << 31)
    if j > 13:
        raise ValueError('unused')
    r = bounded_rank(29, middle)
    if r >= comb(30, 16 - 2 * t):
        raise ValueError('unused')
    return 3 * t | (unrank(30, 16 - 2 * t, r) << 2)


def verify32():
    capacity = sum(comb(29, j) for j in range(14))
    assert capacity == 190876696 and comb(30, 14) == comb(30, 16) == 145422675
    cases = 0
    for pair in range(4):
        h = 16 - pair.bit_count()
        size = comb(30, h)
        probes = {0, 1, size // 2, size - 2, size - 1, comb(29, h) - 1, comb(29, h)}
        probes.update(sum(comb(29, i) for i in range(j)) + delta
                      for j in range(15) for delta in (-1, 0, 1))
        for r in probes:
            if 0 <= r < size:
                x = pair | (unrank(30, h, r) << 2)
                code = encode32(x)
                assert code < 1 << 30 and decode32(code) == x
                assert ((code >> 1).bit_count() <= 13) == (pair in (0, 3))
                # The canonical version uses a different main code on exceptions.
                y = (x >> 1) & low(30)
                t, j = y & 1, (y >> 1).bit_count()
                sigma = (2 * t - 1) if pair in (0, 3) else 0
                assert 1 - t + sigma == x & 1
                assert 15 - j - sigma == x >> 31
                cases += 1
    return cases


if __name__ == '__main__':
    print('position cases', verify_positions())
    print('whole-row cases', verify_whole_rows())
    print('conditional cases', verify_conditional())
    print('proxy cases', verify_proxy())
    verify_counterexamples()
    print('32-column boundary cases', verify32())
    print('OK')
