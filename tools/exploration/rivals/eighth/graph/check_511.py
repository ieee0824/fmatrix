"""7色、左511件・右856件の独立検算。探索コードを読み込まない。"""
from collections import Counter
from itertools import combinations, combinations_with_replacement
from math import comb, prod


SIZES = (3, 3, 4, 3, 3, 3, 3)
COLORS = ''.join(str(i)*s for i, s in enumerate(SIZES))
RIGHT_X = set('345 245 015 014 123 023 045 026 046 246 136 156 356'.split())
LEFT = set('''000 111 222 333 444 555 666
015 014 123 045 026 136 156 356
001 002 003 004 005 112 113 116 122 223 224 225
133 334 335 336 144 344 445 155 355 455 166 366 466'''.split())


def right(t):
    return len(set(t)) < 3 or t in RIGHT_X


def profile_checks():
    # 該当する色型の三つ組は、どの点を選んでも同じ窓に入る。
    names = [''.join(t) for t in combinations_with_replacement('0123456', 3)]
    size = {t: prod(comb(SIZES[int(i)], t.count(i)) for i in set(t)) for t in names}
    assert sum(size[t] for t in LEFT) == 511
    assert sum(size[t] for t in names if right(t)) == 856
    assert all(right(t) for t in LEFT)
    count = total = 0
    forced = set()
    alternatives = []
    for profile in combinations_with_replacement('0123456', 6):
        cnt = Counter(profile)
        if any(v > SIZES[int(i)] for i, v in cnt.items()):
            continue
        possible = {}
        for t in names:
            other = cnt.copy()
            other.subtract(t)
            if min(other.values()) < 0 or ''.join(other.elements()) not in LEFT:
                continue
            possible[t] = prod(comb(cnt[i], t.count(i)) for i in set(t))
        allowed = [t for t in possible if right(t)]
        assert allowed, profile
        if len(allowed) == 1:
            forced.update(allowed)
        alternatives.append(possible)
        count += 1
        total += prod(comb(SIZES[int(i)], v) for i, v in cnt.items())
    assert count == 749 and total == comb(22, 6)
    print('色数、全支持', count, total)
    print('左固定・右を元の色型の部分集合にしたときの必須件数',
          sum(size[t] for t in forced), '型', ' '.join(sorted(forced)))
    # 右側を色型単位とせず、代わりに各型の採用率を使う充填下界。
    for restrict in (True, False):
        budget = {t: 60*size[t] for t in names if not restrict or right(t)}
        rows = [{t: c for t, c in rec.items() if t in budget} for rec in alternatives]
        best = 0
        for priority in (lambda r: (len(r), sum(r.values())),
                         lambda r: (sum(r.values()), len(r)),
                         lambda r: (sum(c/size[t] for t, c in r.items()), len(r))):
            room = budget.copy()
            value = 0
            for row in sorted(rows, key=priority):
                y = min(room[t]//c for t, c in row.items())
                for t, c in row.items():
                    room[t] -= y*c
                value += y
            assert min(room.values()) >= 0
            best = max(best, value)
        print('右を元の候補内に制限', restrict, '充填下界', best, '/60')


def supports():
    left, tail = [], []
    for triple in combinations(range(22), 3):
        t = ''.join(COLORS[j] for j in triple)
        if t in LEFT:
            left.append(triple)
        elif right(t):
            tail.append(triple)
    table = left+tail
    assert len(left) == 511 and len(table) == 856
    index = {t: i for i, t in enumerate(table)}
    # 各6点を左右の異なる三つ組にする全20通りから直接検索。
    count = 0
    for hole in combinations(range(22), 6):
        for a in combinations(hole, 3):
            ix = index.get(a, 1024)
            if ix >= 511:
                continue
            b = tuple(j for j in hole if j not in a)
            if b not in index:
                continue
            code = ix | (index[b] << 9)
            x = table[code & 511]
            y = table[code >> 9]
            assert code < 1 << 19 and tuple(sorted(x+y)) == hole
            count += 1
            break
        else:
            raise AssertionError(hole)
    assert count == comb(22, 6)
    print('19ビット復号', count, '右表のバイト数', 6*len(table))


if __name__ == '__main__':
    profile_checks()
    supports()
