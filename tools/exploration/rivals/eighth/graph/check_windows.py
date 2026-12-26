"""5色の9+10ビット構成。各色数の組と全74,613支持を独立に検査。"""
from itertools import combinations, combinations_with_replacement
from math import comb


SIZES = (4, 4, 5, 4, 5)
BASE = {0, 1, 3}
MIX = {(2, 3, 4), (0, 1, 4), (0, 1, 2)}
COLORS = [i for i, n in enumerate(SIZES) for _ in range(n)]


def membership(t):
    a, b, c = sorted(t)
    if a == c:
        return True, True
    if a != b and b != c:
        return False, (a, b, c) in MIX
    single = c if a == b else a
    return single in BASE or (single == 2 and b in BASE), True


def assignments(row):
    for i, j in combinations(range(1, 6), 2):
        yield ((row[0], row[i], row[j]),
               tuple(row[k] for k in range(1, 6) if k not in (i, j)))


def check_color_counts():
    total = 0
    for row in combinations_with_replacement(range(5), 6):
        if any(row.count(i) > n for i, n in enumerate(SIZES)):
            continue
        assert any((membership(x)[0] and membership(y)[1]) or
                   (membership(x)[1] and membership(y)[0])
                   for x, y in assignments(row)), row
        total += 1
    return total


def check_all():
    left, right = set(), set()
    for t in combinations(range(22), 3):
        l, r = membership(tuple(COLORS[x] for x in t))
        if l:
            left.add(t)
        if r:
            right.add(t)
    assert left <= right and (len(left), len(right)) == (506, 956)
    table = sorted(left)+sorted(right-left)
    pos = {t: i for i, t in enumerate(table)}
    count = 0
    for row in combinations(range(22), 6):
        for x, y in assignments(row):
            if y in left and x in right:
                x, y = y, x
            if x in left and y in right:
                # 9+10ビットに詰め、同じ表から直接取り出す。
                code = pos[x] | (pos[y] << 9)
                assert code < 1 << 19
                a, b = table[code & 511], table[code >> 9]
                assert tuple(sorted(a+b)) == row
                count += 1
                break
        else:
            raise AssertionError(row)
    assert count == comb(22, 6)
    return count


if __name__ == '__main__':
    print('5色の配分と全支持', check_color_counts(), check_all())
