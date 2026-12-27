"""Two polynomial cases of bounded forward hops. See docs/HOP_PATHS.md."""
import argparse
from collections import deque
from itertools import combinations_with_replacement, permutations, product


def free_paths(sizes, cap):
    """Minimum number of chains, free table order, all pairs possible on each hop.

    Each chain lists table indices. Its first lookup has a separate base.
    """
    if not sizes or min(sizes) < 1 or cap < 0:
        raise ValueError("positive table sizes and a nonnegative cap required")
    ids = sorted(range(len(sizes)), key=sizes.__getitem__)
    left, right = 1, len(ids)
    while left < right:
        m = (left + right + 1) // 2
        if all(sizes[ids[i]] + sizes[ids[m - 1 - i]] <= cap + 1
               for i in range(m // 2)):
            left = m
        else:
            right = m - 1
    m = left
    zigzag = tuple(ids[m - 1 - i // 2] if i % 2 == 0 else ids[i // 2]
                   for i in range(m))
    return (zigzag,) + tuple((x,) for x in ids[m:])


def _matching(adj):
    """One perfect matching via augmenting paths, with no recursive DFS."""
    n = len(adj)
    right = [-1] * n
    left = [-1] * n
    for root in range(n):
        todo = deque([root])
        pred = [-1] * n
        end = -1
        while todo and end < 0:
            x = todo.popleft()
            for y in adj[x]:
                if pred[y] != -1:
                    continue
                pred[y] = x
                if left[y] < 0:
                    end = y
                    break
                todo.append(left[y])
        if end < 0:
            raise ValueError("boundary has no perfect matching")
        while end >= 0:
            x = pred[end]
            left[end] = x
            right[x], end = end, right[x]
    return right


def _topological(after):
    degree = [0] * len(after)
    for targets in after:
        for v in targets:
            degree[v] += 1
    todo = deque(i for i, d in enumerate(degree) if d == 0)
    order = []
    while todo:
        u = todo.popleft()
        order.append(u)
        for v in after[u]:
            degree[v] -= 1
            if not degree[v]:
                todo.append(v)
    return order if len(order) == len(after) else None


def _expand(labels, order):
    return tuple(tuple(table[i] for i in order) for table in labels)


def matched_paths(width, links):
    """Minimum contiguous chains, fixed table order and table sizes = cap = width.

    links[t][x] is the mask of neighbors in table t+1. Each boundary
    must admit a perfect matching. Return one tuple of local orders per chain.
    """
    if width < 1:
        raise ValueError("positive width required")
    result = []
    identity = tuple(range(width))
    labels = [identity]  # local symbol in each table, indexed by common ID
    after = [set() for _ in identity]
    order = identity
    for rows in links:
        if len(rows) != width or any(row < 0 or row >> width for row in rows):
            raise ValueError("invalid boundary")
        adj = [tuple(y for y in identity if mask & (1 << y)) for mask in rows]
        mate = _matching(adj)
        nxt = tuple(mate[x] for x in labels[-1])
        common = [0] * width
        for i, y in enumerate(nxt):
            common[y] = i
        for i, x in enumerate(labels[-1]):
            for y in adj[x]:
                if common[y] != i:
                    after[common[y]].add(i)
        new_order = _topological(after)
        if new_order is None:
            # Removing this boundary also removes its matching constraints.
            result.append(_expand(labels, order))
            labels = [identity]
            after = [set() for _ in identity]
            order = identity
        else:
            labels.append(nxt)
            order = new_order
    result.append(_expand(labels, order))
    return tuple(result)


def matched_order(width, links):
    """One chain, or None if impossible. Missing perfect matching raises ValueError."""
    paths = matched_paths(width, links)
    return paths[0] if len(paths) == 1 else None


def _check_free():
    count = one = 0
    for n in range(1, 6):
        for sizes in combinations_with_replacement(range(1, 6), n):
            # For each permutation, split every boundary whose worst hop is too big.
            gaps = [tuple(sizes[x] + sizes[y] - 1 for x, y in zip(order, order[1:]))
                    for order in permutations(range(n))]
            for cap in range(10):
                want = 1 + min(sum(g > cap for g in row) for row in gaps)
                paths = free_paths(sizes, cap)
                flat = [i for path in paths for i in path]
                if (len(paths) != want or sorted(flat) != list(range(n))
                        or not all(paths)
                        or any(sizes[x] + sizes[y] - 1 > cap
                               for path in paths for x, y in zip(path, path[1:]))):
                    raise AssertionError((sizes, cap, paths, want))
                count += 1
                one += want == 1
    print(f"free order: {count} cases, {one} single chains")


def _valid(rows, a, b):
    # Check actual address differences, without common IDs or graph ordering.
    w = len(rows)
    return all(w + j - i <= w or not (rows[x] & (1 << y))
               for i, x in enumerate(a) for j, y in enumerate(b))


def _costs(rows, orders):
    return tuple(tuple(int(not _valid(rows, a, b)) for b in orders) for a in orders)


def _compare(w, links, costs):
    # Try every pair of permutations at every boundary. For a fixed current
    # permutation the cheapest prefix suffices, even if we restarted the address.
    best = [1] * len(costs[links[0]])
    for rows in links:
        best = [min(a + b for a, b in zip(best, col)) for col in zip(*costs[rows])]
    want = min(best)
    paths = matched_paths(w, links)
    if len(paths) != want or sum(map(len, paths)) != len(links) + 1:
        raise AssertionError((w, links, paths, want))
    t = 0
    for path in paths:
        if not path or any(sorted(o) != list(range(w)) for o in path):
            raise AssertionError((w, links, path))
        for a, b in zip(path, path[1:]):
            if not _valid(links[t], a, b):
                raise AssertionError((w, links, path, t))
            t += 1
        t += 1
    return want


def _check_matched(w, n):
    orders = tuple(permutations(range(w)))
    costs = {}
    for rows in product(range(1 << w), repeat=w):
        # Independently decide whether this relation is in the special case.
        if any(all(rows[x] & (1 << y) for x, y in enumerate(p)) for p in orders):
            costs[rows] = _costs(rows, orders)
        else:
            try:
                matched_order(w, (rows,))
            except ValueError:
                continue
            raise AssertionError(("missing matching", w, rows))
    count = one = 0
    for links in product(costs, repeat=n - 1):
        one += _compare(w, links, costs) == 1
        count += 1
    print(f"width {w}, {n} tables: {count} cases, {one} single chains")


def check():
    _check_free()
    _check_matched(2, 5)
    _check_matched(3, 3)
    # Scrambled dictionary lengths, including byte-addressed 8-byte entries.
    for sizes, cap, want in (((17, 16, 15, 16), 31, 1), ((17, 16, 17, 16), 31, 3),
                             ((128, 135, 121, 130, 126), 255, 1)):
        paths = free_paths(sizes, cap)
        if len(paths) != want or any(sizes[x] + sizes[y] - 1 > cap
                                     for p in paths for x, y in zip(p, p[1:])):
            raise AssertionError((sizes, cap, paths, want))
    if matched_order(1, ()) != ((0,),):
        raise AssertionError("one table")
    for w in (2, 5, 31, 255):
        diag = tuple(1 << i for i in range(w))
        a = (1, 3) + diag[2:]
        b = (3, 2) + diag[2:]
        if (matched_order(w, (a, b)) is not None
                or len(matched_paths(w, (a, b))) != 2
                or matched_order(w, (a, a)) is None):
            raise AssertionError(("incompatible orders", w))
    # Distinct local names for the same common ID on five successive tables.
    w = 5
    links = []
    for t in range(4):
        rows = [1 << ((x + 1) % w) for x in range(w)]
        rows[(2 * t + 1) % w] |= 1 << ((2 * t + 1) % w)
        links.append(tuple(rows))
    orders = tuple(permutations(range(w)))
    costs = {rows: _costs(rows, orders) for rows in links}
    if _compare(w, links, costs) != 1:
        raise AssertionError("rotated matchings")
    print("additional checks passed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", required=True,
                        help="compare both algorithms with permutation enumeration")
    parser.parse_args()
    check()
