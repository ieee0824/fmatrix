"""Certificates for the half-difference lemma in docs/TRIT_TRISECT.md.

The inputs of Grid are unsigned byte projections. Add 128 to the bias of
each signed byte projection before using this checker. No timing or sampling.
"""

from fractions import Fraction
from functools import cache
from itertools import product
from math import gcd


def require(condition, detail):
    if not condition:
        raise ValueError(detail)


def norm(d):
    return sum(map(abs, d))


def subtract(x, y):
    return tuple(a - b for a, b in zip(x, y, strict=True))


def residue(d):
    return tuple(a % 3 for a in d)


def cycle_bound(u):
    """729 times the upper bound on a single new absolute coordinate."""
    return 243 * u + 2 * max(k * (256 - k - u) for k in range(82))


BOUNDS = tuple(cycle_bound(u) for u in range(128))


def check_inequalities():
    # The two nonnegative gaps of an ascending cycle have total span b.
    # The sum of the positive parts above u is convex in the middle
    # value, so it is bounded at the extremes. Check both orientations.
    for b in range(256):
        for u in range(128):
            rhs = 3 * u + 2 * max(0, b - u)
            for c in (0, b):
                for first, second in ((b, c), (c, b)):
                    lhs = abs(u - first) + abs(u - second + first) + abs(u + second)
                    require(lhs <= rhs, (b, u, first, second))
    # A single coordinate may take each of its values several times.
    for g in (1, 2, 4, 8, 16, 32, 64, 128, 256):
        values = [q // g * g for q in range(256)]
        for k in range(82):
            require(sum(values[256-k:]) - sum(values[:k]) <= k * (256-k), (g, k))
        for offset in range(g):
            for e in range(-(229 // g) * g, 230, g):
                count = sum(not (0 <= x + offset + e < 256) for x in values)
                require(count == abs(e), (g, offset, e))
    require((BOUNDS[0], BOUNDS[-1]) == (28350, 39181), BOUNDS)
    for u, rhs in enumerate(BOUNDS):
        exact = Fraction(rhs, 729)
        require(exact <= 39 + Fraction(u, 8), u)
        require(exact <= Fraction(350, 9) + Fraction(117 * u, 1000), u)
    rough = [5 * 127]
    sharp = rough.copy()
    for _ in range(2):
        rough.append(195 + rough[-1] // 8)
        sharp.append(int(Fraction(1750, 9) + Fraction(117 * sharp[-1], 1000)))
    require(rough == [635, 274, 229] and sharp == [635, 268, 225], (rough, sharp))
    require(256 - rough[-1] > 2 * 13, "surviving edge")
    return rough, sharp


class Grid:
    """Five projections whose 243 used points are a complete mod-3 grid."""

    def __init__(self, multipliers, biases, holes):
        require(len(multipliers) == len(biases) == 5, "five projections required")
        self.m = tuple(x % 256 for x in multipliers)
        self.used = sorted(set(range(256)) - set(holes))
        require(len(self.used) == 243, "need 243 used symbols")
        self.f = [tuple((x * q + y) % 256 for x, y in zip(self.m, biases))
                  for q in range(256)]
        self.by_residue = {residue(self.f[q]): q for q in self.used}
        require(len(self.by_residue) == 243, "not injective modulo 3")
        self.pivot = next(i for i, x in enumerate(self.m) if x % 2)
        self.inv = pow(self.m[self.pivot], -1, 256)

    def step(self, d):
        """Return the common increment in the symbol, or None if d is outside L."""
        if len(d) != 5:
            return None
        t = d[self.pivot] * self.inv % 256
        return t if all((v - m * t) % 256 == 0 for v, m in zip(d, self.m)) else None

    def difference(self, edge):
        a, b = edge
        return subtract(self.f[a], self.f[b])

    def small_vectors(self):
        for t in range(256):
            d = tuple((x * t + 128) % 256 - 128 for x in self.m)
            if -128 not in d:
                yield d

    def contract(self, d):
        """Choose an edge v so that d = v + 3d' and ||d'||_1 is small."""
        require(self.step(d) is not None and max(map(abs, d)) <= 127, d)
        checks = [0] * 5
        best = None
        for p in self.used:
            q = self.by_residue[tuple((x + y) % 3 for x, y in zip(self.f[p], d))]
            rem = subtract(d, self.difference((q, p)))
            require(all(x % 3 == 0 for x in rem), (d, p, q))
            short = tuple(x // 3 for x in rem)
            score = norm(short)
            if best is None or score < best[0]:
                best = (score, (q, p), short)
            for i, x in enumerate(short):
                checks[i] += abs(x)
        for i, total in enumerate(checks):
            require(3 * total <= BOUNDS[abs(d[i])], (d, i, total))
        score, edge, short = best
        require(score <= 195 + norm(d) // 8, (d, score))
        require(score <= Fraction(1750, 9) + Fraction(117 * norm(d), 1000), (d, score))
        require(self.step(short) is not None and max(map(abs, short)) <= 127, short)
        return edge, short

    def direct(self, d):
        t = self.step(d)
        require(t is not None, d)
        selected = set(self.used)
        for p in self.used:
            q = (p + t) % 256
            if q in selected and self.difference((q, p)) == d:
                return q, p
        raise AssertionError(("missing direct edge", d))

    def decompose(self, d):
        """Return actual symbol pairs witnessing d in D + 3D + 9D."""
        first, short = self.contract(d)
        second, tail = self.contract(short)
        third = self.direct(tail)
        edges = (first, second, third)
        a, b, c = map(self.difference, edges)
        recovered = tuple(x + 3*y + 9*z for x, y, z in zip(a, b, c))
        require(tuple(d) == recovered, (d, recovered))
        return edges

    def split(self, d):
        """Gives the stronger two-edge identity, assuming three odd slopes."""
        require(sum(x % 2 for x in self.m) >= 3, "need at least three odd slopes")
        first, v = self.contract(d)
        return first, self.direct(v)

    def same_parity(self, a, b):
        v = self.difference((a, b))
        if any(x % 2 for x in v):
            return None
        d = tuple(x // 2 for x in v)
        return d if self.step(d) is not None else None


def weighted(values, codes, weights):
    return tuple(sum(k * values[q][j] for k, q in zip(weights, codes, strict=True))
                 for j in range(5))


@cache
def relative_costs():
    """Minimum overlap for a common divisor, relative slope and step.

    Both coordinates have residues z, a*z+b mod M with multiplicity g.
    The sentinel 256 excludes an impossible pair.
    """
    result = {}
    for g in (1, 2, 4):
        size = 256 // g
        for a in range(1, size):
            if (a * g) % 8 == 0:
                continue
            out = [(a * z) % size for z in range(size)]
            at = [0] * size
            for z, y in enumerate(out):
                at[y] |= 1 << z
            steps = [(r, a * r % size) for r in range(1, size // 2)
                     if a * r % size < size // 2]
            best = [256] * (size // 2)
            for b in range(size):
                cells = [0] * 9
                for z, y in enumerate(out):
                    cells[3 * (z % 3) + ((y + b) % size) % 3] += g
                if min(cells) < 27:
                    continue
                # mask[s] marks all z for which (a*z+b)%size >= size-s.
                mask = [0]
                for s in range(1, size // 2):
                    mask.append(mask[-1] | at[(-s-b) % size])
                for r, s in steps:
                    overlap = g * (mask[s] >> (size - r)).bit_count()
                    if overlap < best[r]:
                        best[r] = overlap
            result[g, a] = best
    return result


def tree_weight(labels, cost):
    """Maximum spanning tree weight. Equal labels are still distinct vertices."""
    unseen = list(labels[1:])
    best = [cost[labels[0], x] for x in unseen]
    total = 0
    while unseen:
        i = best.index(max(best))
        total += best.pop(i)
        u = unseen.pop(i)
        for j, w in enumerate(unseen):
            best[j] = max(best[j], cost[u, w])
    return total


def steps_for(h, table):
    """Nonnegative coordinate increments of an admissible multiplier times 2**h."""
    step = 1 << h
    lifts = {}
    for a in range(1, 256):
        x = step * a % 256
        if a % 8 and x <= 127:
            lifts.setdefault(x, []).append(a)
    slopes = [a for group in lifts.values() for a in group]
    cost = {}
    for a in slopes:
        for b in slopes:
            g = gcd(a, b, 256)
            if (a // g) % 2 == 0:
                continue
            size = 256 // g
            relative = (b // g) * pow(a // g, -1, size) % size
            r = (step * a % 256) // g
            # Two zero increments never wrap. No need for a stronger bound here.
            value = table[g, relative][r] if r else 0
            cost[a, b] = cost[b, a] = value
    lower = {(x, y): min(cost[a, b] for a in v for b in w)
             for x, v in lifts.items() for y, w in lifts.items()}
    return lifts, cost, lower


def profiles(h, lifts, lower):
    """Descending absolute increments; the partial tree can only grow."""
    values = sorted(lifts, reverse=True)

    def visit(prefix, first, total, weight, odd):
        remaining = 5 - len(prefix)
        if not remaining:
            if total - tree_weight(prefix, lower) >= 230:
                yield prefix
            return
        for i in range(first, len(values)):
            x = values[i]
            if total + remaining * x - weight < 230:
                break
            if total + x > 268:
                continue
            cnt = odd + ((x >> h) & 1)
            if cnt + remaining - 1 < 3:
                continue
            new = weight + max((lower[x, z] for z in prefix), default=0)
            if new <= 38:
                yield from visit(prefix + (x,), i, total + x, new, cnt)

    yield from visit((), 0, 0, 0, 0)


def simultaneous(h, profile, lifts, cost):
    """Fix one odd multiplier using the units preserving the step."""
    v = sorted(profile)
    pivot = next(i for i, x in enumerate(v) if (x >> h) & 1)
    v.insert(0, v.pop(pivot))
    cap = sum(v) - 230

    def visit(m):
        i = len(m)
        if i == 5:
            if tree_weight(m, cost) <= cap:
                yield m
            return
        for a in lifts[v[i]]:
            if i >= 2 and v[i] == v[i-1] and a < m[-1]:
                continue
            if all(cost[a, b] <= cap for b in m):
                yield from visit(m + (a,))

    yield from visit((v[0] >> h,))


def certify():
    """Finite proof that a single contraction always leaves an actual edge."""
    table = relative_costs()
    counts = []
    low = 269
    high = 0
    for h in range(7):
        lifts, cost, lower = steps_for(h, table)
        shapes = list(profiles(h, lifts, lower))
        kept = 0
        for v in shapes:
            for m in simultaneous(h, v, lifts, cost):
                kept += 1
                low = min(low, sum(v))
                for t in range(256):
                    d = [abs((x * t + 128) % 256 - 128) for x in m]
                    if 128 not in d:
                        high = max(high, sum(BOUNDS[x] for x in d))
        counts.append((len(shapes), kept))
    require(counts == [(8, 8), (19, 13), (87, 0), (23, 0),
                       (3, 0), (1, 0), (1, 0)], counts)
    require(low == 264 and high == 191708 and high < 729 * low, (low, high))
    return counts, low, high


def collision(grid, trits):
    """Construct a length-3 witness, given the actual table of trit labels."""
    all_trits = set(product((-1, 0, 1), repeat=5))
    require({trits[q] for q in grid.used} == all_trits, "not a ternary bijection")
    support = {q: tuple(x != 0 for x in trits[q]) for q in grid.used}
    for a in grid.used:
        for b in grid.used:
            if support[a] == support[b]:
                continue
            d = grid.same_parity(a, b)
            if d is None:
                continue
            edges = grid.split(d)
            left = (a,) + tuple(y for x, y in edges)
            right = (b,) + tuple(x for x, y in edges)
            return left, right, (1, 2, 6)
    # All the corners belong to one parity class. The sum-counting and
    # tripling lemma in TRIT_PARITY.md implies a two-column collision.
    corners = [q for q in grid.used if all(support[q])]
    pad = grid.used[0]
    for w in ((1, 1), (3, 1)):
        seen = {}
        for pair in product(corners, repeat=2):
            key = weighted(grid.f, pair, w)
            prev = seen.setdefault(key, pair)
            if weighted(trits, prev, w) != weighted(trits, pair, w):
                return prev + (pad,), pair + (pad,), w + (1,)
    raise AssertionError("corner collision missing")


def example():
    m = (1, 3, 9, 27, 81)
    holes = (0, 19, 38, 57, 76, 98, 117, 136, 155, 177, 196, 215, 234)
    grid = Grid(m, (0,) * 5, holes)
    labels = {q: tuple((x + 1) % 3 - 1 for x in grid.f[q]) for q in grid.used}
    a, b, weights = collision(grid, labels)
    proj = weighted(grid.f, a, weights)
    y, z = weighted(labels, a, weights), weighted(labels, b, weights)
    require(proj == weighted(grid.f, b, weights) and y != z, (a, b, weights))
    print("left codes", a, b, "weights", weights)
    print("projection", proj, "trits", y, z)
    vectors = list(grid.small_vectors())
    require(len(vectors) == 255, len(vectors))
    for d in vectors:
        grid.decompose(d)
        grid.split(d)
    print("verified lattice vectors", len(vectors))


if __name__ == "__main__":
    print("successive norm bounds", *check_inequalities())
    print("pairs of counts, minimum norm, maximum numerator", *certify())
    example()
