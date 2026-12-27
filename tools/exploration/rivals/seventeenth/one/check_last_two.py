"""Independent finite checks of the two remaining labelings in CIRCUITS §8.

No imports from the search program.  A number in a word is an axis name.
Coefficient vectors are separate bit masks on the 26 independent coordinates.
"""
from itertools import combinations


EXAMPLES = (
    ((1, 1), (2, 0, 3), (2, 3), (0, 4, 0), (0, 5, 0, 6),
     (0, 6, 7, 6), (0, 0, 8, 0, 9), (1, 9, 10)),
    ((1, 2), (1, 0, 2), (3, 3), (0, 4, 0), (0, 5, 0, 6),
     (0, 6, 7, 6), (0, 0, 8, 0, 9), (3, 9, 10)),
)


def rows(words):
    raw = []
    value = {}
    n = 0
    for digit in words:
        group = []
        for axis in digit:
            v = 1 << n
            group.append(v)
            value[v] = (1 << axis) if axis else 0
            n += 1
        raw.append(group)
    assert n == 26
    deltas = {}
    for i in range(1, len(raw)):
        for j in range(1, len(raw[i])):
            # Direct support, without a running carry or a quotient update.
            mask = raw[i][j - 1] | raw[i][j]
            for earlier in raw[:i]:
                mask |= earlier[0] | earlier[-1]
            deltas[10 * (i + 1) + j] = mask
    y = sum(group[0] for group in raw)

    def label(mask):
        a = 0
        while mask:
            x = mask & -mask
            a ^= value[x]
            mask ^= x
        assert a.bit_count() <= 1
        return a.bit_length() - 1 if a else 0

    assert len(deltas) == 17 and label(y) == 0
    assert [j for j, v in deltas.items() if not label(v)] == [31, 61, 71]
    return raw, deltas, y, label


def partitions(items):
    if not items:
        yield ()
        return
    x, *rest = items
    for tail in partitions(rest):
        yield ((x,),) + tail
        for i, block in enumerate(tail):
            yield tail[:i] + ((x,) + block,) + tail[i + 1:]


def verify_constructions(modulus):
    """Check the two upper bounds on all basis coordinates at once."""
    widths = (3, 3, 2, 3, 4, 4, 5, 3)
    n = sum(widths)
    inputs = iter(tuple(int(i == j) for i in range(n)) for j in range(n))
    groups = [[next(inputs) for _ in range(w)] for w in widths]
    calls = 0

    def normalize(x):
        return x % modulus if modulus else x

    def add(x, y, sign=1):
        nonlocal calls
        calls += 1
        return tuple(normalize(a + sign * b) for a, b in zip(x, y))

    carry = (0,) * n
    for i, group in enumerate(groups):
        if i and modulus == 2:
            corrected = [add(x, carry) if j % 2 else x for j, x in enumerate(group)]
            diff = [add(x, y) for x, y in zip(corrected, corrected[1:])]
        else:
            inner = [add(y, x, -1) for x, y in zip(group, group[1:])]
            diff = [add(v, carry) for v in inner] if i else inner
        for j, v in enumerate(diff):
            expected = tuple(normalize(group[j + 1][k] - group[j][k]
                                       + sum(g[0][k] - g[-1][k] for g in groups[:i]))
                             for k in range(n))
            assert v == expected
        if i == len(groups) - 1:
            break
        if not i:
            carry = add(group[0], group[-1], -1)
        elif len(group) == 2:
            carry = diff[0] if modulus == 2 else add(carry, inner[0], -1)
        elif modulus == 2 and len(group) % 2 == 0:
            carry = add(group[0], corrected[-1])
        else:
            carry = add(add(carry, group[0]), group[-1], -1)
    y = groups[0][0]
    for group in groups[1:]:
        y = add(y, group[0])
    assert y == tuple(sum(g[0][k] for g in groups) for k in range(n))
    assert calls == (45 if modulus == 2 else 55)
    print('modulus', modulus or 'integers', 'preparation', calls)


def calculate(words):
    raw, delta, y, axis = rows(words)
    label = {j: axis(v) for j, v in delta.items()}
    nzraw = sum(v for group in raw for v in group if axis(v))
    E, g, t = raw[4][0], raw[5][1], raw[5][3]
    # Enumerate all 2^17 sums independently of the triangular solver.
    items = list(delta.items())
    vectors = [0]
    counts = [0]
    for j, v in items:
        vectors += [x ^ v for x in vectors]
        counts += [c + bool(label[j]) for c in counts]
    assert len(set(vectors)) == 1 << 17
    paths = {}
    expansions = []
    for subset, mask in enumerate(vectors):
        chosen = y ^ mask
        cost = counts[subset] + (chosen & nzraw).bit_count()
        if mask.bit_count() != 2 and cost > 4:
            continue
        names = tuple(j for k, (j, _) in enumerate(items) if (subset >> k) & 1)
        if mask.bit_count() == 2:
            paths[mask] = names
        if cost <= 4:
            assert cost == 4 and chosen & E and not (chosen & (g | t))
            assert set(names) <= {21, 22, 31}
            expansions.append(names)
    assert set(expansions) == {(), (21,), (31,), (22, 31)}

    # A deliberately weak pairwise test. No cut nesting or compatibility
    # between different groups is assumed here.
    savings = []
    forced = set()
    for group in raw:
        best = -1
        common = None
        for partition in partitions(group):
            facts = set()
            ok = True
            for block in partition:
                for a, b in combinations(block, 2):
                    path = paths.get(a ^ b, ())
                    if len(path) < 2 or any(label[j] and label[j] not in
                                            {axis(x) for x in group} for j in path):
                        ok = False
                        break
                    if len(path) == 2:
                        # First and last edges meet raw vertices.  The middle
                        # vertex must be a helper: a difference cannot be raw+raw.
                        ways = [(i, j) for i, j in (path, path[::-1])
                                if (label[i], label[j]) == (axis(a), axis(b))]
                        if not ways:
                            ok = False
                            break
                        if len(ways) == 1:
                            facts.add((ways[0][0], a))
                            facts.add((ways[0][1], b))
                if not ok:
                    break
            if not ok:
                continue
            score = len(group) - len(partition)
            if score > best:
                best, common = score, facts
            elif score == best:
                common &= facts
        savings.append(best)
        forced |= common
    assert savings == [0, 1, 0, 1, 1, 1, 2, 1]
    assert (61, raw[5][0]) in forced and (71, raw[6][0]) in forced

    # Test each possible first high gate and the first two inputs of its
    # required helper.  Y is allowed before the high gate as a relaxation.
    ordinary = [x for group in raw for x in group]
    ordinary += [v for j, v in items if j < 60] + [y]
    assert all(not (v & (g | t)) for v in ordinary if v not in (g, t))
    tests = 0
    for j, v in items:
        if j < 60:
            continue
        choices = ([x for k, x in forced if k == j] if not label[j]
                   else [x for x in ordinary if axis(x) == label[j]])
        assert choices
        for x in choices:
            helper = v ^ x
            assert helper & E and helper & (g | t)
            tests += 1
    for x, z in combinations(ordinary, 2):
        if axis(x) == axis(z) and (x ^ z) & (g | t):
            assert not ((x ^ z) & E)
    assert {v for v in ordinary if not axis(v) and v & E} == {E, y}
    print('sums', len(vectors), 'savings', savings,
          'Y_subsets', sorted(expansions), 'first_gate_choices', tests)


if __name__ == '__main__':
    if not __debug__:
        raise SystemExit('Run without -O; checks use assertions.')
    for case in EXAMPLES:
        calculate(case)
    for modulus in (None, 2 ** 16, 2):
        verify_constructions(modulus)
