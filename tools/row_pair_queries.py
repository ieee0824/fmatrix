"""Exact adaptive triple-query depth for seven of fourteen lights and two anchors."""
import argparse
from collections import Counter
from itertools import combinations
import json
from math import comb
import sys


LIGHTS = range(14)
A, B = 14, 15
QUESTIONS = tuple(combinations(range(16), 3))
ASSIGNMENTS = tuple(x for x in range(1 << 14) if x.bit_count() == 7)


def require(ok, message):
    if not ok:
        raise AssertionError(message)


def identify(ask):
    """Upper bound. ask(i,j,k) answers whether the three symbols have one color."""
    known = {}
    for x, y, anchor in ((0, 1, A), (0, 2, B), (1, 2, A)):
        if ask(x, y, anchor):
            known[x] = known[y] = int(anchor == A)
            break
    else:
        # If 1 were A, then 0 and 2 would both be B, forcing the second yes.
        known[1] = 0
    pivot = next(iter(known))
    anchor = A if known[pivot] else B
    pending = [x for x in LIGHTS if x not in known]
    for x in pending[:-1]:
        known[x] = known[pivot] if ask(pivot, x, anchor) else 1 - known[pivot]
    known[pending[-1]] = 7 - sum(known.values())
    require(known[pending[-1]] in (0, 1), "inconsistent answers")
    return sum(value << x for x, value in known.items())


def check_upper():
    histogram = Counter()
    for mask in ASSIGNMENTS:
        calls = 0
        colors = tuple((mask >> x) & 1 for x in LIGHTS) + (1, 0)

        def ask(i, j, k):
            nonlocal calls
            require(len({i, j, k}) == 3 and 0 <= min(i, j, k) <= max(i, j, k) < 16,
                    "invalid query")
            calls += 1
            return colors[i] == colors[j] == colors[k]

        require(identify(ask) == mask, ("wrong assignment", mask))
        histogram[calls] += 1
    require(max(histogram) == 15, histogram)
    return dict(sorted(histogram.items()))


# A state is an integer. Bit number m denotes the balanced assignment m.
FULL = sum(1 << m for m in ASSIGNMENTS)
IN_A = tuple(sum(1 << m for m in ASSIGNMENTS if m & (1 << i))
             for i in LIGHTS) + (FULL, 0)


def positive(i, j, k):
    x, y, z = IN_A[i], IN_A[j], IN_A[k]
    return (x & y & z) | (FULL ^ (x | y | z))


YES = tuple(positive(*query) for query in QUESTIONS)
SWAPS = {(i, j): ((1 << j) - (1 << i), IN_A[i] & (FULL ^ IN_A[j]))
         for i, j in combinations(LIGHTS, 2)}


def swap(state, i, j):
    """Exchange two light names, i < j. The paired assignment indices differ by shift."""
    shift, low = SWAPS[i, j]
    changed = (state ^ (state >> shift)) & low
    return state ^ changed ^ (changed << shift)


def blocks(state):
    groups = []
    for i in LIGHTS:
        for group in groups:
            if swap(state, group[0], i) == state:
                group.append(i)
                break
        else:
            groups.append([i])
    return groups


def rename(state):
    """Choose a permutation, not a hash. Only equal resulting bitsets are merged."""
    groups = sorted(blocks(state), key=lambda g: (-len(g), (state & IN_A[g[0]]).bit_count()))
    order = [i for group in groups for i in group]
    for i in LIGHTS:
        j = order[i]
        if j != i:
            k = order.index(i)
            order[i], order[k] = order[k], order[i]
            state = swap(state, i, j)
    return state


def children(state, depth):
    """Every question, including constant questions. On a tie the adversary says yes."""
    count = state.bit_count()
    limit = 1 << (depth - 1)
    seen = set()
    for yes in YES:
        child = state & yes
        if 2 * child.bit_count() < count:
            child = state ^ child
        if child.bit_count() <= limit and child not in seen:
            seen.add(child)
            yield rename(child)


def generate():
    levels = [set() for _ in range(15)]
    levels[14].add(FULL)
    for d in range(14, 0, -1):
        for state in levels[d]:
            levels[d-1].update(children(state, d))
    require(not levels[0], "adversary failed")
    return levels


def verify(levels):
    """A closed family of states is sufficient. The construction history is irrelevant."""
    require(FULL in levels[14] and not levels[0], "bad root or leaf")
    for d in range(1, 15):
        for state in levels[d]:
            require(0 < state.bit_count() <= 1 << d, "invalid state size")
            require(all(t in levels[d-1] for t in children(state, d)),
                    ("missing reply", d, state.bit_count()))


def certificate(levels):
    """One JSON line per state. Store counts in symmetric blocks of light symbols."""
    for d in range(14, 0, -1):
        for state in sorted(levels[d]):
            groups = blocks(state)
            masks = [sum(1 << i for i in group) for group in groups]
            profiles = set()
            remaining = state
            while remaining:
                bit = remaining & -remaining
                m = bit.bit_length() - 1
                profiles.add(tuple((m & group).bit_count() for group in masks))
                remaining ^= bit
            yield json.dumps([d, masks, sorted(profiles)], separators=(",", ":"))


def decode(lines):
    levels = [set() for _ in range(15)]
    for line in lines:
        d, groups, profiles = json.loads(line)
        require(1 <= d <= 14, "invalid remaining depth")
        require(all(0 < g < 1 << 14 for g in groups) and
                all(sum((g >> i) & 1 for g in groups) == 1 for i in LIGHTS),
                "not a partition")
        allowed = set(map(tuple, profiles))
        state = sum(1 << m for m in ASSIGNMENTS
                    if tuple((m & g).bit_count() for g in groups) in allowed)
        levels[d].add(state)
    return levels


def check_masks():
    require(len(ASSIGNMENTS) == comb(14, 7) == 3432, "assignment count")
    require(Counter(y.bit_count() for y in YES) == {0: 14, 792: 182, 660: 364},
            "question counts")
    # Direct membership checks, independent of the packed Boolean operations.
    colors = [(m, m | (1 << A)) for m in ASSIGNMENTS]
    for query, packed in zip(QUESTIONS, YES, strict=True):
        triple = sum(1 << i for i in query)
        require(packed == sum(1 << m for m, x in colors if (x & triple) in (0, triple)),
                ("wrong answer mask", query))
    # Check every transposition on all balanced assignment indices.
    for i, j in SWAPS:
        for m in ASSIGNMENTS:
            different = ((m >> i) ^ (m >> j)) & 1
            other = m ^ ((1 << i) | (1 << j)) if different else m
            require(swap(1 << m, i, j) == 1 << other, "bad transposition")


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    mode = cli.add_mutually_exclusive_group(required=True)
    mode.add_argument("--check", action="store_true", help="verify bounds and certificate round trip")
    mode.add_argument("--certificate", action="store_true", help="write the lower bound to stdout")
    mode.add_argument("--verify", action="store_true", help="check a certificate on stdin")
    args = cli.parse_args()
    if args.certificate:
        for line in certificate(generate()):
            print(line)
        return
    check_masks()
    if args.check:
        original = generate()
        levels = decode(certificate(original))
        require(levels == original, "certificate round trip")
    else:
        levels = decode(sys.stdin)
    verify(levels)
    print("states at remaining depths 14..0:", *(len(level) for level in reversed(levels)))
    print("upper bound, calls to assignments:", check_upper())
    print("exact worst-case number of queries: 15")


if __name__ == "__main__":
    main()
