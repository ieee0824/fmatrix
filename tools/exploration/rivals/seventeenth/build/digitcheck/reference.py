"""A deliberately small-input oracle for the digit difference cost model."""

from itertools import product
from random import Random

if __package__:
    from .solver import solve
else:
    from solver import solve


def _paths(m, path=(1,)):
    """Enumerate all ordered factorizations with at least two stages."""
    if path[-1] == m:
        if len(path) >= 3:
            yield path
        return
    for radix in range(9, 1, -1):
        nxt = path[-1] * radix
        if m % nxt == 0:
            yield from _paths(m, path + (nxt,))


def _parent_choices(path, mode):
    # At j=1 both parents coincide. True means reset; False means step.
    slots = [(u, j) for u, v in zip(path, path[1:]) for j in range(2, v // u)]
    if mode == "reset" or mode == "step":
        yield dict.fromkeys(slots, mode == "reset")
    else:
        for flags in product((False, True), repeat=len(slots)):
            yield dict(zip(slots, flags))


def _tree(rows, path, reset):
    """Actually trace all paths in the tree; no patch interval formula."""
    parent = [0] * len(rows)
    classes = {}
    for t in range(1, len(rows)):
        i = max(index for index, u in enumerate(path) if t % u == 0)
        u, v = path[i:i + 2]
        j = (t % v) // u
        parent[t] = t - (j if reset.get((u, j), True) else 1) * u
        delta = tuple(x - y for x, y in zip(rows[t], rows[parent[t]]))
        classes.setdefault((u, j), []).append((t, delta))
    reached = [0] * len(rows)
    for t in range(1, len(rows)):
        while t:
            reached[t] += 1
            t = parent[t]
    return classes, reached


def _literal_cost(samples, reached, k, penalty):
    # Every ternary center, including centers absent from the samples.
    best = None
    for center in product((-1, 0, 1), repeat=k):
        stored = 1 + sum(abs(d) for d in center)
        affected = patches = 0
        for t, delta in samples:
            if delta != center:
                stored += 4 + sum(abs(d - c) for d, c in zip(delta, center))
                affected += reached[t]
                patches += 1
        key = (stored + penalty * affected, affected, patches)
        if best is None or key < best:
            best = key
    return best


def brute_force(a: bytes, m: int, k: int, mode: str):
    """Exhaust all paths, parent maps and cuts, trying 3**k centers per class.

    Intended for tiny matrices only. Once the tree is fixed, class costs
    add independently, so their minimizations may be separated exactly.
    """
    if mode not in ("reset", "step", "mix", "work"):
        raise ValueError("unknown mode")
    if not (0 < m <= 65535 and 0 < k <= 128 and len(a) == m * k):
        raise ValueError("invalid shape")
    if any(x not in (0, 1) for x in a):
        raise ValueError("a must be binary")
    rows = [a[t*k:(t+1)*k] for t in range(m)]
    penalty = 8 if mode == "work" else 0
    best_key = answer = None
    for path in _paths(m):
        for reset in _parent_choices(path, mode):
            classes, reached = _tree(rows, path, reset)
            score = 4 + sum(rows[0]) + 2 * (len(path) - 1)
            affected = patches = 0
            for samples in classes.values():
                extra, nrows, count = _literal_cost(samples, reached, k, penalty)
                score += extra
                affected += nrows
                patches += count
            for q in reversed(path[1:-1]):
                work = 8 * (q + m // q)
                key = (score + work, affected, patches, q)
                if best_key is None or key < best_key:
                    best_key = key
                    answer = (key[0], key[0] - penalty * affected, work,
                              affected, patches)
    return answer


def compare(a: bytes, m: int, k: int, mode: str):
    """Compare both algorithms and return the result, including None."""
    actual = solve(a, m, k, mode)
    expected = brute_force(a, m, k, mode)
    if actual != expected:
        raise AssertionError((m, k, mode, a, actual, expected))
    return actual


def selfcheck():
    """Return number of checks; no downloads, input files or subprocesses."""
    modes = ("reset", "step", "mix", "work")
    checked = 0
    # The only cut at m=4 is q=2. A zero center can cost less than an
    # observed difference, even though it requires an extra patch.
    for mode in modes:
        weighted = mode == "work"
        for a, k, expected in (
            (bytes(4), 1, (42, 42, 32, 0, 0)),
            (bytes([0, 0, 0, 1]), 1, (55 if weighted else 47, 47, 32, 1, 1)),
            (bytes([0, 1, 1, 0]), 1, (58 if weighted else 50, 50, 32, 1, 1)),
            (bytes([1]) * 512, 128, (170, 170, 32, 0, 0)),
            (bytes(8) + bytes([1]) * 16 + bytes(8), 8,
             (86, 78, 32, 1, 1) if weighted else (74, 74, 32, 2, 2)),
        ):
            actual = solve(a, 4, k, mode)
            if actual != expected:
                raise AssertionError((mode, a, actual, expected))
            checked += 1

        # Radix 4 first. A step at j=2 and a reset at j=3 make both
        # differences zero. Either uniform policy needs one more byte.
        a = bytes([0, 1, 1, 0]) * 2
        size = 61 if mode in ("mix", "work") else 62
        actual = compare(a, 8, 1, mode)
        if actual != (size, size, 48, 0, 0):
            raise AssertionError((mode, a, actual))
        checked += 1

    # All binary 4x2 and 6x1 matrices. The latter permits both orders of
    # the factors and distinct parents at j=2.
    for m, k in ((4, 2), (6, 1)):
        for bits in range(1 << (m * k)):
            a = bytes((bits >> t) & 1 for t in range(m * k))
            for mode in modes:
                compare(a, m, k, mode)
                checked += 1

    # Include no-cut cases, composite radices up to 9, repeated prime
    # factors, different cuts, and corrections with overlapping subtrees.
    rng = Random(271828)
    for m, k in ((1, 1), (2, 2), (7, 1), (22, 1),
                 (8, 3), (9, 3), (10, 2), (12, 3), (14, 2),
                 (16, 2), (18, 1), (20, 2), (24, 1), (25, 1)):
        a = bytes(rng.randrange(2) for _ in range(m * k))
        for mode in modes:
            compare(a, m, k, mode)
            checked += 1
    return checked
