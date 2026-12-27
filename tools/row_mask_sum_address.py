"""Verify free address layouts for sums of selected bits. See docs/MASK_SUM_ADDRESS.md."""

import argparse
from itertools import combinations, product
from math import gcd


MOD = 1 << 16


def _columns(widths, rows):
    """One output vector per input bit. A physical symbol is a (group, mask) pair."""
    if not rows or not widths or min(widths) < 1:
        raise ValueError("expected at least one row and nonempty bit groups")
    if any(len(row) != len(widths) or
           any(not 0 <= x < 1 << w for w, x in zip(widths, row)) for row in rows):
        raise ValueError("mask does not fit its group")
    return [tuple((row[i] >> j) & 1 for row in rows)
            for i, w in enumerate(widths) for j in range(w)]


def _det(cols):
    """Only used for the small cases, with at most four columns."""
    if not cols:
        return 1
    return sum((-1)**j * x * _det(tuple(c[1:] for i, c in enumerate(cols) if i != j))
               for j, x in enumerate(c[0] for c in cols) if x)


def _bounds(columns, g):
    """Return d+1 for Z and for Z/(2**16), by integer minors of [A, g*1]."""
    m = len(columns[0])
    augmented = columns + [(g,) * m]
    # The two indices use respectively [A,h,MOD*I] and [2A,h,MOD*I].
    index = doubled = MOD**m
    for k in range(1, min(m, len(augmented))+1):
        without = with_h = 0
        for selected in combinations(range(len(augmented)), k):
            uses_h = selected[-1] == len(columns)
            for rows in combinations(range(m), k):
                minor = _det(tuple(tuple(augmented[j][i] for i in rows) for j in selected))
                if uses_h:
                    with_h = gcd(with_h, minor)
                else:
                    without = gcd(without, minor)
        all_minors = gcd(with_h, without)
        if not all_minors:
            break
        integer_bound = k + int(with_h != all_minors)
        scale = MOD**(m-k)
        index = gcd(index, scale * all_minors)
        doubled = gcd(doubled, scale * (1 << (k-1)) * gcd(with_h, 2*without))
    ratio, rem = divmod(doubled, index)
    if rem or ratio < 1 or ratio & (ratio-1):
        raise AssertionError(("indices", doubled, index))
    return integer_bound, ratio.bit_length()


def _covers(generators, columns, mod16):
    """Test all columns against a fixed layout without evaluating the lower bound."""
    m = len(columns[0])
    gen = list(generators)
    if mod16:
        gen.extend(tuple(MOD * int(i == j) for i in range(m)) for j in range(m))
    # Each Euclidean step on two generators keeps their integer span.
    pivots = {}
    for v in gen:
        for i in range(m):
            while v[i] and i in pivots:
                p = pivots[i]
                q = v[i] // p[i]
                v = tuple(x - q*y for x, y in zip(v, p))
                if v[i]:
                    v, pivots[i] = p, v
            if v[i]:
                pivots[i] = v
                break
    for v in columns:
        for i in range(m):
            if not v[i]:
                continue
            if i not in pivots:
                return False
            p = pivots[i]
            q, rem = divmod(v[i], p[i])
            if rem:
                return False
            v = tuple(x - q*y for x, y in zip(v, p))
    return True


def _layouts(n):
    """All set partitions, numbering addresses at their first occurrence."""
    def visit(prefix, slots):
        if len(prefix) == n:
            yield prefix, slots
            return
        for i in range(slots+1):
            yield from visit(prefix + (i,), max(slots, i+1))
    yield from visit((), 0)


def _context_bound(rows):
    """For each group, connect two symbols seen with identical other groups."""
    lower = 1
    for i in range(len(rows[0])):
        graph = {}
        first = {}
        for row in rows:
            v = row[i]
            u = first.setdefault(row[:i]+row[i+1:], v)
            graph.setdefault(v, set()).add(u)
            graph.setdefault(u, set()).add(v)
        largest = 0
        while graph:
            todo = {next(iter(graph))}
            size = 0
            while todo:
                x = todo.pop()
                if x in graph:
                    size += 1
                    todo.update(graph.pop(x))
            largest = max(largest, size)
        lower += largest - 1
    return lower


def _small(widths, rows, expected=None):
    columns = _columns(widths, rows)
    symbols = sorted({(i, mask) for row in rows for i, mask in enumerate(row)})
    ids = {symbol: j for j, symbol in enumerate(symbols)}
    choices = [tuple(ids[i, x] for i, x in enumerate(row)) for row in rows]
    bounds = _bounds(columns, len(widths))
    best = [len(symbols)+1] * 2
    count = 0
    for layout, slots in _layouts(len(symbols)):
        packed = [tuple(layout[j] for j in row) for row in choices]
        counts = [tuple(row.count(i) for row in packed) for i in range(slots)]
        for mod in (0, 1):
            if _covers(counts, columns, mod):
                best[mod] = min(best[mod], slots)
        count += 1
    context = _context_bound(rows)
    if any(not max(context, lower) <= found <= len(symbols)
           for lower, found in zip(bounds, best)):
        raise AssertionError(("lower", rows, bounds, best))
    if best[1] > 1 << (bounds[1]-1):
        raise AssertionError(("upper", rows, bounds, best))
    if expected is not None and tuple(best) != expected:
        raise AssertionError(("minimum", rows, expected, best))
    if expected is None and best[1] != bounds[1]:
        raise AssertionError(("laminar", rows, bounds, best))
    return count


def _pairs_connected(rows):
    for i, j in combinations(range(len(rows[0])), 2):
        edges = {(row[i], row[j]) for row in rows}
        left, right = {rows[0][i]}, set()
        while True:
            before = len(left) + len(right)
            right.update(y for x, y in edges if x in left)
            left.update(x for x, y in edges if y in right)
            if before == len(left) + len(right):
                break
        if any(x not in left or y not in right for x, y in edges):
            return False
    return True


def _wide(wide):
    """Check every input bit and every observation basis vector, with no large search."""
    extra = 7 if wide else 1
    latent = 8 + extra
    widths = (8,) * 16 if wide else (8,) + (1,) * 9
    xs = list(range(257-extra-1)) + [255]
    points = xs + [1 << (8+j) for j in range(extra)]
    subsets = [s for s in range(1, 128) if s & (s-1)][:105]
    rows = []
    for point in points:
        x, y = point & 255, point >> 8
        row = [x if y == 0 else 255]
        for i in range(latent):
            mask = (point >> i) & 1
            if wide:
                for bit, subset in enumerate(subsets[7*i:7*i+7], 1):
                    mask |= int(bool(y & subset)) << bit
            row.append(mask)
        rows.append(tuple(row))
    columns = _columns(widths, rows)
    m = len(rows)
    if (m != 257 or len(set(rows)) != m or len(set(columns)) != sum(widths)
            or any(c[0] or not any(c) for c in columns)):
        raise AssertionError(("rows and bits", wide))
    if not wide and not _pairs_connected(rows):
        raise AssertionError("a two-group projection is disconnected")

    # The first group always points to slot 0. The remaining groups use bit 0.
    ids = {z: i for i, z in enumerate(points)}
    units = [ids[1 << j] for j in range(latent)]
    packed = [(0,) + tuple(i if mask & 1 else 0 for i, mask in enumerate(row[1:], 1))
              for row in rows]
    for column in columns:
        words = [0] + [column[i] for i in units]
        if any(sum(words[j] for j in read) != want for read, want in zip(packed, column)):
            raise AssertionError(("bit reconstruction", wide))
    # Restrict A to the selected unit rows and the helpers' bit 0.
    for i, unit in enumerate(units):
        for j in range(latent):
            if columns[sum(widths[:j+1])][unit] != int(i == j):
                raise AssertionError(("rank witness", wide, i, j))

    # For arbitrary per-symbol values, check the image of MP contains I_m.
    # Slot 0 is zero. Each base x gets its own slot. Each exceptional y adds
    # its own correction to the slot of x=255. Ignore the high helper bits.
    by_x = {x: i+1 for i, x in enumerate(xs)}
    reads = []
    for row in rows:
        offsets = tuple(len(xs)+j if mask & 1 else 0
                        for j, mask in enumerate(row[9:], 1))
        reads.append((by_x[row[0]],) + (0,) * 8 + offsets)
    for target in range(m):
        words = [0] + [int(i == target) for i in range(len(xs))]
        base = words[by_x[255]]
        words.extend(int(i == target) - base for i in range(len(xs), m))
        if any(sum(words[j] for j in read) != (i == target) for i, read in enumerate(reads)):
            raise AssertionError(("full image", wide, target))
    print(f"257 rows, {sum(widths)} bits: {latent+1} mask slots, {m+1} arbitrary slots")


def check():
    binary = tuple(product(range(2), repeat=2))
    count = 0
    for subset in range(1, 1 << len(binary)):
        rows = [row for j, row in enumerate(binary) if subset & (1 << j)]
        count += _small((1, 1), rows)
    count += _small((1, 1, 1), list(product(range(2), repeat=3)))
    count += _small((2, 1), list(product((0, 1, 3), range(2))))
    count += _small((2, 1), list(product(range(4), range(2))), (5, 5))
    star = [(x, 0) for x in range(4)] + [(0, 1)]
    if _context_bound(star) != 5 or _bounds(_columns((2, 1), star), 2) != (4, 4):
        raise AssertionError("context bound")
    count += _small((2, 1), star, (5, 5))
    count += _small((2, 1), [(x, 0) for x in range(4)], (4, 4))
    count += _small((1, 1, 1), [(1, 0, 0), (0, 1, 0), (0, 0, 1)], (4, 3))
    parity = [(0, 0, 0), (1, 1, 0), (1, 0, 1), (0, 1, 1)]
    if _bounds(_columns((1, 1, 1), parity), 3) != (4, 4):
        raise AssertionError("reduction modulo two loses one generator")
    count += _small((1, 1, 1), parity, (4, 4))
    print(f"checked {count} partitions over both rings in 22 small instances")
    _wide(False)
    _wide(True)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true", required=True)
    cli.parse_args()
    check()
