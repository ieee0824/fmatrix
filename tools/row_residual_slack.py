"""Exact fixed-class residual tests from docs/RESIDUAL_SLACK.md."""

from argparse import ArgumentParser
from collections import Counter
from dataclasses import dataclass
from functools import reduce
from itertools import combinations, combinations_with_replacement, product
from operator import and_, or_, xor
from random import Random


def _require(ok, why):
    if not ok:
        raise AssertionError(why)


@dataclass(frozen=True)
class _Group:
    common: int
    free: int
    words: frozenset
    checksum: int


def _prepare(classes, capacity, required):
    if not classes or capacity < 1:
        raise ValueError("need nonempty classes and positive capacity")
    if required is None:
        required = [0] * len(classes)
    if len(required) != len(classes):
        raise ValueError("wrong mandatory mask count")
    groups = []
    for rows, must in zip(classes, required):
        if not rows or min(rows) < 0 or must < 0:
            raise ValueError("need nonempty classes of nonnegative masks")
        common = reduce(and_, rows)
        if must & ~common:
            raise ValueError("mandatory bits must be common")
        unique = set()
        for row in rows:
            unique.add(row ^ common)
            if len(unique) > capacity:
                break
        words = frozenset(unique)
        groups.append(_Group(common, common ^ must, words, reduce(xor, words)))
    return groups


def _votes(group, dictionary):
    """Map shift to (number of hits, XOR of uncovered normalized words)."""
    votes = {}
    for d in dictionary:
        t = d & group.common
        r = d ^ t
        if t & ~group.free or r not in group.words:
            continue
        hits, missing = votes.get(t, (0, group.checksum))
        votes[t] = hits + 1, missing ^ r
    return votes


def _full(votes, size):
    return min((t for t, (hits, _) in votes.items() if hits == size), default=None)


def _finish(groups, shifts, capacity):
    if shifts is None:
        return None
    words = set()
    prototypes = []
    for group, t in zip(groups, shifts, strict=True):
        _require(not t & ~group.free, "invalid shift")
        prototypes.append(group.common ^ t)
        words.update(r | t for r in group.words)
    _require(len(words) <= capacity, "dictionary overflow")
    return prototypes, words


def _one_core(groups, core, spare):
    # A class not covered by the core must use the same extra word as
    # every other such class. A singleton just restricts its allowed bits.
    candidates = None
    singleton_bits = -1
    shifts = []
    for group in groups:
        votes = _votes(group, core)
        size = len(group.words)
        t = _full(votes, size)
        shifts.append(t)
        if t is not None:
            continue
        if not spare:
            return None
        if size == 1:
            singleton_bits &= group.free
            continue
        extra = {miss | t for t, (hits, miss) in votes.items() if hits == size-1}
        candidates = extra if candidates is None else candidates & extra
        if not candidates:
            return None
    y = 0 if candidates is None else min(
        (w for w in candidates if not w & ~singleton_bits), default=None)
    if y is None:
        return None
    return [t if t is not None else y & group.common for t, group in zip(shifts, groups)]


def _tags(groups, pivot, spare):
    if spare:
        for group in groups:
            tags = Counter(r & pivot.common for r in group.words)
            if len(tags) > 1:
                if len(tags) > 2:
                    return []
                return sorted(t for t, n in tags.items()
                              if not t & ~pivot.free and n == len(group.words)-1)
    return [0]


def _one(groups, pivot, spare):
    for tag in _tags(groups, pivot, spare):
        shifts = _one_core(groups, {r | tag for r in pivot.words}, spare)
        if shifts is not None:
            return shifts
    return None


def count_one(classes, capacity, required=None):
    """Count prototype choices for slack 0 or 1 and no singleton classes."""
    groups = _prepare(classes, capacity, required)
    pivot = max(groups, key=lambda g: len(g.words))
    spare = capacity - len(pivot.words)
    if spare < 0:
        return 0
    if spare > 1 or any(len(g.words) < 2 for g in groups):
        raise ValueError("counting requires slack <= 1 and no singletons")
    count = 0
    for tag in _tags(groups, pivot, spare):
        core = {r | tag for r in pivot.words}
        changes = {}
        nonzero_product = 1
        zeros = 0
        for group in groups:
            votes = _votes(group, core)
            size = len(group.words)
            full = sum(hits == size for hits, _ in votes.values())
            nonzero_product *= max(1, full)
            zeros += int(not full)
            if spare:
                for t, (hits, miss) in votes.items():
                    if hits == size - 1:
                        changes.setdefault(miss | t, []).append(full)
        base = 0 if zeros else nonzero_product
        count += base
        for changed in changes.values():
            if changed.count(0) != zeros:
                continue
            ways = nonzero_product
            for full in changed:
                if full:
                    ways = ways // full * (full + 1)
            count += ways - base
    common_free = reduce(and_, (g.free for g in groups))
    return count << common_free.bit_count()


def _positions(group, pivot, spare):
    need = len(group.words) - spare
    a = Counter(d & group.common for d in pivot.words)
    b = Counter(r & pivot.free for r in group.words)
    left = [x for x, hits in a.items() if hits >= need and not x & ~group.free]
    right = [x for x, hits in b.items() if hits >= need]
    # For each possible b, d determines both a and r. Count all a at
    # once. At most 1+floor(spare/beta) values of b can reach need.
    hits = Counter()
    for y in right:
        for d in pivot.words:
            x = d & group.common
            if not (x & ~group.free) and ((d ^ x) | y) in group.words:
                hits[x, y] += 1
    return [(x, y, hits[x, y]) for x, y in product(left, right)
            if hits[x, y] >= need]


def _potential(x):
    return 3*x*x - 2*x


def _branch_sizes(choices, n, spare, beta):
    x = 1 + spare//beta
    sizes = [1 + (spare - n + hits)//beta for _, _, hits in choices]
    _require(all(1 <= y < x for y in sizes), "dense child size")
    _require(sum(y*y for y in sizes) <= x*x, "dense leaf budget")
    _require(x + sum(map(_potential, sizes)) <= _potential(x), "dense work budget")
    return sizes


def _dense_paths(groups, pivot, capacity, spare, beta):
    """One record per successful leaf, canonical on the nonsingletons."""
    if len(pivot.words) == 1:
        yield [0] * len(groups)
        return
    # A synthetic pivot is a normalized dictionary with an unknown common
    # shift. Its free bits must survive the merge for the next recursion.
    offsets = {}
    for i, group in enumerate(groups):
        if len(group.words) == 1:
            continue
        choices = _positions(group, pivot, spare)
        if not choices:
            return None
        if len(choices) > 1:
            _branch_sizes(choices, len(group.words), spare, beta)
            _require(sum(hits*hits for _, _, hits in choices)
                     <= len(group.words)*len(pivot.words), "overlap budget")
            for a, b, hits in choices:
                joined = {d | b for d in pivot.words}
                joined.update(r | a for r in group.words)
                used = len(joined) - len(pivot.words)
                _require(used == len(group.words)-hits, "overlap count")
                _require(2*len(group.words)-capacity <= used <= spare, "branch cost")
                free = pivot.free & group.free
                _require(reduce(and_, joined) == 0 and
                         not free & reduce(or_, joined), "merged dictionary")
                child = _Group(free, free, frozenset(joined), reduce(xor, joined))
                yield from _dense_paths(groups, child, capacity, spare-used, beta)
            return
        offsets[i] = choices[0][:2]

    # All relative shifts are forced. Remove the common shift shared
    # by the whole pivot and all non-singletons.
    tag = reduce(or_, (b for a, b in offsets.values()), 0)
    words = {d | tag for d in pivot.words}
    shifts = [None] * len(groups)
    for i, (a, b) in offsets.items():
        shifts[i] = a | (tag & ~b)
        if shifts[i] & ~groups[i].free:
            return None
        words.update(r | shifts[i] for r in groups[i].words)
        if len(words) > capacity:
            return None
    for i, group in enumerate(groups):
        if shifts[i] is None:
            shifts[i] = _full(_votes(group, words), 1)
            if shifts[i] is None:
                if len(words) == capacity:
                    return None
                words.add(0)
                shifts[i] = 0
    yield shifts


def _dense_leaves(groups, pivot, capacity, spare):
    beta = min((2*len(g.words) - capacity for g in groups if len(g.words) > 1), default=1)
    if beta < 1:
        raise ValueError("non-singleton classes must exceed half the capacity")
    if spare >= 0:
        yield from _dense_paths(groups, pivot, capacity, spare, beta)


def count_dense(classes, capacity, required=None):
    """Count all prototype assignments. Singleton classes are excluded."""
    groups = _prepare(classes, capacity, required)
    if any(len(g.words) == 1 for g in groups):
        raise ValueError("counting requires no singleton classes")
    pivot = max(groups, key=lambda g: len(g.words))
    paths = _dense_leaves(groups, pivot, capacity, capacity - len(pivot.words))
    common = reduce(and_, (g.free for g in groups))
    return sum(1 for _ in paths) << common.bit_count()


@dataclass(frozen=True)
class _Component:
    words: frozenset
    free: int


def _links(group, component):
    # One matching pair determines the two directed differences of the
    # relative shift, even when other components join in the same step.
    pairs = set()
    for r in group.words:
        for d in component.words:
            left, right = d & ~r, r & ~d
            if not left & ~group.free and not right & ~component.free:
                pairs.add((left, right))
    return [None, *sorted(pairs)]


def _merge(group, components, links, capacity):
    shift = reduce(or_, (link[0] for link in links if link is not None), 0)
    free = group.free & ~shift
    words = set()
    kept = []
    for component, link in zip(components, links):
        if link is None:
            kept.append(component)
            continue
        left, right = link
        move = right | (shift & ~left)
        if move & ~component.free:
            return None
        free &= component.free & ~move
        for d in component.words:
            if (d | move) in words:
                return None  # two previously separate components overlap
            words.add(d | move)
    words.update(r | shift for r in group.words)
    if len(words) + sum(len(c.words) for c in kept) > capacity:
        return None
    kept.append(_Component(frozenset(words), free))
    return kept


def _components(groups, pivot, capacity):
    def visit(components):
        # Recheck all classes. A class previously covered by one dictionary
        # may no longer fit after a later change to that dictionary.
        shifts = []
        for group in groups:
            for component in components:
                t = _full(_votes(group, component.words), len(group.words))
                if t is not None:
                    shifts.append(t)
                    break
            else:
                break
        else:
            return shifts
        choices = [_links(group, c) for c in components]
        old_size = sum(len(c.words) for c in components)
        for links in product(*choices):
            child = _merge(group, components, links, capacity)
            if child is None:
                continue
            size = sum(len(c.words) for c in child)
            _require(size >= old_size and 2*(size-old_size) > len(child)-len(components),
                     "non-decreasing search potential")
            solution = visit(child)
            if solution is not None:
                return solution
        return None

    if len(set().union(*(g.words for g in groups))) <= capacity:
        return [0] * len(groups)
    return visit([_Component(pivot.words, pivot.free)])


def solve(classes, capacity, required=None, method="auto"):
    """Return (prototypes, actually used residuals) or None.

    The default chooses the near-full test, the dense search, or the
    general components search. The last is intended for small slack.
    """
    groups = _prepare(classes, capacity, required)
    pivot = max(groups, key=lambda g: len(g.words))
    spare = capacity - len(pivot.words)
    if spare < 0:
        return None
    dense = all(len(g.words) == 1 or 2*len(g.words) > capacity for g in groups)
    if method == "auto":
        method = "one" if spare <= 1 else "dense" if dense else "components"
    if method == "one" and spare <= 1:
        shifts = _one(groups, pivot, spare)
    elif method == "dense" and dense:
        shifts = next(_dense_leaves(groups, pivot, capacity, spare), None)
    elif method == "components":
        shifts = _components(groups, pivot, capacity)
    else:
        raise ValueError("unknown method or unmet precondition")
    return _finish(groups, shifts, capacity)


def _direct(classes, capacity, required):
    # Exhaust the original prototype values with no normalization.
    limit = 1 << max(max(group) for group in classes).bit_length()
    choices = [[{x - p for x in group} for p in range(limit)
                if p & must == must and all(p & x == p for x in group)]
               for group, must in zip(classes, required)]
    return sum(len(set().union(*parts)) <= capacity for parts in product(*choices))


def _verify(classes, capacity, required, solution):
    prototypes, words = solution
    seen = set()
    for group, p, must in zip(classes, prototypes, required, strict=True):
        _require(p & must == must, "mandatory bit")
        for row in group:
            d = row ^ p
            _require(not d & p and p+d == row, "non-disjoint reconstruction")
            seen.add(d)
    _require(seen == words and len(seen) <= capacity, "wrong dictionary")


def _compare(classes, capacity, required, stats):
    expected = _direct(classes, capacity, required)
    sizes = [len(set(c)) for c in classes]
    spare = capacity - max(sizes)
    methods = ["auto", "components"]
    if 0 <= spare <= 1:
        methods.append("one")
    if spare >= 0 and all(n == 1 or 2*n > capacity for n in sizes):
        methods.append("dense")
    for method in methods:
        result = solve(classes, capacity, required, method)
        _require((result is not None) == bool(expected), (method, classes, required, capacity))
        if result is not None:
            _verify(classes, capacity, required, result)
        stats[method] += 1
    if 0 <= spare <= 1 and min(sizes) > 1:
        _require(count_one(classes, capacity, required) == expected,
                 ("count", classes, required, capacity, expected))
        stats["count"] += 1
    if min(sizes) > 1 and 2*min(sizes) > capacity:
        free = reduce(and_, (reduce(and_, c) & ~must
                             for c, must in zip(classes, required)))
        normalized, remainder = divmod(expected, 1 << free.bit_count())
        beta = 2*min(sizes) - capacity
        _require(count_dense(classes, capacity, required) == expected,
                 ("dense count", classes, required, capacity, expected))
        _require(not remainder and normalized <= (1+spare//beta)**2,
                 ("dense solution bound", classes, required, capacity, expected))
        stats["bound"] += 1
    stats["feasible"] += int(bool(expected))


def _exhaustive():
    stats = Counter()
    # All two-bit classes with every possible mandatory mask. Class
    # permutations are immaterial. Include arbitrary overlaps and ties.
    options = [(rows, must) for n in range(1, 5) for rows in combinations(range(4), n)
               for must in range(4) if all(x & must == must for x in rows)]
    for parts in combinations_with_replacement(options, 4):
        classes, required = zip(*parts)
        for capacity in range(max(map(len, classes)), 5):
            _compare(classes, capacity, required, stats)
    # Include both orientations of the first varying class with 3-bit rows.
    groups = [c for n in range(1, 4) for c in combinations(range(8), n)]
    for x, y in product(groups, repeat=2):
        _compare((x, y), 1+max(len(x), len(y)), (0, 0), stats)
    rng = Random(548)
    for _ in range(400):
        width = rng.randrange(3, 7)
        classes = []
        required = []
        for _ in range(rng.randrange(2, 6)):
            tag = rng.randrange(1 << width)
            rows = [tag | rng.randrange(1 << width) for _ in range(rng.randrange(1, 7))]
            common = reduce(and_, rows)
            movable = common & rng.randrange(1 << width)
            while movable.bit_count() > 2:
                movable &= movable-1
            required.append(common ^ movable)
            classes.append(rows)
        capacity = max(len(set(c)) for c in classes) + rng.randrange(4)
        _compare(classes, capacity, required, stats)
    print(f"direct: {stats['auto']} cases, {stats['feasible']} feasible, "
          f"one {stats['one']}, dense {stats['dense']}, components {stats['components']}")
    print(f"exact assignment counts: {stats['count']} cases, dense bound: {stats['bound']}")


def _check_positions():
    # Give every pair of groups at least one common optional bit. Directly
    # enumerate both absolute shifts before comparing their relative forms.
    cases = []
    for n in (2, 3):
        for rows in combinations(range(8), n):
            common = reduce(and_, rows)
            for must in range(8):
                if must & ~common:
                    continue
                tagged = [x | 8 for x in rows]
                group, = _prepare([tagged], 3, [must])
                possible = []
                for p in range(16):
                    if p & must == must and all(p & x == p for x in tagged):
                        possible.append(((common | 8) ^ p, {x - p for x in tagged}))
                cases.append((group, possible))
    checked = ambiguous = largest = 0
    for (group, gvals), (pivot, pvals) in product(cases, repeat=2):
        n, m = len(group.words), len(pivot.words)
        if m < n:
            continue
        lifts = Counter((t & ~u, u & ~t, len(d & e))
                        for (t, d), (u, e) in product(gvals, pvals))
        free = (group.free & pivot.free).bit_count()
        # Only overlapping pairs force every common free bit to agree.
        _require(all(count == 1 << free for (_, _, h), count in lifts.items() if h),
                 "unfixed common shift")
        for capacity in range(m, 2*n):
            checked += 1
            wanted = {z for z in lifts if n + m - z[2] <= capacity}
            choices = _positions(group, pivot, capacity - m)
            _require(len(choices) == len(wanted) and set(choices) == wanted,
                     ("relative positions", group, pivot, capacity))
            largest = max(largest, len(choices))
            if len(choices) > 1:
                ambiguous += 1
                _require(all(n-h >= 2*n-capacity for _, _, h in choices), "branch cost")
                _require(sum(h*h for _, _, h in choices) <= n*m, "overlap budget")
                for beta in range(1, 2*n-capacity+1):
                    _branch_sizes(choices, n, capacity-m, beta)
    print(f"positions: {checked} cases, {ambiguous} ambiguous, maximum {largest} choices")


def _sharp_dense():
    # d distinct projections in each direction, with beta shared tags.
    # A remainder smaller than beta may enlarge one bucket on both sides.
    tried = 0
    families = [(d, b, z) for d in range(2, 9) for b in range(1, 6) for z in range(b)]
    families.append((64, 2, 1))
    for d, beta, extra in families:
        span = 1 << (d-1).bit_length()
        mask = span-1
        slots = list(product(range(d), range(beta))) + [(0, beta+j) for j in range(extra)]
        classes = [
            [x | mask*span | tag*span*span for x, tag in slots],
            [mask | x*span | tag*span*span for x, tag in slots],
        ]
        capacity = 2*len(slots)-beta
        groups = _prepare(classes, capacity, None)
        spare = capacity - len(slots)
        _require(1+spare//beta == d, "sharp parameters")
        paths = _dense_leaves(groups, groups[0], capacity, spare)
        seen = set()
        for offsets in paths:
            _require(tuple(offsets) not in seen, "duplicate normalized solution")
            _verify(classes, capacity, [0, 0], _finish(groups, offsets, capacity))
            seen.add(tuple(offsets))
        _require(seen == set(product(range(0, d*span, span), range(d))), "sharp assignments")
        tried += 1
    print(f"sharp quadratic bound: {tried} families, K={capacity}, {len(seen)} assignments")


def _singleton_counts():
    # Independent sets, including the two empty-side cases. Compare with
    # direct prototype enumeration, without using a residual vote formula.
    tried = 0
    for left, right in product(range(1, 4), repeat=2):
        limit = 1 << right
        for edges in product(range(limit), repeat=left):
            classes = [[0, limit], *[[limit-1-e] for e in edges]]
            z = _direct(classes, 3, [0]*(1+left))
            independent = sum(all(not (take >> i & 1) or not v & e
                                  for i, e in enumerate(edges))
                              for take in range(1 << left) for v in range(limit))
            _require(z + (1 << left) + limit - 2 == independent, "singleton count")
            tried += 1
    print(f"singleton counts: {tried} bipartite graphs")


def _examples():
    forced = [[5, 6, 7], [8, 13, 13]]
    _require(solve(forced, 4, [0, 8]) == ([0, 8], {0, 5, 6, 7}), "nonzero pivot")
    _require(solve(forced, 4, [4, 8]) is None, "forbidden shift")
    _require(count_one([[5, 6], [5, 6]], 3) == 2, "common free bit")
    _require(count_one([[2, 3], [1, 3]], 3) == 4, "sharp dense solution bound")
    _require(solve([[0, 1, 2]], 2) is None, "overflow")
    core = [9, 10, 18, 20, 33, 36]
    small = [[3, 11], [6, 22], [5, 37]]
    _require(solve([core, *small], 7) is None, "three incompatible choices")
    for x, y in combinations(small, 2):
        _require(solve([core, x, y], 7) is not None, "pairwise feasibility")
    link = [[17, 18], [36, 40], [17, 36]]
    _require(solve(link, 4) == ([0, 0, 0], {17, 18, 36, 40}), "late merge")
    _require(solve(link, 3) is None, "not enough words")
    three = [[65, 66, 67], [132, 136, 140], [272, 288, 304], [65, 132, 272]]
    _require(solve(three, 9) is not None and solve(three, 8) is None, "three-way merge")
    dense = [[9, 10, 11, 12, 13], [0, 4, 9, 10, 11]]
    for method in ("dense", "components"):
        _require(solve(dense, 7, method=method) ==
                 ([0, 0], {0, 4, 9, 10, 11, 12, 13}), "two spare slots")
        _require(solve([*dense, [0, 5, 9, 10, 11]], 7, method=method) is None,
                 "too many extras")
        tied = [[8, 9, 10, 11], [0, 1, 8, 9], [0, 1, 10, 11]]
        _require(solve(tied, 6, method=method)[0] == [0, 0, 0], "two tied tags")
        restore = [[16, 17, 24, 25], [24, 25, 26, 27], [0, 16, 17, 26]]
        _require(solve(restore, 7, method=method) ==
                 ([0, 0, 0], {0, 16, 17, 24, 25, 26, 27}), "restore common bit")
        _require(solve(restore, 7, [16, 0, 0], method) is None, "blocked common bit")
        nested = [[0, 1, 3, 4], [4, 5, 7, 12], [1, 3, 5, 9]]
        _require(solve(nested, 7, method=method) is not None, "nested branching")
    # The prefix is stored in bits 9..16, separate from the residual tags.
    classes = [list(range(257, 512))]
    required = [i << 9 for i in range(256)]
    for i in range(1, 256):
        classes.append([required[i]] +
                       [required[i] | 256 | x for x in range(1, 256) if x != i])
    for method in ("one", "dense"):
        result = solve(classes, 256, required, method)
        _require(result is not None and result[0] == required, method)
        _verify(classes, 256, required, result)
        _require(result[1] == {0, *range(257, 512)}, "one extra word")
    _require(count_one(classes, 256, required) == 1, "unique large assignment")
    common = [reduce(and_, group) for group in classes]
    raw = {row ^ a for group, a in zip(classes, common) for row in group}
    _require(len(raw) == 511, "AND residuals")
    print("examples: forced pivot, pairwise trap, late merge, 65280 rows: AND 511 -> 256")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", required=True)
    parser.parse_args()
    _exhaustive()
    _check_positions()
    _examples()
    _sharp_dense()
    _singleton_counts()
