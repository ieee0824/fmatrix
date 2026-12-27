"""Find all single class/row exceptions for b_u=1 (docs/ONE_EXCEPTION.md).

The AND and mandatory masks are fixed before omitting any equation. A site
represents all occurrences in one class. The checker uses direct enumeration
and can regenerate the six bit interventions entirely in memory.
"""

from argparse import ArgumentParser
from collections import Counter
from dataclasses import dataclass, field
from functools import reduce
from itertools import product
from operator import and_, or_
from random import Random


@dataclass(frozen=True)
class Site:
    class_index: int
    row: int
    tag: int
    occurrences: int
    add: int
    subtract: int
    _root_shift: int = field(repr=False)
    _lo: int = field(repr=False)
    _hi: int = field(repr=False)

    @property
    def bits(self):
        return (self.add | self.subtract).bit_count()


@dataclass(frozen=True)
class Report:
    mask: int
    tags: tuple
    sites: tuple
    dimension: int | None
    _values: tuple = field(repr=False)
    _order: tuple = field(repr=False)
    _start: int = field(repr=False)
    _stop: int = field(repr=False)

    @property
    def exact(self):
        return not self.mask

    @property
    def min_bits(self):
        return self.mask.bit_count() if self.sites else None

    @property
    def min_occurrences(self):
        return min((s.occurrences for s in self.sites), default=None)

    @property
    def min_updates(self):
        return self.min_bits * self.min_occurrences if self.sites else None

    def recover(self, index=0):
        """One minimum-correction (prototypes, tag -> word) for sites[index]."""
        if not self.sites:
            return None
        site = self.sites[index]
        values = list(self._values)
        for j in range(self._start, self._stop):
            values[self._order[j]] ^= site._root_shift
        for j in range(site._lo, site._hi):
            values[self._order[j]] ^= self.mask
        g = len(values) - len(self.tags)
        return tuple(values[:g]), dict(zip(self.tags, values[g:], strict=True))


def _graph(classes, required):
    if not classes or any(not rows or min(rows) < 0 for rows in classes):
        raise ValueError("need nonempty classes of nonnegative masks")
    common = tuple(reduce(and_, rows) for rows in classes)
    must = (0,) * len(common) if required is None else tuple(required)
    if len(common) != len(must) or any(f < 0 or f & ~a for f, a in zip(must, common)):
        raise ValueError("invalid mandatory masks")
    free = tuple(a ^ f for a, f in zip(common, must))
    universe = reduce(or_, (reduce(or_, rows) for rows in classes))
    immutable = universe ^ reduce(or_, free)
    graph = [[] for _ in classes]
    edges, tags = [], {}
    for i, rows in enumerate(classes):
        seen = set()
        for x, count in Counter(rows).items():
            u = (x ^ common[i]) & immutable
            if u in seen:
                raise ValueError("every tag must have b_u = 1")
            seen.add(u)
            if u not in tags:
                tags[u] = len(graph)
                graph.append([])
            v = tags[u]
            graph[i].append((v, len(edges)))
            graph[v].append((i, len(edges)))
            edges.append((i, v, x, count))
    return graph, edges, tuple(tags), universe, must, free


def _dfs(graph, edges):
    """Depth-first forest. Every chord has comparable endpoints."""
    n = len(graph)
    start, stop, parent, owner, value = ([-1] * n for _ in range(5))
    child = [-1] * len(edges)
    order = []
    for root in range(n):
        if start[root] >= 0:
            continue
        value[root], owner[root] = 0, root
        start[root] = len(order)
        order.append(root)
        stack = [(root, iter(graph[root]))]
        while stack:
            v, it = stack[-1]
            item = next(it, None)
            if item is None:
                stop[v] = len(order)
                stack.pop()
                continue
            w, e = item
            if start[w] >= 0:
                continue
            parent[w], child[e], owner[w] = v, w, root
            value[w] = value[v] ^ edges[e][2]
            start[w] = len(order)
            order.append(w)
            stack.append((w, iter(graph[w])))
    return start, stop, parent, owner, value, child, order


def _outside(local, order, stop, lo, hi):
    """OR over the component minus each subtree, by prefix/suffix OR."""
    suffix = [0] * (hi - lo + 1)
    for j in range(hi - 1, lo - 1, -1):
        suffix[j - lo] = suffix[j + 1 - lo] | local[order[j]]
    prefix = 0
    out = [0] * len(order)
    for j in range(lo, hi):
        v = order[j]
        out[v] = prefix | suffix[stop[v] - lo]
        prefix |= local[v]
    return out


def analyze(classes, required=None):
    """All sites, including all distinct incidences if already exact.

    Inputs are nonempty sequences of nonempty sequences of nonnegative masks.
    A nonzero mask identifies inconsistent bits even if no site suffices.
    dimension is the exponent of two for the number of optimal assignments
    per feasible site, or None if there are none.
    """
    graph, edges, tags, universe, must, free = _graph(classes, required)
    start, stop, parent, owner, value, child, order = _dfs(graph, edges)
    n, g = len(graph), len(must)
    local_one, local_zero = [0] * n, [0] * n
    for i in range(g):
        fixed = universe ^ free[i]
        local_one[i] = (value[i] ^ must[i]) & fixed
        local_zero[i] = fixed ^ local_one[i]
    ones, zeros = local_one.copy(), local_zero.copy()
    bad, good, fail = ([0] * n for _ in range(3))
    common_bad = universe
    total_bad = 0
    for e, (i, v, x, _) in enumerate(edges):
        if child[e] != -1:
            continue
        delta = x ^ value[i] ^ value[v]
        if delta:
            common_bad &= delta
            fail[owner[i]] |= delta
            total_bad += 1
        counts = bad if delta else good
        ancestor, below = (i, v) if start[i] < start[v] else (v, i)
        counts[below] += 1
        counts[ancestor] -= 1

    dimension = 0
    for v in reversed(order):
        p = parent[v]
        if p == -1:
            fail[v] |= ones[v] & zeros[v]
            dimension += (universe ^ (ones[v] | zeros[v])).bit_count()
            continue
        ones[p] |= ones[v]
        zeros[p] |= zeros[v]
        bad[p] += bad[v]
        good[p] += good[v]

    mask = reduce(or_, fail)
    roots = [r for r in order if fail[r]]
    # Every nonzero chord mask is a subset of mask. All must equal it.
    if len(roots) > 1 or (total_bad and common_bad != mask):
        return Report(mask, tags, (), None, (), (), 0, 0)
    base = tuple(value[v] ^ ones[owner[v]] for v in range(n))
    left = right = 0
    if mask:
        root = roots[0]
        left, right = start[root], stop[root]
        outside_one = _outside(local_one, order, stop, left, right)
        outside_zero = _outside(local_zero, order, stop, left, right)

    sites = []
    for e, (i, v, x, count) in enumerate(edges):
        lo = hi = shift = 0
        if mask:
            if owner[i] != root:
                continue
            w = child[e]
            if w == -1:
                if total_bad != 1 or x ^ value[i] ^ value[v] != mask:
                    continue
                if ones[root] & zeros[root]:
                    continue
            else:
                if bad[w] != total_bad or good[w]:
                    continue
                # Flip the subtree by mask. On those bits the two demands swap.
                flip = mask & (ones[w] ^ zeros[w])
                new_one = outside_one[w] | (ones[w] ^ flip)
                new_zero = outside_zero[w] | (zeros[w] ^ flip)
                if new_one & new_zero:
                    continue
                lo, hi = start[w], stop[w]
                shift = ones[root] ^ new_one
        h = base[v] ^ shift ^ (mask if lo <= start[v] < hi else 0)
        sites.append(Site(i, x, tags[v - g], count, mask & ~h, mask & h, shift, lo, hi))
    return Report(mask, tags, tuple(sites), dimension if sites else None,
                  base, tuple(order), left, right)


def _direct(classes, required):
    """Tiny oracle: enumerate legal prototypes, then ignore each occurrence group."""
    width = max(map(max, classes)).bit_length()
    full = (1 << width) - 1
    choices = []
    movable = 0
    for rows, f in zip(classes, required, strict=True):
        legal = [p for p in range(1 << width)
                 if p & f == f and all(p & x == p for x in rows)]
        choices.append(legal)
        movable |= reduce(or_, legal) ^ reduce(and_, legal)
    edges = {}
    for i, rows in enumerate(classes):
        tags = set()
        for x in set(rows):
            u = (x - required[i]) & ~movable
            if u in tags:
                return None
            tags.add(u)
            edges[i, x] = u
    failure = full
    best = {}
    for p in product(*choices):
        actual = {(i, x): x - p[i] for i, x in edges}
        words = {}
        mismatch = 0
        for e, u in edges.items():
            mismatch |= words.setdefault(u, actual[e]) ^ actual[e]
        failure &= mismatch
        for skip, tag in edges.items():
            words = {}
            for e, u in edges.items():
                if e != skip and words.setdefault(u, actual[e]) != actual[e]:
                    break
            else:
                h = words.get(tag, actual[skip])
                add, sub = actual[skip] & ~h, h & ~actual[skip]
                distance = (add | sub).bit_count()
                if skip not in best or distance < best[skip][0]:
                    best[skip] = (distance, [])
                if distance == best[skip][0]:
                    best[skip][1].append((add, sub))
    return edges, failure, best


def _check_product(x, p, h, add, sub, rhs):
    """Use integer addition in each lane, including coincident P and H bits."""
    def lane_sum(mask, lane):
        return sum(rhs[4 * j + lane] for j in range(mask.bit_length()) if mask >> j & 1)

    for lane in range(4):
        corrected = (lane_sum(p, lane) + lane_sum(h, lane)
                     + lane_sum(add, lane) - lane_sum(sub, lane))
        assert corrected == lane_sum(x, lane)


def _compare(classes, required=None):
    must = (0,) * len(classes) if required is None else tuple(required)
    direct = _direct(classes, must)
    try:
        report = analyze(classes, required)
    except ValueError:
        assert direct is None
        return None
    edges, failure, best = direct
    assert report.mask == failure and set(report.tags) == set(edges.values())
    found = {(s.class_index, s.row) for s in report.sites}
    assert found == best.keys() and len(found) == len(report.sites)
    if not best:
        assert not report.exact and report.dimension is None
        assert report.min_bits is report.min_occurrences is report.min_updates is None
        assert report.recover() is None
        return report
    assert report.min_occurrences == min(classes[i].count(x) for i, x in found)
    assert report.min_updates == min(classes[i].count(x) * best[i, x][0] for i, x in found)
    for j, site in enumerate(report.sites):
        e = site.class_index, site.row
        assert site.tag == edges[e] and site.occurrences == classes[e[0]].count(e[1])
        distance, signs = best[e]
        assert len(signs) == 1 << report.dimension
        assert set(signs) == {(site.add, site.subtract)}
        assert site.bits == distance == report.min_bits
        assert site.add ^ site.subtract == failure and not site.add & site.subtract
        p, words = report.recover(j)
        assert set(words) == set(report.tags) and len(set(words.values())) == len(words)
        for i, rows in enumerate(classes):
            assert p[i] & must[i] == must[i] and all(p[i] & x == p[i] for x in rows)
        for (i, x), u in edges.items():
            add, sub = (site.add, site.subtract) if (i, x) == e else (0, 0)
            h = words[u]
            assert not (add & h or sub & ~h)
            assert x - p[i] == (h ^ add ^ sub)
            if (i, x) == e:
                rhs = ([-128, 127, -11, 0, 127, -128, 19, 92] * 4)
                _check_product(x, p[i], h, add, sub, rhs)
    return report


def _check():
    bridge = _compare([[0, 0, 2], [1, 4], [1]])
    assert {(s.class_index, s.occurrences, s.add, s.subtract) for s in bridge.sites} == {
        (0, 2, 0, 1), (1, 1, 1, 0)}
    mixed = _compare([[1, 4], [2, 8], [3]])
    assert {(s.add, s.subtract) for s in mixed.sites} == {(1, 2), (2, 1)}
    cycle = _compare([[0, 3], [1, 3]])
    assert len(cycle.sites) == 4
    assert len(_compare([[0, 7], [3, 7]]).sites) == 4
    assert len(_compare([[0, 3, 5], [1, 3, 5]]).sites) == 2
    assert not _compare([[0, 5, 10], [3, 7, 11]]).sites
    assert not _compare([[0, 2], [0, 4], [1, 8], [1, 16], [1]]).sites
    assert _compare([[2, 6], [1, 8], [1]]).min_bits == 1
    # Recomputing the AND after dropping 0 would incorrectly free bit 0.
    assert not _compare([[0, 3, 5], [2, 4], [1]]).sites
    assert _compare([[3, 5], [2, 4], [1]]).exact
    assert not _compare([[0, 3], [2, 4], [1]], [0, 0, 1]).mask
    assert not _compare([[0, 3], [1, 3], [4, 7], [5, 7]], [0, 0, 4, 4]).sites
    # Two disconnected inconsistent components, and a disconnected free bit.
    separate = [[0, 3], [1, 3], [4, 7, 8], [5, 7, 9]]
    assert not _compare(separate).sites
    assert _compare([[0, 3], [1, 3], [5, 9]]).dimension == 1
    for g in range(2, 7):
        t = [2 << j for j in range(g)]
        ring = [[1 + x, 1 + y] for x, y in zip(t, t[1:])]
        ring.append([t[0], 1 + t[-1]])
        report = _compare(ring)
        assert len(report.sites) == 2 * g and report.mask == 1
    for rows, must in (([], None), ([[]], None), ([[-1]], None),
                       ([[1]], [2]), ([[1]], [-1]), ([[1]], []), ([[0, 1], [1]], None)):
        try:
            analyze(rows, must)
        except ValueError:
            continue
        raise AssertionError((rows, must))
    catalog = []
    for mask in range(1, 16):
        rows = tuple(x for x in range(4) if mask >> x & 1)
        for f in range(4):
            if all(f & x == f for x in rows):
                catalog.append((rows, f))
    eligible = exact = repair = 0
    for triple in product(catalog, repeat=3):
        classes, required = zip(*triple)
        result = _compare(classes, required)
        if result is not None:
            eligible += 1
            exact += result.exact
            repair += not result.exact and bool(result.sites)
    print("2-bit triples", len(catalog) ** 3, "eligible", eligible,
          "exact", exact, "repairable-only", repair, "impossible", eligible - exact - repair)
    rng = Random(20261229)
    for _ in range(300):
        classes, must = [], []
        for _ in range(rng.randrange(2, 6)):
            rows = [(tag << 3) | rng.randrange(8)
                    for tag in rng.sample(range(4), rng.randrange(1, 5))]
            rows.append(rng.choice(rows))
            classes.append(rows)
            must.append(reduce(and_, rows) & (24 | rng.randrange(8)))
        assert _compare(classes, must) is not None
    print("small checks passed including 300 random inputs with duplicates")


def _pair(g, n):
    """Reproduce only the input generation of row_tags_arm.pair, without files."""
    rng = Random(202612282300 + 1000 * g + n)
    high = [rng.getrandbits(43) for _ in range(g)]
    cols = list(range(8, 128))
    rng.shuffle(cols)

    def permute(mask):
        return (mask & 255) | sum(1 << cols[j - 8] for j in range(8, mask.bit_length())
                                  if mask >> j & 1)

    rows = []
    half, r = g // 2, n // 2
    choices = [permute(y << 8) for y in range(256)]
    for i in range(g):
        head = i | ((i == 1) << 20) | (high[i] << 21)
        if i < half:
            head |= 1 << (16 + (i + 1) % 4)
        head = permute(head)
        for d in range(r):
            z = i % 4 + 4 * ((i // 4 * r + d) % 32) if i < half else ((i - half) * r + d) % 128
            for y in (z, z ^ 255):
                rows.append(head | choices[y] | (1 << cols[8 + z % 4]))
    order = list(range(g * n))
    rng.shuffle(order)
    rhs = [-128, 127] + [rng.randrange(-128, 128) for _ in range(510)]
    j, bit = order.index(half * n), cols[12]
    original = [rows[t] for t in order]
    changed = original.copy()
    assert not changed[j] >> bit & 1
    changed[j] |= 1 << bit
    for words in (original, changed):
        assert len(set(words)) == g * n
        classes = [[] for _ in range(g)]
        for x in words:
            classes[x & 255].append(x)
        report = analyze(classes, range(g))
        assert len(report.tags) == 256 and report.exact == (words is original)
        if report.exact:
            continue
        expected = {(j, 1 << bit, 0)}
        if g == 64 and n == 8:
            expected.add((order.index(0), 0, 1 << bit))
        assert report.mask == 1 << bit and report.min_updates == 1
        assert {(changed.index(s.row), s.add, s.subtract) for s in report.sites} == expected
        for k, site in enumerate(report.sites):
            p, dictionary = report.recover(k)
            assert site.tag == 0 and site.occurrences == 1
            for index, x in enumerate(changed):
                i = x & 255
                assert p[i] & x == p[i] and p[i] & 255 == i
                h = dictionary[x & choices[255]]
                add, sub = (site.add, site.subtract) if x == site.row else (0, 0)
                assert not (add & h or sub & ~h) and x - p[i] == (h ^ add ^ sub)
                if x == site.row or index < 3:
                    _check_product(x, p[i], h, add, sub, rhs)
        print("g", g, "n", n, "bit", bit, "add-row", j,
              "subtract-row", order.index(0) if len(expected) == 2 else "-")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="small direct enumeration")
    parser.add_argument("--pairs", action="store_true", help="six in-memory bit interventions")
    args = parser.parse_args()
    if not (args.check or args.pairs):
        parser.print_help()
    if args.check:
        _check()
    if args.pairs:
        for groups in (64, 256):
            for size in (8, 32, 64):
                _pair(groups, size)
