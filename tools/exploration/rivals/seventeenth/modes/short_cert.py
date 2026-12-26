"""Small cyclic support certificate. Usage: python3 short_cert.py L C R [surplus]."""

import sys
from itertools import combinations, product


def allocations(n, k):
    if k == 1:
        yield (n,)
        return
    for a in range(n + 1):
        for b in allocations(n - a, k - 1):
            yield (a,) + b


def rotations(t):
    for i in range(len(t)):
        yield t[i:] + t[:i]


def canonical(t):
    return min(*rotations(t), *rotations(t[::-1]))


def heights(L):
    # Arbitrary integer potential with steps in {-1,0,1}. Extreme points
    # need at most one zero step, and all other steps have opposite signs.
    for steps in product((-1, 0, 1), repeat=L):
        if sum(steps) or steps.count(0) != L % 2:
            continue
        yield tuple(sum(steps[:i]) for i in range(L))


def ball(L, radius):
    # All integral divergences realized by at most radius moves.
    todo = {(0,) * L}
    seen = set(todo)
    for _ in range(radius):
        nxt = set()
        for a in todo:
            for i in range(L):
                for delta in (1, -1):
                    b = list(a)
                    b[i] += delta
                    b[i - 1] -= delta
                    nxt.add(tuple(b))
        todo = nxt - seen
        seen |= todo
    return sorted(seen)


def best(vals, q, R):
    scores = [p - 1 for p in vals]
    for i, count in enumerate(q):
        scores.extend([vals[i]] * count)
    return sum(sorted(scores, reverse=True)[:R])


def dot(a, b):
    return sum(x * y for x, y in zip(a, b))


def run(L, C, R, surplus):
    assert L in (6, 7) and 2 <= C <= L and R >= C and surplus >= 0
    phi = list(heights(L))
    div = ball(L, C - 1)
    rows = []
    for h in phi:
        # bit j is on if dot(h, div[j]) >= needed constant
        values = [dot(h, a) for a in div]
        masks = {z: sum(1 << j for j, y in enumerate(values) if y >= z)
                 for z in range(1-C, C+1)}
        rows.append((h, masks))
    stats = [0, 0, 0]
    examples = []
    survivors = set()
    for q in allocations(R + surplus, L):
        if q != canonical(q):
            continue
        stats[0] += 1
        # First ordinary target x has R points. If even the relaxed
        # test max J <= C-1 holds then W-x belongs to the above ball.
        x = list(q)
        rem = surplus
        for i, y in enumerate(x):
            e = min(y, rem)
            x[i] -= e
            rem -= e
        mask = (1 << len(div)) - 1
        for h, masks in rows:
            needed = best(h, q, R) - dot(h, x) - (C-1)
            mask &= masks[min(needed, C)]
            if not mask:
                break
        if not mask:
            continue
        stats[1] += 1
        stats[2] += mask.bit_count()
        survivors.add(q)
        if len(examples) < 20:
            j = (mask & -mask).bit_length()-1
            w = tuple(t + u for t, u in zip(x, div[j]))
            examples.append((q, w, mask.bit_count()))
    print('L C R surplus', L, C, R, surplus, 'q / q_left / (q,w)_left', *stats)
    for q, w, n in examples:
        print(' ', ''.join(map(str, q)), w, n)
    return survivors


if __name__ == '__main__':
    L, C, R, *ss = map(int, sys.argv[1:])
    run(L, C, R, ss[0] if ss else max(0, 2*C-L))
