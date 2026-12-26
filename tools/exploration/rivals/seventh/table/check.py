"""Arithmetic and width checks. No enumeration of full 16-of-n supports."""
from math import comb
from random import Random


def count(w, lo, hi):
    return sum(comb(w, k) for k in range(max(0, lo), min(w, hi)+1))


def anchored(n, constant):
    """Independent P/D masks after dropping one pivot column."""
    r = n-16

    def sizes(w):
        full = count(w, w-r, 16)
        # Pairing via p complemented coordinates and t fixed holes.
        best = 0
        for p in range(1, w+1):
            for t in range(w-p+1):
                low, high = max(0, w-16)-t, r-t
                paired = count(p, max(low, p-high), min(high, p-low))
                assert paired % 2 == 0
                best = max(best, paired // 2)
        if 1 <= w <= 16:
            p = min(w, 2*r)
            assert best == count(p, p-r, r) // 2
        return full, full-best

    items = [sizes(w) for w in range(n)]
    choices = []
    for u in range(n):
        v = n-1-u
        left = items[u][int(constant)]
        right = items[v][1]
        choices.append((left+right, u, v, left, right))
    return min(choices)


def visible(w, r, h):
    # The sign coordinate is fixed to zero in the representative.
    return h <= r or h >= w-r


def weights(w, r):
    base, both = 0, []
    for h in range(w-1):
        c = comb(w-2, h)
        x, y = visible(w, r, h), visible(w, r, h+1)
        base += c * (x+y)
        both.append(c if x and y else 0)
    return base, both


def plus(a, b):
    return tuple(x+y for x, y in zip(a, b))


def minus(a, b):
    return tuple(x-y for x, y in zip(a, b))


def half(a):
    assert all(x % 2 == 0 for x in a)
    return tuple(x//2 for x in a)


def dot(a, b):
    return sum(x*y for x, y in zip(a, b))


def design(n, w, constant):
    """Optimize the three types of increments within the stated family."""
    v = n-w
    assert 4 <= w <= 16 and 4 <= v <= 16
    r, gap = n-16, 32-n
    assert gap or constant
    p = gap or 16
    orbit = [min(k % p, (w-1-k) % p) for k in range(p)]
    opts = sorted(set(orbit))
    rawA, wa = weights(w, r)
    rawB, wb = weights(v, r)
    gains = {}
    for o in opts:
        a = sum(x for h, x in enumerate(wa) if orbit[h % p] == o)
        b = sum(x for h, x in enumerate(wb) if orbit[(15-h) % p] == o)
        gains[o] = (a, b)
    comp = None if constant else min(opts, key=lambda o: (max(gains[o]), o))
    # A or B removes the distinguished bit in its own group. X pays the offset.
    choice = {o: 'X' if o == comp else ('A' if a >= b else 'B')
              for o, (a, b) in gains.items()}
    label = ''.join(choice[o] for o in orbit)
    sizeA = rawA - sum(gains[o][0] for o in opts if choice[o] == 'A')
    sizeB = rawB - sum(gains[o][1] for o in opts if choice[o] == 'B')
    # Every tuple represents coefficients of (T, B_a, B_b). E[k]=2*C[k].
    inc = {'A': (0, -2, 0), 'B': (0, 0, -2)}
    if comp is not None:
        mult = 2 // label.count('X')
        inc['X'] = (mult, mult*label.count('A'), mult*label.count('B'))
    e = [(0, 0, 0)]
    for k in range(16):
        e.append(plus(e[-1], inc[label[k % p]]))
    fa = [minus(e[k], half(e[w])) for k in range(w+1)]
    fb = [minus(half(plus(e[16], e[16-v])), e[16-l]) for l in range(v+1)]
    c = minus((1, 0, 0), half(e[gap]))
    assert constant or c == (0, 0, 0)
    for k in range(16-v, w+1):
        assert plus(plus(fa[k], fb[16-k]), c) == (1, 0, 0)
    for side, f, size in [(0, fa, sizeA), (1, fb, sizeB)]:
        width = len(f)-1
        assert all(plus(f[k], f[width-k]) == (0, 0, 0) for k in range(width+1))
        # Count directly from actual rank offsets, without using gains.
        slots = 0
        for h in range(width-1):
            additions = (0, 2, 0) if side == 0 else (0, 0, 2)
            states = set()
            if visible(width, r, h):
                states.add(f[h])
            if visible(width, r, h+1):
                states.add(plus(f[h+1], additions))
            slots += len(states)*comb(width-2, h)
        assert slots == size
    return dict(n=n, w=w, sizes=(sizeA, sizeB), label=label, fa=fa, fb=fb, c=c)


def optimum(n, constant):
    choices = [design(n, w, constant) for w in range(n-16, n//2+1)]
    return min(choices, key=lambda x: (sum(x['sizes']), n-2*x['w']))


def prepare(plan, side):
    """Only O(width) region descriptors are materialized, not the tables."""
    n, w = plan['n'], plan['w']
    width = n-w if side else w
    f = plan['fb'] if side else plan['fa']
    extra = (0, 0, 2) if side else (0, 2, 0)
    bases, reps, end = {}, {}, 0
    limits = [0, 0]
    for h in range(width-1):
        seen = {}
        for bit in (0, 1):
            if not visible(width, n-16, h+bit):
                continue
            offset = plus(f[h+1], extra) if bit else f[h]
            if offset not in seen:
                seen[offset] = end
                reps[end] = bit
                end += comb(width-2, h)
                # Any ordinary h-subset gives the same multiset of coefficients.
                mask = ((1 << h)-1) | (bit << (width-2))
                coeff = [f[h+bit][0]] * n
                coeff[w-2] += f[h+bit][1]
                coeff[n-2] += f[h+bit][2]
                for j in range(width):
                    coeff[(w if side else 0)+j] += 2*((mask >> j) & 1)-1
                limits[0] = min(limits[0], sum(min(-128*z, 127*z) for z in coeff))
                limits[1] = max(limits[1], sum(max(-128*z, 127*z) for z in coeff))
            bases[h, bit] = seen[offset]
    assert end == plan['sizes'][side]
    return bases, reps, tuple(limits)


def colex(mask):
    h = rank = 0
    while mask:
        j = (mask & -mask).bit_length()-1
        mask &= mask-1
        h += 1
        rank += comb(j, h)
    return h, rank


def signed16(x):
    return ((x+32768) & 65535) - 32768


def lookup(plan, desc, data, parameters, side, real):
    w = len(data)
    table = plan['fb'] if side else plan['fa']
    bases, reps, limits = desc
    sign = -1 if real >> (w-1) else 1
    u = real if sign > 0 else ((1 << w)-1) ^ real
    bit, ordinary = divmod(u, 1 << (w-2))
    h, rank = colex(ordinary)
    base = bases[h, bit]
    assert base+rank < plan['sizes'][side]
    rb = reps[base]
    representative = ordinary | (rb << (w-2))
    raw = sum((1 if representative >> j & 1 else -1)*x for j, x in enumerate(data))
    raw += dot(table[h+rb], parameters)
    assert limits[0] <= raw <= limits[1]
    k = real.bit_count()
    assert sign*raw == sum((1 if real >> j & 1 else -1)*x for j, x in enumerate(data)) + dot(table[k], parameters)
    return sign*raw


def sample(plan, rng):
    n, w = plan['n'], plan['w']
    desc = [prepare(plan, side) for side in range(2)]
    # Four input channels, sampled separately to make intermediate bounds visible.
    data = [[-128]*n, [127]*n, [(-128, 127)[i % 2] for i in range(n)],
            [rng.randrange(-128, 128) for _ in range(n)]]
    checks = 0
    for k in range(16-(n-w), w+1):
        for _ in range(8):
            mx = sum(1 << j for j in rng.sample(range(w), k))
            my = sum(1 << j for j in rng.sample(range(n-w), 16-k))
            for values in data:
                pars = sum(values), values[w-2], values[n-2]
                x = lookup(plan, desc[0], values[:w], pars, 0, mx)
                y = lookup(plan, desc[1], values[w:], pars, 1, my)
                bias = dot(plan['c'], pars)
                want = sum(a for j, a in enumerate(values) if (mx | my << w) >> j & 1)
                assert x+y+bias == 2*want
                assert signed16(signed16(x) + signed16(y) + signed16(bias)) >> 1 == want
                checks += 1
    return [d[2] for d in desc], checks


if __name__ == '__main__':
    rng = Random(20261227)
    trials = 0
    for n in range(20, 33):
        for reg in (False, True):
            base = anchored(n, reg)
            if n == 32 and not reg:
                print(n, 'register', reg, 'pivot', base, 'both centered impossible')
                assert base[0] == 65536
                continue
            plan = optimum(n, reg)
            lim, checks = sample(plan, rng)
            trials += checks
            total = sum(plan['sizes'])
            print(n, 'register', reg, 'pivot', base, 'periodic', total,
                  plan['w'], plan['sizes'], plan['label'], plan['c'], lim)
            if n == 28:
                assert total == (12224 if reg else 14304)
                assert base[0] == (12288 if reg else 16383)
            if n == 32:
                assert total == base[0] == 49152
            if n == 20:
                assert base[0] == (572 if reg else 607)
    print('OK', trials, 'scalar samples')
