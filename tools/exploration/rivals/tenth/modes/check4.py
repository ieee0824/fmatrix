"""探索コードに依存しない18ビット検算。固定4群、右847項。"""
from itertools import combinations, combinations_with_replacement
from math import prod, comb
from bisect import bisect_right


SIZE = (3, 3, 4, 3, 3, 3, 3)
COLOR = ''.join(str(i) * n for i, n in enumerate(SIZE))
S = [set(row.split()) for row in (
    '000 116 122 123 224 225 333 334 344 466',
    '014 111 133 155 335 336 355 356 366 445 455 555',
    '001 003 005 026 113 144 156 223 444 666',
    '002 004 015 045 112 136 166 222')]
R = [set(row.split()) for row in (
    '000 011 014 015 022 023 026 044 045 046 066 114 115 122 222 224 225 226 233 245 246 333 334 335 444 445 446 455 555 556 566 666',
    '000 002 003 004 011 014 022 023 033 044 046 055 066 111 112 113 114 144 166 222 223 224 233 244 245 246 255 266 333 344 345 444 455 555 556 666',
    '000 001 003 005 022 023 046 055 111 114 115 116 155 166 222 223 224 225 226 233 244 245 246 255 266 333 345 355 356 444 446 455 466 555 556 566',
    '000 002 003 004 011 023 033 044 055 066 112 113 114 115 116 156 166 222 223 233 244 245 246 255 266 333 334 336 345 355 366 444 446 466 556 566 666')]
ALL = set.union(*S, *R)
TAIL = ALL - set.union(*S)
WEIGHT = {t: prod(comb(SIZE[i], t.count(str(i))) for i in range(7)) for t in ALL}
FLAGS = {t: sum((t in r) << k for k, r in enumerate(R)) for t in ALL}
ORDER = '''123 122 344 224 225 000 333 334 116 466
155 356 336 366 133 335 445 014 111 455 555 355
001 005 666 444 003 223 144 113 156 026
015 045 136 002 004 112 166 222
115 446 566 226 022 046 011 044 066 023 114 233 245 246 556 055 244 255 266 345 033'''.split()
PARAMS = (
    (74, 159, 249, 36, 117, 189, 258),
    (47, 159, 205, 54, 162, 306, 351),
    (101, 168, 256, 63, 135, 330, 330),
    (83, 184, 257, 99, 164, 281, 344),
)


def descriptor(t1, t2, t3, d0, d1, d2, d3):
    assert 0 <= d0 < 256 and 0 < t1 < t2 < t3 <= 511
    return (t1 | (t2 << 10) | (t3 << 20) | (d3 << 29) |
            (d2 << 38) | (d1 << 47) | (d0 << 56))


WORDS = tuple(descriptor(*values) for values in PARAMS)


def decode(code):
    u, v = code & 511, code >> 9
    c = WORDS[u >> 7]
    guards = (((v | 512) * 0x100401 - (c & ((1 << 29) - 1))) & 0x20080200)
    j = (((guards >> 9) * 0x100401) >> 20) & 3
    return u, v + ((c >> (56 - 9 * j)) & 511)


def count(group):
    return sum(WEIGHT[t] for t in group)


def default_order():
    gray = [j ^ (j >> 1) for j in range(16)]
    return [t for group in S + [TAIL] for t in sorted(group, key=lambda t: (gray.index(FLAGS[t]), t))]


def get_runs(order, group):
    runs, cursor = [], 0
    for t in order:
        end = cursor + WEIGHT[t]
        if t in group:
            if runs and runs[-1][1] == cursor:
                runs[-1] = (runs[-1][0], end)
            else:
                runs.append((cursor, end))
        cursor = end
    room = 512 - count(group)
    while len(runs) > 1:
        gap, i = min((runs[j+1][0] - runs[j][1], j) for j in range(len(runs)-1))
        if gap > room:
            break
        room -= gap
        runs[i:i+2] = [(runs[i][0], runs[i+1][1])]
    return runs


def describe(runs):
    starts, offsets = [], []
    idx = 0
    for x, y in runs:
        starts.append(idx)
        offsets.append(x - idx)
        idx += y - x
    assert idx <= 512
    return starts[1:], offsets


def validate(order=None, verbose=True):
    assert [count(g) for g in S] == [128, 128, 128, 127]
    assert [count(g) for g in R] == [471, 451, 471, 440]
    assert count(ALL) == 847 and count(TAIL) == 336
    assert len(ALL) == 61 and '006' not in ALL
    if order is None:
        order = ORDER
    fixed = order == ORDER
    assert sorted(order) == sorted(ALL)
    bytype = {t: [] for t in ALL}
    for triple in combinations(range(22), 3):
        t = ''.join(COLOR[i] for i in triple)
        if t in ALL:
            bytype[t].append(triple)
    assert all(len(x) == WEIGHT[t] for t,x in bytype.items())
    table = [v for t in order for v in bytype[t]]
    assert len(table) == len(set(table)) == 847
    first = {v: i for i, v in enumerate(table[:511])}
    for k, group in enumerate(S):
        assert all(first[t] >> 7 == k for key in group for t in bytype[key])
    descriptors, second = [], []
    for k in range(4):
        runs = get_runs(order, R[k])
        d = describe(runs)
        descriptors.append(d)
        ids = {table[v]: j for j, v in enumerate(x for a,b in runs for x in range(a,b))}
        second.append(ids)
        assert len(ids) <= 512 and all(v in ids for key in R[k] for v in bytype[key])
        if fixed:
            assert WORDS[k] < 1 << 64
            for v in range(512):
                assert decode((k << 7) | (v << 9))[1] == v + d[1][bisect_right(d[0], v)]
        if verbose:
            print('mode', k, 'runs', runs, 'cuts offsets', d)
    if fixed:
        print('four uint64', *[hex(x) for x in WORDS])

    # 749色配分を全て構成する。分割を一つ固定してから、点ごとにも検査する。
    choice = {}
    for k in range(4):
        for s in sorted(S[k]):
            for r in sorted(R[k]):
                h = ''.join(sorted(s + r))
                if all(h.count(str(c)) <= SIZE[c] for c in range(7)):
                    choice.setdefault(h, s)
    possible = {''.join(t) for t in combinations_with_replacement('0123456', 6)
                if all(t.count(str(c)) <= SIZE[c] for c in range(7))}
    assert len(possible) == 749 and set(choice) == possible
    seen = set()
    bitstream = bytearray()
    val = width = 0
    for hole in combinations(range(22), 6):
        typ = choice[''.join(COLOR[i] for i in hole)]
        x, y = [], []
        for j in hole:
            if len(x) < 3 and COLOR[j] == typ[len(x)]:
                x.append(j)
            else:
                y.append(j)
        u = first[tuple(x)]
        v = second[u >> 7][tuple(y)]
        code = u | (v << 9)
        assert 0 <= code < 1 << 18 and code not in seen
        seen.add(code)
        f, g = code & 511, code >> 9
        cuts, shifts = descriptors[f >> 7]
        r = g + shifts[bisect_right(cuts, g)]
        if fixed:
            assert decode(code) == (f, r)
        val |= code << width
        width += 18
        while width >= 8:
            bitstream.append(val & 255)
            val >>= 8
            width -= 8
        assert tuple(sorted(table[f] + table[r])) == hole
    assert len(seen) == 74613
    if width:
        bitstream.append(val)
    assert len(bitstream) == (18 * len(seen) + 7) // 8
    if fixed:
        for i, hole in enumerate(combinations(range(22), 6)):
            pos, bit = divmod(i * 18, 8)
            code = (int.from_bytes(bitstream[pos:pos+3], 'little') >> bit) & ((1 << 18)-1)
            a, b = decode(code)
            assert tuple(sorted(table[a] + table[b])) == hole
    print('OK 4 modes, 847 entries, 749 profiles, 74613 rows, descriptor words',
          4 if fixed else sum(len(x)+len(y) for x,y in descriptors))


if __name__ == '__main__':
    validate()
