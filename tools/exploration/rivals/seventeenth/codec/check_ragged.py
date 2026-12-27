"""Finite checks for RAGGED.md. No dependencies on generated data."""

from functools import lru_cache
from itertools import product
from math import prod


def ceildiv(m, n):
    return (m + n - 1) // n


def paths(m, u=1):
    if u > 1:
        yield (ceildiv(m, u),)
    for r in range(2, (m - 1) // u + 1):
        for rest in paths(m, u * r):
            yield (r,) + rest


def factorizations(n):
    yield (n,)
    for r in range(2, n // 2 + 1):
        if n % r == 0:
            for rest in factorizations(n // r):
                yield (r,) + rest


def full(n):
    cost, twos, threes = 0, 0, 0
    p = 2
    while n > 1:
        while n % p == 0:
            cost += p + 2
            twos += p == 2
            threes += p == 3
            n //= p
        p += 1
    return cost - 2 * (twos // 2) - int(twos % 2 and threes > 0)


@lru_cache(None)
def short(n):
    return 0 if n == 1 else min(2 + r + short(ceildiv(n, r))
                               for r in range(2, min(n, 7) + 1))


def splits(m, path):
    q = 1
    for i, r in enumerate(path[:-1], 1):
        q *= r
        yield i, q, ceildiv(m, q)


def half(tags, size):
    # Keep the first block unshifted until the other blocks have copied it.
    table = [None] * size
    step = 1
    for shifts in tags:
        if step == 1:
            table[:len(shifts)] = shifts
        else:
            for j in range(1, len(shifts)):
                count = min(step, size - j * step)
                assert count > 0
                for t in range(count):
                    table[j * step + t] = table[t] + shifts[j]
            for t in range(step):
                table[t] += shifts[0]
        step *= len(shifts)
    assert step >= size and None not in table and len(table) == size
    return table


def check_cross(m, path, split):
    i, q, a = split
    u, tags = 1, []
    for r in path:
        # Nonzero first shifts exercise the overwrite order. The ideal
        # resulting sum is the original row index plus the digit count.
        tags.append([1 + u * v for v in range(r)])
        u *= r
    lo, hi = half(tags[:i], q), half(tags[i:], a)
    whole, end = divmod(m, q)
    out = [h + l for h in hi[:whole] for l in lo]
    if end:
        out.extend(hi[whole] + l for l in lo[:end])
    assert out == list(range(len(path), m + len(path)))


def check_paths():
    count = 0
    for m in range(3, 25):
        direct = set()
        for n in range(m, 2 * m - 1):
            for shape in factorizations(n):
                # A larger nominal last radix may contain entirely unused
                # symbols. Discard those symbols before comparing path sets.
                if len(shape) >= 2 and prod(shape[:-1]) < m:
                    step = prod(shape[:-1])
                    direct.add(shape[:-1] + ((m-1)//step + 1,))
        generated = list(paths(m))
        assert len(generated) == len(direct) and set(generated) == direct
        floor = {}
        for shape in generated:
            for split in splits(m, shape):
                _, q, a = split
                check_cross(m, shape, split)
                floor[q] = min(floor.get(q, 10**9), sum(r + 2 for r in shape))
                count += 1
        assert floor == {q: full(q) + short(ceildiv(m, q)) for q in range(2, m)}
    for n in range(2, 200):
        assert short(n) == min(r + 2 + short(ceildiv(n, r)) for r in range(2, n + 1))
    check_cross(65535, (2,) * 16, (8, 256, 256))
    return count


def vote(x, u, r, c):
    m, v = len(x), u * r
    total = [(m // v) * u + min(u, max(0, m % v - j * u)) for j in range(r)]
    ones = [0] * r
    for i, bit in enumerate(x):
        ones[(i // u) % r] += bit
    assert sum(total) == m and min(total) > 0
    high = sum(2 * h > n for h, n in zip(ones, total))
    low = sum(2 * h < n for h, n in zip(ones, total))
    base = int(1 + low < high)
    mask = sum((base if 2 * h == n else int(2 * h > n)) << i
               for i, (h, n) in enumerate(zip(ones, total)))
    errors = sum(min(h, n - h) for h, n in zip(ones, total))
    return c * errors + min(high, 1 + low), errors, base, mask


def check_votes():
    cases = 0
    for m in range(3, 10):
        for u in range(1, m):
            for r in range(2, ceildiv(m, u) + 1):
                if u == 1 and r == m:
                    continue
                options = []
                for p, mask in product(range(2), range(1 << r)):
                    pred = sum(((mask >> ((i // u) % r)) & 1) << i for i in range(m))
                    lines = mask.bit_count()
                    options.append((p + (r - lines if p else lines), p, mask, pred))
                for bits in range(1 << m):
                    x = [(bits >> i) & 1 for i in range(m)]
                    for c in (3, 11):
                        best = min((w + c * e, e, p, mask)
                                   for w, p, mask, pred in options
                                   for e in ((bits ^ pred).bit_count(),))
                        assert vote(x, u, r, c) == best
                        cases += 1
    return cases


def check_prime():
    m, k = 257, 16
    x = [0] * (m - 1) + [1]
    for c in (3, 11):
        billed = {}
        best = (ceildiv(k, 8) * (m + 2048), 0, 0)
        winners = set()
        for path in paths(m):
            u, col = 1, (10**9, 0)
            for r in path:
                if (u, r) not in billed:
                    billed[u, r] = vote(x, u, r, c)[:2]
                col = min(col, billed[u, r])
                u *= r
            for _, q, a in splits(m, path):
                h = 4 + 8 * (q + a) + sum(2 + r for r in path)
                candidate = (h + k * col[0], k * col[1], q)
                if candidate < best:
                    best, winners = candidate, set()
                if candidate == best:
                    winners.add(u)
        assert best == (309, 0, 16) and winners == {320}
        print("prime", m, "price", c, "best", best, "nominal", sorted(winners))


if __name__ == "__main__":
    print("splits", check_paths(), "votes", check_votes())
    check_prime()
