"""Arithmetic model for the 8-byte ARM64 scans. No target opcodes are executed."""
from random import Random

U = sum(1 << (16 * c) for c in range(4))
MASK = (1 << 64) - 1
PMASK = 0x8000800080008000
Z = (0, 0, 0, 0)


def add(a, b):
    return tuple(x + y for x, y in zip(a, b))


def scale(k, a):
    return tuple(k * x for x in a)


def half(a, up=0):
    return tuple((x + up) // 2 for x in a)


def total(xs):
    return tuple(map(sum, zip(*xs))) if xs else Z


def linear(v):
    return sum(x << (16 * i) for i, x in enumerate(v))


def convert(v):
    w = linear(tuple(x & 65535 for x in v))
    raw = (w - ((w & PMASK) << 1)) & MASK
    signed = raw - (1 << 64) if raw >> 63 else raw
    assert signed == linear(v)
    return signed


def table(seed, xs):
    rows = [seed]
    for x in xs:
        rows += [add(y, x) for y in rows]
    return rows


def qrdmlah(a, d, k):
    # Arm RShr before signed saturation. An out-of-range result is a failure.
    z = ((a << 16) + 2 * d * k + 32768) >> 16
    assert -32768 <= z < 32768
    return z


def make(b, widths):
    anchor = b[-1]
    xs = [add(x, scale(-1, anchor)) for x in b]
    ds, ts, at = [], [], 0
    for w in widths[:-1]:
        group = xs[at:at+w]
        t = total(group)
        ts.append(t)
        ds.append(table(scale(-1, t), [scale(2, x) for x in group[:-1]]))
        at += w
    a = scale(16, anchor)
    p = table(add(a, total([half(t) for t in ts])), xs[at:-1])
    sh = table(add(a, half(total(ts), 1)), xs[at:-1])
    gp = [linear(y) + 2048 * U + ((linear(total(ts)) + 1) >> 1)
          for y in table(a, xs[at:-1])]
    gs = [[convert(y) for y in part] for part in ds]
    assert all(abs(y) < 1 << 63 for y in gp)
    assert all(abs(x) <= 2805 for part in ds for row in part for x in row)
    return ds, p, sh, gs, gp


def encode(mask, widths, last):
    word = int(last) << (32 - len(widths))
    at = pos = 0
    for i, w in enumerate(widths):
        lo = (1 << (w - 1)) - 1
        x = (mask >> at) & lo
        if i < len(widths) - 1 and (mask >> (at + w - 1)) & 1:
            word |= 1 << (31 - i)
            x ^= lo
        word |= x << pos
        pos += w - 1
        at += w
    assert pos <= 32 - len(widths)
    return word


def cmn_signs(word):
    # CMN Ww,Ww returns C and N, in that order.
    z = 2 * (word & 0xffffffff)
    return [z >> 32, (z >> 31) & 1]


def nested_windows(s):
    """An order-2s binary cycle whose first 2**s windows of width s are distinct."""
    small = {2: '0011', 3: '00010111', 4: '0000100110101111'}[s]
    prefix = small + small[:s-1]
    k, n = 2*s-1, 1 << (2*s)
    removed = {prefix[i:i+k+1] for i in range(len(prefix)-k)}
    assert len(removed) == len(small)-s
    starts = {format(i, '0%db' % k) for i in range(1 << k)}
    graph = {v: [v[1:]+b for b in '10' if v+b not in removed] for v in starts}
    stack, rev = [prefix[-k:]], []
    while stack:
        options = graph[stack[-1]]
        if options:
            stack.append(options.pop())
        else:
            rev.append(stack.pop())
    trail = rev[::-1]
    assert trail[0] == prefix[-k:] and trail[-1] == prefix[:k]
    seq = prefix + ''.join(v[-1] for v in trail[1:])
    assert len(seq) == n+k and seq[:k] == seq[-k:]
    width = 4 if s == 2 else 8
    seq = seq[:n] + seq[:width-1]
    values = [16384 if b == '0' else -16384 for b in seq]
    one, two = {}, {}
    for pos in range(n):
        a, b = int(seq[pos:pos+s], 2), int(seq[pos+s:pos+2*s], 2)
        if pos < 1 << s:
            one[a] = pos
        two[a | (b << s)] = pos
    assert len(one) == 1 << s and len(two) == n
    for arity, revmap in enumerate((one, two), 1):
        for value, pos in revmap.items():
            got = values[pos:pos+width]
            assert len(got) == width and pos <= 255
            want = [16384 - 32768*((value >> (r*s + s-1-i)) & 1)
                    for r in range(arity) for i in range(s)]
            assert got[:arity*s] == want
    assert 2*len(values) == {2: 38, 3: 142, 4: 526}[s]
    return one, two


def check_pairs(words, n, q):
    # A pair reads one sign vector. The single tail uses the same first lanes.
    d, s = n - q, q - 1
    stop = 63 - 2*s
    assert 2*d <= stop-1
    coeff = [tuple(16384 - 32768*((z >> (r*s + s-i-1)) & 1)
                   for r in (0, 1) for i in range(s)) for z in range(1 << (2*s))]
    one, two = nested_windows(s)
    m = len(words)
    payload = (1 << d) - 1
    pairs = []
    for j in range(0, m-1, 2):
        last = j+2 == (m & ~1)
        x = (int(last) << stop) | (int(last and (m & 1)) << (stop-1))
        for r in (0, 1):
            word = words[j+r]
            x |= (word & payload) << (r*d)
            x |= (word >> (32-s)) << (64-2*s+r*s)
        pairs.append(x)
    if m == 1:
        assert not pairs
    for k, x in enumerate(pairs):
        assert (x >> stop) & 1 == (k+1 == len(pairs))
        assert ((x >> (stop-1)) & 1) == (k+1 == len(pairs) and m % 2)
        z = x >> (64-2*s)
        assert z < len(coeff)
        short = ((x & ((1 << (2*d))-1)) | (int(k+1 == len(pairs)) << (stop-1))
                 | (two[z] << (64-2*s)))
        assert short >> stop == 2 * two[z]
        assert ((short >> (stop-1)) & 1) == (k+1 == len(pairs))
        assert (short ^ x) & ((1 << (2*d))-1) == 0
        for r in (0, 1):
            a = words[2*k+r]
            assert (x >> (r*d)) & payload == a & payload
            assert coeff[z][r*s:(r+1)*s] == coeff[a >> (32-s)][:s]
    assert 8*len(pairs) + 4*(m & 1) == 4*m
    if m & 1:
        z = words[-1] >> (32-s)
        short = (words[-1] & payload) | (one[z] << (32-s))
        assert short >> (31-s) == 2 * one[z]


def read(word, widths, tables):
    ds, p, sh, gs, gp = tables
    q = len(widths)
    s = q - 1
    flags = word >> (32 - s)
    signs = [1 - 2 * ((flags >> (s - i - 1)) & 1) for i in range(s)]
    cn = cmn_signs(word) + cmn_signs(word << 2)
    assert signs == [1 - 2 * v for v in cn[:s]]
    idx, off = [], 0
    for w in widths:
        idx.append((word >> off) & ((1 << (w - 1)) - 1))
        off += w - 1
    u = idx.pop()
    # Two chains. One starts at zero and the other at P.
    chain = [Z, p[u]]
    acc = [Z, Z]
    xsum = 0
    fallback = p[u]
    for i, (j, sign) in enumerate(zip(idx, signs)):
        d = ds[i][j]
        z = i % 2
        chain[z] = tuple(qrdmlah(a, y, sign * 16384) for a, y in zip(chain[z], d))
        fallback = add(fallback, tuple(qrdmlah(0, y, sign * 16384) for y in d))
        acc[z] = add(acc[z], scale(sign, d))
        xsum += sign * gs[i][j]
        assert abs(xsum) < 1 << 63
        assert all(abs(x) <= 9953 for x in chain[z] + acc[z] + fallback)
    neon = add(*chain)
    assert neon == fallback == add(half(add(*acc)), sh[u])
    packed = gp[u] + (xsum >> 1)
    assert 0 <= packed < 1 << 63
    got = tuple(((packed >> (16 * c)) & 65535) - 2048 for c in range(4))
    assert got == neon and all(-2048 <= x <= 2032 for x in got)
    return got


def coverage(n, widths, rng):
    # Every group mask is feasible since the maximum width is 11.
    rows, at = [], 0
    for w in widths:
        outside = [i for i in range(n) if i < at or i >= at + w]
        rng.shuffle(outside)
        pad = [sum(1 << i for i in outside[:16-j]) for j in range(w + 1)]
        for u in range(1 << w):
            rows.append((u << at) | pad[u.bit_count()])
        at += w
    for _ in range(64):
        rows.append(sum(1 << i for i in rng.sample(range(n), 16)))
    return rows


def main():
    for d in range(-2805, 2806):
        for a in (-9953, 0, 9953):
            for sign in (-1, 1):
                assert qrdmlah(a, d, sign*16384) == a + (sign*d+1)//2
    rng = Random(20261227)
    tested = 0
    for n in (28, 32):
        for q in (3, 4, 5):
            widths = [(n + i) // q for i in range(q)]
            rows = coverage(n, widths, rng)
            words = [encode(mask, widths, i+1 == len(rows)) for i, mask in enumerate(rows)]
            for i, word in enumerate(words):
                assert ((word >> (32 - q)) & 1) == (i+1 == len(words))
            for size in (0, 1, 2, 3, len(words)-1, len(words)):
                check_pairs(words[:size], n, q)
            for b in (
                [(-128, 127, -128, 127)] * n,
                [(-128, 127, i % 2, i - 15) for i in range(n-1)] + [(127, -128, -1, 2)],
                [tuple(rng.randrange(-128, 128) for _ in range(4)) for _ in range(n)],
            ):
                tables = make(b, widths)
                for word, mask in zip(words, rows):
                    assert mask.bit_count() == 16
                    want = total([v for i, v in enumerate(b) if (mask >> i) & 1])
                    assert read(word, widths, tables) == want
                    tested += 1
            print("n", n, "q", q, "widths", widths, "rows", 3 * len(rows))
    print("OK", tested, "rows and", 5611*3*2, "rounding cases")


if __name__ == "__main__":
    main()
