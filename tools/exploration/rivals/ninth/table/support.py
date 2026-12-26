"""All residual supports of size at most two, including non-binary proxies."""
from itertools import combinations
from check import Model, signed, signext, MASK, narrow_safe, dot, plus, binary


def short(model, x):
    """Return (z, [(position, signed scale), ...]) or None if support exceeds 2."""
    r = model.residual(x)
    start = model.code(x)
    options = []
    keep = []
    by_value = {}
    for t, j in enumerate(model.j):
        sign = 2*x[j]-1
        v = tuple((sign*a) & MASK for a in model.s[t])
        keep.append((j, sign, v))
        bucket = by_value.setdefault(v, [])
        if len(bucket) < 2:
            bucket.append(t)

    def consider(bits, rem):
        z = start
        terms = []
        for t in bits:
            z ^= 1 << t
            terms.append(keep[t][:2])
        for j, v in zip(model.d, rem):
            if v:
                if len(terms) == 2:
                    return
                terms.append((j, signed(v)))
        options.append((len(terms), z, terms))

    consider((), r)
    for t, (_, _, v) in enumerate(keep):
        rem = tuple((a-b) & MASK for a, b in zip(r, v))
        consider((t,), rem)
        for j in by_value.get(rem, ()):
            if j != t:
                consider((t, j), ())
    if not options:
        return None
    _, z, terms = min(options)
    return z, terms


def mask(k, ix):
    return tuple(int(j in ix) for j in range(k))


def main():
    # Three normal supports, each of weight 5. Their retained coordinates are 00,10,01.
    a, b, c = [mask(11, ix) for ix in (
        (2, 3, 4, 5, 6), (0, 5, 6, 7, 8), (1, 3, 4, 9, 10))]
    model = Model([0, 1], a, [[y-x for x, y in zip(a, row)] for row in (b, c)])
    x = mask(11, (1, 7, 8, 9, 10))
    assert model.repair(x) is None
    assert min(sum(u != v for u, v in zip(x, row)) for row in (a, b, c)) == 4
    z, terms = short(model, x)
    assert z == 3 and sorted(terms) == [(0, -1), (2, 1)]
    assert not binary(model.predict(z)) and narrow_safe(model.predict(z))
    all_proxy = [model.predict(code) for code in range(4)]
    assert all(sum(map(signed, row)) == 5 for row in all_proxy)
    count = [0]*4
    outcomes = 0
    for picked in combinations(range(11), 5):
        x = mask(11, picked)
        trial = short(model, x)
        best = min(sum(u != v for u, v in zip(x, row)) for row in all_proxy)
        count[min(3, best)] += 1
        if best > 2:
            assert trial is None
            continue
        z, terms = trial
        assert len(terms) == best and best != 1
        p = model.predict(z)
        assert sorted(terms) == [(i, signed(u-v)) for i, (u, v) in enumerate(zip(x, p)) if u != v]
        if any(j in model.j for j, _ in terms):
            assert sorted(v for _, v in terms) == [-1, 1]
            assert narrow_safe(p)
        # Include inputs attaining each extreme for the candidate coefficients.
        rhs = [(127 if signed(v) >= 0 else -128, -128 if signed(v) >= 0 else 127, 127, -128)
               for v in p]
        raw = signext(dot(p, rhs))
        ans = raw
        for j, t in terms:
            ans = plus(ans, tuple(t*b for b in rhs[j]))
        assert signext(ans) == dot(x, rhs)
        if narrow_safe(p):
            assert ans == dot(x, rhs)
        outcomes += 1
    # A very long correction may require 17 signed bits even for two binary rows.
    a, delta = -128*256, 128*256
    assert a + delta == 0 and a + signed(delta) == -65536
    assert signed(a + signed(delta)) == 0
    print('OK: all', sum(count), 'weight-five rows, supports 0, 1, 2, larger', count,
          'verified patches', outcomes)


if __name__ == '__main__':
    main()
