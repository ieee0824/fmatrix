"""Count radius fragments after recovering a hidden family of star graphs.

The column order is inferred only from A. All tests are deterministic, use
ordinary signed integer products, and report counts rather than timings.
"""
from collections import Counter, defaultdict
from itertools import combinations
from random import Random
from statistics import median


def profiles(rows):
    """Column j is represented by its bit set of incident input rows."""
    columns = [0] * 128
    for i, row in enumerate(rows):
        for j in row:
            columns[j] |= 1 << i
    return columns


def recover(columns):
    """Return layered order, serial order, and number of dependent quartets.

    This is a sufficient certificate. A short string means rejection by this
    particular procedure and need not mean the input has no star layout.
    """
    if 0 in columns or len(set(columns)) < 128:
        return 'girth1-2'
    names = set(columns)
    pairs = defaultdict(list)
    for a, b in combinations(range(128), 2):
        difference = columns[a] ^ columns[b]
        if difference in names:
            return 'girth3'
        pairs[difference].append((a, b))
    quads = {tuple(sorted(first + second)) for group in pairs.values()
             for first, second in combinations(group, 2)}
    stars = []
    for quartet in sorted(quads):
        for c in quartet:
            leaves = [x for x in quartet if x != c]
            if any(columns[a] & columns[b] for a, b in combinations(leaves, 2)):
                continue
            if columns[c] == (columns[leaves[0]] | columns[leaves[1]] | columns[leaves[2]]):
                stars.append((c, *leaves))
    if len(stars) != 32 or len(set(sum(stars, ()))) != 128:
        return 'ambiguous'

    def partitions(left):
        """Cover the remaining stars by mutually exclusive groups of four."""
        if not left:
            return []
        a = left[0]
        partners = [b for b in left[1:] if not (columns[a[0]] & columns[b[0]])]
        for group in combinations(partners, 3):
            if any(columns[b[0]] & columns[c[0]] for b, c in combinations(group, 2)):
                continue
            tail = partitions([b for b in left[1:] if b not in group])
            if tail is not None:
                return [(a, *group)] + tail
        return None

    groups = partitions(stars)
    if groups is None:
        return 'packetfail'
    roles = (1, 0, 2, 3)
    layered = [s[j] for g in groups for j in roles for s in g]
    serial = [s[j] for g in groups for s in g for j in roles]
    return layered, serial, len(quads)


def plan(rows, right, order):
    """Reproduce the two orientations, radius tie rule, and 4-wide strips."""
    inv = [0] * 128
    for j, x in enumerate(order):
        inv[x] = j
    used = set()
    for row in rows:
        x = sorted(inv[j] for j in row)
        choices = []
        for s in range(2):
            y = x[s:] + x[:s]
            pairs = [((j - i) % 128, i) for i, j in zip(y[::2], y[1::2])]
            d = sorted(k for k, _ in pairs)
            if d[-2] <= 32 and all(k < 57 or (k == 57 and i % 2 == 0) for k, i in pairs):
                choices.append((d[-1], sum(d), s, pairs))
        selected = min(choices)[3]
        used.update(selected)
        if right:
            for k in range(4):
                expected = sum(right[j][k] for j in row)
                actual = sum(right[order[x]][k] + right[order[(x + d) % 128]][k]
                             for d, x in selected)
                assert expected == actual
    strips = len({(d, x // 4) for d, x in used if d < 57})
    tail = int(any(d == 57 for d, x in used))
    return len(used), len({d for d, x in used}), strips, tail, 4 * strips + 64 * tail


def example(m, k):
    rng = Random(202612260000 + m * 100 + k)
    perm = list(range(128))
    rng.shuffle(perm)
    right = [[rng.randrange(-128, 128) for _ in range(4)] for _ in range(128)]
    rows = []
    for _ in range(m):
        row = []
        for p in range(8):
            c = 16 * p + 4 * rng.randrange(4)
            row.extend([perm[c], perm[c + rng.randrange(1, 4)]])
        rows.append(sorted(row))
    return rows, right


def trial(m, k):
    rows, right = example(m, k)
    result = recover(profiles(rows))
    if isinstance(result, str):
        return result
    order, serial, quads = result
    ans = [plan(rows, right, r) for r in (range(128), serial, order)]
    assert ans[1] == (96, 2, 64, 0, 256)
    assert ans[2] == (96, 2, 24, 0, 96)
    return (quads, *ans)


if __name__ == '__main__':
    print('Each tuple lists used pairs, distances, strips, tail, generated pairs.')
    for m in (63, 127, 257, 511):
        results = [trial(m, k) for k in range(12)]
        cases = [r for r in results if not isinstance(r, str)]
        print(m, Counter(r if isinstance(r, str) else 'ok' for r in results))
        if not cases:
            continue
        print('quads', Counter(r[0] for r in cases), 'k0', results[0])
        for i, name in enumerate(('shuffled', 'serial', 'layered'), 1):
            summary = [(min(values), median(values), max(values))
                       for values in zip(*(r[i] for r in cases))]
            print('plan', name, 'min_med_max', summary)
