"""4,4,4,5,5点の5色で色型単位の9+9ビット配置を検査。
異色型の追加・左右の両側への配置、純色や同色対の省略も許す。
"""
from itertools import combinations, combinations_with_replacement, permutations, product
import sixcolors as sc


def classes():
    sc.X = tuple(''.join(t) for t in combinations('01234', 3))
    sc.T = tuple(''.join(sorted(str(i)*2+str(j))) for i in range(5)
                 for j in range(5) if i != j)
    sc.U = tuple(str(i)*3 for i in range(5))
    sc.types = sc.T+sc.U+sc.X
    sc.n = len(sc.types)
    sym = []
    for p, q in product(permutations('012'), permutations('34')):
        sub = p+q
        sym.append({t: ''.join(sorted(sub[int(x)] for x in t)) for t in sc.X})
    seen = set()
    for m in range(3, 11):
        for sel in combinations(sc.X, m):
            if sel in seen:
                continue
            for trans in sym:
                seen.add(tuple(sorted(trans[t] for t in sel)))
            # 4色ごとに1つは許す異色型が必要。
            if any(all(c in t for t in sel) for c in '01234'):
                continue
            yield sel


def first_rows(s):
    rows = []
    for row in combinations_with_replacement('01234', 6):
        if any(row.count(str(i)) > s[i] for i in range(5)):
            continue
        options = set()
        for positions in combinations(range(6), 3):
            a = ''.join(row[k] for k in positions)
            b = ''.join(row[k] for k in range(6) if k not in positions)
            options.add(sc.cell(a, 0) | sc.cell(b, 1))
        rows.append((None, tuple(options)))
    return rows


def duplicate(s, sel, weights):
    # i を4点と j,k を1点ずつ置き、異色ijkがなければiijとiikは逆の窓が必要。
    extra = 0
    for i in range(5):
        others = [j for j in range(5) if i != j]
        edges = [(j, k) for j, k in combinations(others, 2)
                 if ''.join(sorted(map(str, (i, j, k)))) not in sel]
        costs = {j: weights[sc.types.index(''.join(sorted(str(i)*2+str(j))))] for j in others}
        best = sum(costs.values())
        # 両側に置く頂点を除いた後、残りは2色で塗れる必要がある。
        for assign in product((1, 2, 3), repeat=4):
            assignment = dict(zip(others, assign))
            if all(assignment[j] | assignment[k] == 3 for j, k in edges):
                best = min(best, sum(costs[j] for j in others if assignment[j] == 3))
                if best == 0:
                    break
        extra += best
    return extra


def run(limit=5000):
    s = (4, 4, 4, 5, 5)
    all_classes = list(classes())
    rows = first_rows(s)
    weight = sc.columns(s)
    tally = {m: [0, 0, 0, 0, 0] for m in range(3, 11)}
    mask = (1 << sc.n)-1
    other = (1 << (len(sc.T)+len(sc.U)))-1
    def cost(bits):
        return sum(weight[i] for i in sc.digits(bits))
    for sel in all_classes:
        stat = tally[len(sel)]
        stat[0] += 1
        fixed = sum(sc.cell(t, 0) for t in sel)
        allow = fixed | other
        either = allow | (allow << sc.n)
        must = fixed
        ok = True
        for _, options in rows:
            meet = mask
            for opt in options:
                if opt & ~either == 0:
                    meet &= (opt & mask) | (opt >> sc.n)
            if meet == mask:
                ok = False
                break
            must |= meet
        if not ok or cost(must) > 1024:
            continue
        lower = cost(must)+duplicate(s, sel, weight)
        if lower > 1024:
            continue
        stat[1] += 1
        for orient in product((1, 2, 3), repeat=len(sel)):
            if orient[0] == 2:
                continue
            left = sum(sc.cell(t, 0) for t, y in zip(sel, orient) if y & 1)
            right = sum(sc.cell(t, 0) for t, y in zip(sel, orient) if y & 2)
            if lower+cost(left & right) > 1024:
                continue
            stat[2] += 1
            required = left | (right << sc.n)
            allowed = required | other | (other << sc.n)
            ans, calls, stop = sc.solve(s, required, allowed, rows, 512, limit)
            stat[3] += calls
            stat[4] += int(stop)
            if ans:
                print('解', s)
                for h in (0, 1):
                    slots = [i for i in range(sc.n) if ans & (1 << (i+h*sc.n))]
                    print('LR'[h], sum(weight[i] for i in slots), ' '.join(sc.types[i] for i in slots))
                assert all(any(ans & t == t for t in options) for _, options in rows)
                return
    print('異色型数ごとの代表、費用下界通過、向き通過、探索節点、保留', tally)


if __name__ == '__main__':
    run()
