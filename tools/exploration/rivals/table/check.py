"""円周の固定分割＋両端を束ねた1原子を検算する。外部パッケージ不要。"""
from itertools import combinations
from math import comb
from random import Random
from sys import argv


def extra(k):
    return 0 if k < 2 else (k - 2) * (1 << (k - 1)) + 1


def uniform(n):
    return [128 * (i + 1) // n - 128 * i // n for i in range(n)]


def interpolated(n, total, f):
    x, r = divmod(total, n)
    return (n - r) * f(x) + r * f(x + 1)


def best(q):
    # q+1 個を超すブロックに窓が触れないクラス。ごく少ない本数も基礎表で排除。
    scores = []
    for n in range(1, q * 128 // 23 + 1):
        base = 1 + interpolated(n, 128, lambda x: 2**x - 1)
        fold = interpolated(n, 128 * (q - 1), lambda x: extra(24 - x))
        scores.append((base + fold, n))
    return min(scores)


def pieces(q, n):
    lens = uniform(n)
    starts = [128 * i // n for i in range(n)]
    between = [sum((lens * 2)[i+1:i+q]) for i in range(n)]
    assert min(sum((lens * 2)[i:i+q]) for i in range(n)) >= 23
    blocks = [sum(1 << j for j in range(s, s + w)) for s, w in zip(starts, lens)]
    # bits に入るのは原子の128ビット支持。右側に対応する値は別途生成。
    bits, bases, cross, add = [], [], [], 0
    for i, w in enumerate(lens):
        bases.append(len(bits))
        for mask in range(1 << w):
            bits.append(mask << starts[i])
        add += (1 << w) - 1 - w
        k = 24 - between[i]
        j = (i + q) % n
        assert k - 1 <= min(w, lens[j])
        for a in range(1, k):
            for p in range(1 << (a - 1)):
                left = ((p << 1) | 1) << (w - a)
                for tail in range(1, 1 << (k - a)):
                    cross.append((len(bits), i, left, j, tail))
                    bits.append((left << starts[i]) | (tail << starts[j]))
                    add += 1
        assert len(bits) - bases[-1] == (1 << w) + extra(k)
    assert len(set(bits)) == len(bits) - n + 1 == best(q)[0]
    assert add == len(set(bits)) - 129
    # 外原子の下位は26-Cビット。上位の区間ごとに基点と幅を1件保持。
    stride = (len(bits)-1).bit_length()
    assert q * stride + q - 1 <= 64
    table, first = [], []
    for i, (w, c) in enumerate(zip(lens, between)):
        first.append(len(table))
        count = (1 << w) - 1 + extra(24 - c)
        for lo in range(0, count, 1 << (26 - c)):
            desc = bases[i] + 1 + lo
            for j in range(1, q):
                t = (i + j) % n
                desc |= bases[t] << (stride * j)
                desc |= (lens[t] - min(lens)) << (stride * q + j - 1)
            assert desc < 1 << 64
            table.append(desc)
    assert len(table) <= 64
    return lens, starts, blocks, between, bits, bases, first, table, stride, cross


def check(q, n, exhaustive=False):
    lens, starts, blocks, between, bits, base, first, desc, step, cross = pieces(q, n)
    rng = Random(137 + q)
    b = [[-128, 127, (r * 109 + 23) % 256 - 128, rng.randrange(-128, 128)] for r in range(128)]
    single = [sum((v + 128) << (12 * c) for c, v in enumerate(row)) for row in b]
    sums = [0] * len(bits)
    for s, w, off in zip(starts, lens, base):
        for m in range(1, 1 << w):
            sums[off + m] = sums[off + (m & (m-1))] + single[s + (m & -m).bit_length() - 1]
    for idx, i, a, j, t in cross:
        sums[idx] = sums[base[i] + a] + sums[base[j] + t]
    buf = b''.join(x.to_bytes(6, 'little') for x in sums) + b'\xa5\x5a'
    load = [int.from_bytes(buf[6*i:6*i+8], 'little') for i in range(len(sums))]
    dictionary = {p: i for i, p in enumerate(bits) if p}
    for mask, got in zip(bits, sums):
        want = 0
        while mask:
            bit = mask & -mask
            want += single[bit.bit_length() - 1]
            mask ^= bit
        assert got == want

    def decode(word):
        control = desc[word >> 26]
        src = word & ((1 << 26) - 1)
        ids = []
        for j in range(1, q):
            w = min(lens) + ((control >> (step*q+j-1)) & 1)
            ids.append(((control >> (step*j)) & ((1 << step)-1)) + (src & ((1 << w)-1)))
            src >>= w
        ids.append((control & ((1 << step)-1)) + src)
        return ids

    block_of = [i for i, w in enumerate(lens) for _ in range(w)]
    count, hits, used = 0, 0, set()
    for x in range(128):
        i = block_of[x]
        cases = combinations(range(1, 24), 15) if exhaustive else (
            [list(range(1, 16)), list(range(9, 24)), list(range(1, 15)) + [23]]
            + [rng.sample(range(1, 24), 15) for _ in range(16)]
        )
        for offsets in cases:
            cols = [x] + [(x + d) & 127 for d in offsets]
            support = sum(1 << r for r in cols)
            rest, shift, word = support, 0, 0
            for j in range(1, q):
                a = (i + j) % n
                word |= ((rest & blocks[a]) >> starts[a]) << shift
                shift += lens[a]
                rest &= ~blocks[a]
            assert shift == between[i] and rest & (1 << x)
            hits += bool(rest & ~blocks[i])
            outer = dictionary[rest] - base[i] - 1
            assert outer >= 0
            word |= ((outer << shift) + (first[i] << 26))
            assert 0 <= word < 1 << 32
            used.add(word >> 26)
            ids = decode(word)
            actual, acc = 0, 0
            for idx in ids:
                assert actual & bits[idx] == 0
                actual |= bits[idx]
                acc += load[idx]
            assert actual == support
            acc &= (1 << 64) - 1
            assert all(((acc >> (12*c)) & 4095) - 2048 == sum(b[r][c] for r in cols)
                       for c in range(4))
            count += 1
    assert hits and count == 128 * (comb(23, 15) if exhaustive else 19)
    print(f'q={q} blocks={n} distinct={len(dictionary)+1} physical={len(bits)} '
          f'fold={len(cross)} init={len(dictionary)-128} descriptors={len(desc)} '
          f'used={len(used)} rows={count} crossed={hits}')


if __name__ == '__main__':
    for q, n, unique in [(3, 14, 9665), (4, 19, 2369), (5, 24, 1089)]:
        assert best(q) == (unique, n)
        check(q, n, '--exhaustive' in argv)
