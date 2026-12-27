"""No 9+9 solution with this fixed 13-type palette, even if types may be omitted.

Construct each necessary one-side hitting problem without fixing the
other side. Check special six-distinct rows directly on the survivors,
then restore the opposite side's tricolor restriction. No search cutoff.
"""
from functools import lru_cache
from itertools import product
from math import comb, prod

from seven_overlap import rows
from sevenguard import X, U, T

LABELS = X + U + T
ALL_X = (1 << len(X)) - 1
BUDGET = 512


def members(mask):
    while mask:
        bit = mask & -mask
        yield bit.bit_length() - 1
        mask -= bit


def clauses(splits, opposite=ALL_X):
    # For every color profile take the union of all possible left types,
    # after excluding right tricolor types that cannot occur. Grant the
    # entire non-tricolor dictionary to the opposite side for free.
    demands = set()
    allowed = opposite | ~ALL_X
    for pairs in splits:
        candidates = 0
        for a, b in pairs:
            if (allowed >> b) & 1:
                candidates |= 1 << a
            if (allowed >> a) & 1:
                candidates |= 1 << b
        demands.add(candidates)
    minimal = []
    for d in sorted(demands, key=lambda m: (m.bit_count(), m)):
        if not any((c & d) == c for c in minimal):
            minimal.append(d)
    return minimal


def feasible(costs, demands):
    @lru_cache(None)
    def ids(mask):
        return tuple(members(mask))

    @lru_cache(None)
    def price(mask):
        return min(costs[j] for j in ids(mask))

    def branch(pending, budget):
        if budget < 0:
            return False
        if not pending:
            return True
        # Disjoint outstanding clauses require separate purchases.
        taken = bound = 0
        for mask in pending:
            if taken & mask:
                continue
            bound += price(mask)
            if bound > budget:
                return False
            taken |= mask
        return any(branch([m for m in pending if not (m >> j) & 1], budget-costs[j])
                   for j in ids(pending[0]))

    def accepts(tri):
        forced = tri
        pending = []
        for demand in demands:
            if forced & demand:
                continue
            possibilities = demand & ~ALL_X
            if not possibilities:
                return False
            if possibilities & (possibilities - 1):
                pending.append(possibilities)
            else:
                forced |= possibilities
        budget = BUDGET - sum(costs[j] for j in ids(forced))
        pending = sorted((c for c in pending if not c & forced), key=int.bit_count)
        return branch(pending, budget)
    return accepts


def screen(large):
    size = [3]*7
    size[large] = 4
    costs = [prod(comb(size[int(c)], t.count(c)) for c in set(t)) for t in LABELS]
    splits = rows(size)
    accepts = feasible(costs, clauses(splits))
    ok = [i for i in range(ALL_X+1) if accepts(i)]
    # A row with six different colors accepts only tricolor triples.
    # No left/right symmetry assumption beyond the final ordering.
    pure = [ps for ps in splits if all(b < len(X) for _, b in ps)]
    def cross(ps, a, b):
        return any((a >> x) & (b >> y) & 1 or (b >> x) & (a >> y) & 1 for x, y in ps)
    pairs = [(a, b) for a, b in product(ok, repeat=2)
             if a <= b and all(cross(ps, a, b) for ps in pure)]
    for a, b in pairs:
        left = feasible(costs, clauses(splits, b))(a)
        right = feasible(costs, clauses(splits, a))(b)
        if left and right:
            raise AssertionError(("unresolved", large, a, b))
    return len(ok), pairs


if __name__ == "__main__":
    for i in range(7):
        count, pairs = screen(i)
        print("large", i, "one-sided", count, "remaining pairs", pairs)
        assert count == [65, 9, 21, 4, 85, 61, 30][i]
        assert len(pairs) == [0, 0, 0, 0, 2, 6, 0][i]
        full = [(a, b) for a, b in pairs if a | b == ALL_X]
        assert full == ([(4019, 5884)] if i == 5 else [])
    print("9+9 excluded for all seven positions of the size-four color")
