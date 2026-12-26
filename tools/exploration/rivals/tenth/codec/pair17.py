"""17-bit support code with 11 two-point colors and a 114-byte decoder."""

from itertools import combinations
from math import comb


MASK = 2047


def points(x):
    return [i for i in range(x.bit_length()) if x >> i & 1]


def bits(indices):
    return sum(1 << i for i in indices)


def rotate(x, delta):
    delta %= 11
    return ((x << delta) & MASK) | (x >> (11 - delta))


def representative(x):
    return min(rotate(x, j) for j in range(11))


def reps(k):
    return sorted({representative(bits(c)) for c in combinations(range(11), k)})


TRI = reps(3)
FOUR = reps(4)
SIX = reps(6)
assert (len(TRI), len(FOUR), len(SIX)) == (15, 30, 42)
TYPE = {rotate(x, j): t for t, x in enumerate(TRI) for j in range(11)}
ORIENTED = [[(s, x ^ s) for s in sorted(TYPE) if s & x == s] for x in SIX]
REMOVALS = [[(x ^ (1 << c), c) for c in points(x)] for x in FOUR]


def search():
    need4 = [bits({TYPE[s] for s, c in row}) for row in REMOVALS]
    need6 = [{(1 << TYPE[s]) | (1 << TYPE[t]) for s, t in row} for row in ORIENTED]
    first = None
    for k in range(1, 16):
        for choice in combinations(range(15), k):
            allow = bits(choice)
            if not all(allow & z for z in need4):
                continue
            if not all(any(allow & z == z for z in row) for row in need6):
                continue
            possible_s = [bits({TYPE[s] for s, t in row if allow >> TYPE[t] & 1}) & allow
                          for row in ORIENTED]
            for nfirst in range(1, k + 1):
                left = next((sel for sel in combinations(choice, nfirst)
                             if all(bits(sel) & z for z in possible_s)), None)
                if left is not None:
                    break
            candidate = (nfirst, left, choice)
            if first is None or candidate < first:
                first = candidate
        if first is not None:
            _, left, choice = first
            return list(left), list(left) + sorted(set(choice) - set(left))
    raise AssertionError


LEFT, ALLOW = search()
K = len(ALLOW)
SIZE = 220 + 88 * K
CAT = [TRI[i] for i in ALLOW]
RID = {rotate(x, a): K*a + t for t, x in enumerate(CAT) for a in range(11)}


def prime():
    # Decoder constants and two separate encoder-only maps.
    six, four, enc6, enc4 = [], [], {}, {}
    for i, row in enumerate(ORIENTED):
        s, t = next((s, t) for s, t in row if TYPE[s] in LEFT and TYPE[t] in ALLOW)
        six.extend((RID[s], RID[t]))
        for a in range(11):
            enc6[rotate(s | t, a)] = i, a
    for i, row in enumerate(REMOVALS):
        t, c = next((t, c) for t, c in row if TYPE[t] in ALLOW)
        four.append(RID[rotate(t, -c)])
        for a in range(11):
            enc4[rotate(t | (1 << c), a)] = i, (a + c) % 11
    return bytes(six + four), enc6, enc4


HELPER, ENC6, ENC4 = prime()
assert len(HELPER) == 114


def decode6tri(base, phase, signs):
    idx = base + K * phase
    if idx >= 11*K:
        idx -= 11*K
    return 220 + 8 * idx + signs


def pair_atom(double, single, sign):
    # These two labels are distinct in every encoded input.
    delta = double - single - 1
    if delta < 0:
        delta += 11
    return 2 * (10 * single + delta) + sign


def pair_labels(rank):
    a, gap = divmod(rank, 5)
    b = a + gap + 1
    return a, b if b < 11 else b - 11


def indices(word):
    """Fast path for encoded words. This routine assumes valid inputs."""
    if word & 65536:  # 1 double + 4 singles
        i = (word >> 11) & 31
        y = (word >> 4) & 127
        s = 2 * y + (word & 1)
        t = decode6tri(HELPER[84+i], y // 10, (word >> 1) & 7)
        return s, t
    if word < (42 << 10):  # 6 singles
        i = word >> 10
        a = (word >> 6) & 15
        return (decode6tri(HELPER[2*i], a, word & 7),
                decode6tri(HELPER[2*i+1], a, (word >> 3) & 7))
    if word >= (48 << 10):  # 2 doubles + 2 singles
        a, b = pair_labels((word >> 8) & 63)
        c, d = pair_labels((word >> 2) & 63)
        return pair_atom(a, c, word & 1), pair_atom(b, d, (word >> 1) & 1)
    # 3 doubles, split c between the two triples
    a, b, c = word & 15, (word >> 4) & 15, (word >> 8) & 15
    return pair_atom(a, c, 0), pair_atom(b, c, 1)


def table_order():
    masks = [0] * SIZE
    for a in range(11):
        for b in range(11):
            if a == b:
                continue
            for sign in (0, 1):
                masks[pair_atom(a, b, sign)] = (2049 << a) | (1 << (b + 11*sign))
    for phase in range(11):
        for t, tri in enumerate(CAT):
            local = [(a + phase) % 11 for a in points(tri)]
            for sig in range(8):
                idx = decode6tri(t, phase, sig)
                masks[idx] = bits(a + 11*((sig >> j)&1) for j, a in enumerate(local))
    assert len(set(masks)) == SIZE and all(x.bit_count() == 3 for x in masks)
    return masks


TABLE = table_order()


def signs(up, base, phase):
    return bits(j for j, a in enumerate(points(CAT[base % K]))
                if (up >> ((a + base // K + phase) % 11)) & 1)


def encode_pair(x):
    a, b = points(x)
    if b - a > 5:
        a, b = b, a
    return 5 * a + (b - a) % 11 - 1


def encode(x):
    down, up = x & MASK, x >> 11
    doubles, singles = down & up, down ^ up
    h = doubles.bit_count()
    if h == 0:
        i, phase = ENC6[singles]
        u = signs(up, HELPER[2*i], phase)
        v = signs(up, HELPER[2*i+1], phase)
        return (i << 10) | (phase << 6) | (v << 3) | u
    if h == 1:
        i, single = ENC4[singles]
        y = pair_atom(points(doubles)[0], single, 0) >> 1
        v = signs(up, HELPER[84+i], single)
        return 65536 | (i << 11) | (y << 4) | (v << 1) | ((up >> single) & 1)
    if h == 2:
        r, z = encode_pair(doubles), encode_pair(singles)
        c, d = pair_labels(z)
        return (48 << 10) | (r << 8) | (z << 2) | (((up >> d)&1) << 1) | ((up >> c)&1)
    a, b, c = points(doubles)
    return (44 << 10) | (c << 8) | (b << 4) | a


def main():
    print("left classes", LEFT, "allowed", ALLOW, "physical", SIZE, "helper", len(HELPER))
    print("triples", [points(x) for x in CAT])
    used_s, used_t, codes = set(), set(), set()
    tally = [0, 0, 0, 0]
    examples = {}
    for subset in combinations(range(22), 6):
        x = bits(subset)
        word = encode(x)
        assert 0 <= word < 131072 and word not in codes
        codes.add(word)
        i, j = indices(word)
        assert TABLE[i] & TABLE[j] == 0 and TABLE[i] | TABLE[j] == x
        used_s.add(i)
        used_t.add(j)
        h = ((x >> 11) & x).bit_count()
        tally[h] += 1
        examples.setdefault(h, (format(word, "017b"), i, j, points(TABLE[i]), points(TABLE[j])))
    assert len(codes) == comb(22, 6)
    assert len(used_s | used_t) == SIZE
    print("tally", tally, "S", len(used_s), "T", len(used_t), "union", len(used_s | used_t))
    print("bytes", 6*SIZE + len(HELPER), "examples", examples)
    print("helper", HELPER.hex())


if __name__ == '__main__':
    main()
