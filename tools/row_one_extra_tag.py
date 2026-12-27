"""One extra dictionary word when every immutable tag has b_u = 1.

See docs/ONE_EXTRA_TAG.md.  The solver contracts the constraints shared by
candidate tags.  The reference check enumerates the original prototypes.
"""

from argparse import ArgumentParser
from dataclasses import dataclass
from functools import reduce
from itertools import product
from operator import and_, or_
from random import Random


@dataclass(frozen=True)
class _Instance:
    common: tuple
    required: tuple
    universe: int
    immutable: int
    tags: tuple
    graph: list


def _prepare(classes, required):
    if not classes or any(not rows or min(rows) < 0 for rows in classes):
        raise ValueError("need nonempty classes of nonnegative masks")
    common = tuple(reduce(and_, rows) for rows in classes)
    must = (0,) * len(common) if required is None else tuple(required)
    if len(common) != len(must) or any(f < 0 or f & ~a for f, a in zip(must, common)):
        raise ValueError("invalid mandatory masks")
    universe = reduce(or_, (reduce(or_, rows) for rows in classes))
    movable = reduce(or_, (a ^ f for a, f in zip(common, must)))
    immutable = universe ^ movable
    graph = [[] for _ in classes]
    tags = {}
    for i, rows in enumerate(classes):
        labels = {}
        for x in rows:
            u = (x ^ common[i]) & immutable
            if labels.setdefault(u, x) != x:
                raise ValueError("every tag must have b_u = 1")
        for u, x in labels.items():
            if u not in tags:
                tags[u] = len(graph)
                graph.append([])
            v = tags[u]
            graph[i].append((v, x))
            graph[v].append((i, x))
    return _Instance(common, must, universe, immutable, tuple(tags), graph)


def _path(i, j, parent):
    """Simple path in the spanning tree; the endpoints may coincide."""
    first = []
    while i is not None:
        first.append(i)
        i = parent[i]
    path_set = set(first)
    last = []
    while j not in path_set:
        last.append(j)
        j = parent[j]
    return first[:first.index(j) + 1] + last[::-1]


def _xor(graph, skip=None, witness=None):
    """Return labels with root zero, components and a spanning forest."""
    value = [None] * len(graph)
    owner = [None] * len(graph)
    parent = [None] * len(graph)
    count = 0
    for root in range(len(graph)):
        if root == skip or value[root] is not None:
            continue
        value[root] = 0
        owner[root] = count
        stack = [root]
        while stack:
            v = stack.pop()
            for w, x in graph[v]:
                if w == skip:
                    continue
                z = value[v] ^ x
                if value[w] is None:
                    value[w] = z
                    owner[w] = count
                    parent[w] = v
                    stack.append(w)
                elif value[w] != z:
                    if witness is not None:
                        witness.extend(_path(v, w, parent))
                    return None
        count += 1
    return value, owner, count, parent


def _orient(patterns, free, universe):
    """Two words for the omitted tag.  Return the common prototype bits."""
    ones = zeros = 0
    for c, rows in patterns.items():
        for row in rows:
            ones |= row
            zeros |= universe & ~free[c] & ~row
    delta = ones & zeros

    # A variable z_c selects the word for the first pattern.  Each
    # varying bit j has a variable d_0[j].  Fixed bits impose XOR edges.
    equations = [[] for _ in free]
    index = {}
    for c, rows in patterns.items():
        if len(rows) == 2 and rows[0] ^ rows[1] != delta:
            return None
        bits = delta & ~free[c]
        while bits:
            bit = bits & -bits
            bits ^= bit
            if bit not in index:
                index[bit] = len(equations)
                equations.append([])
            j = index[bit]
            rhs = int(bool(rows[0] & bit))
            equations[c].append((j, rhs))
            equations[j].append((c, rhs))
    result = _xor(equations)
    if result is None:
        return None
    values = result[0]
    d0 = ones & ~delta
    for bit, j in index.items():
        if values[j]:
            d0 |= bit
    words = d0, d0 ^ delta
    # M_iu is one on the entire free mask, so the prototype takes the
    # complement of the selected word there, even for a singleton class.
    return [h & ~words[values[c]] if c in patterns else 0
            for c, h in enumerate(free)]


def _propagate(graph, movable, fixed, universe, skip=None, witness=None):
    """Each left variable is fixed[i] plus any subset of movable[i]."""
    result = _xor(graph, skip, witness)
    if result is None:
        return None
    value, owner, count, parent = result
    roots = [0] * count
    free = [universe] * count
    for i, (w, f) in enumerate(zip(movable, fixed)):
        c = owner[i]
        mask = universe ^ w
        want = (value[i] ^ f) & mask
        conflict = (roots[c] ^ want) & mask & ~free[c]
        if conflict:
            if witness is not None:
                bit = conflict & -conflict
                j = next(j for j in range(i) if owner[j] == c
                         and not movable[j] & bit
                         and (value[j] ^ fixed[j] ^ want) & bit)
                witness.extend(_path(i, j, parent))
            return None
        roots[c] |= want
        free[c] &= ~mask
    base = [value[i] ^ roots[owner[i]] for i in range(len(movable))]
    return base, owner, free


def _extra(labels, free, universe):
    patterns = {}
    for c, y in labels:
        row = y & ~free[c]
        rows = patterns.setdefault(c, [])
        if row not in rows:
            if len(rows) == 2:
                return None
            rows.append(row)
    return _orient(patterns, free, universe)


def _candidate(data, skip, witness=None):
    movable = [a ^ f for a, f in zip(data.common, data.required)]
    result = _propagate(data.graph, movable, data.required, data.universe, skip, witness)
    if result is None:
        return None
    prototypes, owner, free = result
    if skip is not None:
        labels = ((owner[i], x ^ prototypes[i]) for i, x in data.graph[skip])
        extra = _extra(labels, free, data.universe)
        if extra is None:
            return None
        for i in range(len(prototypes)):
            prototypes[i] |= extra[owner[i]]
    used = {x ^ p for i, p in enumerate(prototypes) for _, x in data.graph[i]}
    return prototypes, used


def _contract(free, keep, close, universe):
    """Enforce one word at each closed tag, preserving all pending edges."""
    graph = [[] for _ in range(len(free) + len(close))]
    for v, (_, labels) in enumerate(close, len(free)):
        for i, x in labels:
            graph[i].append((v, x))
            graph[v].append((i, x))
    result = _propagate(graph, free, [0] * len(free), universe)
    if result is None:
        return None
    base, owner, remaining = result
    mapping = {}
    active, pending = [], []
    for v, labels in keep:
        edges = []
        for i, x in labels:
            c = owner[i]
            if c not in mapping:
                mapping[c] = len(active)
                active.append(remaining[c])
            # Parallel edges can demand two different words at this tag.
            edges.append((mapping[c], x ^ base[i]))
        pending.append((v, edges))
    return active, pending


def _split_vertices(data, candidates):
    """Test many choices of the split tag by divide and conquer."""
    if not candidates:
        return
    free = [a ^ f for a, f in zip(data.common, data.required)]
    keep, close = [], []
    for v in range(len(data.common), len(data.graph)):
        labels = [(i, x ^ data.required[i]) for i, x in data.graph[v]]
        (keep if v in candidates else close).append((v, labels))
    stack = [_contract(free, keep, close, data.universe)]
    while stack:
        node = stack.pop()
        if node is None:
            continue
        free, tags = node
        if len(tags) == 1:
            v, labels = tags[0]
            if _extra(labels, free, data.universe) is not None:
                yield v
        else:
            mid = len(tags) // 2
            left, right = tags[:mid], tags[mid:]
            stack.append(_contract(free, right, left, data.universe))
            stack.append(_contract(free, left, right, data.universe))


def solve(classes, capacity=None, required=None):
    """Return (prototypes, used dictionary) or None, for capacity <= L+1.

    With capacity omitted, try L first and then L+1.  Rows and optional
    mandatory prototype subsets are nonnegative integer masks.
    """
    data = _prepare(classes, required)
    lower = len(data.tags)
    if capacity is None:
        capacity = lower + 1
    if capacity < 1 or capacity > lower + 1:
        raise ValueError("expected capacity in 1..L+1")
    if capacity < lower:
        return None
    witness = []
    answer = _candidate(data, None, witness)
    if answer is not None or capacity == lower:
        return answer
    candidates = {v for v in witness if v >= len(data.common)}
    v = next(_split_vertices(data, candidates), None)
    return None if v is None else _candidate(data, v)


def _require(test, message):
    if not test:
        raise AssertionError(message)


def _raw_projection(classes, required):
    # Test each bit separately.  Use F_i itself as the prototype, rather
    # than stripping the AND of the class as in the solver.
    universe = reduce(or_, (x for rows in classes for x in rows))
    immutable = 0
    for j in range(universe.bit_length()):
        bit = 1 << j
        if universe & bit and not any(
                not f & bit and all(x & bit for x in rows)
                for rows, f in zip(classes, required)):
            immutable |= bit
    tags = set()
    for rows, f in zip(classes, required):
        block = {(x - f) & immutable for x in rows}
        if len(block) != len(set(rows)):
            return None
        tags.update(block)
    return immutable, tags


def _direct(classes, required, immutable):
    # Enumerate every prototype that is a subset of each input row.
    # Dictionary words are obtained by ordinary integer subtraction.
    choices = []
    for rows, f in zip(classes, required):
        limit = 1 << max(rows).bit_length()
        choices.append([{x - p for x in rows} for p in range(limit)
                        if p & f == f and all(p & x == p for x in rows)])
    best = None
    feasible = set()
    for parts in product(*choices):
        dictionary = set().union(*parts)
        if best is None or len(dictionary) < best:
            best = len(dictionary)
        counts = {}
        for d in dictionary:
            u = d & immutable
            counts[u] = counts.get(u, 0) + 1
        if len(dictionary) == len(counts):
            feasible.add(None)
        elif len(dictionary) == len(counts) + 1:
            feasible.add(next(u for u in counts if counts[u] == 2))
    return best, feasible


def _verify(classes, data, answer, tag):
    prototypes, used = answer
    actual = set()
    for rows, f, p in zip(classes, data.required, prototypes, strict=True):
        _require(p & f == f, "missing mandatory bit")
        for x in rows:
            d = x ^ p
            _require(not p & d and p + d == x, "not disjoint addition")
            actual.add(d)
    _require(used == actual, "dictionary mismatch")
    counts = {}
    for d in actual:
        u = d & data.immutable
        counts[u] = counts.get(u, 0) + 1
    _require(counts.keys() == set(data.tags), "projection mismatch")
    _require(all(n <= 1 + (u == tag) for u, n in counts.items()), "invalid split")


def _compare(classes, required=None):
    data = _prepare(classes, required)
    _require((data.immutable, set(data.tags)) == _raw_projection(classes, data.required),
             "incorrect immutable projection")
    best, feasible = _direct(classes, data.required, data.immutable)
    lower = len(data.tags)
    witness = []
    _candidate(data, None, witness)
    all_tags = set(range(len(classes), len(data.graph)))
    found = {data.tags[v - len(classes)] for v in _split_vertices(data, all_tags)}
    _require(found == (set(data.tags) if None in feasible else feasible), "batch split")
    if None not in feasible:
        candidates = [data.tags[v - len(classes)] for v in witness if v >= len(classes)]
        _require(feasible <= set(candidates), "missing tag on the witness")
        _require(1 <= len(candidates) <= min(lower, len(classes)), "witness bound")
        _require(len(set(witness)) == len(witness), "not a simple path")
    for j, tag in enumerate((None,) + data.tags):
        skip = None if tag is None else len(classes) + j - 1
        answer = _candidate(data, skip)
        expected = None in feasible or tag in feasible
        _require((answer is not None) == expected, (classes, required, tag, best))
        if answer is not None:
            _verify(classes, data, answer, tag)
    answer = solve(classes, required=required)
    _require((answer is not None) == (best <= lower + 1), "wrong decision")
    if answer is not None:
        _require(len(answer[1]) == best, "not minimal")
    return best - lower


def check():
    examples = [
        ([[34, 42, 34], [3, 10], [3, 5]], [32, 0, 0], 1),
        ([[34, 42, 34], [3, 10], [3, 5]], [32, 2, 0], 2),
        ([[2, 10], [3, 10], [1, 5], [3, 17]], None, 2),
        ([[4, 12], [3, 17], [7, 34]], None, 2),
        ([[0, 4], [1, 4], [2, 4], [3]], None, 2),
        ([[1, 3, 5, 9, 17], [1, 2]], None, 1),
        ([[0, 0], [0]], None, 0),
    ]
    for classes, must, gap in examples:
        _require(_compare(classes, must) == gap, ("example", classes))
    classes, must, _ = examples[0]
    _require(solve(classes, 2, must) is None and solve(classes, 3, must) is None,
             "lower-bound decision")
    _require(solve(classes, 4, must) is not None, "one-extra decision")
    for classes, cap, must in [([[0, 1], [1]], None, None), ([[1]], 3, None),
                               ([[1]], 1, [2]), ([[]], 1, None)]:
        try:
            solve(classes, cap, must)
        except ValueError:
            continue
        raise AssertionError("invalid input accepted")
    print(f"examples: {len(examples)}, plus capacity and precondition checks")
    catalog = []
    for subset in range(1, 16):
        rows = [x for x in range(4) if subset >> x & 1]
        for f in range(4):
            if all(f & x == f for x in rows):
                catalog.append((rows, f))
    gaps = [0, 0, 0]
    outside = 0
    for triplet in product(catalog, repeat=3):
        classes, required = zip(*triplet)
        if _raw_projection(classes, required) is None:
            try:
                _prepare(classes, required)
            except ValueError:
                outside += 1
                continue
            raise AssertionError("accepted a nonunique tag block")
        gaps[min(2, _compare(classes, required))] += 1
    print(f"2-bit triples: gaps 0,1,>=2: {gaps}, outside: {outside}")
    random = Random(231)
    gaps = [0, 0, 0]
    for _ in range(1200):
        classes, required = [], []
        for _ in range(random.randrange(2, 6)):
            tags = random.sample(range(4), random.randrange(1, 5))
            rows = [(t << 3) | random.randrange(8) for t in tags]
            rows.append(random.choice(rows))
            classes.append(rows)
            required.append(reduce(and_, rows) & (24 | random.randrange(8)))
        gaps[min(2, _compare(classes, required))] += 1
    print(f"5-bit random: gaps 0,1,>=2: {gaps}")

    tags = [0]
    for i in range(1, 128):
        tags.extend((2 * i, 256 * i))
    classes = [[u + 1, tags[(i + 1) % len(tags)] + 1] for i, u in enumerate(tags)]
    classes[0][0] = 0
    data = _prepare(classes, None)
    witness = []
    _require(_candidate(data, None, witness) is None, "expected inconsistent cycle")
    candidates = {v for v in witness if v >= len(classes)}
    _require(len(candidates) == 255 and set(data.tags) == set(tags), "too few tags")
    _require(set(_split_vertices(data, candidates)) == candidates, "cycle split")
    for v in candidates:
        _verify(classes, data, _candidate(data, v), data.tags[v - len(classes)])
    _require(len(solve(classes, 256)[1]) == 256, "cycle optimum")
    print("15-bit cycle: 510 rows, L=255, optimum=256, feasible splits=255")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="compare every possible split")
    args = parser.parse_args()
    if args.check:
        check()
    else:
        parser.print_help()
