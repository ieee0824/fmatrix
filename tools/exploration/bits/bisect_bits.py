"""Exact integer reference model for two fixed-width 16-of-128 row encodings.
Pure Python, standard library only. No timing or external inputs. The arrays used
for the memory formulas are packed explicitly or have their byte widths stated.
The Python interpreter and test/encoder objects are not a native memory model.
"""
from __future__ import annotations

from collections import Counter
from itertools import combinations, combinations_with_replacement, product
from math import comb, log2
from random import Random

FULL = (1 << 128) - 1
EVEN = FULL // 3
LOW64 = (1 << 64) - 1


def bits(m):
    while m:
        x = m & -m
        yield x.bit_length() - 1
        m ^= x


def to_mask(row):
    row = tuple(row)
    if len(row) != 16 or any(x < 0 or x >= 128 for x in row) or len(set(row)) != 16:
        raise ValueError("expected 16 distinct indices from 0 to 127")
    return sum(1 << x for x in row)


def rotate(x, amount):
    n = amount & 127
    return ((x << n) & FULL) | (x >> (128 - n))


def bisect(row):
    r = sorted(row)
    to_mask(r)
    u = r + [x + 128 for x in r]
    # [p,p+64) contains precisely the anchor and the next seven points.
    for i, p in enumerate(r):
        if u[i + 7] < p + 64 <= u[i + 8]:
            return (p, [x - p for x in u[i + 1:i + 8]],
                    [x - p - 64 for x in u[i + 8:i + 16]])
    raise AssertionError("no anchored 8:8 bisection")


# 10 B. An 8-tuple starting with 0 has one reserved zero in the final lane.
# Among the remaining 7 labels there is always a repeat, also when no zero
# was reserved. Put a repeated label pair at the front to save 1 bit.
def layout(high):
    h = list(high)
    if h[0] == 0:
        h = h[1:] + [0]
    j = next(i for i in range(6) if h[i] == h[i+1])
    return tuple(h[j:j+2] + h[:j] + h[j+2:])


HIGH = tuple(combinations_with_replacement(range(4), 8))
HIGH_ENC = {h: i for i, h in enumerate(HIGH)}
HIGH_PACKED = b"".join(sum(x << (2 * i) for i, x in enumerate(layout(h)))
                       .to_bytes(2, "little") for h in HIGH)


def high_slow(tag):
    # Table-free alternative. Skipping a whole class costs one small binomial.
    if not 0 <= tag < 165:
        raise ValueError("bad high tag")
    left = 8
    out = []
    for digit in range(3):
        remaining_digits = 3 - digit
        for count in range(left, -1, -1):
            n = comb(left - count + remaining_digits - 1, remaining_digits - 1)
            if tag < n:
                out.extend([digit] * count)
                left -= count
                break
            tag -= n
    return layout(out + [3] * left)


def high_fast(tag):
    x = int.from_bytes(HIGH_PACKED[2*tag:2*tag+2], "little")
    return tuple((x >> (2*i)) & 3 for i in range(8))


def pair7(x, y):
    if x == y:
        raise ValueError("distinct nibbles required")
    a, b = sorted((x, y))
    if b - a > 8:
        a, b = b, a
    return a | ((((b-a) & 15) - 1) << 4)


def unpair7(t):
    a = t & 15
    return a, (a + (t >> 4) + 1) & 15


def ten_half(xs):
    tag = HIGH_ENC[tuple(x >> 4 for x in xs)]
    piles = [[x & 15 for x in xs if x >> 4 == j] for j in range(4)]
    # Consume the highest low digit first so that anchor zero survives until
    # the final lane when present. The layout reserves one high zero.
    low = [piles[h].pop() for h in high_fast(tag)]
    return tag, pair7(low[0], low[1]), low[2:]


def pack10(row):
    p, a, b = bisect(row)
    ta, pa, la = ten_half([0] + a)
    tb, pb, lb = ten_half(b)
    assert ta < 120 and la[5] == 0
    # Four leading bytes store ta, tb, pa, pb. The three free top bits of
    # ta, pa, pb and the empty low nibble in slot 7 store the 7-bit pivot.
    la[5] = p & 15
    return bytes([ta | ((p & 16) << 3), tb, pa | ((p & 32) << 2),
                  pb | ((p & 64) << 1)] +
                 [x | (y << 4) for x, y in zip(la, lb)])


def unpack10(raw, table=True):
    if len(raw) != 10:
        raise ValueError("10-byte row required")
    ta, tb, pa, pb = raw[:4]
    if (ta & 127) >= 120 or tb >= 165:
        raise ValueError("invalid high label")
    p = ((raw[9] & 15) | ((ta >> 7) << 4) | ((pa >> 7) << 5) | ((pb >> 7) << 6))
    la = [*unpair7(pa & 127), *(x & 15 for x in raw[4:9]), 0]
    lb = [*unpair7(pb & 127), *(x >> 4 for x in raw[4:])]
    read = high_fast if table else high_slow
    decoded = [(p + h*16 + x) & 127 for h, x in zip(read(ta & 127), la)]
    decoded += [(p + 64 + h*16 + x) & 127 for h, x in zip(read(tb), lb)]
    return to_mask(decoded)


# 9 B. Rank a 16-bit subset by its two 8-bit half weights, then by each
# half's numeric rank within that weight. The offset subtable has 256 bytes.
C8 = bytes(comb(8, c) for c in range(9))
START8 = bytes(sum(C8[:c]) for c in range(9))
U8 = bytes(sorted(range(256), key=lambda x: (x.bit_count(), x)))
W = bytes((comb(16, c)-1).bit_length() for c in range(9))
R8 = {x: i - START8[x.bit_count()] for i, x in enumerate(U8)}  # encoder only


def rank16(x):
    lo, hi = x & 255, x >> 8
    a, b = lo.bit_count(), hi.bit_count()
    return sum(C8[t]*C8[a+b-t] for t in range(b)) + R8[hi]*C8[a] + R8[lo]


def unrank16(c, rank):
    for b in range(c + 1):
        a = c - b
        n = C8[b] * C8[a]
        if rank < n:
            hi, lo = divmod(rank, C8[a])
            return (U8[START8[b]+hi] << 8) | U8[START8[a]+lo]
        rank -= n
    raise ValueError("out-of-range subset rank")


def classes(k, payload):
    tags, enc, hist = bytearray(), {}, Counter()
    for c in product(range(k+1), repeat=4):
        if sum(c) != k:
            continue
        width = sum(W[t] for t in c)
        hist[width] += 1
        enc[c] = len(tags)//2
        for excess in range(1 << max(0, width-payload)):
            item = c[0] | c[1] << 4 | c[2] << 8 | excess << 12
            tags.extend(item.to_bytes(2, "little"))
    return bytes(tags), enc, hist


T7, E7, H7 = classes(7, 23)
T8, E8, H8 = classes(8, 26)


def encode_half(xs, payload, enc):
    masks = [0] * 4
    for x in xs:
        masks[x >> 4] |= 1 << (x & 15)
    c = tuple(x.bit_count() for x in masks)
    r, pos = 0, 0
    for u, x in zip(c, masks):
        r |= rank16(x) << pos
        pos += W[u]
    return enc[c] + (r >> payload), r & ((1 << payload)-1)


def decode_half(tag, low, k, payload, tags):
    if 2 * tag >= len(tags):
        raise ValueError("invalid count tag")
    item = int.from_bytes(tags[2*tag:2*tag+2], "little")
    c = [(item >> j) & 15 for j in (0, 4, 8)]
    c.append(k - sum(c))
    r = low | ((item >> 12) << payload)
    m = 0
    for i, u in enumerate(c):
        m |= unrank16(u, r & ((1 << W[u]) - 1)) << (16*i)
        r >>= W[u]
    if r:
        raise ValueError("nonzero padding")
    return m


def pack9(row):
    p, a, b = bisect(row)
    ta, ra = encode_half(a, 23, E7)
    tb, rb = encode_half(b, 26, E8)
    # The 56 bits following the tags are 7+23+26 bits, little endian.
    return bytes([ta, tb]) + (p | ra << 7 | rb << 30).to_bytes(7, "little")


def unpack9(raw):
    if len(raw) != 9:
        raise ValueError("9-byte row required")
    x = int.from_bytes(raw[2:], "little")
    a = decode_half(raw[0], (x >> 7) & ((1 << 23)-1), 7, 23, T7)
    b = decode_half(raw[1], x >> 30, 8, 26, T8)
    if a & 1:
        raise ValueError("duplicate anchor")
    return rotate(1 | a | b << 64, x & 127)


# XOR 1-factor. Even/odd positions are adjacent relabelled vertices.
def orig(j, d):
    bit = d & -d
    t = j >> 1
    z = (t & (bit-1)) | ((t & -bit) << 1)
    return z ^ (d if j & 1 else 0)


def relabel(x, d):
    bit = d & -d
    odd = int(bool(x & bit))
    z = x ^ (d if odd else 0)
    return odd | ((z & (bit-1)) << 1) | (z & (-2*bit))


def plan(rows, active_only=True):
    freq = Counter(pair for row in rows for pair in combinations(sorted(row), 2))
    gain = Counter()
    for (x, y), f in freq.items():
        gain[x ^ y] += f - int(active_only)
    d = max(range(1, 128), key=lambda j: gain[j])
    a = 0
    for t in range(64):
        key = tuple(sorted((orig(2*t, d), orig(2*t+1, d))))
        if not active_only or freq[key] > 1:
            a |= 1 << t
    u = len(freq)
    m = len(rows)
    assert sum(gain.values()) == 120*m - int(active_only)*u
    savings = gain[d] - (0 if active_only else 64)
    assert savings >= ((120*m - (u if active_only else 8128) + 126)//127)
    if m >= 13 and active_only:
        assert savings > 0
    return d, a, savings, u


def add4(x, y):
    return tuple(a+b for a, b in zip(x, y))


def exact(row, right):
    return tuple(sum(right[x][j] for x in row) for j in range(4))


def run(rows, right, pack, unpack, active_only):
    d, active, savings, u = plan(rows, active_only)
    codes = [pack(relabel(x, d) for x in row) for row in rows]
    pairs = {t: add4(right[orig(2*t, d)], right[orig(2*t+1, d)]) for t in bits(active)}
    allowed = sum(1 << (2*t) for t in bits(active))
    adds = len(pairs)
    for row, code in zip(rows, codes):
        mask = unpack(code)
        p = mask & (mask >> 1) & EVEN & allowed
        single = mask ^ (3*p)
        chunks = [pairs[x//2] for x in bits(p)]
        chunks += [right[orig(x, d)] for x in bits(single)]
        acc = chunks[0]
        for v in chunks[1:]:
            acc = add4(acc, v)
        assert acc == exact(row, right)
        adds += len(chunks) - 1
    assert adds == 15*len(rows) - savings
    return d, u, active.bit_count(), savings



def token_encode(row, d, active):
    idx = to_mask(relabel(x, d) for x in row)
    allowed = sum(1 << (2*t) for t in bits(active))
    paired = idx & (idx >> 1) & allowed
    p = paired.bit_count()
    out = [x//2 for x in bits(paired)]
    out += [orig(x,d) for x in bits(idx ^ (3*paired))]
    # All t in 0..63, all singleton original positions in 0..127.
    # The top bit of each of the first four bytes is unused.
    for i in range(4):
        out[i] |= ((p >> i) & 1) << 7
    assert len(out) == 16-p
    return bytes(out)


def token_stream_rows(raw,d):
    pos = 0
    while pos < len(raw):
        if pos + 8 > len(raw):
            raise ValueError("truncated token row")
        p = sum((raw[pos+i] >> 7) << i for i in range(4))
        if p > 8 or pos + 16 - p > len(raw):
            raise ValueError("invalid pair count")
        head = int.from_bytes(raw[pos:pos+4], "little")
        assert p == (((head & 0x80808080) * 0x204081) & 0xffffffff) >> 28
        stops = pos + 16 - p
        ts = [x & 127 for x in raw[pos:stops]]
        selected = []
        for t in ts[:p]:
            if t >= 64:
                raise ValueError("invalid pair")
            selected.extend((orig(2*t, d),orig(2*t+1, d)))
        selected.extend(ts[p:])
        yield to_mask(selected)
        pos = stops


def tbl_product(indices, right):
    # Model unsigned indices, TBL's zero fill, and TBX's keep-on-miss.
    result = []
    for c in range(4):
        low = [t[c] for t in right[:64]]
        high = [t[c] for t in right[64:]]
        v = [low[u] if u < 64 else 0 for u in indices]
        j = [(u-64)&255 for u in indices]
        v = [high[u] if u < 64 else old for u, old in zip(j, v)]
        assert -2048 <= sum(v) <= 2032
        result.append(sum(v))
    return tuple(result)


def edge_case_12():
    rows = [[] for _ in range(12)]
    for i,(a,b) in enumerate(combinations(range(12), 2)):
        rows[a].append(i)
        rows[b].append(i)
    for i, row in enumerate(rows):
        row.extend(range(66+5*i, 71+5*i))
    return rows


def tests():
    assert len(HIGH_PACKED) == 330 and len(T7) == 384 and len(T8) == 468
    assert len(T7+T8+U8+C8+START8+W) == 1135
    assert [sum(n << max(0, w-b) for w, n in h.items()) for h,b in
            ((H7,22),(H7,23),(H8,25),(H8,26))] == [308,192,346,234]
    assert 2**66 < comb(128, 16) < 2**67
    assert sum(1 << x for x in range(0,128,2)) == EVEN
    for a,b in combinations(range(16),2):
        assert sorted(unpair7(pair7(a,b))) == [a,b]
    for tag,h in enumerate(HIGH):
        assert high_fast(tag) == high_slow(tag) == layout(h)
        assert (tag<120) == (h[0]==0)
    for q in range(1 << 16):
        u = q.bit_count()
        if u <= 8:
            assert unrank16(u,rank16(q)) == q
            assert rank16(q) < comb(16,u)
    # Verify all class entries, including spills, against their count vectors.
    # Some padding/spill patterns in the allocated table have no valid rank.
    for k,b,t,e in ((7,23,T7,E7),(8,26,T8,E8)):
        for c,start in e.items():
            for x in range(1 << max(0, sum(W[v] for v in c)-b)):
                i = 2 * (start + x)
                y = int.from_bytes(t[i:i+2], "little")
                assert (y&15, (y>>4)&15, (y>>8)&15, y>>12) == (*c[:3],x)
    for d in range(1,128):
        for j in range(128):
            assert orig(j,d)^orig(j^1,d) == d and relabel(orig(j,d),d) == j
    assert len({(x,y) for d in range(1,128) for x in range(128)
                for y in [x^d] if x<y}) == 8128
    assert plan(edge_case_12())[2] == 0
    assert 120*67 <= 64*127 < 120*68
    assert 120*542 <= 513*127 < 120*543
    assert 7*236 <= 1656 < 7*237 and 6*141 <= 851 < 6*142
    assert 7*254 <= 1784 < 7*255 and 6*56 <= 340 < 6*57
    for d in (1,2,17,64,127):
        rows = []
        for count in range(9):
            positions = [*range(2*count),*range(16,16+2*(16-2*count),2)]
            rows.append([orig(j,d)for j in positions])
        raw = b"".join(token_encode(row,d,LOW64)for row in rows)
        assert len(raw) == 9*16 - sum(range(9))
        assert list(token_stream_rows(raw,d)) == [to_mask(r) for r in rows]
    rng = Random(20261226)
    corpus = [tuple((x+y) & 127 for y in base) for x in range(128)
              for base in (range(16),range(0,128,8),[*range(8),*range(64,72)],
                           [*range(0,8),*range(118,126)])]
    corpus += [rng.sample(range(128),16) for _ in range(4096)]
    right0 = [tuple(rng.randrange(-128,128) for _ in range(4)) for x in range(128)]
    for row in corpus:
        m = to_mask(row)
        assert tbl_product(row,right0) == exact(row,right0)
        raw = pack10(row)
        assert len(raw) == 10 and unpack10(raw) == unpack10(raw, False) == m
        raw = pack9(row)
        assert len(raw) == 9 and unpack9(raw) == m
    # Exhaustively test the anchored split claim for smaller even universes.
    small = 0
    for n in range(2,17,2):
        for k in range(2,n+1,2):
            for ss in combinations(range(n),k):
                assert any(sum((x-p)%n < n//2 for x in ss) == k//2 for p in ss)
                small += 1
    print("high_tags=165 lower_pairs=120 half_tags=192,234")
    print("mask16_weight_at_most_8=",sum(comb(16,i)for i in range(9)))
    print("bisection_small_exhaustive=", small, "roundtrip_128_rows=",len(corpus))
    print("dictionary_bytes=330,1135 row_bits_lower_bound=",log2(comb(128,16)))
    print("rows mode d U prepared saved_adds_per_output_column")
    for m in (12,13,63,67,68,127,191,257,4096):
        rows = edge_case_12() + corpus[512:513] if m == 13 else (
               edge_case_12() if m == 12 else corpus[512:512+m])
        for active_only in (False,True):
            ref = None
            for right in ([(-128,127,-1,0)]*128,
                          [tuple(rng.randrange(-128,128) for _ in range(4)) for _ in range(128)]):
                for enc,dec in ((pack9,unpack9),(pack10,unpack10)):
                    v = run(rows,right,enc,dec,active_only)
                    assert ref is None or ref == v
                    ref = v
            d, active, saved, _ = plan(rows,active_only)
            tokens = b"".join(token_encode(row,d,active) for row in rows)
            assert len(tokens) == 16*m - saved - active.bit_count()
            assert list(token_stream_rows(tokens,d)) == [to_mask(r) for r in rows]
            print(m, "active" if active_only else "full", *ref)
    print("OK")


if __name__ == "__main__":
    tests()
