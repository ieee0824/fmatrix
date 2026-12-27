"""Exact radix table costs for row-major bytes containing individual 0 or 1.

Only proper cuts of an ordered factorization are allowed.  The public result is
{3: (score, errors, q) or None, 11: (score, errors, q) or None}.  No fallback.
Running this file directly compares small examples against literal bit masks.
"""
from struct import Struct


def _edges(x, m, k, scale):
    """Compute each edge once, with disjoint blocks, no prefix sums."""
    # Pack independent counts into 16-bit lanes. Even a sum of all m rows
    # never reaches 2**16 in any lane, so integer addition has no carries.
    width = 2*k
    padded = bytearray(2*len(x))
    padded[::2] = x
    rows = [int.from_bytes(padded[t*width:(t+1)*width], "little")
            for t in range(m)]
    unpack = Struct("<" + "H"*k).unpack
    divisors = [u for u in range(1, m+1) if m % u == 0]
    graph = {}
    for u in divisors:
        if u == m:
            continue
        graph[u] = []
        blocks = [sum(rows[t:t+u]) for t in range(0, m, u)]
        for v in divisors:
            if v <= u or v % u or (u == 1 and v == m):
                continue
            r = v // u
            size = m // r
            err, base0, base1 = [0]*k, [0]*k, [1]*k
            for j in range(r):
                counts = unpack(sum(blocks[j::r]).to_bytes(width, "little"))
                for i, ones in enumerate(counts):
                    zeros = size - ones
                    # Both penalties exceed the single byte for overriding
                    # a base bit. Tied lines agree with the chosen base.
                    if ones > zeros:
                        base0[i] += 1
                        err[i] += zeros
                    else:
                        base1[i] += ones < zeros
                        err[i] += ones
            weights = [min(x0, x1) for x0, x1 in zip(base0, base1)]
            # Encode a lexicographic (cost, errors). Even after summing
            # all k choices, the error count is strictly below scale.
            costs = [scale*(w + c*e) + e for c in (3, 11)
                     for w, e in zip(weights, err)]
            graph[u].append((v, r+2, costs))
    return graph


def solve(x: bytes, m: int, k: int) -> dict:
    """Try every 1=u0 | u1 | ... | ud=m with strictly increasing nodes."""
    if not (1 <= m <= 65535 and 1 <= k <= 128 and len(x) == m*k):
        raise ValueError("expected 1..65535 rows, 1..128 columns, m*k bytes")
    if x.count(0) + x.count(1) != len(x):
        raise ValueError("expected one byte 0 or 1 per entry")
    scale = m*k + 1
    graph = _edges(x, m, k, scale)
    best = {3: None, 11: None}

    def visit(u, fees, cut, old):
        for v, header, edge in graph[u]:
            # The two halves carry separate minima for prices 3 and 11.
            new = edge if old is None else [
                a if a <= b else b for a, b in zip(old, edge)]
            if v != m:
                option = (8*(v + m//v), v)
                visit(v, fees + header, min(cut, option), new)
                continue
            work, q = cut
            fixed = fees + header + work
            for c, cost in ((3, sum(new[:k])), (11, sum(new[k:]))):
                payload, errors = divmod(cost, scale)
                result = (fixed + payload, errors, q)
                if best[c] is None or result < best[c]:
                    best[c] = result

    if m > 1:
        visit(1, 4, (float("inf"), 0), None)
    return best


def _tiny(x, m, k):
    """Different test oracle. Generate radices, both bases, every f and cut."""
    from itertools import product

    def paths(n):
        if n == 1:
            yield ()
        for r in range(2, n+1):
            if n % r == 0:
                for tail in paths(n//r):
                    yield (r,) + tail

    best = {3: None, 11: None}
    for path in paths(m):
        if len(path) < 2:
            continue
        cuts = []
        lookup = []
        u = 1
        for r in path:
            for p in (0, 1):
                for f in product((0, 1), repeat=r):
                    pred = bytes(f[(t//u) % r] for t in range(m))
                    lookup.append((p + sum(v != p for v in f), pred))
            u *= r
            if u < m:
                cuts.append(u)
        for c in best:
            pay = errors = 0
            for i in range(k):
                col = x[i::k]
                choices = []
                for w, pred in lookup:
                    e = sum(v != y for v, y in zip(col, pred))
                    choices.append((w + c*e, e))
                price, e = min(choices)
                pay += price
                errors += e
            pay += 4 + sum(r+2 for r in path)
            for q in cuts:
                result = (pay + 8*(q + m//q), errors, q)
                if best[c] is None or result < best[c]:
                    best[c] = result
    return best


if __name__ == "__main__":
    for m in (1, 4, 6, 7, 8, 9, 10, 12, 16, 18):
        k = 7
        x = bytes(bit for t in range(m) for bit in
                  (0, 1, t & 1, t % 3 == 1, (t//2) % 3 == 2,
                   (t*7 + t//3) % 5 < 3, t == m-1))
        answer = solve(x, m, k)
        check = _tiny(x, m, k)
        assert answer == check, (m, answer, check)
        print(m, answer)

    # A proper factor-10 first digit is the only line of size two
    # containing rows 0 and 10 together. The cheaper penalty prefers
    # paying four corrections, with cuts 4 and 5 tied before comparing q.
    x = bytes(t in (0, 10) for t in range(20) for _ in range(2))
    answer = solve(x, 20, 2)
    assert answer == _tiny(x, 20, 2) == {3: (101, 4, 4), 11: (118, 0, 10)}
    print(20, answer)
