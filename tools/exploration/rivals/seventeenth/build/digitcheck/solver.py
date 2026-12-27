"""Exact byte costs for two-table digit differences, without running Go.

Input rows are contiguous bytes, one byte per binary entry.  A cost used
inside the dynamic programs is (score, corrected rows with multiplicity,
number of residual vectors).  The cut position, when present, breaks ties.
"""


def _validate(a, m, k, mode):
    if mode not in ("reset", "step", "mix", "work"):
        raise ValueError("expected reset, step, mix or work")
    if not 1 <= m <= 65535 or not 1 <= k <= 128 or len(a) != m * k:
        raise ValueError("expected m*k bytes, 1 <= m <= 65535 and 1 <= k <= 128")
    if a.count(b"\x00") + a.count(b"\x01") != len(a):
        raise ValueError("the input contains a nonbinary entry")


def _options(rows, u, v, j, gap):
    """Return (stored bytes, patches) for every relevant patch count.

    Convert the difference to a set of signed coordinates. Bits 8*i and
    8*i+1 mean +1 and -1. Their distinct positions make the cardinality
    of a symmetric difference exactly the L1 distance, including +/-2.
    """
    counts = {}
    for t in range(j * u, len(rows), v):
        x, y = rows[t], rows[t - gap]
        changed = x ^ y
        token = (x & changed) | ((y & changed) << 1)
        counts[token] = counts.get(token, 0) + 1
    if len(counts) == 1:
        return ((1 + next(iter(counts)).bit_count(), 0),)

    n = len(rows) // v
    # Bit b of the count for every signed coordinate is stored in planes[b].
    # Add the multiplicity of each distinct token with parallel binary carries.
    planes = [0] * n.bit_length()
    baseline = 0
    for token, freq in counts.items():
        baseline += token.bit_count() * freq
        while freq:
            bit = freq & -freq
            freq -= bit
            pos = bit.bit_length() - 1
            carry = token
            while carry:
                old = planes[pos]
                planes[pos] = old ^ carry
                carry &= old
                pos += 1

    # Add one zero sample to account for the length of the normal token.
    # A strict majority selects a sign. More significant bits override ties
    # from lower positions, so the two signs cannot both be selected.
    threshold = (n + 1) // 2
    median = 0
    for bit, plane in enumerate(planes):
        if (threshold >> bit) & 1:
            median &= plane
        else:
            median |= plane

    # For missing tokens the exact-match discount is always zero. Thus a
    # single median and all observed tokens suffice. At equal frequency just
    # keep the least absolute cost, independent of the future patch span.
    counts.setdefault(median, 0)
    by_misses = {}
    for token, freq in counts.items():
        overlap = 0
        for plane in reversed(planes):
            overlap = (overlap << 1) + (plane & token).bit_count()
        absolute = baseline + (n + 1) * token.bit_count() - 2 * overlap
        misses = n - freq
        stored = 1 + absolute + 4 * misses
        if misses not in by_misses or stored < by_misses[misses]:
            by_misses[misses] = stored
    return tuple((stored, misses) for misses, stored in by_misses.items())


def _at(options, span, penalty):
    return min((size + penalty * span * count, span * count, count)
               for size, count in options)


def _add(x, y):
    return x[0] + y[0], x[1] + y[1], x[2] + y[2]


def _edge(rows, u, r, mode, penalty):
    v = u * r
    header = (2, 0, 0)
    if mode in ("reset", "step"):
        result = header
        for j in range(1, r):
            gap = j * u if mode == "reset" else u
            span = u if mode == "reset" else (r - j) * u
            options = _options(rows, u, v, j, gap)
            result = _add(result, _at(options, span, penalty))
        return result

    first = [None]
    following = [None]
    for j in range(1, r):
        first.append(_options(rows, u, v, j, j * u))
        following.append(first[j] if j == 1 else _options(rows, u, v, j, u))

    # A run [a,b) starts with a reset at a and steps at a+1,...,b-1.
    # The correction from j in this run reaches exactly (b-j)*u rows.
    dp = [None, header]
    for b in range(2, r + 1):
        best = None
        tail = (0, 0, 0)
        for a in range(b - 1, 0, -1):
            span = (b - a) * u
            head = _at(first[a], span, penalty)
            candidate = _add(dp[a], _add(head, tail))
            if best is None or candidate < best:
                best = candidate
            if a > 1:
                tail = _add(tail, _at(following[a], span, penalty))
        dp.append(best)
    return dp[r]


def solve(a: bytes, m: int, k: int, mode: str):
    """Return (score, total_B, work_B, corrected_rows, patches) or None.

    reset uses parent t-j*u, step uses t-u. mix and work may choose either
    parent independently for each (u, r, j), shared across all blocks.
    work adds 8 per corrected row, counting overlapping patches separately.
    All modes order solutions by (score, corrected_rows, patches, q).
    Invalid shapes, data and mode names raise ValueError.
    """
    _validate(a, m, k, mode)
    rest = m
    for p in (2, 3, 5, 7):
        while rest % p == 0:
            rest //= p
    if rest > 1 or m in (1, 2, 3, 5, 7):
        return None

    rows = [int.from_bytes(a[i:i + k], "little") for i in range(0, len(a), k)]
    penalty = 8 if mode == "work" else 0

    # Two layers of the divisor DAG. Crossing layers at interior vertex q
    # buys both work tables exactly once. No terminal without a cut is legal.
    plain = {1: (4 + rows[0].bit_count(), 0, 0)}
    split = {}
    for u in range(1, m):
        if u not in plain:
            continue
        if u > 1:
            score, affected, patches = plain[u]
            bought = (score + 8 * (u + m // u), affected, patches, u)
            if u not in split or bought < split[u]:
                split[u] = bought
        for r in range(2, 10):
            v = u * r
            if v > m:
                break
            if m % v or (v == m and u == 1):
                continue
            edge = _edge(rows, u, r, mode, penalty)
            before = _add(plain[u], edge)
            if v not in plain or before < plain[v]:
                plain[v] = before
            if u in split:
                after = _add(split[u], edge) + (split[u][3],)
                if v not in split or after < split[v]:
                    split[v] = after
    if m not in split:
        return None
    score, affected, patches, q = split[m]
    return (score, score - penalty * affected, 8 * (q + m // q),
            affected, patches)
