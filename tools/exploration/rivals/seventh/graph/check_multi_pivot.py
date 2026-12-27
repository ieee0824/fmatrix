"""MULTI_PIVOT.md の有限例を検算する。Python 3.8 以降、標準ライブラリのみ。"""
from fractions import Fraction as F
from itertools import combinations


def solve_eq(coeff, rhs):
    """C x^T=b から、奇分母でのピボット座標用のアフィン復元式を返す。"""
    k = len(coeff[0])
    rows = [list(row) + [v] for row, v in zip(coeff, rhs)]
    piv = []
    for i in range(len(rows)):
        at = next((t for t in range(i, len(rows)) if any(rows[t][:k])), None)
        if at is None:
            assert all(not r[-1] for r in rows[i:])
            break
        rows[i], rows[at] = rows[at], rows[i]
        div = min(x & -x for x in rows[i][:k] if x)
        assert rows[i][-1] % div == 0
        rows[i] = [x//div for x in rows[i]]
        j = next(c for c, x in enumerate(rows[i][:k]) if x % 2)
        assert j not in piv
        piv.append(j)
        p = rows[i][j]
        for t in range(i+1, len(rows)):
            a = rows[t][j]
            if a:
                rows[t] = [p*x-a*y for x, y in zip(rows[t], rows[i])]
    free = [j for j in range(k) if j not in piv]
    rep = {}
    for i in reversed(range(len(piv))):
        row, j = rows[i], piv[i]
        v = [F(row[-1])] + [F(-row[h]) for h in free]
        for h in piv[i+1:]:
            v = [x-row[h]*y for x, y in zip(v, rep[h])]
        rep[j] = [x/row[j] for x in v]
        assert all(x.denominator % 2 for x in rep[j])
    return free, rep


def from_rows(rows):
    """行差を係数とする同次方程式を解き、(2) へ変換する。"""
    x0 = rows[0]
    d = [[x-y for x, y in zip(row, x0)] for row in rows[1:]]
    # 同次方程式のピボット側が最終的な保存側になる。
    omit, null = solve_eq(d, [0]*len(d))
    kept = sorted(null)
    rep = {}
    for t, j in enumerate(omit):
        v = [-null[h][t+1] for h in kept]
        rep[j] = [F(x0[j])-sum(x0[h]*a for h, a in zip(kept, v))]+v
    return kept, rep


def exact_reconstruction(rows, kept, rep):
    for x in rows:
        for j, v in rep.items():
            assert x[j] == v[0]+sum(a*x[h] for a, h in zip(v[1:], kept))


def rank2(rows):
    basis = {}
    for x in rows[1:]:
        mask = sum((a ^ b) << j for j, (a, b) in enumerate(zip(x, rows[0])))
        while mask:
            h = mask.bit_length()-1
            if h not in basis:
                basis[h] = mask
                break
            mask ^= basis[h]
    return len(basis)


def encode(v, width):
    return sum(x << (i*width) for i, x in enumerate(v))


def packed_checks(rows, kept, rep, widths, degree=16):
    """有理式で作った係数を2の冪での剰余へ移し、4出力を同時に復元する。"""
    width = (255*degree).bit_length()
    assert width == 12 and sum(widths) == len(kept)
    mod = 1 << (4*width)
    reduce_q = lambda a: a.numerator * pow(a.denominator, -1, mod) % mod
    residues = {j: [reduce_q(a) for a in v] for j, v in rep.items()}
    k = len(rows[0])
    rights = [[(s,)*4]*k for s in (-128, 127, 0)]
    for j in range(k):
        rights.append([(int(h == j), -int(h == j), 0, 0) for h in range(k)])
    for t in range(7):
        rights.append([tuple((193*j+73*i+47*t+17*j*t) % 256-128 for i in range(4))
                       for j in range(k)])
    checks = 0
    parities = set()
    for right in rights:
        b = [encode(v, width) % mod for v in right]
        bias = 128*degree
        seed = (encode([bias]*4, width)
                + sum(v[0]*b[j] for j, v in residues.items())) % mod
        weights = [(b[h]+sum(v[i+1]*b[j] for j, v in residues.items())) % mod
                   for i, h in enumerate(kept)]
        # 検算では読みやすさのため全 V_j を保持する。
        groups = []
        offset = 0
        for group, w in enumerate(widths):
            cells = weights[offset:offset+w]
            half = group+1 < len(widths)
            if half:
                total = sum(cells) % mod
                center = (total+1)//2
                seed = (seed+center) % mod
                table = [-center % mod]
                parity = total % 2
                parities.add(parity)
            else:
                table, parity = [seed], 0
            for v in cells[:w-int(half)]:
                table += [(s+v) % mod for s in table]
            groups.append((offset, w, half, parity, table))
            offset += w
        for x in rows:
            word = sum(x[j] << t for t, j in enumerate(kept))
            s = 0
            for offset, w, half, parity, table in groups:
                m = (word >> offset) & ((1 << w)-1)
                if half and m >= len(table):
                    s -= table[((1 << w)-1) ^ m] + parity
                else:
                    s += table[m]
            s %= mod
            decoded = tuple(((s >> (width*i)) & ((1 << width)-1))-bias
                            for i in range(4))
            expected = tuple(sum(a*v[i] for a, v in zip(x, right)) for i in range(4))
            assert decoded == expected, (x, decoded, expected)
            checks += 1
    assert parities == {0, 1}
    return checks


def thirteen():
    A, B, C = range(4), range(4, 10), range(10, 13)
    weights = [0]*4+[2]*6+[5]*3
    rows = [tuple(int(i in s) for i in range(13))
            for s in combinations(range(13), 5) if sum(weights[j] for j in s) == 10]
    assert len(rows) == 18 and rank2(rows) == 11
    counts = {}
    for x in rows:
        typ = tuple(sum(x[j] for j in group) for group in (A, B, C))
        counts[typ] = counts.get(typ, 0)+1
        # 10列と追加の1ビットで全ての省略列を整数のまま復号できる。
        s = int(typ[1] == 5)
        for group, total in zip((A, B, C), (3*(1-s), 5*s, 2*(1-s))):
            assert x[group[-1]] == total-sum(x[j] for j in group[:-1])
    assert counts == {(3, 0, 2): 12, (0, 5, 0): 6}
    # 全ての2列の選び方について、特異か、Cramer 置換のいずれかが非整数。
    singular = noninteger = 0
    for i, j in combinations(range(13), 2):
        det = weights[j]-weights[i]
        if not det:
            assert len({x[:i]+x[i+1:j]+x[j+1:] for x in rows}) < len(rows)
            singular += 1
        else:
            assert any((weights[h]-weights[i]) % det for h in range(13))
            noninteger += 1
    # A,C の最後の列をピボットにするように並べる。
    order = [3, 12]+[j for j in range(13) if j not in (3, 12)]
    free, rep = solve_eq([[1]*13, [weights[j] for j in order]], [5, 10])
    assert set(rep) == {0, 1}
    fixed = ([order[j] for j in free], {order[j]: v for j, v in rep.items()})
    assert fixed[1][3] == [F(3)]+[F(-1)]*3+[F(-3, 5)]*6+[F(0)]*2
    assert fixed[1][12] == [F(2)]+[F(0)]*3+[F(-2, 5)]*6+[F(-1)]*2
    learned = from_rows(rows)
    checks = 0
    for kept, rep in (fixed, learned):
        assert len(kept) == 11
        exact_reconstruction(rows, kept, rep)
        checks += packed_checks(rows, kept, rep, (4, 4, 3))
    return len(rows), singular, noninteger, checks


def even_minors():
    rows = [(x, 1-x, y, 1-y) for x in (0, 1) for y in (0, 1)]
    kept, rep = solve_eq([[1, 1, 1, 1], [1, 1, -1, -1]], [2, 0])
    assert len(kept) == 2 and all(a.denominator == 1 for v in rep.values() for a in v)
    exact_reconstruction(rows, kept, rep)
    return packed_checks(rows, kept, rep, (1, 1))


def large_intermediate():
    t = [1, -1, 1, -2, 3, -5, 8, -13, 21, -34, 55, -89, 144, -233, 377]
    u = [[int(i == j or i > j and (i-j) % 2 == 1) for j in range(15)]
         for i in range(15)]
    assert [sum(a*b for a, b in zip(row, t)) for row in u] == [1]+[0]*14
    assert -128*t[-1] == -48256 < -32768
    assert 2048+255*120 == 32648 < 32768


def memory():
    def size(widths):
        return 6*sum(1 << (w-int(i+1 < len(widths))) for i, w in enumerate(widths))
    assert size([8, 8, 8, 7]) == 3072
    assert size([7, 7, 7, 7]) == 1920
    assert 3072-1920-4*29*6 == 456
    valid = {i for i in range(128) if bin(i).count('1') in (3, 4)}
    reps = {i for i in valid if i < 64}
    assert len(reps) == 35 and reps | {127 ^ i for i in reps} == valid
    assert 6*(3*len(reps)+len(valid)) == 1050
    assert size([4, 4, 4]) == 192
    assert size([4, 4, 3]) == 144
    assert 144-192+2*12*6 == 96 and 96*8 == 768


if __name__ == '__main__':
    print('13列の行数、特異な対、非整数の対、積の照合回数', thirteen())
    print('4列の照合回数', even_minors())
    large_intermediate()
    memory()
    print('表容量と係数込みの増減を確認')
