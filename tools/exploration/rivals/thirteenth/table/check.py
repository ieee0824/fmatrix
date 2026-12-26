"""Small, deterministic counts for the movable-column scheme. Python 3.9+."""
from itertools import combinations_with_replacement, product
from math import comb


def F(w, b):
    return sum(comb(w, j) for j in range(min(w, b)+1))


def choices(n):
    d = min(16, n-16)
    for ws in combinations_with_replacement(range(1, 17), 3):
        a = n - 1 - sum(ws)
        if a >= 0:
            yield a, ws


def slots(w, a, b, d):
    return F(w, d) + F(w+a, b) - F(w, b)


def capacities(ws, bs, a, ks):
    return tuple(min(a, max(0, b-k)) for b, k in zip(bs, ks))


def score(n):
    d = min(16, n-16)
    Q = n - 1
    u0 = sum(1 << ((Q+i)//3) for i in range(3))
    names = ("U", "shared", "PDD", "DDD")
    best = {name: None for name in names}
    fixed = {name: None for name in names}
    # A static arm needs only its own support. A movable arm has the additional
    # cells counted by the Vandermonde identity in slots().
    base = [F(w, d) for w in range(17)]
    half = [0] + [min(base[w], 1 << (w-1)) for w in range(1, 17)]
    B = [(x, y, d-x-y) for x in range(d+1) for y in range(d-x+1)]
    Ftab = [[F(w, b) for b in range(d+1)] for w in range(n+1)]
    for a, ws in choices(n):
        # Even the cheapest sign model retains all mobile-only masks in
        # the arm of largest b, and at least the base half per arm.
        if a and (Ftab[a][(d+2)//3] > u0 or sum(half[w] for w in ws)-2 > u0):
            continue
        discounts = [base[w]-half[w] for w in ws]
        save = sum(discounts)
        save2 = save - min(discounts)
        menus = [[base[w] + Ftab[w+a][b] - Ftab[w][b] for b in range(d+1)]
                 for w in ws]
        c0, c1, c2 = menus
        whole = Ftab[a]
        for bs in (B if a else [(0, 0, 0)]):
            i, j, k = bs
            full = c0[i] + c1[j] + c2[k]
            shared = full - whole[i] - whole[j] - whole[k] + whole[max(bs)]
            values = (full, shared, full-save2, full-save)
            for name, cost in zip(names, values):
                if not a and (fixed[name] is None or cost < fixed[name]):
                    fixed[name] = cost
                if best[name] is None or (cost, a, ws, bs) < best[name]:
                    best[name] = (cost, a, ws, bs)
    return u0, fixed, best


def verify_threshold():
    # Exhaustively compare the iff condition even for budgets with sum != d.
    count = 0
    for ws in combinations_with_replacement(range(1, 4), 3):
        for a in range(1, 4):
            options = list(product(*(range(w+1) for w in ws)))
            for bs in product(range(5), repeat=3):
                allowed = [(sum(ks), sum(capacities(ws, bs, a, ks))) for ks in options]
                for d in range(1, sum(ws)+a+1):
                    exact = all(c >= d-k for k,c in allowed if 0 <= d-k <= a)
                    predicted = sum(bs) >= d or sum(max(0,b-w) for b,w in zip(bs, ws)) >= a
                    assert exact == predicted, (ws, a, bs, d)
                    count += 1
    print("threshold cases", count)


def verify_32():
    # Group incidences of 15 independent complementary pairs. No search over
    # inputs or 2^15 orientations is needed for the lower bound.
    candidates = 0
    for ws in combinations_with_replacement(range(1, 16), 3):
        if sum(ws) != 30:
            continue
        p = tuple(15-w for w in ws)
        assert sum(p) == 15 and all(sum(p)-z == w for z,w in zip(p,ws))
        assert sum(1 << w for w in ws) + (1 << min(ws)) >= 4096
        candidates += 1
    assert comb(16, 8) > 4096
    print("one mobile, n=32 width triples", candidates)


def show():
    plans = {}
    print("n full  fixed-U/shared/PDD/DDD  best-U/shared/PDD/DDD  chosen a:w:b in same order")
    for n in range(20,41):
        u0, fixed, best = score(n)
        plans[n] = best
        def fmt(t):
            return ".".join(map(str,t))
        costs = [p[0] for p in best.values()]
        print(n, u0, "/".join(map(str, fixed.values())), "/".join(map(str, costs)),
              " ".join(f"{a}:{fmt(ws)}:{fmt(bs)}" for cost,a,ws,bs in best.values()))
        assert all(best[name][0] <= fixed[name] for name in best)
    assert plans[32]["U"][0] <= 4096
    assert plans[38]["U"][0] <= 15462
    assert plans[40]["U"][0] <= 24252
    assert plans[22]["DDD"][0] <= 168
    return plans


def verify_masks(plans):
    checks = 0
    for n, best in plans.items():
        d = min(16, n-16)
        for name, (cost,a,ws,bs) in best.items():
            raw = [slots(w,a,b,d) for w,b in zip(ws,bs)]
            # A second count by chosen core size and number of mobile bits.
            count = [sum(comb(w,k)*F(a,max(0,b-k)) for k in range(min(w,d)+1))
                     for w,b in zip(ws,bs)]
            assert count == raw
            for ks in product(*(range(min(d,w)+1) for w in ws)):
                c = capacities(ws,bs,a,ks)
                for pivot in (0,1):
                    r = d - pivot - sum(ks)
                    if not 0 <= r <= a:
                        continue
                    assert sum(c) >= r
                    # Assign in group order. Numerical tests are in arithmetic.py.
                    used = 0
                    for cap in c:
                        used += min(cap, r-used)
                    assert used == r
                    checks += 1
    print("winning profile checks", checks)


if __name__ == "__main__":
    verify_threshold()
    verify_32()
    data = show()
    verify_masks(data)
    print("OK")
