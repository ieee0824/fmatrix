"""Exact cardinality-priced matching from a short list of linear matching queries.

Edge weights are nonnegative integer savings. Fees and the unit price use
the same integer scale. A solver(num, den) returns a matching maximizing
sum(den * edge_weight - num); no particular tie-breaking is required.
The bundled exhaustive solver is only for small mathematical checks.
"""
from functools import lru_cache
from itertools import accumulate, combinations, combinations_with_replacement, islice, product


def require(ok, text):
    if not ok:
        raise ValueError(text)


def batch(k, p, d, b, start=0):
    """Fee to issue h updates in groups of b, including an optional initial fee."""
    require(k >= 0 and p >= 0 and d >= 0 and b > 0 and start >= 0, "batch parameters")
    return (0,) + tuple(start + p*h + d*((h+b-1)//b) for h in range(1, k+1))


def normalize(unit, fee):
    """Suffix minima, one-based marginal fees, and outside query constraints."""
    require(isinstance(unit, int) and unit > 0 and len(fee) > 1 and
            all(isinstance(v, int) for v in fee), "integer price scale")
    c = list(fee)
    for i in range(len(c)-2, -1, -1):
        c[i] = min(c[i], c[i+1])
    inc = [0] + [v-u for u, v in zip(c, c[1:])]
    low = -1 if tuple(c) != tuple(fee) else min(inc[1:])//unit
    high = (max(inc[2:], default=0)-1)//unit
    return c, inc, low, high


def schedule(unit, fee):
    """Generate a shortest nonadaptive list of half-integer thresholds t+1/2."""
    if len(fee) == 1:
        return
    _, inc, t, high = normalize(unit, fee)
    yield t
    while t < high:
        cap = min((x//unit for x, y in zip(inc[1:], inc[2:]) if y > unit*(t+1)),
                  default=high)
        t = min(high, max(t+2, cap))
        yield t


def obstruction(unit, fee, probes):
    """For a failed schedule return a witness type and a critical fee index."""
    if len(fee) == 1:
        return None
    _, inc, low, high = normalize(unit, fee)
    require(all(isinstance(t, int) and t >= -1 for t in probes), "thresholds")
    q = sorted(set(probes))
    if not q:
        return "none", 1, 1, 0
    if q[0] > low:
        j = next(i for i in range(1, len(fee)) if fee[i]-fee[i-1] < unit*q[0])
        return "low", j, q[0], 0
    if q[-1] < high:
        lower = q[-1]+1
        j = next(i for i in range(1, len(fee)-1) if inc[i+1] > unit*lower)
        return "high", j, max(lower+2, inc[j]//unit+1), lower
    for t, u in zip(q, q[1:]):
        if u-t < 3:
            continue
        for j in range(1, len(fee)-1):
            if inc[j] < unit*u and inc[j+1] > unit*(t+1):
                return "gap", j, u, t+1
    return None


def witness(unit, fee, probes):
    """A complete graph defeating the specified list under adversarial ties."""
    failure = obstruction(unit, fee, probes)
    if not failure:
        return None
    kind, j, u, lower = failure
    w = dict.fromkeys(combinations(range(2*(len(fee)-1)), 2), 0)
    anchor = 1+u+(max(fee)-min(fee))//unit
    if kind == "none":
        w[0, 1] = anchor
        return w
    for i in range(j-1):
        w[2*i, 2*i+1] = anchor
    i = 2*(j-1)
    if kind == "low":
        w[i, i+1] = u
    else:
        w[i, i+1], w[i+1, i+2], w[i+2, i+3] = u-1, u, lower+1
    return w


def value(w, edges):
    return sum(w[e] for e in edges)


def objective(unit, fee, w, edges):
    return unit*value(w, edges)-fee[len(edges)]


def exchanges(w, small, large):
    """Sort augmenting components. A neutral component can stay as in small."""
    small, large = frozenset(small), frozenset(large)
    rest = set(small ^ large)
    at = {}
    for e in rest:
        for i in e:
            at.setdefault(i, []).append(e)
    moves = []
    while rest:
        stack = [rest.pop()]
        comp = set(stack)
        while stack:
            for i in stack.pop():
                for e in at[i]:
                    if e in rest:
                        rest.remove(e)
                        comp.add(e)
                        stack.append(e)
        drop = small & comp
        add = large & comp
        d = len(add)-len(drop)
        gain = value(w, add)-value(w, drop)
        require(d == 1 or (d == 0 and gain == 0), "incompatible supporting prices")
        if d == 1:
            moves.append((gain, drop, add))
    require(len(moves) == len(large)-len(small), "augmenting count")
    return sorted(moves, key=lambda item: -item[0])


def interpolate(w, small, large):
    """Exact when the marginal values between the two endpoints differ by <=1."""
    yield small
    for _, drop, add in exchanges(w, small, large):
        small = (small-drop) | add
        yield small


def nonadaptive(unit, fee, w, solve, probes=None):
    """Best matching using only edges in the predetermined oracle answers."""
    if len(fee) == 1:
        return frozenset()
    c, _, _, _ = normalize(unit, fee)
    queries = tuple(schedule(unit, fee)) if probes is None else tuple(sorted(set(probes)))
    require(obstruction(unit, fee, queries) is None, "incomplete query list")
    points = [frozenset(solve(2*t+1, 2)) for t in queries]
    candidates = [frozenset(), *points]
    for i, (t, u) in enumerate(zip(queries, queries[1:])):
        if u-t <= 2:
            candidates.extend(interpolate(w, points[i+1], points[i]))
    best = max(candidates, key=lambda s: (objective(unit, c, w, s), len(s)))
    require(c[len(best)] == fee[len(best)], "rightmost tie must attain the original fee")
    return best


def adaptive_frontier(k, w, solve):
    """Return one optimum at each cardinality with at most k linear queries."""
    points = {0: frozenset()}
    if not k:
        return points
    points[k] = frozenset(solve(-1, 2))
    require(len(points[k]) == k, "need a nonnegative complete graph")
    work = [(0, k)]
    while work:
        i, j = work.pop()
        if j == i+1:
            continue
        base = value(w, points[i])
        num, den = value(w, points[j])-base, j-i
        middle = frozenset(solve(num, den))
        gap = den*(value(w, middle)-base) - num*(len(middle)-i)
        require(gap >= 0, "invalid weighted optimum")
        if gap == 0:
            # Every point on the chord is optimal at this same price.
            for m in interpolate(w, points[i], points[j]):
                points[len(m)] = m
        else:
            r = len(middle)
            require(i < r < j, "strictly better point outside the queried interval")
            points[r] = middle
            work.extend(((i, r), (r, j)))
    return points


def optimize(unit, fee, w, solve):
    """Cap a possibly huge fixed price list at the number of available pairs."""
    k = len(fee)-1
    require(k >= 0, "fee for zero edges is required")
    probes = tuple(islice(schedule(unit, fee), k+1))
    if len(probes) <= k:
        return nonadaptive(unit, fee, w, solve, probes)
    frontier = adaptive_frontier(k, w, solve)
    return max(frontier.values(), key=lambda s: objective(unit, fee, w, s))


def matchings(vertices):
    if not vertices:
        yield ()
        return
    a = vertices[0]
    yield from matchings(vertices[1:])
    for i in range(1, len(vertices)):
        for tail in matchings(vertices[1:i]+vertices[i+1:]):
            yield ((a, vertices[i]),)+tail


@lru_cache(maxsize=10)
def small_matchings(k):
    require(0 <= k <= 4, "exhaustive verification is limited to eight vertices")
    return tuple(sorted(matchings(tuple(range(2*k)))))


class Tiny:
    """Small independent matching oracle. Lexicographic ties favor the two side edges."""

    def __init__(self, w, k, reverse=False):
        self.w = w
        self.calls = 0
        self.all = []
        self.best = [(-1, frozenset()) for _ in range(k+1)]
        roster = small_matchings(k)
        for edges in (reversed(roster) if reverse else roster):
            gain = value(w, edges)
            size = len(edges)
            current = (gain, frozenset(edges))
            self.all.append(current)
            if gain > self.best[size][0]:
                self.best[size] = current
        self.reverse = reverse

    def __call__(self, num, den):
        self.calls += 1
        require(den > 0, "positive price denominator")
        return max(self.best, key=lambda v: (den*v[0]-num*len(v[1]),
                                             (1 if self.reverse else -1)*len(v[1])))[1]

    def maximum(self, unit, fee, available=None):
        return max(unit*gain-fee[len(edges)] for gain, edges in self.all
                   if available is None or edges <= available)


def verify_result(answer, test, unit, fee):
    require(len({v for edge in answer for v in edge}) == 2*len(answer), "overlapping result")
    require(objective(unit, fee, test.w, answer) == test.maximum(unit, fee),
            "nonoptimal combined matching")


@lru_cache(maxsize=64)
def possible_profiles(probes):
    """All monotone marginal sequences of length three with entries 0..6."""
    curves = []
    for data in combinations_with_replacement(range(7), 3):
        delta = data[::-1]
        counts = [sum(d > q for d in delta) for q in probes]
        seen = {0, *counts}
        for i in range(len(counts)-1):
            if probes[i+1]-probes[i] <= 2:
                seen.update(range(counts[i+1], counts[i]+1))
        curves.append((tuple(accumulate(delta, initial=0)), tuple(seen)))
    return curves


def test_obstructions():
    # All 6-bit nonadaptive query lists. Endpoints outside this range
    # never shorten a successful list for these finite tables.
    checked = failed = drops = profiles = 0
    for unit in (1, 2):
        for tail in product(range(5), repeat=3):
            fee = (0,)+tail
            prices = normalize(unit, fee)[0]
            optimum = tuple(schedule(unit, fee))
            shortest = 10
            for mask in range(64):
                probes = tuple(i-1 for i in range(6) if mask & (1 << i))
                w = witness(unit, fee, probes)
                checked += 1
                if w is None:
                    shortest = min(shortest, len(probes))
                    for f, seen in possible_profiles(probes):
                        _, index = max((unit*f[j]-prices[j], j) for j in seen)
                        require(prices[index] == fee[index] and
                                unit*f[index]-fee[index] == max(unit*y-p for y, p in zip(f, fee)),
                                "undetected hidden cardinality")
                        profiles += 1
                    continue
                failed += 1
                test = Tiny(w, 3)
                available = set().union(*(test(2*t+1, 2) for t in probes))
                require(test.maximum(unit, fee, available) < test.maximum(unit, fee),
                        f"failed obstruction {unit} {fee} {probes}")
                verify_result(nonadaptive(unit, fee, w, test), test, unit, fee)
            require(shortest == len(optimum), "not a shortest list")
            drops += any(y < x for x, y in zip(fee, fee[1:]))
    print("price tables 250, including", drops, "with a discount;", checked,
          "lists,", failed, "graph obstructions and", profiles, "accepted profiles")


def test_graphs():
    graphs = checks = 0
    for k, weights in ((2, range(4)), (3, range(5))):
        edges = tuple(combinations(range(2*k), 2))
        # All complete graphs on four vertices. On six vertices only
        # the five edges of a path have varying weights.
        variables = edges if k == 2 else tuple((i, i+1) for i in range(2*k-1))
        fees = ((2, batch(k, 1, 6, 2)), (1, batch(k, 1, 2, 3, 1)),
                (1, (0, 1, 5, 0)[:k+1]), (1, (0, 5, 2, 6)[:k+1]),
                (1, (0, 2, 0, 4)[:k+1]), (1, (0, -1, 1, 2)[:k+1]))
        for data in product(weights, repeat=len(variables)):
            w = dict.fromkeys(edges, 0)
            w.update(zip(variables, data))
            graphs += 1
            test = Tiny(w, k, reverse=bool(sum(data) & 1))
            f = adaptive_frontier(k, w, test)
            require(test.calls <= k and len(f) == k+1, "adaptive query count")
            for i in range(k+1):
                require(len(f[i]) == i and value(w, f[i]) == test.best[i][0],
                        "wrong cardinality optimum")
            for unit, fee in fees:
                test.calls = 0
                answer = nonadaptive(unit, fee, w, test)
                verify_result(answer, test, unit, fee)
                require(test.calls == len(tuple(schedule(unit, fee))), "fixed query count")
                checks += 1
    print("graphs", graphs, "full cardinality frontiers and", checks, "fixed price checks")


def test_examples():
    native = batch(64, 11, 2, 8, 10)
    require(tuple(schedule(4, native)) == (2, 3), "ARM example")
    print("ARMv6", tuple(schedule(4, native)), "equivalent to 4w-11 and 4w-13")
    for k in range(1, 9):
        for b in range(1, 10):
            for p, d, a in product(range(6), range(9), range(1, 5)):
                lo = p//a
                span = max(0, (p+d-1)//a-lo) if 1 < b < k else 0
                fee = batch(k, p, d, b, 13)
                q = tuple(schedule(a, fee))
                require(len(q) == 1+(span+1)//2, "single batch formula")
    print("batch formula 15552 cases")
    # The middle edge never occurs in a solution to either extreme query.
    fee = batch(3, 1, 6, 2)
    w = dict.fromkeys(combinations(range(6), 2), 0)
    w.update({(0, 1): 10, (2, 3): 2, (3, 4): 3, (4, 5): 2})
    test = Tiny(w, 3)
    probes = tuple(schedule(2, fee))
    require(probes == (0, 2, 3), "three queries")
    allowed = test(1, 2) | test(7, 2)
    require((3, 4) not in allowed and test.maximum(2, fee, allowed) == 16 and
            test.maximum(2, fee) == 18, "missed middle edge")
    verify_result(nonadaptive(2, fee, w, test), test, 2, fee)
    print("two extreme prices give 16, exact 18 with", probes)
    for reverse in (False, True):
        test = Tiny(w, 3, reverse)
        fee = batch(3, 1, 10**9, 2)
        verify_result(optimize(1, fee, w, test), test, 1, fee)
        require(test.calls <= 3, "wide price range was not capped")
    # The following two tables have identical min and max increments.
    flat = (0, 10, 20, 20, 20)
    pulse = (0, 10, 10, 20, 20)
    require(tuple(schedule(1, flat)) == (0, 9) and
            tuple(schedule(1, pulse)) == (0, 2, 4, 6, 8, 9), "fee-order sensitivity")
    print("same marginal extremes", tuple(schedule(1, flat)), tuple(schedule(1, pulse)))


if __name__ == "__main__":
    test_examples()
    test_obstructions()
    test_graphs()
