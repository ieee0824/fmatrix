"""Small adversarial checks of the independent certificate verifier."""
from itertools import combinations, permutations
from random import Random

import row_certify as c


def check_error(f, *args):
    try:
        f(*args)
    except ValueError:
        return
    raise RuntimeError("invalid certificate accepted")


def main():
    rng = Random(281226)
    checked = 0
    for _ in range(240):
        groups = c.index([sorted(rng.sample(range(7), rng.randint(1, 5))) for _ in range(5)])
        pairs = list(c.edges(groups))
        if not pairs:
            continue
        d = list(map(len, groups))
        n = len(d)
        prices = [rng.randrange(0, 4*c.SCALE) for _ in d]
        uv = [(u, v) for u, v, _ in pairs]
        branch = rng.choice(uv)
        s = set(rng.sample(range(n), rng.randint(1, n-1)))
        crossed = [(i, j) for i, j in uv if (i in s) != (j in s)]
        if not crossed:
            continue
        odd = [(list(s), crossed[:len(crossed) if len(crossed)%2 else -1], rng.randint(1, c.SCALE*3))]
        certificate = dict(price=prices, odd=odd)
        tree = [list(branch), certificate, certificate]
        val, leaves, depth = c.branch_bound(d, pairs, tree)
        lo = c.round_up(val, sum(d), c.lattice(d, pairs))
        best = [sum(d)+1, sum(d)+1]
        rows = list(map(set, groups))
        # Enumerate every ordering, with a forced transition taking precedence
        # over an optional restart. The two branches are checked independently.
        for p in permutations(range(n)):
            edges = [(i, j) for i, j in zip(p, p[1:])]
            for take in (False, True):
                if take and not any(tuple(sorted(e)) == branch for e in edges):
                    continue
                cost = d[p[0]]
                for u, v in edges:
                    step = len(rows[u] ^ rows[v])
                    if tuple(sorted((u, v))) == branch:
                        cost += step if take else d[v]
                    else:
                        cost += min(step, d[v])
                best[take] = min(best[take], cost)
        for take in (False, True):
            forced, banned = ([branch], []) if take else ([], [branch])
            lower = c.lower_bound(d, pairs, prices, odd, forced, banned)
            c.require(lower <= best[take]*c.SCALE, "bad branch lower bound")
        c.require(leaves == 2 and depth == 1 and lo <= min(best), "invalid split")
        checked += 1
    c.require(checked > 100, "inadequate coverage")
    d = [2, 2, 2]
    pairs = [(i, j, 1) for i, j in combinations(range(3), 2)]
    zeros = [0]*3
    leaf = dict(price=zeros, odd=[])
    edge = [0, 1]
    check_error(c.branch_bound, d, pairs, [edge, leaf])
    check_error(c.branch_bound, d, pairs, [edge, leaf, [edge, leaf, leaf]])
    check_error(c.branch_bound, d, pairs, [[0, 4], leaf, leaf])
    check_error(c.lower_bound, d, pairs, [-1, 0, 1])
    check_error(c.lower_bound, d, pairs, [0.0, 0, 1])
    for odd in [([0], [(0, 1), (0, 2)], 1), ([0], [(1, 2)], 1), ([0], [(0, 1)]*3, 1),
                ([0], [(0, 1)], -1), ([0, 0], [(0, 1)], 1)]:
        check_error(c.lower_bound, d, pairs, zeros, [odd])
    check_error(c.apply, [(0,), (1,)], [0, 0], [], [], [])
    print(checked, "conditional lower bounds checked under both edge choices")


if __name__ == "__main__":
    main()
