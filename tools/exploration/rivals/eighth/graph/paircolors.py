"""同色ペアを赤青の2種に分けたときの9+9配置の試験。
各ペア型は少なくとも片側、純色は両側、異色は片側の仮定。探索打切りあり。
"""
from itertools import combinations, combinations_with_replacement, product
from math import comb
import sixcolors as sc


def pieces():
    symbolic = []
    for row in combinations_with_replacement('012345', 6):
        count = tuple(row.count(str(j)) for j in range(6))
        if max(count) > 4:
            continue
        four = count.index(4) if 4 in count else None
        double = [i for i, c in enumerate(count) if c == 2]
        for bits in product((0, 1), repeat=len(double)):
            pin = dict(zip(double, bits))
            def classes(t):
                if t in sc.U:
                    return (-1,)
                if t in sc.X:
                    return (-2-sc.X.index(t),)
                h = int(t[1])
                return tuple(2*sc.T.index(t)+b for b in ((pin[h],) if h in pin else (0, 1)))
            options = set()
            done = False
            for ix in combinations(range(6), 3):
                a = ''.join(row[i] for i in ix)
                b = ''.join(row[i] for i in range(6) if i not in ix)
                if a not in sc.types or b not in sc.types:
                    continue
                if a in sc.U or b in sc.U:
                    done = True
                    break
                for x, y in product(classes(a), classes(b)):
                    options.add(tuple(sorted((x, y))))
            if not done:
                symbolic.append((four, tuple(sorted(options))))
    return set(symbolic)


def clauses(rows, orient):
    mandatory = set()
    extra = [set() for i in range(6)]
    for big, options in rows:
        direct = 0
        pairs = []
        for x, y in options:
            if y < 0:
                if orient[-2-x] != orient[-2-y]:
                    break
            elif x < 0:
                direct |= 1 << (y+60*(1-orient[-2-x]))
            else:
                pairs.append((1 << x) | (1 << y))
        else:
            # どれかの辺で左右を分ける条件を選言標準の各項から節に直す。
            phi = [direct]
            for pair in pairs:
                phi = [c | (pair << side) for c in phi for side in (0, 60)]
            target = mandatory if big is None else extra[big]
            for c in phi:
                if not (c & (c >> 60)):
                    target.add(c)
    return mandatory, extra


def attempt(form, s, orient, cutoff):
    universe = (1 << 60)-1
    base, extra = form
    clauses = set(base)
    for i, size in enumerate(s):
        if size == 4:
            clauses.update(extra[i])
    if not all(clauses):
        return None, 0, False
    weights = []
    for t in sc.T:
        i = int(t[1])
        j = int(t[0]) if t[0] != t[1] else int(t[2])
        weights.extend([s[j]*n for n in ((1, 2) if s[i] == 3 else (3, 3))])
    pure = sum(comb(w, 3) for w in s)
    diff = [s[int(t[0])]*s[int(t[1])]*s[int(t[2])] for t in sc.X]
    a0 = pure+sum(w for w, y in zip(diff, orient) if y == 0)
    b0 = pure+sum(w for w, y in zip(diff, orient) if y == 1)
    slack = 1024-a0-b0-sum(weights)
    if slack < 0:
        return None, 0, False
    cnf = sorted(clauses, key=lambda c: (bin(c).count('1'), c))
    covers = [0 for i in range(120)]
    for i, clause in enumerate(cnf):
        for p in sc.digits(clause):
            covers[p] |= 1 << i
    freq = [bin(mask).count('1') for mask in covers]
    count = 0
    failed = set()
    def walk(left, right, a, b, avail, openbits):
        nonlocal count
        if count >= cutoff:
            return None
        count += 1
        if not openbits:
            # 残った型を左右へ分ける。部分和の小さな動的計画。
            sums = {0: 0}
            total = 0
            for i in sc.digits(avail & universe):
                w = weights[i]
                total += w
                sums.update({q+w: subset | (1 << i) for q, subset in sums.items() if a+q+w <= 512})
            for q, subset in sums.items():
                if b+total-q <= 512:
                    return left | subset, right | (avail & universe & ~subset)
            return None
        state = (openbits, avail, a, b)
        if state in failed:
            return None
        # 現在未充足の短い節から、関与する節の多い型を選ぶ。
        candidates = openbits
        best = 1000
        group = 0
        for _ in range(24):
            if not candidates:
                break
            c = candidates & -candidates
            candidates ^= c
            rem = cnf[c.bit_length()-1] & avail
            if not rem:
                return None
            length = bin(rem).count('1')
            if length < best:
                best, group = length, rem
                if best == 1:
                    break
        p = max(sc.digits(group), key=lambda i: freq[i])
        i = p % 60
        w, bit = weights[i], 1 << i
        next_avail = avail & ~(bit | (bit << 60))
        l, r = covers[i], covers[i+60]
        opts = [(1, 0, l), (0, 1, r)]
        if p >= 60:
            opts.reverse()
        if best == 1:
            opts.pop()
        opts.append((1, 1, l | r))
        for u, v, hit in opts:
            aa, bb = a+u*w, b+v*w
            if aa > 512 or bb > 512:
                continue
            if u and v:
                if aa+bb+sum(weights[j] for j in sc.digits(next_avail & universe)) > 1024:
                    continue
            sol = walk(left | (bit if u else 0), right | (bit if v else 0),
                       aa, bb, next_avail, openbits & ~hit)
            if sol:
                return sol
        failed.add(state)
        return None
    sol = walk(0, 0, a0, b0, (1 << 120)-1, (1 << len(cnf))-1)
    if sol:
        mask = sol[0] | (sol[1] << 60)
        assert all(mask & c for c in cnf)
        print('サイズ', s, '異色', orient)
        for side, x in enumerate(sol):
            pay = (a0, b0)[side]+sum(weights[i] for i in sc.digits(x))
            print('LR'[side], pay, ' '.join(sc.T[i//2]+'.'+str(i%2) for i in sc.digits(x)))
    return sol, count, count >= cutoff


def main():
    rows = pieces()
    sizes = []
    for small in combinations(range(6), 2):
        s = tuple(3 if i in small else 4 for i in range(6))
        if s[2] <= s[3] and s[4] <= s[5]:
            sizes.append(s)
    choices = sorted(product((0, 1), repeat=5),
                     key=lambda b: (int(b[0]!=b[1])+int(b[2]!=b[3])+b[4], abs(sum(b)-2.5)))
    attempts = nodes = limited = 0
    for a, b, c, d, f in choices:
        orient = (a, b, c, d, 0, f, 1)
        form = clauses(rows, orient)
        for s in sizes:
            sol, used, stop = attempt(form, s, orient, 150)
            attempts += 1
            nodes += used
            limited += int(stop)
            if sol:
                print('解まで', attempts, nodes, limited)
                return
    print('試験、探索節点、打切り', attempts, nodes, limited)


if __name__ == '__main__':
    main()
