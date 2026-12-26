"""Design three local tables using group-size counts, never actual masks.

Search scope: one degree pivot, balanced blocks, at most two split
groups, and at most one transferred coordinate. No optimality claim.
"""
from functools import lru_cache
from itertools import product
from math import comb, prod


def layouts(s, targets):
    n = len(targets) * s - 1
    quota = tuple((n + i) // 3 for i in range(3))
    seen = set()
    for pivot_d in sorted(set(targets)):
        rest = list(targets)
        rest.remove(pivot_d)
        specs = [(s - 1, pivot_d)] + [(s, d) for d in sorted(rest)]
        row = []

        def search(k, left, split):
            if k == len(specs):
                assert sum(left) == 0
                shapes = tuple(tuple(sorted((u[i], d) for d, u in row if u[i]))
                               for i in range(3))
                key = tuple(sorted(shapes))
                if key not in seen:
                    seen.add(key)
                    yield shapes, tuple(row)
                return
            t, d = specs[k]
            for x in range(min(left[0], t)+1):
                for y in range(min(left[1], t-x)+1):
                    u = (x, y, t - x - y)
                    if u[2] > left[2]:
                        continue
                    if k and specs[k] == specs[k-1] and u < row[-1][1]:
                        continue
                    cost = int(max(u) < t)
                    if cost > split:
                        continue
                    row.append((d, u))
                    yield from search(k+1, tuple(a - b for a, b in zip(left, u)), split-cost)
                    row.pop()
        yield from search(0, quota, 2)


@lru_cache(None)
def measure(s, shape):
    """Return total, normal, and safe donor counts per signed move."""
    intervals = [(max(0, d + m - s), min(m, d)) for m, d in shape]

    def status(count):
        up = sum(max(0, k - h) for k, (_, h) in zip(count, intervals))
        down = sum(max(0, l - k) for k, (l, _) in zip(count, intervals))
        return up + down if up <= 1 and down <= 1 else -1

    total = normal = 0
    moves = {}
    for count in product(*(range(m+1) for m, _ in shape)):
        state = status(count)
        if state < 0:
            continue
        weight = prod(comb(m, k) for k, (m, _) in zip(count, shape))
        total += weight
        if not state:
            normal += weight
            continue
        for i, (m, d) in enumerate(shape):
            for sign in (1, -1):
                # sign=1 removes t at the donor and places it at a receiver.
                k = count[i]
                other = k - sign
                if not 0 <= other <= m:
                    continue
                changed = count[:i] + (other,) + count[i+1:]
                if status(changed) < 0:
                    continue
                amount = weight * (k if sign == 1 else m - k) // m
                stats = moves.setdefault((i, sign), [0, 0])
                stats[0] += amount
                if state == 2:
                    stats[1] += amount
    return total, normal, moves


def proposals(s, shapes):
    prices = [measure(s, block) for block in shapes]
    sizes = tuple(p[0] for p in prices)
    yield sizes, ()
    for donor in range(3):
        others = tuple(i for i in range(3) if i != donor)
        for (frag, sign), (all_moves, paired) in prices[donor][2].items():
            for receivers, amount in [(others, all_moves), ((others[0],), paired), ((others[1],), paired)]:
                if not amount:
                    continue
                modified = tuple(sizes[i] - (amount if i == donor else 0)
                                 + (prices[i][1] if i in receivers else 0) for i in range(3))
                yield modified, (donor, shapes[donor][frag], sign, receivers, amount)


def design(s, targets):
    best = None
    checked = 0
    for shapes, rows in layouts(s, targets):
        checked += 1
        for size, move in proposals(s, shapes):
            # Assign smaller tables to the narrower fields.
            order = tuple(sorted(range(3), key=lambda i: size[i]))
            widths = [(size[i] - 1).bit_length() for i in order]
            q = max(24, *(3 * w - i for i, w in enumerate(widths)))
            if q > 40:
                continue
            assert all(size[i] <= 1 << ((q + k) // 3) for k, i in enumerate(order))
            score = q, sum(size), len(move)
            if best is None or score < best[0]:
                best = score, rows, size, order, move
    return checked, best


if __name__ == "__main__":
    for width, counts, limit in [(4, (2,) * 8, (30, 2364)),
                                 (5, (2,) * 8, (36, 11400)),
                                 (6, (3, 3, 3, 3, 2, 2), (32, 4890))]:
        checked, best = design(width, counts)
        assert best is not None and best[0][:2] <= limit
        print("width", width, "layouts", checked, "score/rows/size/order/move", best)
