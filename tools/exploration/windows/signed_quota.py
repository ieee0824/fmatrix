"""Check exact counts, equality and the matching bound for every signed dictionary through n=5."""
from itertools import combinations


def ordinary(n, edges, queries):
    feasible, matching = [], []
    for graph in range(1 << len(edges)):
        adj = [0]*n
        for j, (a, b) in enumerate(edges):
            if graph >> j & 1:
                adj[a] |= 1 << b
                adj[b] |= 1 << a
        dp, worst = [0]*(1 << n), [n]*(n+1)
        for mask in range(1, 1 << n):
            first = mask & -mask
            rest = mask ^ first
            best, candidates = dp[rest], rest & adj[first.bit_length()-1]
            while candidates:
                v = candidates & -candidates
                best = max(best, 1+dp[rest ^ v])
                candidates ^= v
            dp[mask] = best
            k = mask.bit_count()
            worst[k] = min(worst[k], best)
        feasible.append(sum(1 << i for i, (d, p) in enumerate(queries) if worst[d] >= p))
        matching.append(dp[-1])
    return feasible, matching


def verify(n):
    edges = list(combinations(range(n), 2))
    queries = [(d, p) for d in range(2, n+1) for p in range(1, d//2+1)]
    feasible, nu = ordinary(n, edges, queries)
    limits, ways = [], []
    for i in range(len(queries)):
        costs = [g.bit_count() for g, f in enumerate(feasible) if f >> i & 1]
        limits.append(min(costs))
        ways.append(costs.count(limits[-1]))
    # Complementing the full sign vector leaves the same compatible edges.
    cuts = [sum(1 << i for i, (a, b) in enumerate(edges) if ((s >> a) ^ (s >> b)) & 1)
            for s in range(1 << (n-1))]
    assert len(set(cuts)) == len(cuts)
    ties = [0]*len(queries)
    for plus, initial in enumerate(feasible):
        for minus in range(len(feasible)):
            f = initial
            for cut in cuts[1:]:
                f &= feasible[plus ^ ((plus ^ minus) & cut)]
                if not f:
                    break
            if not f:
                continue
            cost = plus.bit_count()+minus.bit_count()
            while f:
                bit = f & -f
                i = bit.bit_length()-1
                f -= bit
                slack = cost-2*limits[i]
                assert slack >= nu[plus ^ minus]
                if slack == 0:
                    assert plus == minus
                    ties[i] += 1
    assert ties == ways
    print("n", n, "dictionaries", len(feasible)**2, "d p signed_minimizers")
    for (d, p), k, count in zip(queries, limits, ties):
        print(d, p, 2*k, count)


if __name__ == "__main__":
    for size in range(2, 6):
        verify(size)
