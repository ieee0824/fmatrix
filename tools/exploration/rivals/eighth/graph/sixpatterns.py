"""6色、各3〜4点、許す異色型が計7種の全形を同型を除いて調べる。
色ごとの三つ組の型は両側に置くことも可。1回の分岐に上限あり。
"""
from itertools import combinations, permutations, product
import sixcolors as sc


def patterns():
    # 全色各1点を覆う2型として012,345を決め、左に012、右に345を置く。
    base = ('012', '345')
    rest = [''.join(s) for s in combinations('012345', 3) if ''.join(s) not in base]
    squares = [set(a+b) for a in combinations('012', 2) for b in combinations('345', 2)]
    cover = {t: sum(1 << i for i, q in enumerate(squares) if set(t) <= q) for t in rest}
    sym = []
    for p, q in product(permutations('012'), permutations('345')):
        for sub in (p+q, q+p):
            sym.append(({t: ''.join(sorted(sub[int(x)] for x in t)) for t in rest}, sub))
    seen = set()
    for parts in combinations(rest, 5):
        a, b, c, d, e = parts
        if cover[a] | cover[b] | cover[c] | cover[d] | cover[e] != 511:
            continue
        for small in combinations('012345', 2):
            if (parts, small) in seen:
                continue
            for relabel, sub in sym:
                seen.add((tuple(sorted(relabel[t] for t in parts)),
                          tuple(sorted(sub[int(x)] for x in small))))
            yield base+parts, tuple(3 if str(i) in small else 4 for i in range(6))


def entry_constraints(s, rows):
    mask = (1 << sc.n)-1
    must = 0
    links = [0]*sc.n
    for large, options in rows:
        if large is not None and s[large] == 3:
            continue
        either = {(v & mask) | (v >> sc.n) for v in options}
        both = mask
        for v in either:
            both &= v
        must |= both
        if len(either) == 1:
            only = next(iter(either))
            for i in sc.digits(only):
                links[i] |= only ^ (1 << i)
    return must, links


def main():
    cases = list(patterns())
    print('6色7型、基準2型を指定した色サイズ込みの代表', len(cases), flush=True)
    bits = tuple(1 << i for i in range(len(sc.T)+len(sc.U), sc.n))
    allowed_other = (1 << (len(sc.T)+len(sc.U)))-1
    allowed_other |= allowed_other << sc.n
    oriented = []
    for orient in product((1, 3), (2, 3), *((1, 2, 3),)*5):
        a = sum(x for x, y in zip(bits, orient) if y & 1)
        b = sum(x for x, y in zip(bits, orient) if y & 2)
        oriented.append((a, b))
    oriented.sort(key=lambda z: bin(z[0] & z[1]).count('1'))
    tested = pruned = calls = unknown = 0
    cache = {}
    for xx, s in cases:
        sc.X = xx
        sc.types = sc.T+sc.U+sc.X
        if xx not in cache:
            cache[xx] = sc.first_rows()
        rows = cache[xx]
        must, links = entry_constraints(s, rows)
        weights = sc.columns(s)
        def cost(mask):
            return sum(weights[i] for i in sc.digits(mask))
        for a, b in oriented:
            tested += 1
            la, rb = a, b
            for i in sc.digits(a & ~b):
                rb |= links[i]
            for i in sc.digits(b & ~a):
                la |= links[i]
            allowed = allowed_other | a | (b << sc.n)
            mandatory = la | (rb << sc.n)
            if (mandatory & ~allowed or cost(must | la | rb)+cost(la & rb) > 1024
                    or max(cost(la), cost(rb)) > 512):
                pruned += 1
                continue
            ans, used, stop = sc.solve(s, mandatory, allowed, rows, 512, 5000)
            calls += used
            unknown += int(stop)
            if ans:
                print('解', s, xx)
                for side in (0, 1):
                    tt = [i for i in range(sc.n) if ans & (1 << (i+sc.n*side))]
                    print('LR'[side], sum(weights[i] for i in tt),
                          ' '.join(sc.types[i] for i in tt))
                assert all(any(ans & opt == opt for opt in opts)
                           for i, opts in rows if i is None or s[i] == 4)
                break
            if calls >= 12000:
                print('全体の分岐数上限に到達、保留')
                break
        else:
            continue
        break
    print('7型の向き、費用下界で除外、探索節点、5000節点保留', tested, pruned, calls, unknown)


if __name__ == '__main__':
    main()
