"""22列の任意の6穴を、固定の2表から9+9ビットで読む。標準ライブラリのみ。"""
from itertools import combinations
from math import comb

COLOR = "0001112223334445555666"
LEFT0 = set("""012 034 035 045 345 456 222 333 444 555 666 001 003 004 005 006
               113 114 115 116 022 122 224 225 033 334 335 044 344 445 055 155
               355 455 556 366 466 566""".split())
RIGHT0 = set("""012 016 026 123 124 126 136 236 000 111 222 333 444 555 666
                001 002 005 006 011 112 113 116 022 122 223 224 226 033 133 233
                336 144 244 344 446 155 255 556 066 166 266 366""".split())

def label(t):
    return "".join(COLOR[i] for i in t)

def windows():
    left1 = (LEFT0 - {"003"}) | {"000", "002"}
    L, R = set(), set()
    for t in combinations(range(22), 3):
        name = label(t)
        if name in left1:
            # 同じ2座標を持つ削除点がないので、1座標の交換で必ず救済できる。
            if name != "012" or sum(t) % 3:
                L.add(t)
        if name in RIGHT0:
            R.add(t)
    assert (len(L), len(R), len(L | R)) == (504, 508, 838)
    return L, R

def verify(L, R):
    assert max(len(L), len(R)) <= 512
    table = sorted(L-R) + sorted(L & R) + sorted(R-L)
    offset = len(L-R)
    assert set(table[:len(L)]) == L and set(table[offset:]) == R
    ids = {t:i for i,t in enumerate(table)}
    codes = set()
    for row in combinations(range(22), 6):
        for a in combinations(row, 3):
            if a not in L:
                continue
            b = tuple(i for i in row if i not in a)
            if b in R:
                break
        else:
            raise AssertionError((row, label(row)))
        i, j = ids[a], ids[b] - offset
        assert 0 <= i < 512 and 0 <= j < 512
        code = i | (j << 9)
        assert code < 1 << 18 and code not in codes
        assert tuple(sorted(table[code & 511] + table[offset + (code >> 9)])) == row
        codes.add(code)
    assert len(codes) == comb(22, 6) == 74613
    print("L/R/shared/union/offset/rows", len(L), len(R), len(L & R), len(table), offset, len(codes))

if __name__ == "__main__":
    verify(*windows())
