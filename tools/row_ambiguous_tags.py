"""Exact attainment of the tag projection lower bound. See docs/AMBIGUOUS_TAGS.md."""

from argparse import ArgumentParser
from collections import Counter, defaultdict
from dataclasses import dataclass
from functools import reduce
from itertools import combinations, combinations_with_replacement, product
from operator import and_, or_


def _require(ok, detail):
    if not ok:
        raise AssertionError(detail)


def _bits(mask):
    while mask:
        bit = mask & -mask
        yield bit
        mask ^= bit


@dataclass(frozen=True)
class Result:
    lower: int
    count: int
    prototypes: tuple = ()
    dictionary: tuple = ()
    addresses: tuple = ()


@dataclass
class _System:
    lower: int
    common: list
    free: list
    equations: list
    lists: list


def _system(classes, required):
    if not classes or len(classes) != len(required):
        raise ValueError("need classes and one mandatory mask per class")
    common, free = [], []
    for rows, must in zip(classes, required):
        if not rows or min(rows) < 0 or must < 0:
            raise ValueError("need nonempty classes and nonnegative masks")
        a = reduce(and_, rows)
        if must & ~a:
            raise ValueError("a mandatory bit is missing")
        common.append(a)
        free.append(a ^ must)

    movable = reduce(or_, free)
    tags = defaultdict(dict)
    for i, rows in enumerate(classes):
        for x in rows:
            r = x ^ common[i]
            tags[r & ~movable].setdefault(i, set()).add(r)

    lower = 0
    equations, lists = [], []
    # (i,bit) names a shift bit, None the constant zero.
    for blocks in tags.values():
        p = max(blocks, key=lambda k: len(blocks[k]))
        base = blocks[p]
        lower += len(base)
        for i, rows in blocks.items():
            if p == i:
                continue
            values = {r & free[p] for r in rows}
            if len(values) != 1:
                equations.append((None, None, 1))
                continue
            b = values.pop()
            for bit in _bits(free[i] & free[p]):
                equations.append(((i, bit), (p, bit), 0))
            for bit in _bits(free[p] & ~free[i]):
                equations.append(((p, bit), None, int(bool(bit & b))))

            # Each base word can vote for only one location.
            need = {r ^ b for r in rows}
            hits = Counter()
            for d in base:
                a = d & common[i]
                if not a & ~free[i] and d ^ a in need:
                    hits[a] += 1
            choices = {a for a, count in hits.items() if count == len(rows)}
            lists.append((i, free[i] & ~free[p], choices))
    return _System(lower, common, free, equations, lists)


def _combine(lists):
    # Intersect duplicate scopes. For each class, use one list of size at
    # most three to filter any contained scopes, without expanding a product.
    by_scope = {}
    for i, mask, choices in lists:
        if (i, mask) in by_scope:
            by_scope[i, mask] &= choices
        else:
            by_scope[i, mask] = choices.copy()
    largest = {}
    for (i, mask), values in by_scope.items():
        if len(values) <= 3 and (i not in largest or
                                 mask.bit_count() > largest[i].bit_count()):
            largest[i] = mask
    for i, mask in list(by_scope):
        if i not in largest or mask == largest[i] or mask & ~largest[i]:
            continue
        small = by_scope.pop((i, mask))
        by_scope[i, largest[i]] = {a for a in by_scope[i, largest[i]]
                                   if a & mask in small}
    return [(i, mask, tuple(values)) for (i, mask), values in by_scope.items()]


def _parity(system, choices):
    edges = defaultdict(list)

    def connect(x, y, parity):
        edges[x].append((y, parity))
        edges[y].append((x, parity))

    for x, y, parity in system.equations:
        connect(x, y, parity)
    for index, (i, mask, values) in enumerate(choices):
        a, other = values[0], values[-1]
        for bit in _bits(mask):
            selector = (-1, index) if bit & (a ^ other) else None
            connect((i, bit), selector, int(bool(a & bit)))

    # Start at zero first. Every two-valued selector touches an actual bit.
    vertices = [None] + [(i, bit) for i, mask in enumerate(system.free)
                         for bit in _bits(mask)]
    color = {}
    floating = 0
    for root in vertices:
        if root in color:
            continue
        floating += int(root is not None)
        color[root] = 0
        todo = [root]
        while todo:
            x = todo.pop()
            for y, parity in edges[x]:
                value = color[x] ^ parity
                if y not in color:
                    color[y] = value
                    todo.append(y)
                elif color[y] != value:
                    return 0, None
    shifts = tuple(sum(bit for bit in _bits(mask) if color[i, bit])
                   for i, mask in enumerate(system.free))
    return 1 << floating, shifts


def solve(classes, required=None):
    """Count prototype assignments attaining L, returning one if any.

    An unattainable lower bound says nothing about feasibility above L.
    Enumeration uses disjoint pairs of alternatives, not all bit settings.
    """
    if required is None:
        required = [0] * len(classes)
    system = _system(classes, required)
    scopes = _combine(system.lists)
    count, witness = 0, None
    for starts in product(*(range(0, len(values), 2) for _, _, values in scopes)):
        choices = [(i, mask, values[j:j+2])
                   for (i, mask, values), j in zip(scopes, starts)]
        ways, shifts = _parity(system, choices)
        count += ways
        if ways and witness is None:
            witness = shifts
    if witness is None:
        return Result(system.lower, 0)
    prototypes = tuple(a ^ t for a, t in zip(system.common, witness))
    lookup = {}
    addresses = []
    for rows, p in zip(classes, prototypes):
        addresses.append(tuple(lookup.setdefault(x ^ p, len(lookup)) for x in rows))
    _require(len(lookup) == system.lower, "not at the lower bound")
    return Result(system.lower, count, prototypes, tuple(lookup), tuple(addresses))


def _options(rows, must):
    # Every prototype is a subset of the first row. Enumerate those
    # subsets directly, including the empty optional part.
    extra = rows[0] & ~must
    bits = extra
    while True:
        p = must | bits
        if all(p & x == p for x in rows):
            yield {x - p for x in rows}
        if bits == 0:
            return
        bits = (bits - 1) & extra


def _brute(classes, required):
    """Independent projection by coordinate, followed by actual prototype search."""
    width = max(max(rows) for rows in classes).bit_length()
    visible = [1 << k for k in range(width)
               if all(must & (1 << k) or any(not x & (1 << k) for x in rows)
                      for rows, must in zip(classes, required))]
    sizes = Counter()
    for rows in classes:
        varying = [bit for bit in visible if any(not x & bit for x in rows)]
        local = Counter(sum(x & bit for bit in varying) for x in set(rows))
        sizes |= local
    lower = sum(sizes.values())
    options = [tuple(_options(rows, must)) for rows, must in zip(classes, required)]
    counts = Counter(len(set().union(*parts)) for parts in product(*options))
    _require(min(counts) >= lower, "projection exceeds optimum")
    return lower, counts[lower], min(counts)


def _check_rows(classes, required, result):
    if not result.count:
        return
    used = set()
    for rows, f, p, ids in zip(classes, required, result.prototypes,
                              result.addresses, strict=True):
        _require(p & f == f, "mandatory bits")
        for x, address in zip(rows, ids, strict=True):
            d = result.dictionary[address]
            _require(not p & d and p + d == x, "reconstruction")
            used.add(d)
    _require(len(used) == result.lower, "word count")


def _compare(classes, required, stats):
    lower, count, optimum = _brute(classes, required)
    result = solve(classes, required)
    _require((result.lower, result.count) == (lower, count),
             (classes, required, lower, count, result))
    _check_rows(classes, required, result)
    stats["total"] += 1
    stats["infeasible"] += int(not count)
    stats["nonunique"] += int(count > 1)
    return optimum


def _exhaustive():
    stats = Counter()
    groups = [(rows, f) for n in range(1, 5) for rows in combinations(range(4), n)
              for f in range(4) if all(x & f == f for x in rows)]
    for group in combinations_with_replacement(groups, 3):
        classes, required = zip(*group)
        _compare(classes, required, stats)
    groups = [rows for n in range(1, 9) for rows in combinations(range(8), n)]
    for x, y in combinations_with_replacement(groups, 2):
        _compare((x, y), (0, 0), stats)
    print(f"direct: {stats['total']} cases, above L {stats['infeasible']}, "
          f"nonunique {stats['nonunique']}")


def _examples():
    bad = [[3, 7], [0, 3, 5, 6]]
    good = [[3, 7], [0, 3, 6, 7]]
    lists = _system(bad, [0, 0]).lists
    _require([values for _, _, values in lists] == [{0, 3}, {1, 2}], "two lists")
    _require(_compare(bad, (0, 0), Counter()) == 5 and solve(bad).lower == 4, "gap")
    fit = solve(good)
    _require(fit.count == 1 and fit.prototypes == (0, 0), "non-greedy")
    _compare([good[0] + [3], good[1]], (0, 0), Counter())
    _compare(good, (1, 0), Counter())
    _require(not solve(good, (1, 0)).count, "mandatory bit")
    # Local characterization for all distinct triples of four-bit words.
    total = friendly = 0
    for a, b, c in combinations(range(16), 3):
        total += 1
        majority = (a & b) | (a & c) | (b & c)
        values = {a, b, c}
        if majority in values:
            friendly += 1
            v, w = (x ^ majority for x in values if x != majority)
            _require(not v & w, "overlapping changes")
            decoded = {majority ^ (v * i) ^ (w * j) for i, j in product(range(2), repeat=2)
                       if not (i and j)}
            _require(decoded == values, "two selectors")
    print(f"examples: L 4, optimum 5 or 4, majority in list {friendly}/{total}")


def _encode(scopes, *, independent=False):
    """Duplicate every tag with its complement. Use a projected table per incidence."""
    variables = sorted(set().union(*map(set, scopes)))
    number = len(variables)
    bit = {v: 1 << i for i, v in enumerate(variables)}
    # Classes are ordered by variable, then constraint, then one common base.
    classes = [[] for _ in range(number + len(scopes) + 1)]
    variable_class = dict(zip(variables, classes))
    blocks = sum(1 + len(scope) for scope in scopes)
    full = (1 << (2 * blocks - 1).bit_length()) - 1

    def emit(first, target, owner, base, index):
        for tag in (index, full ^ index):
            prefix = tag << number
            first.append(prefix | target)
            owner.extend(prefix | d for d in base)

    index = 0
    for j, scope in enumerate(scopes):
        _require(len(set(scope)) == len(scope) == (2 if independent else 3), "width")
        local = classes[number + j]
        unit = [bit[v] for v in scope]
        mask = sum(unit)
        table = [0] + unit if independent else unit
        emit(local, mask, classes[-1], table, index)
        index += 1
        for v in scope:
            base = {bit[v] | (w & ~bit[v]) for w in table}
            emit(local, mask, variable_class[v], base, index)
            index += 1
    return variables, classes


def _check_reduction():
    cases = unsat = 0
    for n in (4, 5):
        triples = list(combinations(range(n), 3))
        for m in range(1, 5):
            for clauses in combinations(triples, m):
                variables, classes = _encode(clauses)
                count = 0
                for assignment in product(range(2), repeat=len(variables)):
                    truth = dict(zip(variables, assignment))
                    count += int(all(sum(truth[v] for v in clause) == 1 for clause in clauses))
                result = solve(classes)
                required = [0] * len(classes)
                raw = _system(classes, required)
                _require(len(raw.lists) == 8*m and all(len(c) == 3 for _, _, c in raw.lists),
                         "tag sizes")
                _require(sum(map(len, classes)) == 32*m, "rows")
                _require((result.lower, result.count) == (24*m, count), (clauses, result))
                _check_rows(classes, required, result)
                cases += 1
                unsat += int(count == 0)
    print(f"positive 1-in-3: {cases} formulas, {unsat} unsatisfiable")

    pairs = list(combinations(range(4), 2))
    cases = 0
    for m in range(1, len(pairs) + 1):
        for edges in combinations(pairs, m):
            variables, classes = _encode(edges, independent=True)
            count = 0
            for assignment in product(range(2), repeat=len(variables)):
                truth = dict(zip(variables, assignment))
                count += int(all(not (truth[v] and truth[w]) for v, w in edges))
            result = solve(classes)
            _require((result.lower, result.count) == (14*m, count), (edges, result))
            _require(sum(map(len, classes)) == 20*m, "independent rows")
            _check_rows(classes, [0] * len(classes), result)
            cases += 1
    print(f"independent sets: {cases} nonempty graphs, isolated vertices omitted")


def _prefix_pair():
    original = list(combinations(range(4), 3))
    required = [i << 12 for i in (*range(8), 255)]
    for repeated, flipped in ((False, ()), (True, ()), (False, (12,)), (False, (12, 19))):
        clauses = original.copy()
        if repeated:
            clauses[-1] = clauses[0]
        expected = 256 if repeated else 258 - len(flipped)
        _, classes = _encode(clauses)
        # 32 existing tags and 160 new tags in the base class only.
        classes[-1].extend(tag << 4 for tag in range(32, 192))
        for tag in flipped:
            i = classes[-1].index((tag << 4) | 2)
            classes[-1][i] ^= 2
        classes = [[prefix | row for row in rows]
                   for prefix, rows in zip(required, classes, strict=True)]
        _require(sum(map(len, classes)) == 288 and max(map(max, classes)).bit_length() == 20,
                 "prefix shape")
        choices = [len(tuple(_options(rows, p))) for rows, p in zip(classes, required)]
        _require(choices == [2] * 4 + [8] * 4 + [1], "65536 prototype choices")
        if not repeated and not flipped:
            reference = classes
        if flipped:
            for group, other in zip(reference, classes, strict=True):
                _require([(x >> 4) & 255 for x in group] == [(x >> 4) & 255 for x in other],
                         "same class and tag sizes")
            distance = sum((x ^ y).bit_count() for group, other in zip(reference, classes)
                           for x, y in zip(group, other))
            _require(distance == len(flipped), "changed bits")
        if len(flipped) != 1:
            for rows in classes:
                masks = set(rows)
                _require(all((x ^ (31 << 4)) in masks for x in rows if ((x >> 4) & 255) < 32),
                         "matched five-bit complement tags")
        result = solve(classes, required)
        _require((result.lower, result.count) == (256, int(expected == 256)), "prefix L")
        _require(_compare(classes, required, Counter()) == expected, "prefix optimum")
        # One true variable witnesses the optimum of each instance.
        shifts = [1, 0, 0, 0] + [int(0 in clause) for clause in clauses] + [0]
        prototypes = [reduce(and_, rows) ^ t for rows, t in zip(classes, shifts)]
        used = Counter()
        for word in {x ^ p for rows, p in zip(classes, prototypes) for x in rows}:
            used[word >> 4] += 1
        extra = {tag for tag, size in used.items() if size == 4}
        _require(extra == (set() if repeated else {12, 19} - set(flipped)), "extra tags")
        _require(sum(used.values()) == expected and len(used) == 192, "prefix witness")
    print("fixed prefix: 20 columns, 288 rows, 9 classes, L 256, optima 258 and 256")
    print("same shape: 0, 1, 2 bit changes, optima 258, 257, 256")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", required=True)
    parser.parse_args()
    _examples()
    _exhaustive()
    _check_reduction()
    _prefix_pair()
