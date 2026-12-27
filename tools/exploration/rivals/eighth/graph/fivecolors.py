"""5色を4,4,4,5,5点とした場合の異色3型を検査する。
各型は両側扱いも可。4色を全て覆う3型は色の入れ替えで1種類。
"""
from itertools import combinations, combinations_with_replacement, product
import sixcolors as sc


def solve_one_size(s):
    rows = []
    for seq in combinations_with_replacement('01234', 6):
        if any(seq.count(str(i)) > s[i] for i in range(5)):
            continue
        options = set()
        for ix in combinations(range(6), 3):
            a = ''.join(seq[i] for i in ix)
            b = ''.join(seq[i] for i in range(6) if i not in ix)
            if a in sc.types and b in sc.types:
                options.add(sc.cell(a, 0) | sc.cell(b, 1))
        if not options:
            return
        rows.append((None, tuple(options)))
    for orient in product((1, 2, 3), repeat=3):
        if orient[0] == 2:
            continue
        fixed = sum(sc.cell(t, h) for t, o in zip(sc.X, orient)
                    for h in (0, 1) if o & (1 << h))
        allowed = fixed | sum(sc.cell(t, h) for t in sc.T+sc.U for h in (0, 1))
        ans, used, stop = sc.solve(s, fixed, allowed, rows, 512, 5000)
        if ans:
            print('サイズ', s, '向き', orient)
            for h in (0, 1):
                tt = [i for i in range(sc.n) if ans & (1 << (i+h*sc.n))]
                print('LR'[h], sum(sc.columns(s)[i] for i in tt),
                      ' '.join(sc.types[i] for i in tt))
            assert all(any(ans & opt == opt for opt in options) for _, options in rows)
        yield bool(ans), used, int(stop)


def main():
    sc.X = ('234', '014', '012')
    sc.T = tuple(''.join(sorted(str(i)*2+str(j))) for i in range(5)
                 for j in range(5) if i != j)
    sc.U = tuple(str(i)*3 for i in range(5))
    sc.types = sc.T+sc.U+sc.X
    sc.n = len(sc.types)
    tests = calls = unknown = 0
    for large in combinations(range(5), 2):
        s = tuple(5 if i in large else 4 for i in range(5))
        if s[0] > s[1] or s[2] > s[4]:
            continue
        for success, used, stop in solve_one_size(s):
            tests += 1
            calls += used
            unknown += stop
            if success:
                print('解まで', tests, calls, unknown)
                return
    print('検査数、分岐数、上限に達した組', tests, calls, unknown)


if __name__ == '__main__':
    main()
