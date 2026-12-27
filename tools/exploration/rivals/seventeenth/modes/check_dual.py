"""Checks for DUAL.md. --all covers every m < 10. --cell checks section 7."""
from collections import deque
from itertools import product
import sys


def price(x, pairs, p, high, low, c):
    e = sum(abs(bit-p-high[i]-low[j]) for bit, (i, j) in zip(x, pairs))
    w = p+sum(map(abs, high))+sum(map(abs, low))
    return w+c*e, e


def mincut(edges):
    """Capacities are small in vertex count, integral in value."""
    total = 0
    while True:
        reach = {0: None}
        queue = deque([0])
        while queue and 1 not in reach:
            u = queue.popleft()
            for v, w in edges[u].items():
                if w and v not in reach:
                    reach[v] = u
                    queue.append(v)
        if 1 not in reach:
            return total, reach
        path = []
        v = 1
        while v:
            u = reach[v]
            path.append((u, v))
            v = u
        flow = min(edges[u][v] for u, v in path)
        for u, v in path:
            edges[u][v] -= flow
            edges[v][u] = edges[v].get(u, 0)+flow
        total += flow


def cut_solution(x, pairs, p, c):
    h, l = (1+max(a) for a in zip(*pairs))
    d = 3*len(x)+1
    weight = c*d+1
    edges = [{} for _ in range(2+2*(h+l))]

    def threshold(i, t):
        return 0 if t < 0 else 1 if t > 1 else 2+2*i+t

    def arc(i, j, w):
        if i != j:
            edges[i][j] = edges[i].get(j, 0)+w

    for i in range(h+l):
        z, o = threshold(i, 0), threshold(i, 1)
        arc(0, z, d)
        arc(o, 1, d)
        arc(o, z, weight*len(x)+1)
    for bit, (i, j) in zip(x, pairs):
        for t in (-1, 0, 1, 2):
            a, b = threshold(i, t), threshold(h+j, t-bit+p)
            arc(a, b, weight)
            arc(b, a, weight)
    cost, reach = mincut(edges)
    val = [sum(threshold(i, t) in reach for t in (0, 1))-1 for i in range(h+l)]
    u, v = val[:h], [-a for a in val[h:]]
    out = price(x, pairs, p, u, v, c)
    assert divmod(cost+d*p, d) == out
    assert not (-1 in v and 1 in v)
    assert all(-1 <= p+u[i]+v[j] <= 2 for i, j in pairs)
    return out, u, v


def compact(x, pairs, p, c):
    """One cut of section 3.3, using the first coordinate as nonnegative."""
    a, b = (1+max(t) for t in zip(*pairs))
    d = 3*len(x)+1
    weight = c*d+1
    z = [t ^ p for t in x]
    balance = [0]*(a+b)
    edges = [{} for _ in range(2+a+b)]
    for bit, (i, j) in zip(z, pairs):
        balance[i] += 2*bit-1
        balance[a+j] += 2*bit-1
    offset = p*d+weight*sum(z)
    for i, freq in enumerate(balance[:a]):
        gain = freq*weight-d
        if gain >= 0:
            offset -= gain
            edges[0][i+2] = gain
        else:
            edges[i+2][1] = -gain
    for j, freq in enumerate(balance[a:], a+2):
        if freq:
            gain = abs(freq)*weight-d
            offset -= gain
            if freq > 0:
                edges[j][1] = gain
            else:
                edges[0][j] = gain
    for bit, (i, j) in zip(z, pairs):
        freq = balance[a+j]
        if freq*(2*bit-1) > 0:
            u, v = i+2, a+j+2
            if not bit:
                u, v = v, u
            edges[u][v] = edges[u].get(v, 0)+2*weight
    flow, side = mincut(edges)
    sign = 1-2*p
    u = [sign*int(i+2 in side) for i in range(a)]
    v = [sign*((t > 0 and i not in side)-(t < 0 and i in side))
         for i, t in enumerate(balance[a:], a+2)]
    out = price(x, pairs, p, u, v, c)
    assert divmod(offset+flow, d) == out
    return out


def check_shape(pairs):
    a, b = (1+max(t) for t in zip(*pairs))
    degrees = [0]*(a+b)
    for i, j in pairs:
        degrees[i] += 1
        degrees[a+j] += 1
    cuts = (sum(((s >> i) ^ (s >> (a+j))) & 1 for i, j in pairs)
            for s in range(1, 1 << (a+b-1)))
    assert min(cuts) == min(degrees)


def brute(x, pairs, p, c, fixed_sign=False):
    """Direct signed assignments. Fix one table and exhaust every other line."""
    h, l = (1+max(a) for a in zip(*pairs))
    if h > l:
        return brute(x, [(j, i) for i, j in pairs], p, c, fixed_sign)
    lines = [[] for _ in range(l)]
    for bit, (i, j) in zip(x, pairs):
        lines[j].append((i, bit-p))
    signs = ((-1, 0), (0, 1)) if fixed_sign else ((-1, 0, 1),)
    best = None
    for options in signs:
        for u in product(options, repeat=h):
            for choices in signs:
                w = p+sum(map(abs, u))
                e = 0
                for line in lines:
                    values = []
                    for v in choices:
                        err = sum(abs(a-u[i]-v) for i, a in line)
                        values.append((abs(v)+c*err, err))
                    a, b = min(values)
                    w, e = w+a, e+b
                if best is None or (w, e) < best:
                    best = w, e
    return best


def check(x, pairs, minimal=False):
    swapped = [(j, i) for i, j in pairs]
    for c in (3, 11):
        scores = []
        for p in (0, 1):
            score = cut_solution(x, pairs, p, c)[0]
            assert score == brute(x, pairs, p, c)
            assert score == min(compact(x, pairs, p, c), compact(x, swapped, p, c))
            scores.append(score)
        best = min(scores)
        if minimal:
            assert best == min(brute(x, pairs, p, c, True) for p in (0, 1))
    return True


def examples():
    for c in (3, 11):
        for text, w, e, double in (("1111001000", 3, 1, 0),
                                   ("011100100", 2, 2, -2),
                                   ("100011011", 3, 2, 2),
                                   ("0110111", 3, 0, 0)):
            x = tuple(map(int, text))
            pairs = [divmod(t, 3) for t in range(len(x))]
            check(x, pairs)
            best, p, u, v = min((out, p, u, v) for p in (0, 1)
                                  for out, u, v in [cut_solution(x, pairs, p, c)])
            assert best == (w+c*e, e)
            assert best == min(brute(x, pairs, p, c) for p in (0, 1))
            if len(x) == 10:
                assert all(brute(x, pairs, p, c, True) > best for p in (0, 1))
            pred = [p+u[i]+v[j] for i, j in pairs]
            if double:
                assert x[0]-pred[0] == double
            # Same row, same ID, repeated. Check all four lanes independently.
            rhs = (-128, 127, 1, -1)
            data = []
            for t, (bit, y) in enumerate(zip(x, pred)):
                data.extend([(t, -1 if bit < y else 1)]*abs(bit-y))
            for b in rhs:
                dst = [y*b for y in pred]
                for t, sign in data:
                    dst[t] += sign*b
                assert dst == [bit*b for bit in x]
            assert len(data) == e
    print("three signs, double corrections and short tail")


def check_cell():
    """Equal input rows and columns may be tied, preserving any one violation."""
    truth = ((0, 0, 1, 0), (0, 0, 1, 1), (1, 1, 0, 0), (0, 1, 0, 1))
    for size in ((2, 2, 3, 1), (6, 6, 8, 1)):
        n = sum(size)
        stated = {}
        count = {}
        winner = {}
        for p in (0, 1):
            for labels in product((-1, 0, 1), repeat=8):
                u, v = labels[:4], labels[4:]
                w = p + sum(r*(abs(a)+abs(b)) for r, a, b in zip(size, u, v))
                y = [p+a+b for a in u for b in v]
                for flip in (0, 1):
                    wrong = sum(size[i]*size[j] for i in range(4) for j in range(4)
                                if y[4*i+j] != (truth[i][j] ^ flip))
                    for c in (3, 11):
                        key = (flip, c)
                        score = (w+c*wrong, wrong)
                        if key not in stated or score < stated[key]:
                            stated[key] = score
                            count[key] = 0
                            winner[key] = (p, u, v)
                        count[key] += int(score == stated[key])
        for (flip, c), score in stated.items():
            optimum = (0, 0, 1-2*flip, 2*flip-1)
            assert count[flip, c] == 1
            assert winner[flip, c] == (flip, optimum, optimum)
            e = 18 if n == 8 else 89
            assert score == (2*(size[2]+1)+flip+c*e, e)
        print(n, "cell charge, unique layouts for both prices and complements")


if __name__ == "__main__":
    examples()
    if "--cell" in sys.argv:
        check_cell()
    for m in range(3, 10 if "--all" in sys.argv else 7):
        n = 0
        for q in range(2, m):
            pairs = [divmod(t, q) for t in range(m)]
            check_shape(pairs)
            n += sum(check(x, pairs, True) for x in product((0, 1), repeat=m))
        print(m, n, "binary columns and fixed ragged splits")
    for m, q, high, low, stride in ((37, 6, 3, 3, 2), (59, 8, 2, 4, 1),
                                    (47, 12, 4, 2, 3), (61, 9, 3, 3, 1)):
        pairs = [(t//q % high, t//stride % low) for t in range(m)]
        check_shape(pairs)
        for seed in range(16):
            x = [int((t*t+seed*t+7) % 29 < 3+seed) for t in range(m)]
            check(x, pairs)
    print("mixed digit multiplicities")
