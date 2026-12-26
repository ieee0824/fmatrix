"""6色の異色7型を1窓ずつに置き、同色を含む型を必要な窓だけに置く。
既定の上限まで調べて解があれば1例で止める。Python標準ライブラリのみ。
"""
from itertools import combinations, combinations_with_replacement, product
from math import comb


X = ('345', '245', '015', '014', '123', '023', '045')
T = tuple(''.join(sorted(str(i)*2+str(j))) for i in range(6) for j in range(6) if i != j)
U = tuple(str(i)*3 for i in range(6))
types = T+U+X
n = len(types)
def cell(t, side):
    return 1 << (types.index(t)+n*side)


def first_rows():
    allrows = []
    for w in combinations_with_replacement('012345', 6):
        if max(w.count(i) for i in set(w)) > 4:
            continue
        need4 = next((int(i) for i in set(w) if w.count(i) == 4), None)
        options = set()
        for indices in combinations(range(6), 3):
            a = ''.join(w[i] for i in indices)
            b = ''.join(w[i] for i in range(6) if i not in indices)
            if a in types and b in types:
                options.add(cell(a, 0) | cell(b, 1))
        assert options
        allrows.append((need4, tuple(options)))
    return allrows


def digits(mask):
    while mask:
        bit = mask & -mask
        yield bit.bit_length()-1
        mask ^= bit


def columns(s):
    weights = []
    for t in types:
        v = 1
        for i in set(t):
            v *= comb(s[int(i)], t.count(i))
        weights.append(v)
    return weights


def solve(s, mandatory, allowed, allrows, cap, limit):
    weights = columns(s)
    leftmask = (1 << n)-1
    def cost(mask):
        return sum(weights[i] for i in digits(mask & leftmask)), sum(
                   weights[i] for i in digits(mask >> n))
    rows = []
    for need4, options in allrows:
        if need4 is not None and s[need4] == 3:
            continue
        good = tuple(o for o in options if o & allowed == o)
        if not good:
            return 0, 0, False
        common = good[0]
        for item in good[1:]:
            common &= item
        mandatory |= common
        rows.append(good)
    calls = 0
    def visit(mask, rows):
        nonlocal calls
        if calls >= limit:
            return 0
        calls += 1
        a, b = cost(mask)
        if a > cap or b > cap:
            return 0
        remaining = set()
        force = 0
        for opts in rows:
            choices = set()
            for opt in opts:
                x = opt & ~mask
                if not x:
                    break
                u, v = cost(x)
                if a+u <= cap and b+v <= cap:
                    choices.add(x)
            else:
                if not choices:
                    return 0
                common = next(iter(choices))
                singles = 0
                for item in choices:
                    common &= item
                    if item & (item-1) == 0:
                        singles |= item
                force |= common
                # 各選択肢は最大2個。1個だけで済む選択を含む2個の案を除く。
                minimal = tuple(sorted(x for x in choices if not (x & singles)
                                       or x & (x-1) == 0))
                if len(minimal) == 1:
                    force |= minimal[0]
                remaining.add(minimal)
        if not remaining:
            return mask
        if force:
            return visit(mask | force, remaining)
        clauses = sorted(remaining, key=lambda row: (len(row), row))
        covered = 0
        pay = 0
        freq = [0]*(2*n)
        for row in clauses:
            support = 0
            for x in row:
                support |= x
            if not covered & support:
                covered |= support
                pay += min(sum(cost(x)) for x in row)
            for i in digits(support):
                freq[i] += 1
        if pay > 2*cap-a-b:
            return 0
        options = min(clauses, key=lambda r: (len(r), -sum(freq[i] for x in r for i in digits(x))))
        for opt in sorted(options, key=lambda x: sum(cost(x))/sum(freq[i] for i in digits(x))):
            ans = visit(mask | opt, clauses)
            if ans:
                return ans
        return 0
    ans = visit(mandatory, rows)
    return ans, calls, calls >= limit


def main():
    rows = first_rows()
    sizes = []
    for small in combinations(range(6), 2):
        s = tuple(3 if i in small else 4 for i in range(6))
        if s[2] <= s[3] and s[4] <= s[5]:
            sizes.append(s)
    tests = calls = unknown = 0
    choices = sorted((bits for bits in product(range(2), repeat=5)),
                     key=lambda b: (int(b[0]!=b[1])+int(b[2]!=b[3])+b[4],
                                    abs(sum(b)-2.5)))
    for both_pure in (True, False):
        for a, b, c, d, f in choices:
            fixed = sum(cell(t, side) for t, side in zip(X, (a, b, c, d, 0, f, 1)))
            allowed = fixed | sum(cell(t, side) for t in T+U for side in (0, 1))
            mandatory = fixed | (sum(cell(t, side) for t in U for side in (0, 1))
                                 if both_pure else 0)
            for s in sizes:
                ans, used, stop = solve(s, mandatory, allowed, rows, 512, 5000)
                tests += 1
                calls += used
                unknown += int(stop)
                if ans:
                    print('サイズ', s, 'U両側', both_pure)
                    for side in (0, 1):
                        tt = [i for i in range(n) if ans & (1 << (i+n*side))]
                        print('LR'[side], sum(columns(s)[i] for i in tt), ' '.join(types[i] for i in tt))
                    assert all(any(ans & opt == opt for opt in opts)
                               for i, opts in rows if i is None or s[i] == 4)
                    print('通過まで', tests, calls, unknown)
                    return
    print('検査数、分岐数、上限に達した組', tests, calls, unknown)


if __name__ == '__main__':
    main()
