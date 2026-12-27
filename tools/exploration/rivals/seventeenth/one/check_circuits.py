"""Check necessary gates for pure adjacent differences over F2.

Default: small examples.  --large: the 8-digit example, assuming P<=35.
--large --budget 36 runs the stronger, potentially longer, search.
The check uses only the quotient and cut conditions in CIRCUITS.md.
A surviving labeling need not admit a circuit.
"""
import argparse
from collections import Counter, defaultdict
from functools import lru_cache
from itertools import combinations


SMALL = (3, 4, 4, 2, 3)
LARGE = (3, 3, 2, 3, 4, 4, 5, 3)


def designated(words):
    """Raw values in bit coordinates, then (actual vector, quotient image)."""
    raw = []
    delta = []
    y = h = carry = c = 0
    for i, word in enumerate(words):
        xs = [1 << (len(raw) + pos) for pos in range(len(word))]
        raw.extend(zip(xs, word))
        if i:
            for j in range(1, len(xs)):
                delta.append((carry ^ xs[j - 1] ^ xs[j], c ^ word[j - 1] ^ word[j]))
        y ^= xs[0]
        h ^= word[0]
        carry ^= xs[0] ^ xs[-1]
        c ^= word[0] ^ word[-1]
    return raw, delta, (y, h)


def reduce_by_zero(known):
    """Eliminate all currently available arguments of zero image, freely."""
    pivots = {}
    for v, axis in known:
        if axis:
            continue
        while v:
            j = v.bit_length() - 1
            if j not in pivots:
                pivots[j] = v
                break
            v ^= pivots[j]
    rows = sorted(pivots.items(), reverse=True)

    def reduce_vec(v):
        for j, row in rows:
            if (v >> j) & 1:
                v ^= row
        return v

    return reduce_vec


def cut_test(known, waste):
    """Optimistic cost test, allowing an arbitrary combination of free rows."""
    assert waste in (0, 1, 2)
    reduce_vec = reduce_by_zero(known)
    groups = defaultdict(set)
    for v, axis in known:
        if axis:
            groups[axis].add(reduce_vec(v))
    # A sum of unit images giving zero is the sum of equal-axis pairs.
    pairs = {0}
    for group in groups.values():
        pairs.update(x ^ y for x in group for y in group)
    sums = pairs if not waste else {x ^ y for x in pairs for y in pairs}

    def possible(target):
        v, axis = target
        v = reduce_vec(v)
        # Nonzero output: one single and <= 1+waste pairs.
        # Zero output: <= 2+waste pairs.
        if waste == 2:
            if not axis:
                return any((v ^ x) in sums for x in sums)
            return any((v ^ x ^ y) in sums for x in groups[axis] for y in pairs)
        choices = groups[axis] if axis else pairs
        return any((v ^ x) in sums for x in choices)

    return possible


def direct_count(raw, delta):
    """Minimum helpers just to deliver the differences with nonzero image.

    Every such gate uses a helper and one ordinary source. A helper + another
    designated value can serve at most one difference; a helper + raw may
    serve several through the *same* coefficient vector. Set cover is tiny.
    """
    cover = defaultdict(int)
    goals = 0
    for j, (v, axis) in enumerate(delta):
        if axis:
            goals |= 1 << j
            for x, a in raw:
                if a == axis:
                    cover[x ^ v] |= 1 << j
    shared = tuple(mask for mask in set(cover.values()) if mask.bit_count() > 1)

    @lru_cache(None)
    def need(left):
        if not left:
            return 0
        bit = left & -left
        return 1 + min(need(left ^ bit),
                       min((need(left & ~mask) for mask in shared if mask & bit),
                           default=len(delta)))

    return need(goals)


def xor_coordinates(delta):
    """Identify labels on a path joining two known raw vertices of a tree."""
    pivots = {}
    for j, (v, _) in enumerate(delta):
        sig = 1 << j
        while v:
            k = v.bit_length() - 1
            if k not in pivots:
                pivots[k] = v, sig
                break
            x, mask = pivots[k]
            v ^= x
            sig ^= mask
        else:
            raise AssertionError('dependent differences')

    def coordinates(v):
        sig = 0
        while v:
            k = v.bit_length() - 1
            if k not in pivots:
                return None
            x, mask = pivots[k]
            v ^= x
            sig ^= mask
        return sig

    return coordinates


def bits(mask):
    while mask:
        bit = mask & -mask
        yield bit.bit_length() - 1
        mask ^= bit


def raw_tree(vertices, coordinates):
    """Necessary shape for the tree spanned by a given set of raw inputs.

    Each difference label separates a set of descendants from the root.
    Equal cuts give a chain; all other cuts must be nested or disjoint.
    """
    root = vertices[0]
    cuts = defaultdict(int)
    used = 0
    for x in vertices[1:]:
        path = coordinates((1 << root) ^ (1 << x))
        if path is None:
            return None
        used |= path
        for label in bits(path):
            cuts[label] |= 1 << x
    arcs = defaultdict(int)
    for label, cut in cuts.items():
        arcs[cut] |= 1 << label
    if any(a & b and a & ~b and b & ~a for a, b in combinations(arcs, 2)):
        return None
    full = sum(1 << x for x in vertices)
    nodes = sorted([*arcs, full], key=int.bit_count)
    occupied = {}
    for x in vertices:
        node = next(z for z in nodes if z & (1 << x))
        if node in occupied:
            return None
        occupied[node] = x
    tests = []
    for child, labels in arcs.items():
        parent = next(z for z in nodes if child != z and not (child & ~z))
        ends = tuple(occupied[z] for z in (child, parent) if z in occupied)
        # An edge between two raws cannot produce a specified difference.
        if len(ends) > labels.bit_count():
            return None
        tests.append((tuple(bits(labels)), ends))
    return full, used, tuple(tests)


@lru_cache(None)
def trees_per_digit(widths):
    """Raw coefficient vectors do not depend on a particular labeling."""
    _, delta, _ = designated(tuple((0,) * w for w in widths))
    coordinates = xor_coordinates(delta)
    groups = []
    start = 0
    for width in widths:
        group = []
        for size in range(2, width + 1):
            for vertices in combinations(range(start, start + width), size):
                tree = raw_tree(vertices, coordinates)
                if tree is not None:
                    group.append(tree)
        start += width
        groups.append(tuple(group))
    return tuple(groups)


def enough_savings(words, raw, delta, target):
    """Pack components disjointly in raw coordinates and in edge labels."""
    if target <= 0:
        return True
    options = []
    for group in trees_per_digit(tuple(map(len, words))):
        # Subsets sharing some raw vertices must not both be chosen.
        part = {(0, 0): 0}
        for rmask, dmask, tests in group:
            if any(sorted(delta[j][1] for j in js if delta[j][1])
                   != sorted(raw[x][1] for x in xs if raw[x][1])
                   for js, xs in tests):
                continue
            gain = rmask.bit_count() - 1
            for (r, d), score in list(part.items()):
                if r & rmask or d & dmask:
                    continue
                key = r | rmask, d | dmask
                part[key] = max(part.get(key, 0), score + gain)
        best = {}
        for (_, d), score in part.items():
            best[d] = max(best.get(d, 0), score)
        options.append(sorted(best.items(), key=lambda it: -it[1]))
    cap = [0] * (len(options) + 1)
    for i in reversed(range(len(options))):
        cap[i] = cap[i + 1] + options[i][0][1]

    def visit(i, used, required):
        if required <= 0:
            return True
        if cap[i] < required:
            return False
        return any(visit(i + 1, used | dmask, required - score)
                   for dmask, score in options[i] if not (used & dmask))

    return visit(0, 0, target)


def reachable_with_cone(raw, delta, y, selected, dependent):
    """The tight Y cut has already used all helper-helper gates.

    selected is the raw support in the expansion, dependent is the list of
    nonzero designated differences used there.  Keep the selected zero raws
    visible, but allow every other zero argument at no cost.
    """
    free = [(v, a) for v, a in raw if not a and not (v & selected)]
    free += [(v, a) for v, a in delta if not a]
    if not y[1]:
        free.append(y)
    red = reduce_by_zero(free)
    protected = [red(v) for v, a in raw if not a and v & selected]
    ordinary = [(red(v), a, 0) for v, a in raw if a and v & selected]
    ordinary += [(red(v), a, v) for v, a in dependent]
    # Every helper below Y has at least one pair of nonzero terminals.
    # Its other arguments (after projection) are selected zero raws.
    zero_sums = {0}
    for v in protected:
        zero_sums |= {v ^ w for w in zero_sums}
    cone = defaultdict(set)
    for count in range(2, len(ordinary) + 1, 2):
        for sub in combinations(ordinary, count):
            value = axis = 0
            req = set()
            for v, a, d in sub:
                value ^= v
                axis ^= a
                if d:
                    req.add(d)
            if not axis:
                cone[frozenset(req)].update(value ^ w for w in zero_sums)
    y_requires = {v for v, _ in dependent}
    left = {v: (red(v), a) for v, a in delta if a}
    groups = defaultdict(set)
    sources = Counter()
    for v, a in raw:
        if a:
            groups[a].add(red(v))
            sources[a] += 1
    while left:
        if y[1] and not y_requires.intersection(left):
            groups[y[1]].add(red(y[0]))
        # An external helper can start with at most one protected zero raw.
        helpers = {0, *protected}
        for req, values in cone.items():
            if not req.intersection(left):
                helpers.update(values)
        for axis, group in groups.items():
            if sources[axis] >= 2:
                helpers.update(x ^ x2 for x, x2 in combinations(group, 2))
        ready = [v for v, (x, a) in left.items()
                 if any(x ^ other in helpers for other in groups[a])]
        if not ready:
            return False
        for v in ready:
            x, a = left.pop(v)
            groups[a].add(x)
    return True


def ordered_cone(raw, delta, y, selected, dependent, zero_delta):
    """Keep both kinds of protected zero argument; reveal free rows in order."""
    marked = {v for v, a in raw if not a and v & selected} | set(zero_delta)
    zeros = sum(a == 0 for _, a in raw)
    if len(marked) > zeros:
        return False
    sources = Counter(a for _, a in raw)
    # All these terms are needed before Y; only already known subsets can
    # participate in a cone helper at any given iteration.
    nonzero = [(v, a) for v, a in raw if a and v & selected] + list(dependent)
    cone = []
    for count in range(2, len(nonzero) + 1, 2):
        for sub in combinations(nonzero, count):
            value = axis = 0
            for v, a in sub:
                value ^= v
                axis ^= a
            if not axis:
                cone.append((value, frozenset(v for v, _ in sub)))
    y_requires = {v for v, _ in dependent} | set(zero_delta)
    left = dict(delta)
    known = dict(raw)
    while left:
        if not y_requires.intersection(left):
            known[y[0]] = y[1]
        red = reduce_by_zero((v, a) for v, a in known.items() if v not in marked)
        wide_red = reduce_by_zero(known.items())
        groups = defaultdict(set)
        for v, a in known.items():
            if a:
                groups[a].add(red(v))
        # Outside the Y trees:
        # (i) zero, a marked singleton only if a zero-class merge is left,
        # (ii) any same-axis pair whose axis has at least two raw inputs.
        singles = {red(v) for v in marked if v in known}
        direct = {0}
        if len(marked) < zeros:
            direct.update(singles)
        for axis, group in groups.items():
            if sources[axis] >= 2:
                direct.update(x ^ y2 for x, y2 in combinations(group, 2))
        # Inside: allow arbitrary currently known marked arguments, by
        # reducing modulo all known zeros only for this part of the test.
        trees = {wide_red(v) for v, req in cone if not req.intersection(left)}

        def helper(x):
            return x in direct or wide_red(x) in trees

        def possible(v, a):
            x = red(v)
            if a:
                return any(helper(x ^ t) for t in groups[a])
            if v in marked:
                # Two helpers or a marked source would make this protected
                # argument linearly dependent on a previous one.
                return helper(x)
            if any(helper(x ^ t) for t in direct | singles):
                return True  # helper + direct helper, or helper + zero
            w = wide_red(x)
            return any(w ^ t in trees for t in trees)  # two cone helpers

        ready = [v for v, a in left.items() if possible(v, a)]
        if not ready:
            return False
        for v in ready:
            known[v] = left.pop(v)
    return True


def cone_possible(words, raw, delta, y, waste, ordered):
    """Apply a stronger test when every Y expansion must saturate its cut."""
    cap = 3 + int(not y[1]) + 2 * waste
    full = sum(all(word) for word in words)
    if full < cap - 1:
        # Cut capacities have the parity of the target's quotient image.
        if waste > 0:
            if cut_test(raw + delta, waste - 1)(y):
                return True
        else:
            red = reduce_by_zero(raw + delta)
            if y[1]:
                if any(a == y[1] and red(v ^ y[0]) == 0 for v, a in raw + delta):
                    return True
            else:
                groups = defaultdict(set)
                for v, a in raw + delta:
                    if a:
                        groups[a].add(red(v))
                yy = red(y[0])
                if not yy or any((yy ^ x) in g for g in groups.values() for x in g):
                    return True
    nz = sum(v for v, a in raw if a)
    nonzero = [(v, a) for v, a in delta if a]
    zspan = [(0, ())]
    for v, a in delta:
        if not a:
            zspan.extend([(v ^ x, z + (v,)) for x, z in zspan])
    for k in range(cap - full + 1):
        for sub in combinations(nonzero, k):
            base = y[0]
            for v, _ in sub:
                base ^= v
            for free, zero_delta in zspan:
                selected = base ^ free
                if (selected & nz).bit_count() + k != cap:
                    continue
                if reachable_with_cone(raw, delta, y, selected, sub):
                    if not ordered or ordered_cone(raw, delta, y, selected, sub, zero_delta):
                        return True
    return False


def failure(words, waste, classes=False, forest=False, cone=False, ordered=False):
    """Return first obstruction or 'survived' for the relaxation."""
    raw, delta, y = designated(words)
    assert all(axis.bit_count() <= 1 for _, axis in delta + [y])
    if not cut_test(raw + delta, waste)(y):
        return 'Y_cut'
    # At least d-2 distinct helper parities have weights in [2,d-1].
    b = len(set(x for _, x in raw if x))
    productive = len(raw) - b + waste - (len(words) - 2)
    if classes and direct_count(raw, delta) > productive:
        return 'classes'
    if forest and not enough_savings(words, raw, delta, len(delta) - productive):
        return 'forest'
    known = raw
    remaining = delta + [y]
    while remaining:
        possible = cut_test(known, waste)
        new = [target for target in remaining if possible(target)]
        if not new:
            return 'gate_order'
        known = known + new
        remaining = [target for target in remaining if target not in new]
    if (cone or ordered) and not cone_possible(words, raw, delta, y, waste, ordered):
        return 'ordered_cone' if ordered else 'cone'
    return 'survived'


class Search:
    def __init__(self, widths, budget, axes, limit, classes, forest, count_only, cone, ordered):
        assert widths[0] == 3 and all(w >= 2 for w in widths)
        self.widths = widths
        self.axes = axes
        q = 1 + sum(w - 1 for w in widths[1:])
        self.waste = budget - 2 - q - (sum(widths) - 1 - axes)
        assert self.waste in (0, 1, 2)
        self.limit = limit
        self.classes = classes
        self.forest = forest
        self.count_only = count_only
        self.cone = cone
        self.ordered = ordered
        self.counts = Counter()
        self.first = None
        self.second = None
        self.incomplete = False

    def gain(self, i, high):
        """Upper bound on additional axes from digit i onward."""
        tail = self.widths[i:]
        if high:
            tail = tail[1:]
        return sum(w // 2 for w in tail) + (tail[-1] % 2 if tail else 0)

    @lru_cache(None)
    def words(self, i, k, c):
        """Restricted growth strings; zero has its own fixed name."""
        w = self.widths[i]
        need = self.axes - self.gain(i + 1, False)
        words = []

        def extend(word, axes):
            if axes + (w - len(word) + 1) // 2 < need:
                return
            if len(word) == w:
                after = c ^ word[0] ^ word[-1]
                if axes + self.gain(i + 1, after.bit_count() > 1) >= self.axes:
                    words.append((word, axes, after, int(all(word))))
                return
            for label in range(min(axes + 1, self.axes) + 1):
                x = (1 << (label - 1)) if label else 0
                if word and (c ^ word[-1] ^ x).bit_count() > 1:
                    continue
                extend(word + (x,), max(axes, label))

        extend((), k)
        return words

    def valid(self, i, k, c, h, full):
        if full > 4 + 2 * self.waste:
            return False
        if i == len(self.widths):
            return (k == self.axes and h.bit_count() <= 1
                    and full <= 4 + 2 * self.waste - bool(h))
        if k + self.gain(i, c.bit_count() > 1) < self.axes:
            return False
        # Only future feasibility is memoized. All different histories are
        # still visited before applying the exact vector tests.
        return self.has_tail(i, k, c.bit_count(), h.bit_count(),
                             (c & h).bit_count(), full)

    @lru_cache(None)
    def has_tail(self, i, k, wc, wh, both, full):
        c = (1 << wc) - 1
        h = ((1 << both) - 1) | (((1 << (wh - both)) - 1) << wc)
        assert h.bit_length() <= k
        reduce = sum if self.count_only else any
        return reduce(self.valid(i + 1, kk, cc, h ^ w[0], full + f)
                      for w, kk, cc, f in self.words(i, k, c))

    def visit(self, prefix, k, c, h, full):
        i = len(prefix)
        if not self.valid(i, k, c, h, full):
            return
        if i == len(self.widths):
            if self.limit and self.counts.total() >= self.limit:
                self.incomplete = True
                return
            reason = failure(prefix, self.waste, self.classes, self.forest, self.cone,
                             self.ordered)
            self.counts[reason] += 1
            if reason == 'survived' and self.second is None:
                result = tuple(tuple(x.bit_length() for x in w) for w in prefix)
                if self.first is None:
                    self.first = result
                else:
                    self.second = result
            return
        for word, kk, cc, f in self.words(i, k, c):
            self.visit(prefix + (word,), kk, cc, h ^ word[0], full + f)
            if self.incomplete:
                break

    def run(self):
        expected = 0
        for a, b in [(0, 0), (0, 1), (1, 0), (1, 1), (1, 2)]:
            if self.count_only:
                expected += self.valid(1, max(a, b), a ^ b, a, int(bool(a and b)))
                continue
            self.visit(((a, b),), max(a, b), a ^ b, a, int(bool(a and b)))
            if self.incomplete:
                break
        if self.count_only:
            print('axes', self.axes, 'after_prefix', expected, flush=True)
        else:
            print('axes', self.axes, 'waste<=', self.waste,
                  'incomplete' if self.incomplete else 'complete',
                  'after_prefix', self.counts.total(), dict(self.counts), flush=True)
        if self.first:
            print('first survivor', self.first, flush=True)
        if self.second:
            print('second survivor', self.second, flush=True)
        self.words.cache_clear()
        self.has_tail.cache_clear()
        return not self.incomplete and self.first is None


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--large', action='store_true', help='test P<=35 on 8 digits')
    ap.add_argument('--budget', type=int, choices=[35, 36], default=None,
                    help='budget for --large (default 35)')
    ap.add_argument('--limit', type=int, default=0,
                    help='per-axis leaf limit, 0 for exhaustive search')
    ap.add_argument('--classes', action='store_true',
                    help='also test direct delivery of all nonzero differences')
    ap.add_argument('--forest', action='store_true',
                    help='also test forests for all differences including zeros')
    ap.add_argument('--count-only', action='store_true',
                    help='count all histories after prefix tests, no gate checks')
    ap.add_argument('--cone', action='store_true',
                    help='add a synchronized closure when the Y cut is tight')
    ap.add_argument('--ordered-cone', action='store_true',
                    help='also protect selected zero differences, implies --cone')
    args = ap.parse_args()
    if args.limit < 0:
        ap.error('limit must be nonnegative')
    if args.budget and not args.large:
        ap.error('--budget requires --large')
    # A quotient passing the adjacent-pair test but failing the Y cut.
    witness = ((1, 2), (1, 0, 2), (0, 3), (3, 4, 3), (3, 5, 3, 6),
               (0, 6, 7, 6), (0, 8, 0, 9, 0), (10, 0, 11))
    example = tuple(tuple((1 << (x - 1)) if x else 0 for x in w) for w in witness)
    assert failure(example, 0) == 'Y_cut'
    assert cut_test([(1, 1), (2, 1), (4, 2)], 0)((7, 2))
    widths = LARGE if args.large else SMALL
    p0 = sum(widths) - len(widths) + 1 + sum((w + 1) // 2 for w in widths[1:])
    budget = args.budget or p0 + int(args.large)
    bmax = 2 + sum(w // 2 for w in widths[1:])
    print('widths', widths, 'budget', budget, flush=True)
    excluded = True
    for b in range(bmax, bmax - (budget - p0) - 1, -1):
        excluded &= Search(widths, budget, b, args.limit, args.classes, args.forest,
                           args.count_only, args.cone, args.ordered_cone).run()
    if not args.count_only:
        print('excluded' if excluded else 'not excluded by this check', budget)


if __name__ == '__main__':
    main()
