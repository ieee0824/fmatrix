"""Check the one-choice construction, small XOR lower bounds and in-dst lifetime."""
from itertools import combinations
from math import prod
import sys


def targets(widths, m):
    rows = []
    for t in range(m):
        mask = offset = 0
        for r in widths:
            mask |= 1 << (offset+t % r)
            offset += r
            t //= r
        rows.append(mask)
    return rows


def construct(widths, m, pivot):
    raw, step = [], []
    for i, r in enumerate(widths):
        raw.append([1 << (sum(widths[:i])+j) for j in range(r)])
        step.append(prod(widths[:i]))
    out = [None]*m
    known = []
    seed = sum(row[0] for i, row in enumerate(raw) if i != pivot)
    count = len(widths)-2
    for j, y in enumerate(raw[pivot]):
        t = step[pivot]*j
        out[t] = seed+y
        count += 1
        known.append(t)
    for i, row in enumerate(raw):
        if i == pivot:
            continue
        old = list(known)
        for j in range(1, len(row)):
            shift = row[j]-row[0]
            count += 1
            for t in old:
                z = t+j*step[i]
                if z < m:
                    assert out[z] is None
                    out[z] = out[t]+shift
                    known.append(z)
                    count += 1
    assert out == targets(widths, m)
    assert count == m+sum(widths)-widths[pivot]-1
    return count


def exclude_smaller(n, rows, budget):
    # Try every subset of possible extra XOR values. Outputs may be reused
    # before all extras are available. No quotient assumptions enter here.
    inputs = {1 << j for j in range(n)}
    want = set(rows)
    extras = set(range(1, 1 << n))-inputs-want
    checks = 0
    for allowed in combinations(extras, budget):
        checks += 1
        old, pending = set(inputs), want.union(allowed)
        while True:
            new = {a ^ b for a, b in combinations(old, 2)} & pending
            if not new:
                break
            old.update(new)
            pending.difference_update(new)
            assert not want.issubset(old)
    return checks


def alias(m, q):
    b, tail = divmod(m, q)
    a = b+int(tail != 0)
    lo = 2*b*q-q
    hi = lo-a
    assert hi >= 0
    mem = [None]*(2*m)
    mem[hi:lo] = [("h", i) for i in range(a)]
    mem[lo:lo+q] = [("l", j) for j in range(q)]

    def emit(i, j, h):
        t = 2*(q*i+j)
        assert h == ("h", i) and mem[lo+j] == ("l", j)
        mem[t:t+2] = [("out", i), ("out", j)]

    # An out-of-order prefix, then sequential full rows.
    safe = hi//(2*q)
    for j in reversed(range(q)):
        for i in reversed(range(safe)):
            emit(i, j, mem[hi+i])
    for i in range(safe, b-1):
        h = mem[hi+i]
        for j in range(q):
            emit(i, j, h)
    last = mem[hi+b-1]
    if tail:
        h = mem[hi+b]
        for j in range(tail):
            emit(b, j, h)
    for j in range(q):
        emit(b-1, j, last)
    assert all(mem[2*t:2*t+2] == [("out", t//q), ("out", t % q)] for t in range(m))


def shifted_nursery():
    """Independent coefficient check of the 286-gate upper bound, section 2.5."""
    widths = (3, 3, 2, 3, 4, 4, 5, 3)
    n = sum(widths)
    raw = [tuple(int(i == j) for j in range(n)) for i in range(n)]
    groups = [raw[sum(widths[:i]):sum(widths[:i+1])] for i in range(len(widths))]
    ops = 0

    def gate(a, b, sign=1):
        nonlocal ops
        ops += 1
        return tuple(x+sign*y for x, y in zip(a, b))

    lo = [(0,)*n]
    for group in groups[:5]:
        old = lo[:]
        for value in group[1:]:
            d = gate(value, group[0], -1)
            lo.append(d)
            lo.extend(gate(prev, d) for prev in old[1:])
    assert len(lo) == 216 and ops == 215
    # The middle digit of the high table has maximal width 5.
    start = groups[0][0]
    for i in (1, 2, 3, 4, 5, 7):
        start = gate(start, groups[i][0])
    hi = {4*i: gate(start, value) for i, value in enumerate(groups[6])}
    for group, step in ((groups[5], 1), (groups[7], 20)):
        old = hi.copy()
        for j, value in enumerate(group[1:], 1):
            d = gate(value, group[0], -1)
            for t, prev in old.items():
                hi[t+step*j] = gate(prev, d)
    assert len(hi) == 60 and ops == 286
    for t, mask in enumerate(targets(widths, prod(widths))):
        i, j = divmod(t, 216)
        assert all(a+b == (mask >> s & 1)
                   for s, (a, b) in enumerate(zip(lo[j], hi[i])))
    print("shifted 216+60, 286 gates, 12960 rows")


if __name__ == "__main__":
    if "--shift" in sys.argv:
        shifted_nursery()
    lower = 0
    for shape in ((1, 1, 2), (1, 2, 3), (2, 2, 2), (2, 3, 2), (1, 1, 2, 2)):
        for m in range(1+prod(shape)-prod(shape[:-1]), prod(shape)+1):
            best = min(construct(shape, m, p) for p in range(len(shape)))
            lower += exclude_smaller(sum(shape), targets(shape, m), best-m-1)
    print("XOR extra sets excluded", lower)
    for radices, m in (((3, 3, 2, 3, 4, 4, 5, 3), 12960),
                       ((2, 2, 2, 2, 2, 2, 16, 16, 2, 2), 65472)):
        for cut in (range(5, 6) if m == 12960 else (6, 7)):
            q = prod(radices[:cut])
            a = (m+q-1)//q
            parts = [(radices[:cut], q), (radices[cut:], a)]
            costs = [sum(construct(w, size, w.index(max(w)) if wide else 0)
                         for w, size in parts) for wide in (True, False)]
            print(m, q, a, "widest, first", *costs)
            alias(m, q)
    for m in range(3, 65):
        for q in range(2, m):
            alias(m, q)
    print("dst lifetime through 64")
