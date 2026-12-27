"""FAST.md の二つの復号規則と、従来の表で生成できた集合の包含を照合する。"""

from collections import Counter
from itertools import combinations, combinations_with_replacement


ONE = [1 << k for k in range(128)]
X, R, Z = ONE[1], ONE[126], ONE[127]
H = 15 << 123
MOD = (1 << 64) - 1
C = 0x8000800080008000
UNIT = 0x0001000100010001
ALT = int("55" * 16, 16)
ODD = int("963c" * 8, 16)


def lanes(mask):
    n = mask.bit_count()
    return (-128 * n, 127 * n, 255 * (mask & ALT).bit_count() - 128 * n,
            128 * (mask & ODD).bit_count() - n)


def packed(mask):
    return sum((v & 65535) << (16 * j) for j, v in enumerate(lanes(mask)))


def linear(mask):
    raw = packed(mask)
    value = (raw - (((raw >> 15) & UNIT) << 16)) & MOD
    assert value == sum(v << (16 * j) for j, v in enumerate(lanes(mask))) & MOD
    if mask.bit_count() <= 1:
        raw8 = raw & (UNIT * 255)
        assert value == (raw8 - (((raw8 >> 7) & UNIT) << 8)) & MOD
    return value


def reference(extra):
    # 元の辺集合を列番号から直接生成。各辺の表内の順序には依存しない。
    items = [0] + ONE[:127 if extra else 128]
    for start in range(0, 126, 3):
        items.extend(a | b for a, b in combinations(ONE[start:start + 3], 2))
    items += [ONE[0] | R, ONE[3] | R] if extra else [R | Z]
    assert len(items) == 256
    rows = {a | b for a, b in combinations_with_replacement(items, 2) if not a & b}
    if extra:
        rows |= {m | Z for m in rows}
    return rows


def six(start):
    return [m << start for m in (1, 2, 4, 6, 5, 3)]


def make_table(n):
    if n == 40:
        t = [m for start in range(6, 126, 3) for m in six(start)]
        t += six(0) + [0] + six(3) + [R, ONE[0] | R, ONE[3] | R]
        assert t[241] == X
    else:
        t = [m for start in range(0, 123, 3) for m in six(start)]
        t += [m << 123 for m in (1, 2, 4, 8, 3, 0, 5, 6, 9, 10)]
        assert t[252] | t[255] == H and not (t[252] & t[255])
    assert len(set(t)) == len(t) == 256
    assert max(m.bit_count() for m in t) == 2
    return t


def corner40(i, j):
    s = ((i & 15) << 4) | (j & 15)
    u = s >> 1
    bias = Z if s & 1 else 0
    if u < 49:
        a, b = 240 + u // 7, 246 + u % 7
    elif u < 51:
        a = 240 + 7 * (u - 49)
        b = a + 3
    elif u < 64:
        a, b = 253, 240 + u - 51
    elif u < 66:
        a, b = 254 + u - 64, 243 + 7 * (u - 64)
    elif u < 72:
        a, b = 254, 247 + u - 66
    elif u < 77:
        a, b = 255, 241 + u - 72
    elif u < 117:
        a = 6 * (u - 77)
        b = a + 3
    else:
        a, b = u - 117, 253
        bias |= X
    return a, b, bias


def corner41(i, j):
    s = 10 * (i - 246) + (j - 246)
    if s < 32:
        a = (251, 246, 248, 252)[s & 3]
        b = (251, 247, 249, 255)[(s >> 2) & 3]
        return a, b, Z if s >= 16 else 0
    if s < 73:
        a = 6 * (s - 32)
        return a, a + 3, 0
    return 6 * (s - 73), 251, H


def check(n, old, expanded):
    t = make_table(n)
    lt = [linear(m) for m in t]
    constants = {m: (C + linear(m)) & MOD for m in (0, X, Z, X | Z, H, H | Z)}
    rows = set()
    counts = Counter()
    used = Counter()
    for word in range(65536):
        i, j = word & 255, word >> 8
        r = j - 6 * ((171 * i) >> 10)
        corner = (i & j) >= 240 if n == 40 else min(i, j) >= 246
        same = (r & 0xffffffff) < 6
        assert corner == (min(i, j) >= 6 * n)
        assert same == (i // 6 == j // 6)
        subtract = False
        if corner:
            counts["corner"] += 1
            a, b, bias = (corner40 if n == 40 else corner41)(i, j)
        elif same:
            counts["same"] += 1
            if n == 40:
                a, b, bias = i, 247 + r, X
            else:
                a, b, bias = i, 246 + min(r, 4), H | (Z if r == 5 else 0)
                subtract = True
        else:
            counts["direct"] += 1
            a, b, bias = i, j, Z if i > j else 0
        assert 0 <= a < 256 and 0 <= b < 256
        # 各整数係数が常に 0 または 1 であることを集合演算で検査する。
        if subtract:
            assert not t[b] & ~bias
            assert not t[a] & bias
            mask = t[a] | (bias ^ t[b])
        else:
            assert not t[a] & t[b]
            assert not (t[a] | t[b]) & bias
            mask = t[a] | t[b] | bias
        total = lt[a] + (-lt[b] if subtract else lt[b]) + constants[bias]
        assert ((total & MOD) ^ C) == packed(mask)
        assert mask not in rows, (n, i, j, hex(mask))
        if corner or same:
            path = "corner" if corner else "same"
            used["old", path] += int(mask in old)
            used["expanded", path] += int(mask in expanded)
        rows.add(mask)
    assert len(rows) == 65536 and old <= rows
    assert all(m < 1 << 128 for m in rows)
    weights = Counter(m.bit_count() for m in rows)
    hist = [weights[k] for k in range(max(weights) + 1)]
    routes = [counts[s] for s in ("direct", "same", "corner")]
    assert used["old", "same"] == 0 and used["old", "corner"] == (130 if n == 40 else 70)
    if n == 40:
        assert routes == [63840, 1440, 256], routes
        assert hist == [1, 128, 8128, 24278, 24639, 8362], hist
        assert expanded <= rows
        assert used["expanded", "same"] == 0 and used["expanded", "corner"] == 234
    else:
        assert routes == [63960, 1476, 100], routes
        assert hist == [1, 128, 8128, 24036, 24605, 8638], hist
        witness = ONE[0] | ONE[3] | R
        assert witness in expanded and witness not in rows
    print(n, "unique", len(rows), "weights", hist, "routes", routes,
          "old", len(old & rows), "expanded", len(expanded & rows))
    return rows


def normalized40(original, expanded, narrow=False):
    t = make_table(40)
    lt = [linear(m) for m in t]
    masks = (0x003e403f403fc037, 0x9b80c000403f403f,
             0x9f801f009f809f80, 0xfbc1e077e0009f80)
    prefix = (0, 26, 48, 74)
    direct_corner = set()
    for u in range(77):
        s = 2 * u
        a, b, _ = corner40(240 + s // 16, 240 + s % 16)
        direct_corner.update(((a, b), (b, a)))
    if narrow:
        # 旧添字で同じ三つ組を表す二つの方法を交換してから、物理位置へ写す。
        for a, b, u, v in ((253, 245, 254, 241), (253, 252, 255, 248)):
            assert t[a] | t[b] == t[u] | t[v]
            direct_corner.remove((a, b))
            direct_corner.remove((b, a))
            direct_corner.update(((u, v), (v, u)))
        order = [6 * g + r for g in range(40) for r in (0, 5, 4, 2, 1, 3)]
        order += [243, 241, 242, 244, 245, 240, 254, 246,
                  253, 255, 247, 252, 251, 249, 248, 250]
        assert sorted(order) == list(range(256))
        physical = {k: p for p, k in enumerate(order)}
        direct_corner = {(physical[a], physical[b]) for a, b in direct_corner}
        t = [t[k] for k in order]
        lt = [linear(m) for m in t]
        masks = (0x007f007f003f001f, 0x024003fc027e017f,
                 0xff007e003fe00b50, 0xf800fc00fe00fe00)
        prefix = (0, 25, 50, 78)
    assert len(direct_corner) == 153
    # 順序を含む 153 対の補集合からビット列と順位を独立に確認する。
    missing = [s for s in range(256)
               if (240 + s // 16, 240 + s % 16) not in direct_corner]
    assert len(missing) == 103 and missing[-1] == 255
    assert sum(1 << s for s in missing) == sum(m << (64 * j) for j, m in enumerate(masks))
    bias64 = {m: (C + linear(m)) & MOD for m in (0, X, Z, X | Z)}
    rows, direct = set(), set()
    counts = Counter()
    quick = 0
    for word in range(65536):
        i, j = word & 255, word >> 8
        kind = "direct"
        a, b, bias = i, j, Z if i > j else 0
        if narrow and ((i - j + 4) & 0xffffffff) > 8:
            quick += 1
        elif (i & j) >= 240:
            s = 16 * (i - 240) + (j - 240)
            w, r = divmod(s, 64)
            bit = 1 << r
            if masks[w] & bit:
                k = prefix[w] + (masks[w] & (bit - 1)).bit_count()
                assert missing[k] == s
                kind = "corner"
                if k < 80:
                    if narrow:
                        a, b = 3 * k + 2 * (k & 1), 255 - 5 * (k & 1)
                    else:
                        a, b = 3 * k, 250 - 3 * (k & 1)
                    bias = X
                elif k < 102:
                    v = (k - 80) // 2
                    a, b = (v + int(v >= 7), 248) if narrow else (v, 253)
                    bias = X | (Z if k & 1 else 0)
                else:
                    a = b = 247 if narrow else 246
                    bias = Z
        elif i // 6 == j // 6 and (narrow or (i % 6, j % 6) not in ((0, 3), (3, 0))):
            kind = "same"
            a, b, bias = i, (250 if narrow else 247) + (j % 6), X
        assert not (t[a] & t[b] or (t[a] | t[b]) & bias)
        mask = t[a] | t[b] | bias
        assert (((lt[a] + lt[b] + bias64[bias]) & MOD) ^ C) == packed(mask)
        assert mask not in rows, (i, j)
        rows.add(mask)
        counts[kind] += 1
        if kind == "direct":
            direct.add(mask)
    assert direct == expanded - {Z}
    assert rows == original
    assert counts == {"direct": 64073, "same": 1360, "corner": 103}
    assert quick == (63252 if narrow else 0)
    print("narrow" if narrow else "normalized", len(rows), dict(counts),
          "metadata", 4 * 8 + 4, "quick", quick)


if __name__ == "__main__":
    baseline = reference(False)
    enlarged = reference(True)
    assert len(baseline) == 32050 and len(enlarged) == 64074
    assert baseline <= enlarged
    original40 = check(40, baseline, enlarged)
    check(41, baseline, enlarged)
    normalized40(original40, enlarged)
    normalized40(original40, enlarged, narrow=True)
