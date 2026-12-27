"""Small-instance certificate checks for JOINT_GRID.md, using only Python.

The reference enumerates all ordered factorizations and all nontrivial
cuts. This is a checker for the sufficient conditions, not a timing tool.
"""

from itertools import product
from math import isqrt


INF = float("inf")


def _header(edge):
    u, v = edge
    return 2 + v // u


def _work(m, q):
    return 8 * (q + m // q)


def _edges(path):
    return tuple(zip(path, path[1:]))


def _build(a, m, k, price):
    if not (1 <= m <= 65535 and 1 <= k <= 128 and len(a) == m * k):
        raise ValueError("invalid shape")
    if any(x not in (0, 1) for x in a) or price not in (3, 11):
        raise ValueError("expected binary data and price 3 or 11")
    cols = [a[c::k] for c in range(k)]
    nodes = [u for u in range(1, m + 1) if m % u == 0]
    if len(nodes) < 3:
        return None
    constants = tuple(min(price * sum(col), 1 + price * (m - sum(col)))
                      for col in cols)
    costs = {}
    for u in nodes:
        for v in nodes:
            if v <= u or v % u or (u == 1 and v == m):
                continue
            r = v // u
            g = m // r
            values = []
            for col in cols:
                votes = [0] * r
                for t, bit in enumerate(col):
                    votes[(t // u) % r] += bit
                cost = min(p + sum(min(price * x + p, price * (g - x) + 1 - p)
                                   for x in votes) for p in (0, 1))
                if r <= 5:
                    # Check against explicit binary functions, not just votes.
                    direct = min(
                        min(sum(f), 1 + r - sum(f))
                        + price * sum(bit != f[(t // u) % r]
                                      for t, bit in enumerate(col))
                        for f in product((0, 1), repeat=r)
                    )
                    assert direct == cost
                values.append(cost)
            costs[u, v] = tuple(values)
    d = min(q + m // q - 2 for q in nodes[1:-1])
    safe = []
    for col, base in zip(cols, constants):
        frequent = max(sum(col), m - sum(col))
        ceil_root = isqrt(m * frequent - 1) + 1
        errors = max((d + 1) // 2, ceil_root - frequent)
        safe.append(min(base, 1 + price * errors))
    return nodes, costs, constants, tuple(safe)


def _limits(costs, m, k):
    """A prefix min and a max-min over paths, both in topological order."""
    minimum = {1: [INF] * k}
    widest = {1: [INF] * k}
    second = [INF] * k
    for (u, v), values in sorted(costs.items()):
        low = minimum.setdefault(v, [INF] * k)
        high = widest.setdefault(v, [-INF] * k)
        for c, x in enumerate(values):
            second[c] = min(second[c], max(minimum[u][c], x))
            low[c] = min(low[c], minimum[u][c], x)
            high[c] = max(high[c], min(widest[u][c], x))
    return tuple(second), tuple(widest[m]), tuple(minimum[m])


def _discount(values, caps):
    return sum(max(0, cap - x) for x, cap in zip(values, caps))


def _shortest(nodes, costs, caps, pin=None, mark=None):
    """Two layers for the table cut; optionally settle one column exactly."""
    m = nodes[-1]
    dp = {(1, False, mark is None): (4 + sum(caps), 0, (1,))}
    outgoing = {u: [] for u in nodes}
    for u, v in costs:
        outgoing[u].append(v)

    def put(key, val):
        if key not in dp or val < dp[key]:
            dp[key] = val

    for u in nodes[:-1]:
        for cut in (False, True):
            for paid in (False, True):
                key = u, cut, paid
                if key not in dp:
                    continue
                score, q, prefix = dp[key]
                if not cut and u > 1 and pin in (None, u):
                    put((u, True, paid), (score + _work(m, u), u, prefix))
                for v in outgoing[u]:
                    xs = costs[u, v]
                    val = score + _header((u, v)) - _discount(xs, caps)
                    path = prefix + (v,)
                    put((v, cut, paid), (val, q, path))
                    if not paid:
                        extra = max(0, xs[mark] - caps[mark])
                        put((v, cut, True), (val + extra, q, path))
    return dp[m, True, True]


def _routes(nodes, costs, prefix=(1,)):
    """Enumerate paths without using the shortest-path states."""
    if prefix[-1] == nodes[-1]:
        yield prefix
        return
    for v in nodes:
        if (prefix[-1], v) in costs:
            yield from _routes(nodes, costs, prefix + (v,))


def _row(path, costs):
    edges = _edges(path)
    values = tuple(map(min, zip(*(costs[e] for e in edges))))
    tables, q = min((_work(path[-1], i), i) for i in path[1:-1])
    fixed = 4 + tables + sum(map(_header, edges))
    return fixed + sum(values), q, path, values


def _check_tails(nodes, costs, constants, caps, routes, clipped):
    """Verify (5) and (6) for every prefix, against enumerated completions."""
    m = nodes[-1]
    z = {edge: tuple(max(0, l - x) for l, x in zip(caps, values))
         for edge, values in costs.items()}
    fee = {edge: _header(edge) - sum(z[edge]) for edge in costs}
    plain, need = {m: 0}, {m: INF}
    best, credited, marked = {m: constants}, {m: [0]*len(caps)}, {m: [INF]*len(caps)}
    for u in reversed(nodes[:-1]):
        children = [v for v in nodes if (u, v) in costs]
        plain[u] = min(fee[u, v] + plain[v] for v in children)
        need[u] = min(fee[u, v] + need[v] for v in children)
        if u > 1:
            need[u] = min(need[u], _work(m, u) + plain[u])
        best[u], credited[u], marked[u] = [], [], []
        for c in range(len(caps)):
            best[u].append(min(min(costs[u, v][c], best[v][c]) for v in children))
            credited[u].append(min(z[u, v][c] + credited[v][c] for v in children))
            marked[u].append(min(z[u, v][c] + min(costs[u, v][c] + credited[v][c],
                                                   marked[v][c]) for v in children))

    truth = {}
    for actual, _, path, _ in routes:
        for length in range(1, len(path) + 1):
            prefix = path[:length]
            truth[prefix] = min(actual, truth.get(prefix, INF))
    for prefix, exact in truth.items():
        u = prefix[-1]
        edges = _edges(prefix)
        past = min((_work(m, q) for q in prefix if 1 < q < m), default=INF)
        tail = min(plain[u] + past, need[u])
        chosen = [min([base] + [costs[e][c] for e in edges])
                  for c, base in enumerate(constants)]
        bound6 = 4 + sum(map(_header, edges)) + tail + sum(
            min(x + credited[u][c], marked[u][c]) for c, x in enumerate(chosen))
        assert bound6 <= exact
        if clipped:
            bound5 = 4 + sum(caps) + sum(fee[e] for e in edges) + tail + sum(
                max(0, min(x, best[u][c]) - caps[c]) for c, x in enumerate(chosen))
            assert bound5 <= exact
            if u == m:
                assert bound5 == exact
        if u == m:
            assert bound6 == exact


def trace(a: bytes, m: int, k: int, price=3):
    """Check all sufficient conditions and return a small-instance report."""
    model = _build(a, m, k, price)
    if model is None:
        return None
    nodes, costs, constants, safe = model
    routes = [_row(path, costs) for path in _routes(nodes, costs)]
    optimum, cut, path, _ = min(routes)
    caps, widest, low = _limits(costs, m, k)
    for c in range(k):
        seconds = [sorted(costs[e][c] for e in _edges(p))[1] for _, _, p, _ in routes]
        assert safe[c] <= caps[c] == min(seconds)
        assert widest[c] == max(xs[c] for _, _, _, xs in routes)
        assert low[c] == min(xs[c] for _, _, _, xs in routes)
    fixed = _shortest(nodes, costs, ())[0]
    assert fixed == min(score - sum(xs) for score, _, _, xs in routes)
    for limits in (safe, caps):
        relaxed = _shortest(nodes, costs, limits)
        direct = []
        for actual, q, p, xs in routes:
            loss = sum(max(0, x - l) for l, x in zip(limits, xs))
            direct.append((actual - loss, q, p))
            for c in range(k):
                amount = sum(max(0, limits[c] - costs[e][c]) for e in _edges(p))
                assert limits[c] - amount == min(limits[c], xs[c])
        assert relaxed == min(direct)
        if all(x <= l for x, l in zip(widest, limits)):
            assert relaxed[0] == optimum
        actual = _row(relaxed[2], costs)[0]
        if actual == relaxed[0]:
            assert actual == optimum
        # The fixed floor here already includes the four initial bytes.
        lower = [min(l, x) for l, x in zip(limits, low)]
        slack = actual - fixed - sum(lower)
        if all(l == b or l - x >= slack for l, b, x in zip(limits, constants, lower)):
            assert relaxed[0] == optimum
    conditioned = []
    for q in nodes[1:-1]:
        edges = {(u, v): xs for (u, v), xs in costs.items() if q % v == 0 or u % q == 0}
        local_caps = _limits(edges, m, k)[0]
        conditioned.append(_shortest(nodes, edges, local_caps, pin=q)[0])
    marked = tuple(_shortest(nodes, costs, caps, mark=c)[0] for c in range(k))
    assert relaxed[0] <= min(conditioned) <= optimum
    assert all(relaxed[0] <= x <= optimum for x in marked)
    if k == 1:
        assert marked[0] == optimum
    _check_tails(nodes, costs, constants, caps, routes, True)
    _check_tails(nodes, costs, constants, constants, routes, False)
    return dict(score=optimum, span=cut, radices=tuple(v // u for u, v in _edges(path)),
                caps=caps, bound=relaxed[0], conditioned=min(conditioned), marked=marked)


def solve(a: bytes, m: int, k: int, price=3):
    """Reference score only. Enumerates all paths; use small m."""
    result = trace(a, m, k, price)
    return None if result is None else result["score"]


def selfcheck():
    count = 0
    for price in (3, 11):
        for m in (1, 2, 3, 5, 7):
            assert solve(bytes(m), m, 1, price) is None
        for m in (4, 6, 8, 9):
            for bits in range(1 << m):
                a = bytes((bits >> t) & 1 for t in range(m))
                trace(a, m, 1, price)
                count += 1
        for m in (12, 16, 18):
            for i in range(4):
                a = bytes(bit for t in range(m)
                          for bit in (int(t % 3 == i % 3 or (t // 3) % 3 == 0),
                                      int((t // (i+1)) % 2 == 0)))
                trace(a, m, 2, price)
                count += 1
    a = bytes(bit for pair in zip((1, 1, 1, 1, 0, 0, 1, 0, 0)*2, (1, 0)*9)
              for bit in pair)
    example = trace(a, 18, 2)
    assert example["caps"] == (13, 27)
    assert example["radices"] == (6, 3) and example["span"] == 6
    assert example["bound"] == 104
    assert example["score"] == example["conditioned"] == example["marked"][0] == 106
    print("PASS joint grid", count, example)


if __name__ == "__main__":
    selfcheck()
