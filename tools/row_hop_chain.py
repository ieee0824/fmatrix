"""Exact bounded forward hops between consecutive dictionaries. See docs/HOP_CHAIN.md."""
import argparse
from itertools import combinations, permutations, product


def _bits(mask):
    while mask:
        bit = mask & -mask
        yield bit.bit_length() - 1
        mask ^= bit


def _mask(indices):
    return sum(1 << i for i in indices)


def _incoming(rows, b):
    result = [0] * b
    for x, row in enumerate(rows):
        for y in _bits(row):
            result[y] |= 1 << x
    return result


def _validate(sizes, links, caps):
    if not sizes or any(a < 1 for a in sizes):
        raise ValueError("positive dictionary sizes required")
    if len(links) != len(sizes) - 1 or len(caps) != len(links):
        raise ValueError("one relation and one hop limit per boundary")
    for a, b, rows, cap in zip(sizes, sizes[1:], links, caps):
        if cap < 0 or len(rows) != a or any(row < 0 or row >> b for row in rows):
            raise ValueError("invalid limit or adjacency masks")


def _first_use(order, rows, size):
    remaining = (1 << size) - 1
    for x in order:
        yield from _bits(rows[x] & remaining)
        remaining &= ~rows[x]
    yield from _bits(remaining)


def middle_order(sizes, links, caps):
    """Order three tables using only subsets of the middle one, or return None."""
    _validate(sizes, links, caps)
    a, b, c = sizes
    left, right = links
    full = (1 << b) - 1
    parent = {}
    stack = [(0, 0)]
    while stack:
        chosen, reached = stack.pop()
        k = chosen.bit_count()
        rest = full ^ chosen
        if reached.bit_count() > max(0, k + caps[1] - b):
            continue
        if sum(bool(row & rest) for row in left) > max(0, caps[0] - k):
            continue
        if not rest:
            backwards = []
            while chosen:
                x = parent[chosen]
                backwards.append(x)
                chosen ^= 1 << x
            order = tuple(reversed(backwards))
            rev_left = tuple(_first_use(backwards, _incoming(left, b), a))
            return rev_left[::-1], order, tuple(_first_use(order, right, c))
        for x in _bits(rest):
            new = chosen | (1 << x)
            if new not in parent:
                parent[new] = x
                stack.append((new, reached | right[x]))
    return None


def _start(front, a, p):
    """Join the incoming suffix to an outgoing prefix of size p."""
    full = (1 << a) - 1
    states = {}
    for (suffix, overlap), (done, tail) in front.items():
        if overlap:
            prefixes = [(full ^ suffix) | _mask(overlap)]
        else:
            prefixes = map(_mask, combinations(_bits(full ^ suffix), p))
        for prefix in prefixes:
            key = prefix, overlap, 0, ()
            if key not in states:
                # Store an arbitrary witness separately from the state key.
                middle = tuple(_bits(full ^ (suffix | prefix)))
                states[key] = done, middle + tail[len(overlap):], ()
    return states


def _step(states, r, w, a, b, incoming, keep):
    """Fill the two local positions r in descending order, including padding."""
    result = {}
    for (left, fixed, right, head), (done, xs, ys) in states.items():
        if r > a:
            choices = (None,)
        elif fixed:
            choices = (fixed[-1],)
        else:
            choices = tuple(_bits(left))
        if r <= w - b:
            targets = (None,)
        else:
            targets = _bits(((1 << b) - 1) ^ right)
        for y in targets:
            # Test before removing x: equality of local positions is forbidden.
            if y is not None and incoming[y] & left:
                continue
            new_right, new_head, new_ys = right, head, ys
            if y is not None:
                new_right |= 1 << y
                new_ys = (y,) + ys
                if r - max(0, w - b) <= keep:
                    new_head = (y,) + head
            for x in choices:
                if x is None:
                    key = left, fixed, new_right, new_head
                    result.setdefault(key, (done, xs, new_ys))
                else:
                    key = left ^ (1 << x), fixed[:-1], new_right, new_head
                    result.setdefault(key, (done, (x,) + xs, new_ys))
    return result


def chain_order(sizes, links, caps):
    """Return permutations of 0-based labels or None. links[i][x] is a bit mask."""
    _validate(sizes, links, caps)
    widths = [max(0, a + b - cap - 1)
              for a, b, cap in zip(sizes, sizes[1:], caps)] + [0]
    # Key: suffix set, ordered overlap. Value: earlier tables, concrete suffix.
    front = {(0, ()): ((), ())}
    for i, (a, b, rows) in enumerate(zip(sizes, sizes[1:], links)):
        w = widths[i]
        keep = max(0, min(w, b) + min(widths[i + 1], b) - b)
        incoming = _incoming(rows, b)
        states = _start(front, a, min(w, a))
        for r in range(w, 0, -1):
            states = _step(states, r, w, a, b, incoming, keep)
            if not states:
                return None
        front = {(right, head): (done + (xs,), ys)
                 for (_, _, right, head), (done, xs, ys) in states.items()}
    (suffix, _), (done, tail) = next(iter(front.items()))
    return done + (tuple(_bits(((1 << sizes[-1]) - 1) ^ suffix)) + tail,)


def _valid(sizes, links, caps, orders):
    """Check the original address differences, independently of the DP rules."""
    if len(orders) != len(sizes):
        return False
    if any(sorted(order) != list(range(a)) for order, a in zip(orders, sizes)):
        return False
    for i, rows in enumerate(links):
        for x, mask in enumerate(rows):
            for y in range(sizes[i + 1]):
                if mask & (1 << y):
                    hop = sizes[i] + orders[i + 1].index(y) - orders[i].index(x)
                    if hop > caps[i]:
                        return False
    return True


def _compare(sizes, links, caps):
    brute = any(_valid(sizes, links, caps, orders)
                for orders in product(*(permutations(range(a)) for a in sizes)))
    for solve in ([chain_order, middle_order] if len(sizes) == 3 else [chain_order]):
        result = solve(sizes, links, caps)
        if ((result is not None) != brute or
                (result is not None and not _valid(sizes, links, caps, result))):
            raise AssertionError((solve.__name__, sizes, links, caps, brute, result))
    return brute


def _cases(sizes, caps_list):
    # Every binary relation, including empty rows and unreferenced words.
    spaces = [product(range(1 << b), repeat=a) for a, b in zip(sizes, sizes[1:])]
    count = possible = 0
    for links in product(*spaces):
        for caps in caps_list:
            possible += _compare(sizes, links, caps)
            count += 1
    print(f"{sizes}: {count} cases, {possible} feasible")
    return count


def check():
    count = _cases((2, 2), [(c,) for c in range(4)])
    count += _cases((2, 2, 2), list(product(range(4), repeat=2)))
    count += _cases((2, 3, 2), [(2, 2), (3, 3)])
    count += _cases((2, 2, 2, 2), [(1, 1, 1), (2, 2, 2)])
    if not _compare((3,), (), ()):
        raise AssertionError("one table")
    # All individual boundaries and their composition pass, the chain fails.
    left, right = (1, 3, 6, 15), (3, 1, 1, 15)
    composed = []
    for mask in left:
        row = 0
        for x in _bits(mask):
            row |= right[x]
        composed.append(row)
    if not all(_compare((4, 4), (rows,), (4,)) for rows in (left, right, composed)):
        raise AssertionError("pair or composition")
    if _compare((4, 4, 4), (left, right), (4, 4)):
        raise AssertionError("incompatible first words")
    # Same boundary sets, different required order on the two common positions.
    nested = (1, 3, 7, 15)
    for right, expected in ((nested, True), ((1, 7, 3, 15), False)):
        if _compare((4, 4, 4), (nested, right), (4, 4)) != expected:
            raise AssertionError("ordered overlap")
    # The middle boundary must consume and emit ordered overlaps at once.
    links = (nested, (1, 5, 7, 15), (1, 7, 3, 15))
    if not _compare((4, 4, 4, 4), links, (4, 4, 4)):
        raise AssertionError("two ordered overlaps")
    print(f"{count} exhaustive cases and 8 extra cases passed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", required=True,
                        help="compare the two DPs with permutation enumeration")
    parser.parse_args()
    check()
