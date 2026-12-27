"""局所費用 P<0 の実在例を、各区画の余りに対する最大マッチングで検算する。"""
from functools import lru_cache
from itertools import combinations_with_replacement, product


def adjacent(a, b):
    # B,C,D は 1,2,3。j0 は全普通点に隣接、ji は O_i にだけ非隣接。
    if b in ('x', 'y'):
        a, b = b, a
    if a in ('x', 'y'):
        return b[0] in ('ov' if a == 'x' else 'ou')
    if b[0] == 'o':
        a, b = b, a
    if a[0] != 'o' or b[0] == 'o':
        return True
    if b[0] == 'j':
        return a[1] != b[1]
    return a[1] == b[1]


@lru_cache(None)
def matching(vertices):
    if len(vertices) < 2:
        return 0
    a, *rest = vertices
    rest = tuple(rest)
    best = matching(rest)
    for i, b in enumerate(rest):
        if adjacent(a, b):
            best = max(best, 1 + matching(rest[:i] + rest[i+1:]))
            if best == len(vertices) // 2:
                break
    return best


def choices(group):
    return [tuple(c + group for c in kind)
            for kind in ('', 'o', 'u', 'v', 'oo', 'ou', 'ov', 'uv')]


def check():
    # A の万能点は x または y に弱められる。1点だけなら x,y は対称。
    groups = [((), ('x',), ('x', 'y'))] + [choices(g) for g in '123']
    counts = {1: 0, 4: 0, 7: 0, 10: 0}
    for a, b, c, d in product(*groups):
        prefix = a + b + c + d
        for r in counts:
            j = r - len(prefix)
            if 0 <= j <= 4:
                for end in combinations_with_replacement(('j0', 'j1', 'j2', 'j3'), j):
                    v = prefix + end
                    m = matching(v)
                    assert (16 - r) // 3 + r - m <= 7, (v, m)
                    counts[r] += 1
    # q=84, b=2, p=6, z=12, λ=3, a_A=22, o=0。1000倍の厳密値。
    cost = 155*84 - 8340 + 240*2 - 6000 + 105*12 + 21*(480*2 - 1000)
    assert cost == -420
    print('residue class counts', counts, 'P * 1000', cost)


if __name__ == '__main__':
    check()
