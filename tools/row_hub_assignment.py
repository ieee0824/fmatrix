"""Assignment oracle for C[i,j] = min_r(A[i,r]+B[j,r]); integer costs."""
from itertools import permutations
from random import Random

from armprobe.report import require
import row_random_bound as bound


def check_shape(a, b):
    require(len(a) == len(b) > 0, "nonempty square assignment")
    p = len(a[0])
    require(p and all(len(row) == p for row in (*a, *b)), "hub dimension")
    return p


def residual(a, b, src, dst):
    """Keep the cheapest witness of each directed move; the two sides are independent."""
    edges = {}
    for i, (u, v) in enumerate(zip(src, dst, strict=True)):
        for r in range(len(a[i])):
            if r != u:
                offer = (a[i][r]-a[i][u], i+1)
                if (u, r) not in edges or offer < edges[u, r]:
                    edges[u, r] = offer
            if r != v:
                offer = (b[i][r]-b[i][v], -i-1)
                if (r, v) not in edges or offer < edges[r, v]:
                    edges[r, v] = offer
    return [(u, v, c, k) for (u, v), (c, k) in edges.items()]


def moves(p, edges, init, steps):
    """Min costs and paths of at most steps edges; use fewest hops on ties."""
    best = [(init[r], 0, ()) for r in range(p)]
    for _ in range(steps):
        nxt = list(best)
        for u, v, cost, tag in edges:
            val, length, path = best[u]
            if val+cost < nxt[v][0] or val+cost == nxt[v][0] and length+1 < nxt[v][1]:
                nxt[v] = (val+cost, length+1, path+((u, v, tag),))
        if nxt == best:
            break
        best = nxt
    return best


def change(src, dst, path):
    for u, v, tag in path:
        if tag > 0:
            require(src[tag-1] == u, "source move")
            src[tag-1] = v
        else:
            require(dst[-tag-1] == v, "destination move")
            dst[-tag-1] = u


def objective(a, b, order):
    return sum(min(x+y for x, y in zip(a[i], b[j], strict=True)) for i, j in enumerate(order))


def verify(a, b, order, value, pi):
    """Check a certificate directly, without constructing the quadratic cost matrix."""
    p = check_shape(a, b)
    require(sorted(order) == list(range(len(a))) and len(pi) == p, "permutation and prices")
    lower = sum(min(x-z for x, z in zip(row, pi, strict=True)) for row in a)
    lower += sum(min(y+z for y, z in zip(row, pi, strict=True)) for row in b)
    require(objective(a, b, order) == value == lower, "matching lower and upper bounds")


def prices(p, edges):
    paths = moves(p, edges, [0]*p, p-1)
    pi = [x for x, _, _ in paths]
    if any(pi[v] > pi[u]+c for u, v, c, _ in edges):
        return None
    return pi


def certificate(a, b, order):
    p = check_shape(a, b)
    require(sorted(order) == list(range(len(a))), "candidate order")
    src, dst = [], [None]*len(b)
    for i, j in enumerate(order):
        label = min(range(p), key=lambda r: a[i][r]+b[j][r])
        src.append(label)
        dst[j] = label
    pi = prices(p, residual(a, b, src, dst))
    if pi is not None:
        verify(a, b, order, objective(a, b, order), pi)
    return pi


def exact(a, b):
    """Extend an optimal prefix by one supply and one demand, then pair within hubs."""
    p = check_shape(a, b)
    total, src, dst = 0, [], []
    for i in range(len(a)):
        edges = residual(a, b, src, dst)
        routes = moves(p, edges, a[i], p-1)
        value, _, v, path = min((x+b[i][j], n, j, path)
                                for j, (x, n, path) in enumerate(routes))
        u = path[0][0] if path else v
        change(src, dst, path)
        src.append(u)
        dst.append(v)
        total += value
    slots = [[] for _ in range(p)]
    for j in reversed(range(len(dst))):
        slots[dst[j]].append(j)
    order = [slots[r].pop() for r in src]
    pi = prices(p, residual(a, b, src, dst))
    require(pi is not None, "residual cycle")
    verify(a, b, order, total, pi)
    return order, total, pi


def curves(freq, others, external):
    return ([tuple(f*s for s in (*bound.TAIL, 0)) for f in freq],
            [bound.prices(counts, u) for counts, u in zip(others, external, strict=True)])


def linearize(freq, b):
    """Freeze a supporting slope at each position, starting with the identity."""
    slopes = (*bound.TAIL, 0)
    key = [min((x+y*f, y) for x, y in zip(row, slopes, strict=True))[1]
           for f, row in zip(freq, b, strict=True)]
    order = [None]*len(freq)
    for i, j in zip(sorted(range(len(freq)), key=lambda k: -freq[k]),
                    sorted(range(len(freq)), key=key.__getitem__), strict=True):
        order[i] = j
    return order


def brute(a, b):
    tab = [[min(x+y for x, y in zip(row, col, strict=True)) for col in b] for row in a]
    return min(sum(row[j] for row, j in zip(tab, order, strict=True))
               for order in permutations(range(len(tab))))


def tests():
    rng = Random(2026122979)
    checks = count = 0
    for n in range(1, 8):
        for p in range(1, 9):
            for k in range(8):
                def side():
                    return [[rng.randint(-k, k) for _ in range(p)] for _ in range(n)]
                a, b = side(), side()
                order, value, _ = exact(a, b)
                require(brute(a, b) == value, "exhaustive assignment")
                require(certificate(a, b, order) is not None, "price recovery")
                rng.shuffle(order)
                require((certificate(a, b, order) is not None) == (objective(a, b, order) == value),
                        "detect suboptimal assignment")
                checks += 1
    for n in (1, 2, 4, 7, 16, 32, 64):
        for _ in range(16):
            f = [rng.randrange(1000) for _ in range(n)]
            rest = [[rng.randrange(1000) for _ in range(rng.randrange(9))] for _ in range(n)]
            ext = [rng.randrange(100) for _ in range(n)]
            a, b = curves(f, rest, ext)
            moved, optimum, _ = exact(a, b)
            direct = sum(bound.cost(rest[j]+[f[i]], ext[j]) for i, j in enumerate(moved))
            require(direct == optimum, "recompute per-set bound")
            q = linearize(f, b)
            after = objective(a, b, q)
            require(optimum <= after <= objective(a, b, range(n)), "affine upper bound")
            require((certificate(a, b, q) is not None) == (after == optimum), "slope optimality")
            count += 1
    f = [15, 2, 1]
    a, b = curves(f, [[14, 9, 2, 2], [15, 6, 3, 3], [14, 13, 6, 1]], [0]*3)
    here = linearize(f, b)
    swaps = ((0, 2, 1), (1, 0, 2), (2, 1, 0))
    require(here == [0, 1, 2] and objective(a, b, here) == 2360, "local minimum")
    require(sorted(objective(a, b, q) for q in swaps) == [2370, 2380, 2460], "pairwise traps")
    require(exact(a, b)[1] == 2340 and certificate(a, b, here) is None, "three-cycle")
    print(checks, "exhaustive instances,", count, "affine cache instances, three-cycle checked")


if __name__ == "__main__":
    tests()
