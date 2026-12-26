"""6 B の奇数法と列置換案を、標準ライブラリのみで照合。"""
from itertools import combinations, product
from random import Random


R = 4096
Q = 1 << 48
M = Q - 1
U = (1 + R + R**2 + R**3)
BIAS = 2052


def pack(v):
    return sum(x << (12 * c) for c, x in enumerate(v))


def unpack(z, bias):
    return tuple(((z >> (12 * i)) & 4095) - bias for i in range(4))


def fold(t):
    assert -M <= t <= 2 * M
    f = (t + (t >> 48)) & M
    assert (f - t) % M == 0
    return f


def normalize(t):
    assert -(1 << 63) <= t < (1 << 63)
    return fold((t & M) + (t >> 48))


def place(b, i, t):
    b[6 * i:6 * i + 6] = (t & M).to_bytes(6, 'little')


def load(b, i, signed):
    start = 6 * i - 2 * (i & 1)
    assert 0 <= start and start + 8 <= len(b)
    v = int.from_bytes(b[start:start + 8], 'little')
    y = v >> 16 if i & 1 else v & M
    return y - Q if signed and y >= Q // 2 else y


def subset(x):
    a = [0]
    for t in x:
        a.extend([s + t for s in a])
    return a


def direct(b, row):
    return tuple(sum(b[j][c] for j in row) for c in range(4))


def trial(b, widths, mode, all_d, rows):
    assert sum(widths) + 1 == len(b)
    base = pack(b[-1])
    x = [pack(v) - base for v in b[:-1]]
    q = len(widths)
    d = q if all_d else q - 1
    fast = mode != 'canonical'
    centered = mode == 'center'
    # 2W は差分総和から作る。負の算術右シフトは floor。
    twice_w = 32 * base + sum(x)
    top = 2046 - (twice_w >> 37) if centered else BIAS
    assert 14 <= top <= 4095
    bias = (BIAS, BIAS, BIAS, top)
    combined = pack(bias)
    c = 16 * base + combined
    odd = 0
    count = sum(1 << (w - int(i < d)) for i, w in enumerate(widths))
    buf = bytearray(6 * count)
    groups = []
    at = first = 0
    for i, w in enumerate(widths):
        a = x[first:first + w]
        values = subset(a)
        signed = False
        if i < d:
            t = sum(a)
            p = t & 1
            odd += p
            h = (t - p * M) // 2
            assert (2 * h - t) % M == 0
            c += h
            start = -h
            assert start == ((-t) >> 1) + ((t & 1) << 47)
            assert (start & M) == ((((-t) >> 1) ^ (t << 47)) & M)
            size = 1 << (w - 1)
            signed = fast and p == 0
        else:
            h = -c
            start = c
            size = 1 << w
        # 可変の拡張方法を許す場合、D は毎項の折り返しを全て省ける。
        # P も区間が片側に収まるなら省き、それ以外は必ず正規化する。
        no_fold = fast and i < d
        if centered and i >= d:
            start += (odd // 2) * M
            signed = odd & 1
            no_fold = True
            assert 2 * start == twice_w - sum(a) + 2 * combined - signed * M
            partial = twice_w - sum(a)
            assert start == combined + ((partial + 1) >> 1) - ((partial & 1) << 47)
            assert (start & M) == ((combined + (((partial + 1) >> 1) ^ (partial << 47))) & M)
        elif fast and i >= d:
            low = start + min(values)
            span = max(values) - min(values)
            for lo in (0, -Q // 2):
                shift = ((low - lo) // M) * M
                if low + span - shift <= lo + M:
                    start -= shift
                    signed = lo < 0
                    no_fold = True
                    break
        generated = [start if no_fold else normalize(start)]
        for j in range(1, size):
            bit = j & -j
            v = generated[j ^ bit] + a[bit.bit_length() - 1]
            generated.append(v if no_fold else fold(v))
        for j, v in enumerate(generated):
            if signed:
                assert -Q // 2 <= v < Q // 2
            else:
                assert 0 <= v <= M
            assert (v - (values[j] - h)) % M == 0
            place(buf, at + j, v)
        groups.append((at, first, w, signed, values, h))
        at += size
        first += w
    assert at == count

    def read(i, mask):
        off, _, w, signed, _, _ = groups[i]
        negative = i < d and (mask >> (w - 1)) != 0
        u = mask ^ ((1 << w) - 1) if negative else mask
        v = load(buf, off + u, signed)
        return -v if negative else v

    for i, (_, _, _, _, values, h) in enumerate(groups):
        for mask, v in enumerate(values):
            assert (read(i, mask) + h - v) % M == 0
    for row in rows:
        code = sum(1 << j for j in row)
        if all_d and centered:
            z = c + (odd // 2) * M
            assert 2 * z == twice_w + 2 * combined - (odd & 1) * M
            assert -Q // 2 <= z <= M
        else:
            z = normalize(c) if all_d else 0
        for i, (_, j, w, _, _, _) in enumerate(groups):
            z += read(i, (code >> j) & ((1 << w) - 1))
        target = direct(b, row)
        digits = tuple(t + r for t, r in zip(target, bias))
        assert all(0 <= v < R for v in digits)
        xtrue = pack(digits)
        assert (z - xtrue) % M == 0
        k = (z - xtrue) // M
        assert abs(k) <= q + int(all_d) and z >> 48 == k
        assert ((z + (z >> 48)) & M) == xtrue
        assert tuple(t - r for t, r in zip(unpack(z + (z >> 48), 0), bias)) == target


def permutation(sig):
    if 0 in sig:
        low = sig.index(0)
        order = [low] + [i for i in range(4) if i != low]
        return order, 0
    a, b = next((i, j) for i, j in combinations(range(4), 2) if sig[i] == sig[j])
    return [a] + [i for i in range(4) if i not in (a, b)] + [b], 1


def check_permutation():
    counts = [0, 0]
    for sig in product(range(4), repeat=4):
        order, e = permutation(sig)
        assert sig[order[0]] ^ (sig[order[3]] * e) == 0
        counts[e] += 1
        for v in product((0, 1, 4080), repeat=4):
            y = [v[i] for i in order]
            z = (pack(y) + e * y[3]) & M
            assert z >> 36 == y[3]
            assert z - e * (z >> 36) == pack(y)
    assert counts == [175, 81]
    return counts


def check_edges():
    for t in (-M, -M + 1, -1, 0, 1, M - 1, M, M + 1, 2 * M):
        fold(t)
    for t in (-(1 << 63), -7 * M, -2 * M, 0, 6 * M, (1 << 63) - 1):
        assert normalize(t) % M == t % M
    for v in product((4, 5, 4083, 4084), repeat=4):
        x = pack(v)
        for k in range(-6, 7):
            z = x + k * M
            assert (z >> 48) == k and (z + (z >> 48)) & M == x
    # 2048 で全成分最小だと真値 0 になり、正の M のまま復元に失敗する。
    assert ((M + (M >> 48)) & M) != 0
    # 6 B の代表を符号拡張すると、法 M では Q の差が 1 残る。
    assert (M - Q) % M != M % M
    assert 9 * 255 * U >= Q // 2 and 16 * 255 * U < M
    # 28点、基準は27、D1=0..8 から0,8を避けて1..7と9..17を選ぶ。
    # 点0だけ最下位が−126、残りは全成分−128。
    b = [(-126, -128, -128, -128)] + [(-128,) * 4] * 27
    row = tuple(range(1, 8)) + tuple(range(9, 18))
    assert len(row) == 16 and direct(b, row) == (-2048,) * 4
    h = (pack(b[0]) - pack(b[-1])) // 2
    z = normalize(-h) + normalize(16 * pack(b[-1]) + 2048 * U + h)
    assert z == M and unpack(z + (z >> 48), 2048) != direct(b, row)


def main():
    check_edges()
    cases = check_permutation()
    rng = Random(6719)
    plans = [(9, 9, 9), (10, 9, 8), (10, 11, 10), (11, 11, 9),
             (7, 7, 7, 6), (8, 8, 8, 7), (6, 6, 6, 5, 4), (7, 7, 6, 6, 5)]
    runs = tests = 0
    for widths in plans:
        n = sum(widths) + 1
        lo, hi = (-128,) * 4, (127,) * 4
        rights = [[lo] * n, [hi] * n, [lo] * (n - 1) + [hi], [hi] * (n - 1) + [lo],
                  [(127, -128, 127, -128) if j % 2 else (-128, 127, -128, 127) for j in range(n)]]
        rights.extend([[tuple(rng.randrange(-128, 128) for _ in range(4)) for _ in range(n)]
                       for _ in range(4)])
        rows = [tuple((i + j) % n for j in range(16)) for i in range(n)]
        rows.extend(tuple(rng.sample(range(n), 16)) for _ in range(40))
        for b, mode, all_d in product(rights, ('canonical', 'interval', 'center'), (False, True)):
            trial(b, widths, mode, all_d, rows)
            runs += 1
            tests += len(rows)
    print('odd modulus OK', runs, 'table layouts', tests, 'rows', 'permutations', cases)


if __name__ == '__main__':
    main()
