"""Sample-only recognition of anonymous column groups for three layouts.

The detector gets sampled row masks and the active column indices only.
The optional archive check reads just 8 x 64 rows from each PMM1 fixture.
The generator seed is used by the independent comparison, never by detect().
"""
from collections import Counter, defaultdict
from itertools import combinations
from math import comb
from pathlib import Path
from random import Random
from struct import unpack_from
import sys

P = 8191
TEMPLATES = {32: (4, (2,) * 8), 36: (6, (3, 3, 3, 3, 2, 2)), 40: (5, (2,) * 8)}


def constraints(window, columns):
    """Stand-in for the already available common.basis in repairChart."""
    n = len(columns)
    pivots = {}
    for mask in window:
        v = [(mask >> j) & 1 for j in columns] + [1]
        for p, base in pivots.items():
            if v[p]:
                scale = v[p]
                v = [(x - scale * y) % P for x, y in zip(v, base)]
        if not any(v):
            continue
        j = next(i for i, x in enumerate(v) if x)
        inverse = pow(v[j], -1, P)
        v = tuple(a * inverse % P for a in v)
        for p, base in pivots.items():
            if base[j]:
                pivots[p] = tuple((x - base[j] * y) % P for x, y in zip(base, v))
        pivots[j] = v
    for j in range(n + 1):
        if j not in pivots:
            # The affine constant is immaterial to equality of directions.
            yield tuple((int(i == j) - (pivots[i][j] if i in pivots else 0)) % P
                        for i in range(n))


def rook(columns, sig):
    pair_sums = defaultdict(list)
    for a, b in combinations(columns, 2):
        total = tuple((x + y) % P for x, y in zip(sig[a], sig[b]))
        pair_sums[total].append((a, b))
    if Counter(map(len, pair_sums.values())) != Counter({1: 180, 2: 225}):
        return
    neighbors = {i: set() for i in columns}
    for pairs in pair_sums.values():
        if len(pairs) == 1:
            a, b = pairs[0]
            neighbors[a].add(b)
            neighbors[b].add(a)
    if any(len(v) != 10 for v in neighbors.values()):
        return
    a = columns[0]
    produced = set()
    for b in sorted(neighbors[a]):
        first = {a, b} | (neighbors[a] & neighbors[b])
        if len(first) != 6 or frozenset(first) in produced:
            continue
        produced.add(frozenset(first))
        groups = [frozenset({i} | (neighbors[i] - first)) for i in sorted(first)]
        if all(len(g) == 6 for g in groups) and len(set().union(*groups)) == 36:
            yield groups


def split_by_counts(classes, width, rows, retry=False):
    """Heuristic for merged signatures. No guessed relation proves a row."""
    active = set().union(*classes)
    occ = {x: sum(((r >> x) & 1) << j for j, r in enumerate(rows)) for x in active}
    m = len(rows)
    cnt = {x: occ[x].bit_count() for x in active}
    out = []
    for group in classes:
        if len(group) % width:
            return None
        left = set(group)
        while len(left) > width:
            x = min(left)
            best = sorted(left - {x}, key=lambda y: (m * (occ[x] & occ[y]).bit_count()
                                                       - cnt[x] * cnt[y], y))
            pool = best if retry and comb(len(best), width-1) <= 512 else best[:width + 2]
            candidates = (frozenset((x,) + c) for c in combinations(pool, width - 1))

            def score(g):
                lo = mid = hi = 0
                for i in g:
                    v = occ[i]
                    hi ^= lo & mid & v
                    mid ^= lo & v
                    lo ^= v
                # The current templates seek 2 or 3 ones per group.
                return max((mid & ~hi & lo).bit_count(), (mid & ~hi & ~lo).bit_count())

            winner = max(candidates, key=score)
            out.append(winner)
            left.difference_update(winner)
        out.append(frozenset(left))
    return out


def detect(windows, columns, retry=False):
    width, target = TEMPLATES[len(columns)]
    rows = [x for window in windows for x in window]
    equations = [v for window in windows for v in constraints(window, columns)]
    sig = {x: tuple(v[i] for v in equations) for i, x in enumerate(columns)}
    classes = defaultdict(set)
    for j in columns:
        classes[sig[j]].add(j)

    def counts(groups):
        if groups is None or len(groups) != len(target):
            return None
        found = []
        for g in groups:
            mask = sum(1 << j for j in g)
            [(d, votes)] = Counter((r & mask).bit_count() for r in rows).most_common(1)
            if 2 * votes <= len(rows):
                return None
            found.append((d, frozenset(g)))
        if sorted(d for d, _ in found) != sorted(target):
            return None
        return frozenset(found)

    if all(len(group) == width for group in classes.values()):
        result = counts(classes.values())
        if result:
            return "equal", result
    if len(columns) == 36 and len(classes) == 36:
        for groups in rook(columns, sig):
            result = counts(groups)
            if result:
                return "rook", result
    groups = split_by_counts(tuple(classes.values()), width, rows, retry)
    if groups is not None:
        result = counts(groups)
        if result:
            return "split", result
    return "decline", None


def check_archive(root):
    families = ("eight4", "eight5", "six6", "grid36")
    changes = ("clean", "dirty", "near", "mixed")
    totals = Counter()
    for file in sorted(root.glob("repair-*.pmm1")):
        _, family, kind, size = file.stem.split("-")
        with file.open("rb") as stream:
            m, k, n = unpack_from("<3I", stream.read(64), 36)
            assert (m, k, n) == (int(size), 128, 4)
            windows = []
            for block in range(8):
                stream.seek(64 + block * (m - 64) // 7 * k)
                data = stream.read(64 * k)
                windows.append([sum((x << j) for j, x in enumerate(data[i:i+k]) if x)
                                for i in range(0, len(data), k)])
        active = 0
        for window in windows:
            for row in window:
                active |= row
        columns = [j for j in range(k) if active & (1 << j)]
        route, result = detect(windows, columns)
        # Compare only after detection. The seed is not an input to the fit.
        seed = 202701050000 + 100*m + 4*families.index(family) + changes.index(kind)
        image = Random(seed).sample(range(128), len(columns))
        assert sorted(image) == columns
        w, counts = TEMPLATES[len(columns)]
        choices = [frozenset((d, frozenset(image[w*i:w*i+w])) for i, d in enumerate(counts))]
        if family == "grid36":
            choices.append(frozenset((d, frozenset(image[j::6])) for j, d in enumerate(counts)))
        ok = result in choices
        totals[route, ok] += 1
        if not ok or route == "split":
            print(file.stem, route, "matched", ok)
    print("sampled files", sum(totals.values()), "results", sorted(totals.items()))
    assert sum(totals.values()) == 64 and all(ok for (_, ok) in totals)


if __name__ == "__main__":
    if len(sys.argv) > 1:
        check_archive(Path(sys.argv[1]))
    else:
        # No external fixtures needed for the standalone checker.
        rows = [[sum(1 << (4*g+(i+g) % 4) | 1 << (4*g+(i+g+1) % 4) for g in range(8))
                 for i in range(64)]]
        assert len(list(constraints(rows[0], list(range(32))))) > 8
        # Derive independent random windows for an unlabeled partition.
        rng = Random(20261227)
        groups = [list(range(j, 32, 8)) for j in range(8)]
        normal = frozenset((2, frozenset(g)) for g in groups)
        windows = [[sum(1 << i for g in groups for i in rng.sample(g, 2))
                    for j in range(64)] for w in range(8)]
        assert detect(windows, list(range(32))) == ("equal", normal)
        print("unlabeled groups verified")
