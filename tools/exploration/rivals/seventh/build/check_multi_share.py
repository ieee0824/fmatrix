"""MULTI_SHARE.md の有限例。Python 3.9 以降、外部パッケージ不要。"""
from collections import Counter
from itertools import combinations, product
from math import comb, prod
from random import Random


def bitwidth(n):
    assert n >= 1
    return (n - 1).bit_length()


def counts(n, s, p):
    """n 列中 s 個を印とするとき、p 列の投影数と反転対象数を返す。"""
    assert 1 <= s <= n // 2 and 0 <= p < n
    a = sum(comb(p, k) for k in range(max(0, p - n + s), min(s, p) + 1))
    m = min(p, 2 * s)
    r = sum(comb(m, k) for k in range(max(0, m - s), min(s, m) + 1))
    return a, r


def mask(indices):
    return sum(1 << i for i in indices)


def fixed_order(p, k):
    """隣接する二つが1列の交換である、層内の再帰順序。"""
    if not k or k == p:
        return [(1 << k) - 1]
    head = 1 << (p - 1)
    return fixed_order(p - 1, k) + [
        head | x for x in reversed(fixed_order(p - 1, k - 1))
    ]


def check_centres():
    tests = 0
    for n in range(2, 10):
        for s in range(1, n // 2 + 1):
            whole = [mask(xs) for xs in combinations(range(n), s)]
            for p in range(n):
                a, r = counts(n, s, p)
                visible = {x & ((1 << p) - 1) for x in whole}
                assert len(visible) == a
                layers = []
                for k in range(max(0, p - n + s), min(p, s) + 1):
                    layer = fixed_order(p, k)
                    if len(layers) % 2:
                        layer.reverse()
                    layers.append(layer)
                seq = [x for layer in layers for x in layer]
                assert len(seq) == a and set(seq) == visible
                assert all(bin(x ^ y).count("1") in (1, 2)
                           for x, y in zip(seq, seq[1:]))
                if p:
                    # 対ごとに各座標の和 0,1,2 をそのまま分類する。
                    ct = Counter((x & y, x ^ y) for x, y in combinations(visible, 2))
                    assert 2 * max(ct.values()) == r, (n, s, p)
                    flip = (1 << min(p, 2 * s)) - 1
                    assert ct[0, flip] * 2 == r
                else:
                    assert a == r == 1
                tests += 1
    for T in range(-9, 10):
        for X in range(-12, 13):
            h = (T + 1) // 2
            assert (T - X) - h == -(X - h) - (T & 1)
    print("centres and layer transitions", tests)


def parts(total, cap, length):
    """正の部分を大きい順に並べ、個数は length 以下とする。"""
    if total == 0:
        yield ()
        return
    if length == 0 or total > cap * length:
        return
    for k in range(min(total, cap), 0, -1):
        for tail in parts(total - k, k, length - 1):
            yield (k,) + tail


def local_bound(n, s, groups):
    """各表だけを見た列配分の全分割から、独立に下界を得る。"""
    f = (n - 1) * groups
    full, signed = {}, {}
    info = {}
    for width in range(1, f + 1):
        rows = []
        for split in parts(width, n - 1, groups):
            ar = [counts(n, s, p) for p in split]
            N = prod(a for a, _ in ar)
            R = prod(r for _, r in ar)
            assert R % 2 == 0
            rows.append((N, N - R // 2, split))
        full[width] = min(row[0] for row in rows)
        signed[width] = min(row[1] for row in rows)
        info[width] = sorted(rows)
        h, v = divmod(width, n - 1)
        if n == 4:
            assert full[width] == 6 ** h * 2 ** v == 2 * signed[width]
        elif n == 5:
            assert full[width] == 5 ** h * (v + 1)
            assert signed[width] == full[width] - 2 ** (h + int(v > 0) - 1)
        elif n == 8:
            av = (1, 2, 4, 8, 16, 30, 50)
            assert full[width] == 70 ** h * av[v] == 2 * signed[width]
    for prices in (full, signed):
        diffs = [prices[t + 1] - prices[t] for t in range(1, f)]
        assert diffs == sorted(diffs)
    return full, signed, info


def lower_dp(f, g, full, signed, extra_constant):
    """別定数なしの場合は先頭を全数表とし、全幅の最適分割を求める。"""
    layer = {0: 0}
    for i in range(g):
        prices = signed if extra_constant or i else full
        nxt = {}
        for prev, cost in layer.items():
            for width in range(1, f - prev - (g - i - 1) + 1):
                k = prev + width
                nxt[k] = min(nxt.get(k, float("inf")), cost + prices[width])
        layer = nxt
    return layer[f]


def blocks(copies, width):
    return [tuple(width if i == j else 0 for i in range(len(copies)))
            for j, cnt in enumerate(copies) for _ in range(cnt)]


def examples():
    # 各項目は n, 選択数列, 各小組の担当幅, 別加算時の件数,
    # 別加算なしの件数, 独立ビット数, 連結ビット数。
    quota4 = (2,) * 10
    yield 4, quota4, blocks((5, 5), 3), 7776, 11664, 26, 26
    yield 4, quota4, blocks((3, 3, 3), 3) + [(1, 1, 1)], 648, 864, 27, 27
    yield 4, quota4, blocks((2, 2, 2, 3), 3) + [(1, 1, 1, 0)], 216, 252, 29, 27
    yield 4, quota4, blocks((2,) * 5, 3), 90, 108, 30, 26
    quota5 = (4,) * 6 + (1,) * 2
    yield 5, quota5, blocks((4, 4), 4), 1234, 1242, 20, 19
    yield 5, quota5, blocks((2, 2, 3), 4) + [(2, 2, 0)], 263, 267, 21, 20
    yield 5, quota5, blocks((2,) * 4, 4), 92, 94, 20, 19
    yield (5, quota5, blocks((1, 1, 1, 1, 2), 4)
           + [(2, 2, 0, 0, 0), (0, 0, 2, 2, 0)], 75, 77, 21, 21)
    yield (8, (4,) * 7, blocks((1, 1, 1, 1), 7)
           + [(5, 0, 0, 2), (0, 5, 0, 2), (0, 0, 6, 1)], 4970, None, 48, 45)


def layout(n, quotas, alloc):
    assert len(alloc) == len(quotas)
    g = len(alloc[0])
    panels = [[] for _ in range(g)]
    for j, (r, pieces) in enumerate(zip(quotas, alloc)):
        assert len(pieces) == g and sum(pieces) == n - 1
        cursor = n * j
        for panel, p in zip(panels, pieces):
            if p:
                panel.append((n, min(r, n - r), tuple(range(cursor, cursor + p))))
            cursor += p
    assert all(panels)
    return panels


def panel_states(panel):
    """右の値と独立に符号を決める。正の代表の後に単独項目を置く。"""
    choices, flip, domain = [], 0, 0
    N = R = 1
    for n, s, cols in panel:
        p = len(cols)
        a, r = counts(n, s, p)
        N, R = N * a, R * r
        domain |= mask(cols)
        flip |= mask(cols[:min(2*s, p)])
        choices.append([mask(xx) for k in range(max(0, p - n + s), min(s, p) + 1)
                        for xx in combinations(cols, k)])
    states = sorted(sum(row) for row in product(*choices))
    possible = set(states)
    assert len(possible) == len(states) == N
    paired = [x for x in states if not x & ~flip and x ^ flip in possible]
    assert len(paired) == R and R % 2 == 0
    first = [x for x in paired if x < x ^ flip]
    rest = sorted(possible - set(paired))
    canon = first + rest
    D = N - R // 2
    assert len(first) == R // 2 and len(canon) == D
    code = {x: i for i, x in enumerate(canon)}
    code.update({x ^ flip: D + i for i, x in enumerate(first)})
    assert set(code) == possible and set(code.values()) == set(range(N))
    return domain, flip, states, canon, code


def read(table, z, parity):
    if z < len(table):
        return table[z]
    return -table[z - len(table)] - parity


def weighted(mask_value, weights):
    t = 0
    while mask_value:
        bit = mask_value & -mask_value
        t += weights[bit.bit_length() - 1]
        mask_value -= bit
    return t


def verify_right(n, quotas, specs, extra_constant, expected, B, rng):
    d = sum(quotas)
    w = bitwidth(255 * d + 1)
    M = 1 << (4 * w)
    bias = 128 * d

    def pack(v):
        return sum(x << (i * w) for i, x in enumerate(v)) % M

    raw = [pack(row) for row in B]
    weights = [0] * len(raw)
    offset = pack([bias] * 4)
    for j, r in enumerate(quotas):
        start = j * n
        pivot = start + n - 1
        if 2 * r <= n:
            offset += r * raw[pivot]
            direction = 1
        else:
            offset += sum(raw[start:pivot+1]) - (n-r) * raw[pivot]
            direction = -1
        for pos in range(start, pivot):
            weights[pos] = direction * (raw[pos] - raw[pivot]) % M

    banks = []
    for i, (domain, flip, states, canon, code) in enumerate(specs):
        if not extra_constant and not i:
            h = parity = 0
            kept = states
            code = {x: z for z, x in enumerate(states)}
        else:
            T = weighted(flip, weights) % M
            h, parity = (T + 1) // 2, T & 1
            kept = canon
        offset += h
        table = [(weighted(x, weights) - h) % M for x in kept]
        for x in states:
            assert (read(table, code[x], parity) + h - weighted(x, weights)) % M == 0
        banks.append((domain, code, table, parity))
    assert sum(len(bank[2]) for bank in banks) == expected
    if not extra_constant:
        table = banks[0][2]
        table[:] = [(x + offset) % M for x in table]
        offset = 0

    for trial in range(30):
        marked = 0
        actual = [0] * 4
        for j, r in enumerate(quotas):
            whole = set(range(j*n, (j+1)*n))
            if trial == 0:
                chosen = set(sorted(whole)[:r])
            elif trial == 1:
                chosen = set(sorted(whole)[-r:])
            else:
                chosen = set(rng.sample(sorted(whole), r))
            marks = chosen if 2 * r <= n else whole - chosen
            marked |= mask(marks - {(j+1)*n - 1})
            for pos in chosen:
                for k in range(4):
                    actual[k] += B[pos][k]
        z = offset
        for domain, code, table, parity in banks:
            z += read(table, code[marked & domain], parity)
        z %= M
        got = [((z >> (k * w)) & ((1 << w) - 1)) - bias for k in range(4)]
        assert got == actual, (got, actual)


def main():
    check_centres()
    rng = Random(20261227)
    bounds = {}
    for n, quotas, alloc, centred, folded, bits, mixed in examples():
        groups, g = len(quotas), len(alloc[0])
        f = groups * (n - 1)
        if n not in bounds:
            bounds[n] = local_bound(n, min(quotas[0], n - quotas[0]), groups)
        full, signed, info = bounds[n]
        cost = lower_dp(f, g, full, signed, True)
        if n == 8:
            assert cost == 4900
            assert info[12][0] == (2100, 1050, (7, 5))
            assert info[13][0] == (3500, 1750, (7, 6))
            assert info[12][1][0] == 2240 and info[13][1][0] == 4200
            # 4個の完全な小組と4個の真の部分が必要。
            # 各真の部分は5列以上で、二つは同じ7列に収まらない。
            assert 4 + 4 > groups and min(5 + 5, 5 + 6) > n - 1
            outside = min(sum(signed[x] for x in widths)
                          for widths in parts(f, f, g)
                          if len(widths) == g and widths != (13, 12, 12, 12))
            assert outside == 5110
            assert cost + min(info[x][1][1] - info[x][0][1] for x in (12, 13)) == centred
        else:
            assert cost == centred
            assert lower_dp(f, g, full, signed, False) == folded

        panels = layout(n, quotas, alloc)
        specs = [panel_states(p) for p in panels]
        sizes = [len(row[2]) for row in specs]
        assert sum(bitwidth(t) for t in sizes) == bits
        assert bitwidth(prod(sizes)) == mixed
        assert bitwidth(prod(comb(n, r) for r in quotas)) == {4:26, 5:19, 8:43}[n]
        k = n * groups
        rights = [
            [(-128, -128, -128, -128)] * k,
            [(127, 127, 127, 127)] * k,
            [tuple((-128, 127)[(i+h) % 2] for h in range(4)) for i in range(k)],
            [tuple(rng.randrange(-128, 128) for _ in range(4)) for _ in range(k)]
        ]
        for B in rights:
            verify_right(n, quotas, specs, True, centred, B, rng)
            if folded is not None:
                verify_right(n, quotas, specs, False, folded, B, rng)
        print("n,d,g", k, sum(quotas), g, "states", sizes,
              "bits", bits, mixed, "entries", centred, folded)
    print("all checks passed")


if __name__ == "__main__":
    main()
