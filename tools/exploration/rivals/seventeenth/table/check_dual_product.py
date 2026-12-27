"""Small deterministic checks for table/DUAL.md, independent of the encoder."""

from itertools import product
from math import factorial
import struct


def sx16(v):
    return ((v + 32768) & 65535) - 32768


def binary16(x):
    return struct.unpack("<e", struct.pack("<e", x))[0]


def check_binary16():
    assert binary16(2159) == 2160 and binary16(2160 - 127) == 2033
    assert binary16(binary16(2032 - 127) + 127) == 2032
    for g in (1, 2):
        for x in range(-2048, 2049):
            assert binary16(g * x) == g * x
    for n in range(1, 129):
        for block in ((1,), (2,), (-1,), (-2,), (3,), (2, -1), (-3, 2)):
            v = [block[i % len(block)] for i in range(n)]
            g = 1 if any(c % 2 for c in v) else 2
            if sum(map(abs, v)) <= 16 * g:
                continue
            x = sum(127 * c if c > 0 else -128 * c for c in v)
            if (x // g) % 2 == 0:
                x -= abs(next(c for c in v if (c // g) % 2))
            assert x // g > 2048 and binary16(x) != x


def check_addressing():
    # Fields of LDRSB Xt (post-index), LDR St (scaled Xm) and ADD (UXTH #4).
    assert 0x38800400 | (1 << 12) | (2 << 5) | 5 == 0x38801445
    for rn, word in ((0, 0xbc657801), (9, 0xbc657921)):
        assert (0xbc600800 | (5 << 16) | (3 << 13) | (1 << 12)
                | (rn << 5) | 1) == word
    assert (0x8b200000 | (5 << 16) | (1 << 13) | (4 << 10)
            | (4 << 5) | 3) == 0x8b253083
    for code in range(256):
        signed = code - 256 if code >= 128 else code
        offset = (512 if signed < 0 else 0) + 4 * signed
        assert offset == 4 * (code & 127)
    for pos, neg in product(range(10), repeat=2):
        if pos + neg == 0:
            continue
        # LDRSB, test until first negative, LDR S, ALU, SUBS, BNE.
        count, testing = 0, True
        for negative in [False] * pos + [True] * neg:
            count += 5 + testing
            testing &= not negative
        count += testing  # B next_group on the all-positive path
        assert count == 6 * pos + 5 * neg + 1


def check_arithmetic():
    for total in range(260):
        for p in range(total + 1):
            n = total - p
            ok = 128*p + 127*n <= 32768 and 127*p + 128*n <= 32767
            assert ok == (total < 256 or (total == 256 and p > 0)
                          or (p, n) == (129, 128))
    for p, h, l, x in product((0, 1), (-1, 0, 1), (-1, 0, 1), (0, 1)):
        a = p + h
        y = a + l
        d = x - y
        for j in range(abs(d) + 1):
            term = j if d >= 0 else -j
            assert -1 <= a + term <= 2
            if -1 <= y <= 2:
                assert -1 <= y + term <= 2
        for b in range(-128, 128):
            # 128 identical columns also hit the two dangerous end cases.
            base = 128 * b
            assert sx16((a + d) * base) + l * base == x * base
            assert sx16(sx16(y * base) + d * base) == x * base
    assert -32768 + sx16(32768) == -65536
    assert sx16(-49152) == 16384
    assert sx16(sx16(-49152) + 49152) == 0


def extreme(keys, l, r, high=False):
    assert 0 <= l < r <= len(keys)
    while r - l > 1:
        j = (l + r - 1) // 2
        if (keys[j] > keys[j + 1]) != high:
            l = j + 1
        else:
            r = j + 1
    return l


# A key is (row, column). The sign travels in bit 7 of the column byte.
def records(keys, data):
    return bytes(x for t, a in keys
                 for x in (t & 255, t >> 8, a | (128 if data[t, a] < 0 else 0)))


def unpack(raw):
    assert len(raw) % 3 == 0
    keys, signs = [], {}
    for i in range(0, len(raw), 3):
        x, y, z = raw[i:i + 3]
        k = (x + 256 * y, z & 127)
        assert k not in signs
        keys.append(k)
        signs[k] = -1 if z >= 128 else 1
    return keys, signs


def valley(items):
    b = items[min(items)]
    first = sorted((k for k in items if items[k] != b), reverse=True)
    second = sorted(k for k in items if items[k] == b)
    return first + second, len(first), b


def pack2(data):
    if len(data) <= 3:
        keys = sorted(data)
        mask = sum(1 << i for i, k in enumerate(keys) if abs(data[k]) == 2)
        return (bytes((mask,)) if mask else b"") + records(keys, data)
    keys, p, b = valley({k: abs(v) for k, v in data.items()})
    i = 0 if p >= 2 else len(keys) - 2
    keys[i:i + 2] = sorted(keys[i:i + 2], reverse=(b == 2))
    return records(keys, data)


def unpack2(raw):
    n, h = divmod(len(raw), 3)
    keys, signs = unpack(raw[h:])
    if n <= 3:
        mask = raw[0] if h else 0
        return {k: signs[k] * (1 + (mask >> i & 1)) for i, k in enumerate(keys)}
    assert not h
    ends = [0, 1, n - 2, n - 1]
    if n > 4:
        ends.append(extreme(keys, 2, n - 2))
    p = min(ends, key=keys.__getitem__)
    i = 0 if p >= 2 else n - 2
    b = 1 + (keys[i] > keys[i + 1])
    return {k: signs[k] * (3 - b if i < p else b) for i, k in enumerate(keys)}


def check_rows(data):
    bins = {}
    for (t, a), delta in data.items():
        bins.setdefault(t, {})[a | (128 if delta < 0 else 0)] = abs(delta)
    for header in (3, 4):
        raw = bytearray()
        for t, items in sorted(bins.items()):
            keys, p, b = valley(items)
            raw.extend((t & 255, t >> 8))
            if header == 3:
                raw.append(len(keys) - 1 + 128 * (b - 1))
            else:
                keys = sorted(items, key=lambda z: (items[z], z))
                s = sum(v == 1 for v in items.values())
                raw.extend((s, len(items) - s))
            raw.extend(keys)
        assert len(raw) == header * len(bins) + len(data)
        i, decoded = 0, {}
        while i < len(raw):
            t, x = raw[i] + 256 * raw[i + 1], raw[i + 2]
            if header == 3:
                n, b = (x & 127) + 1, 1 + (x >> 7)
                p = extreme(raw, i + 3, i + 3 + n) - i - 3
            else:
                p, n, b = x, x + raw[i + 3], 2
            i += header
            for j, z in enumerate(raw[i:i+n]):
                decoded[t, z & 127] = (-1 if z >= 128 else 1) * (3 - b if j < p else b)
            i += n
        assert decoded == data


def check_ends(data, r, compact, gaps=False):
    """Encode a row mask and verify group ends with signed byte addressing."""
    buckets = {}
    bits = 16 - 2 * r
    limit = 1 << bits
    assert compact or not gaps
    for (t, a), delta in data.items():
        h = 2 * (abs(delta) - 1) + (delta < 0)
        assert 0 <= h < 2 * r
        buckets.setdefault(t, {}).setdefault(h, []).append(a)
    raw = bytearray()
    dummy = []
    out = 0
    for t, groups in sorted(buckets.items()):
        mask = sum(1 << h for h in groups)
        if compact:
            if gaps:
                while t - out >= limit:
                    raw.extend((limit - 1).to_bytes(2, "little"))
                    out += limit
                    dummy.append(out - 1)
            delta = t - out
            assert 0 <= delta < limit
            raw.extend((delta | (mask << bits)).to_bytes(2, "little"))
            if gaps:
                out = t + 1
        else:
            raw.extend((t & 255, t >> 8, mask))
        for h, cols in sorted(groups.items()):
            raw.extend(cols)
            raw[-1] |= 128
    assert len(dummy) <= (65535 - len(buckets)) // limit
    assert len(raw) == (3 - compact) * len(buckets) + len(data) + 2 * len(dummy)
    j, operations, decoded = 0, 0, {}
    out, skipped = 0, []
    while j < len(raw):
        t = raw[j] + (raw[j+1] << 8)
        j += 2
        if compact:
            mask, t = divmod(t, 1 << bits)
            if gaps:
                t += out
                out = t + 1
                assert out <= 65535
                if not mask:
                    assert t not in buckets
                    skipped.append(t)
                    continue
        else:
            mask = raw[j]
            j += 1
        assert 0 < mask < 1 << (2*r)
        for h in range(2*r):
            if not mask & (1 << h):
                continue
            while True:
                s = raw[j] if raw[j] < 128 else raw[j] - 256
                j += 1
                offset = (512 if s < 0 else 0) + 4 * s
                key = (t, offset // 4)
                assert key not in decoded
                decoded[key] = (1 + h // 2) * (-1 if h % 2 else 1)
                operations += 4 if s < 0 else 5
                if s < 0:
                    break
    assert skipped == dummy
    assert operations == 5 * len(data) - sum(map(len, buckets.values()))
    assert decoded == data
    return bytes(raw)


def tag(a, b, c, d, e):
    return a | (b << 2) | (c << 4) | (d << 6) | (e << 7)


TAGS = [0] + [tag(a, b, c, d, e)
              for a, b, c in product(range(4), repeat=3)
              if b and (not a or c)
              and len({a, b, c} - {0}) == bool(a) + bool(b) + bool(c)
              for d in ((0, 1) if a else (0,))
              for e in ((0, 1) if c else (1,))]


def pack3(data):
    if not data:
        return b""
    groups = {v: sorted(k for k in data if abs(data[k]) == v) for v in (1, 2, 3)}
    a, c, b = sorted(groups, key=lambda v: len(groups[v]))
    x, y, z = groups[a][::-1], groups[b], groups[c][::-1]
    d = bool(x) and x[-1] < y[0]
    e = not z or y[-1] > z[0]
    h = tag(a if x else 0, b, c if z else 0, d, e)
    assert h in TAGS
    return bytes((h,)) + records(x + y + z, data)


def unpack3(raw):
    if not raw:
        return {}
    h = raw[0]
    a, b, c, d, e = h & 3, (h >> 2) & 3, (h >> 4) & 3, (h >> 6) & 1, h >> 7
    keys, signs = unpack(raw[1:])
    n = len(keys)
    if n <= 3:
        p, q = int(bool(a)), n - bool(c)
    else:
        j = n // 2 - 1 if a else 0
        assert keys[j] < keys[j + 1]
        p = extreme(keys, 0, j + 2) + d
        q = extreme(keys, j, n, True) + e
    return {k: signs[k] * (a if i < p else b if i < q else c)
            for i, k in enumerate(keys)}


def check_tags():
    assert len(set(TAGS)) == len(TAGS) == 40
    assert unpack3(b"") == {}
    for h in TAGS[1:]:
        a, b, c, d, e = h & 3, (h >> 2) & 3, (h >> 4) & 3, (h >> 6) & 1, h >> 7
        # A last below B first iff d, C first below B last iff e.
        items = [(1 if d else 5, a)] if a else []
        items += [(3, b), (4, b), (6, b)]
        if c:
            items += [(2 if e else 7, c)]
        data = {(0, key): v for key, v in items}
        assert unpack3(bytes((h,)) + records(data, data)) == data


def permuted(items, index):
    pool = sorted(items)
    assert 0 <= index < factorial(len(pool))
    while pool:
        pos, index = divmod(index, factorial(len(pool) - 1))
        yield pool.pop(pos)


def rank(keys):
    pool, n = sorted(keys), 0
    for k in keys:
        i = pool.index(k)
        n = n * len(pool) + i
        pool.pop(i)
    return n


def order3(data):
    keys = sorted(data)
    head, remaining = keys[:10], keys[10:]
    assert len(head) >= 7
    rest = pack3({k: data[k] for k in remaining})
    index = TAGS.index(rest[0] if rest else 0)
    for k in head:
        index = 3 * index + abs(data[k]) - 1
    return records(permuted(head, index), data) + rest[1:]


def restore3(raw):
    head, signs = unpack(raw[:30])
    index = rank(head)
    out = {}
    for k in sorted(head, reverse=True):
        index, d = divmod(index, 3)
        out[k] = signs[k] * (d + 1)
    if index:
        out.update(unpack3(bytes((TAGS[index],)) + raw[30:]))
    return out


def test(data):
    if all(abs(d) <= 2 for d in data.values()):
        raw = pack2(data)
        extra = len(data) <= 3 and any(abs(d) == 2 for d in data.values())
        assert len(raw) == 3 * len(data) + extra and unpack2(raw) == data
        check_rows(data)
    for r in (1, 2, 3):
        if all(abs(d) <= r for d in data.values()):
            check_ends(data, r, False)
            if all(t < (1 << (16 - 2*r)) for t, a in data):
                check_ends(data, r, True)
    raw = pack3(data)
    assert len(raw) == 3 * len(data) + bool(data) and unpack3(raw) == data
    if len(data) >= 7:
        raw = order3(data)
        assert len(raw) == 3 * len(data) and restore3(raw) == data


if __name__ == "__main__":
    check_arithmetic()
    check_binary16()
    check_addressing()
    check_tags()
    assert 40 * 3**10 < factorial(10)
    assert {u * (u+1) // 2 - 1 + d for u in range(1, 22)
            for d in range(u+1)} == set(range(252))
    example = {(513, 0): 1, (513, 127): 1, (513, 35): -2}
    assert check_ends(example, 2, False) == bytes.fromhex("01 02 09 00 ff a3")
    for r in (1, 2, 3):
        row = (1 << (16 - 2*r)) - 1
        for gap in (0, 1, row - 1, row, row + 1, row + 2, 65534):
            check_ends({(gap, 0): -r}, r, True, gaps=True)
        check_ends({(0, 127): 1, (row + 2, 126): -min(r, 2),
                    (row + 3, 0): r, (65534, 64): -r}, r, True, gaps=True)
        for mask in range(1, 1 << (2*r)):
            data = {(row, 127-h): (h//2+1)*(-1)**h
                    for h in range(2*r) if (mask >> h) & 1}
            check_ends(data, r, True)
    test({})
    for choices, end in (((-2, -1, 1, 2), 5), ((-3, -2, -1, 1, 2, 3), 4)):
        for n in range(1, end + 1):
            for seq in product(choices, repeat=n):
                test({(65534 if i % 2 else 0, 127-i): d for i, d in enumerate(seq)})
    for seq in product((1, 2, 3), repeat=7):
        test({(4, i): x if i % 2 else -x for i, x in enumerate(seq)})
    for n in range(8, 33):
        for cut in range(n + 1):
            test({(i // 3, i): (-1)**i * (1 if i < cut else 2 + i % 2)
                  for i in range(n)})
    for v in (-3, -2, -1, 1, 2, 3):
        test({(65534, a): v for a in range(128)})
    print("OK, int16 and binary16 bounds, 2/3 magnitudes, row headers, group ends and 40 permutation tags")
