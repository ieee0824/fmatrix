"""17 bits as direct 9-bit physical S + 8-bit T selector; 72 helper bytes.

pair17.py is used for reference construction and the independent cross-check.
The runtime decoder indices() uses only H, integer operations and a few constants.
"""

from collections import Counter
from itertools import combinations
import pair17 as ref


# These numbers refer to the relative triple ranks 7*phase+type of pair17.py.
# Consecutive runs deliberately share endpoints. See DIRECT17.md.
FOUR = [9, 11, 54, 8, 10, 12, 7, 15, 13, 14, 16, 21, 18, 17, 22, 23,
        28, 29, 25, 19, 20, 24, 31, 26, 27, 38, 33, 34, 40, 41]
START = [0, 3, 6, 9, 15, 12, 18, 22, 25, 28]
assert sorted(FOUR) == sorted(ref.HELPER[84:])


def make_helper():
    six = [[], [], []]
    for i in range(42):
        s, t = ref.HELPER[2*i:2*i+2]
        a, st = divmod(s, 7)
        b, tt = divmod(t, 7)
        six[st].append(((b - a) % 11) + 16 * tt)
    assert list(map(len, six)) == [19, 10, 13]
    four = [16 * (v % 7) + v // 7 for v in FOUR]
    h = bytes(sum(six, []) + four)
    assert len(h) == 72
    return h


H = make_helper()


def mixed(a, c, sign):
    d = a - c - 1
    if d < 0:
        d += 11
    return 2 * (10*c + d) + sign


def tri_id(base, phase, signs):
    p = phase + (base & 15)
    if p >= 11:
        p -= 11
    return 220 + 8*(11*(base >> 4)+p) + signs


def triple_offsets(base):
    # Preparation / validity check only. 7 bytes if kept in a separate array.
    t = base >> 4
    a = base & 15
    return tuple((a + i) % 11 for i in ref.points(ref.CAT[t]))


def start(delta):
    if delta == 5:
        return 15
    if delta == 6:
        return 12
    return 3 * (delta - 1) + (delta >= 8)


def offsets(p, k):
    # p = min(delta,11-delta), 1..5. Output u,v in 1..5.
    n = 5 - p
    if k < 3*n:
        u, v = 1 + k // 3, 1 + k % 3
        v += v >= p
        v += v >= p + u
    else:
        q = k - 3*n
        u, v = 1 + n + (q >> 2), 1 + (q & 3)
        v += v >= p
    return u, v


def indices(word, checked=True):
    """No masks, per-S table or variable-size list in the fast path."""
    s, v = word & 511, word >> 9
    if checked and (s >= 484 or not 0 <= v <= 255):
        return None
    if s >= 220:
        t, phase = divmod((s - 220) >> 3, 11)
        lo = 0 if t == 0 else (19 if t == 1 else 29)
        i = lo + (v >> 3)
        if checked and i >= (19 if t == 0 else (29 if t == 1 else 42)):
            return None
        return s, tri_id(H[i], phase, v & 7)
    c, d = divmod(s >> 1, 10)
    delta = d + 1
    a = c + delta
    if a >= 11:
        a -= 11
    p = min(delta, 11 - delta)
    m = 2 * (15 + p)
    if v < m:
        u, w = offsets(p, v >> 1)
        if delta > 5:
            u, w = w, u
        b, other = a + u, c + w
        b -= 11 * (b >= 11)
        other -= 11 * (other >= 11)
        return s, mixed(b, other, v & 1)
    if v < m + 10 - delta:
        b = a + 1 + v - m
        if checked and ((s & 1) or b >= c):
            return None
        return s, mixed(b, c, 1)
    j = (v >> 3) - 2 + start(delta)
    if j >= 30:
        j -= 30
    base = H[42+j]
    if checked and delta in triple_offsets(base):
        return None
    return s, tri_id(base, c, v & 7)


def relabel(old):
    if old < 220:
        return old
    z, f = divmod(old - 220, 8)
    a, t = divmod(z, 7)
    return 220 + 8*(11*t+a) + f


def selector(s, t):
    """Left preparation from the chosen pair of physical entries."""
    if s >= 220:
        typ, phase = divmod((s - 220) >> 3, 11)
        base, sign = divmod(t - 220, 8)
        target, rot = divmod(base, 11)
        k = H.index(16*target + (rot-phase) % 11, (0, 19, 29)[typ], (19, 29, 42)[typ])
        return 8 * (k - (0, 19, 29)[typ]) + sign
    c, d = divmod(s >> 1, 10)
    delta = d + 1
    a = (c + delta) % 11
    if t >= 220:
        base, sign = divmod(t - 220, 8)
        target, rot = divmod(base, 11)
        k = FOUR.index(7*((rot-c) % 11) + target)
        return 8 * (2 + (k - start(delta)) % 30) + sign
    other, diff = divmod(t >> 1, 10)
    b = (other + diff + 1) % 11
    p = min(delta, 11 - delta)
    if other == c:
        assert a < b < c and (s & 1) == 0 and (t & 1) == 1
        return 2 * (15 + p) + b - a - 1
    u, w = (b - a) % 11, (other - c) % 11
    if delta > 5:
        u, w = w, u
    assert 1 <= u <= 5 and 1 <= w <= 5 and w not in (p, p + u)
    before = 3 * min(u - 1, 5 - p) + 4 * max(0, u - 1 - (5 - p))
    within = w - 1 - (w > p) - (w > p + u)
    return 2 * (before + within) + (t & 1)


def verify():
    for delta in range(1, 11):
        p = min(delta, 11 - delta)
        bound = 2*(15+p) + 10 - delta
        k = (bound + 7) // 8 - 2
        assert start(delta) == START[delta - 1]
        assert all(delta in triple_offsets(H[42+(start(delta)+j) % 30]) for j in range(k))
        expected = {(u, v) for u in range(1, 6) for v in range(1, 6)
                    if v not in (p, p + u)}
        assert {offsets(p, i) for i in range(15+p)} == expected
    table = {relabel(i): m for i, m in enumerate(ref.TABLE)}
    assert set(table) == set(range(836))
    all_codes, all_rows, used = set(), set(), Counter()
    examples = {}
    for word in range(1 << 17):
        pair = indices(word)
        if pair is None:
            continue
        s, t = pair
        assert pair == indices(word, False)
        assert selector(s, t) == word >> 9
        assert s == word & 511 and s in range(484) and t in range(836)
        assert table[s] & table[t] == 0
        row = table[s] | table[t]
        assert row not in all_rows
        all_rows.add(row)
        all_codes.add(word)
        used[s] += 1
        h = ((row >> 11) & row).bit_count()
        examples.setdefault(h, (format(word, "017b"), s, t, ref.points(table[s]), ref.points(table[t])))
    assert len(all_rows) == len(all_codes) == 74613
    assert len(used) == 484 and max(used.values()) == 256
    for row in combinations(range(22), 6):
        x = ref.bits(row)
        i, j = ref.indices(ref.encode(x))
        s, t = relabel(i), relabel(j)
        word = s | (selector(s, t) << 9)
        assert word in all_codes and indices(word) == (s, t)
    print("direct 9+8", len(all_rows), "S", len(used), "T", len(table),
          "max", max(used.values()), "helper", len(H), "bytes", 6 * len(table) + len(H))
    print("examples", examples)
    print("helper", H.hex())


if __name__ == '__main__':
    verify()
