"""Fixed-class disjoint residuals at and above half capacity.

See docs/HALF_RESIDUALS.md.  Only the Python standard library is needed.
"""

from argparse import ArgumentParser
from collections import Counter
from dataclasses import dataclass
from functools import reduce
from itertools import combinations, product
from operator import and_
from random import Random


@dataclass(frozen=True)
class _Class:
    common: int
    free: int
    words: frozenset


def _prepare(classes, capacity, required):
    if not classes or capacity < 1 or len(classes) != len(required):
        raise ValueError("need nonempty classes, positive capacity and one mask per class")
    groups = []
    for rows, must in zip(classes, required):
        if not rows or must < 0 or min(rows) < 0:
            raise ValueError("expected nonempty classes of nonnegative masks")
        common = reduce(and_, rows)
        if must & ~common:
            raise ValueError("mandatory bits must be common")
        words = set()
        for row in rows:
            words.add(row ^ common)
            if len(words) > capacity:
                return None
        if 1 < len(words) and 2 * len(words) < capacity:
            raise ValueError("a non-singleton is smaller than half capacity")
        groups.append(_Class(common, common ^ must, frozenset(words)))
    return groups


def _steps(words, free, group, capacity):
    """Stream legal children, retaining just one full placement if h > 0.

    At h == 0 the caller chose two distinct normalized sets and requires
    a shared word in this particular search.  No full shortcut is taken.
    """
    h = len(words) + len(group.words) - capacity
    need = max(h, 1)
    p = Counter(d & group.common for d in words)
    q = Counter(r & free for r in group.words)
    left = [a for a, hits in p.items() if hits >= need and not a & ~group.free]
    right = [b for b, hits in q.items() if hits >= need]
    new_free = free & group.free
    if h > 0:
        for a in left:
            if p[a] >= len(group.words) and all((r | a) in words for r in group.words):
                yield a, 0, words, new_free
                return
    for a, b in product(left, right):
        joined = {d | b for d in words}
        joined.update(r | a for r in group.words)
        if len(joined) <= len(words) + len(group.words) - need:
            yield a, b, joined, new_free


def _finish(groups, singletons, capacity, words, order=(), path=()):
    # Start with an empty common shift on the non-singletons.  If there
    # is room, zero works for every singleton simultaneously.
    shifts = [0] * len(groups)
    if len(words) == capacity:
        for i in singletons:
            t = next((d for d in words if not d & ~groups[i].free), None)
            if t is None:
                return None
            shifts[i] = t
    common = 0
    for i, (a, b) in zip(reversed(order), reversed(path), strict=True):
        shifts[i] = a | common
        common |= b
    prototypes = [group.common ^ t for group, t in zip(groups, shifts)]
    used = {r | t for group, t in zip(groups, shifts) for r in group.words}
    return prototypes, used


def _search(groups, singletons, capacity, order):
    # Each iterator represents one depth.  The dummy root shift (0,0)
    # recovers the shift of the first class when unwinding a solution.
    pivot = groups[order[0]]
    stack = [iter(((0, 0, pivot.words, pivot.free),))]
    path = []
    while stack:
        step = next(stack[-1], None)
        if step is None:
            stack.pop()
            if path:
                path.pop()
            continue
        a, b, words, free = step
        if len(stack) == len(order):
            result = _finish(groups, singletons, capacity, words, order, path + [(a, b)])
            if result is not None:
                return result
        else:
            group = groups[order[len(stack)]]
            path.append((a, b))
            stack.append(_steps(words, free, group, capacity))
    return None


def solve(classes, capacity, required=None):
    """Return (prototypes, used residuals) or None, not the assignment count.

    Every non-singleton class must have at least capacity / 2 distinct rows.
    Rows, prototypes and optional mandatory bits are nonnegative integer masks.
    """
    if required is None:
        required = [0] * len(classes)
    groups = _prepare(classes, capacity, required)
    if groups is None:
        return None
    many = [i for i, v in enumerate(groups) if len(v.words) > 1]
    singles = [i for i, v in enumerate(groups) if len(v.words) == 1]
    if not many:
        return _finish(groups, singles, capacity, set())
    p = max(many, key=lambda i: len(groups[i].words))
    if 2 * len(groups[p].words) > capacity:
        order = [p] + [i for i in many if i != p]
        return _search(groups, singles, capacity, order)

    # Exactly half.  If two other distinct types both avoid p, their
    # actual dictionaries both fill its complement, so their types agree.
    representatives = [p]
    for i in many:
        if all(groups[i].words != groups[j].words for j in representatives):
            representatives.append(i)
            if len(representatives) == 3:
                break
    if len(representatives) < 3:
        zero = set().union(*(groups[j].words for j in representatives))
        answer = _finish(groups, singles, capacity, zero)
        if answer is not None:
            return answer
    for j in representatives[1:]:
        order = [p, j] + [i for i in many if i != p and i != j]
        answer = _search(groups, singles, capacity, order)
        if answer is not None:
            return answer
    return None


def _require(test, message):
    if not test:
        raise AssertionError(message)


def _direct(classes, capacity, required):
    # Exhaust *original prototypes*, including those of singleton classes.
    # This oracle knows no normalized words, shifts or overlap thresholds.
    possibilities = []
    for rows, must in zip(classes, required):
        limit = 1 << max(rows).bit_length()
        possibilities.append([
            {row - p for row in rows} for p in range(limit)
            if p & must == must and all(p & row == p for row in rows)
        ])
    return sum(len(set().union(*choice)) <= capacity
               for choice in product(*possibilities))


def _compare(classes, capacity, required=None):
    if required is None:
        required = [0] * len(classes)
    count = _direct(classes, capacity, required)
    answer = solve(classes, capacity, required)
    _require(bool(count) == (answer is not None), (classes, capacity, required, count))
    if answer is not None:
        prototypes, used = answer
        expected = set()
        for rows, must, p in zip(classes, required, prototypes, strict=True):
            _require(must & p == must, "missing mandatory bit")
            for row in rows:
                residual = row ^ p
                _require(p + residual == row and not p & residual, "bad reconstruction")
                expected.add(residual)
        _require(used == expected and len(used) <= capacity, "bad used dictionary")
    return count


def _weight(size, capacity):
    x = 1 + capacity - size
    return x * x + (x if 2 * size == capacity + 2 else 0)


def _check_steps():
    # Independent two-class oracle: remove the shared shift by requiring
    # disjoint shifts.  Check the actual children as well as the weight.
    catalog = []
    for size in range(2, 5):
        for rows in combinations(range(8), size):
            common = reduce(and_, rows)
            for must in range(8):
                if must & ~common == 0:
                    catalog.append(_prepare([rows], 4, [must])[0])
    checked = fixed = first = 0
    for pivot, group in product(catalog, repeat=2):
        M, n = len(pivot.words), len(group.words)
        if M < n:
            continue
        h = M + n - 4
        if not h and pivot.words == group.words:
            continue
        expected = {}
        for a, b in product(range(8), repeat=2):
            if a & ~group.free or b & ~pivot.free or a & b:
                continue
            left = {r | a for r in group.words}
            right = {d | b for d in pivot.words}
            if left & right and len(left | right) <= 4:
                expected[a, b] = left | right
        found = list(_steps(pivot.words, pivot.free, group, 4))
        got = {(a, b): words for a, b, words, _ in found}
        _require(len(got) == len(found), "duplicate child")
        for a, b, words, free in found:
            _require(words == expected[a, b] and not reduce(and_, words), "child")
            _require(free == pivot.free & group.free, "shared bits")
        if h and any(len(words) == M for words in expected.values()):
            fixed += 1
            _require(len(got) == 1 and len(next(iter(got.values()))) == M, "full")
            _require(all(b == 0 for a, b in expected), "unexpected nonzero b")
        else:
            _require(got == expected, "lost a pair")
        weight = sum(_weight(len(words), 4) for words in got.values())
        if h:
            _require(weight <= _weight(M, 4), "weight")
        else:
            first += 1
            _require(weight <= 6 * M * M, "first pair weight")
        checked += 1
    print(f"steps: {checked}, initial pairs: {first}, full shortcuts: {fixed}")


def check():
    fixtures = [
        (4, [[4, 5, 6], [0, 1], [4, 8]], None, 0),
        (4, [[2, 3], [4, 5], [3, 4], [2, 5]], None, 1),
        (6, [[0, 1, 4, 8], [4, 5, 6], [0, 5, 6]], None, 1),
        (4, [[0, 1], [2, 4], [1, 4]], None, 1),
        (4, [[5, 6], [5, 8], [0]], None, 1),
        (4, [[5, 6], [5, 8], [0]], [4, 0, 0], 0),
        (4, [[0, 1]] + [[2, 3]] * 7, None, 128),
        (4, [[0, 1, 2, 3]] + [[2, 3]] * 7, None, 128),
        (7, [[16, 17, 24, 25], [24, 25, 26, 27], [0, 16, 17, 26]], None, 1),
    ]
    for capacity, classes, required, expected in fixtures:
        _require(_compare(classes, capacity, required) == expected, ("example", classes))
    _require(solve([[0, 1, 2]], 2) is None, "over capacity")
    try:
        solve([[0, 1]], 5)
    except ValueError:
        pass
    else:
        raise AssertionError("accepted a class smaller than half")
    print(f"examples: {len(fixtures)}, plus capacity and precondition checks")
    _check_steps()
    # K = 256, M = 129, n = 128, h = 1.  The two fields have 8 and
    # 7 bits.  Every surviving pair makes exactly one common word.
    classes = [[(a << 7) | 127 for a in range(129)],
               [(255 << 7) | b for b in range(128)]]
    pivot, group = _prepare(classes, 256, [0, 0])
    tags = set()
    for a, b, words, _ in _steps(pivot.words, pivot.free, group, 256):
        _require(len(words) == 256 and (a | b) in words, "saturated pair")
        tags.add((a >> 7, b))
    _require(tags == set(product(range(129), range(128))), "boundary rectangle")
    _require(len(tags) == _weight(129, 256), "sharp weight")
    print(f"K=256: {len(tags)} saturated pairs")
    catalog = []
    for mask in range(1, 16):
        rows = [i for i in range(4) if mask >> i & 1]
        for must in range(4):
            if all(must & row == must for row in rows):
                catalog.append((rows, must))
    cases = feasible = 0
    for triplet in product(catalog, repeat=3):
        classes, required = zip(*triplet)
        feasible += bool(_compare(classes, 4, required))
        cases += 1
    print(f"exhaustive 2-bit triples: {cases}, feasible: {feasible}")
    cases = feasible = 0
    for classes in product(combinations(range(8), 2), repeat=3):
        feasible += bool(_compare(classes, 4))
        cases += 1
    print(f"exhaustive 3-bit half-sized triples: {cases}, feasible: {feasible}")
    random = Random(107)
    feasible = 0
    for trial in range(1200):
        capacity = random.randrange(2, 11)
        half = (capacity + 1) // 2
        classes, required = [], []
        for _ in range(random.randrange(2, 6)):
            n = half if trial % 2 else random.randint(half, capacity)
            if random.randrange(5) == 0:
                n = 1
            rows = random.sample(range(16), n)
            rows.append(random.choice(rows))
            classes.append(rows)
            required.append(reduce(and_, rows) & random.randrange(16))
        feasible += bool(_compare(classes, capacity, required))
    print(f"random 4-bit inputs: 1200, feasible: {feasible}")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="run small direct comparisons")
    args = parser.parse_args()
    if args.check:
        check()
    else:
        parser.print_help()
