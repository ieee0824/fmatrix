"""元の7色13型で右側全856件を維持し、左側だけを512以下にできるか。
候補三つ組の色型単位で制約を求め、全被覆に対する単純な枝分けを行う。
"""
from itertools import combinations, combinations_with_replacement
from math import comb
from sixcolors import digits


X = '345 245 015 014 123 023 045 026 046 246 136 156 356'.split()
U = [str(i)*3 for i in range(7)]
T = [''.join(sorted(str(i)*2+str(j))) for i in range(7) for j in range(7) if i != j]
names = U+X+T
idx = {t: 1 << i for i, t in enumerate(names)}


def make(size):
    cost = []
    for t in names:
        weight = 1
        for i in set(t):
            weight *= comb(size[int(i)], t.count(i))
        cost.append(weight)
    constraints = set()
    for row in combinations_with_replacement('0123456', 6):
        if any(row.count(t) > size[int(t)] for t in set(row)):
            continue
        choice = 0
        for i, j in combinations(range(1, 6), 2):
            a = ''.join(row[q] for q in (0, i, j))
            b = ''.join(row[q] for q in range(1, 6) if q not in (i, j))
            if a in idx and b in idx:
                choice |= idx[a] | idx[b]
        assert choice
        constraints.add(choice)
    minimal = []
    for c in sorted(constraints, key=lambda x: (bin(x).count('1'), x)):
        if not any(z & c == z for z in minimal):
            minimal.append(c)
    return cost, minimal


def run(size, budget, limit):
    cost, req = make(size)
    masks = [0]*len(names)
    for i, clause in enumerate(req):
        for j in digits(clause):
            masks[j] |= 1 << i
    calls = 0
    def visit(paid, seen, active, remaining):
        nonlocal calls
        if not remaining:
            return seen
        if calls >= limit or paid >= budget:
            return 0
        calls += 1
        least = 100
        lower = paid
        used = 0
        chosen = 0
        for i in digits(remaining):
            clause = req[i] & active
            if not clause:
                return 0
            if not used & clause:
                lower += min(cost[j] for j in digits(clause))
                used |= clause
                if lower > budget:
                    return 0
            count = bin(clause).count('1')
            if count < least:
                chosen, least = clause, count
        for j in sorted(digits(chosen),
                        key=lambda c: cost[c]/bin(masks[c] & remaining).count('1')):
            active &= ~(1 << j)
            if paid+cost[j] <= budget:
                answer = visit(paid+cost[j], seen | (1 << j), active, remaining & ~masks[j])
                if answer:
                    return answer
        return 0
    left = visit(0, 0, (1 << len(names))-1, (1 << len(req))-1)
    print('4点色', size.index(4), '制約数・探索数', len(req), calls, '右', sum(cost))
    if left:
        assert all(c & left for c in req)
        print('左', sum(cost[i] for i in digits(left)), ' '.join(names[i] for i in digits(left)))
    elif calls >= limit:
        print('保留')
    return left


if __name__ == '__main__':
    for z in (1, 2, 3, 6, 0, 4, 5):
        s = tuple(4 if i == z else 3 for i in range(7))
        if run(s, 512, 2000):
            break
