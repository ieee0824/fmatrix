"""Check the two sharp examples in docs/MIXED_LINEAR_SPLIT.md."""

import argparse
from itertools import combinations, combinations_with_replacement, product


def _require(ok, *detail):
    if not ok:
        raise AssertionError(detail)


def _stream(x):
    while True:
        x ^= (x << 13) & 0xffffffff
        x ^= x >> 17
        x ^= (x << 5) & 0xffffffff
        yield x


def _labels(seed, size):
    values = []
    for word in _stream(seed):
        x = word & 255
        if x and x not in values:
            values.append(x)
            if len(values) == size:
                return values


def _dot(a, b):
    return (a & b).bit_count() & 1


def _rank(values):
    basis = {}
    for x in values:
        while x:
            k = x.bit_length()
            if k not in basis:
                basis[k] = x
                break
            x ^= basis[k]
    return len(basis)


def _i16(x):
    _require(-32768 <= x <= 32767, "int16", x)
    return x


def _walsh(labels, weights, size):
    """One lane of the sum of weights with nonzero inner product."""
    h = [0] * size
    for a, w in zip(labels, weights, strict=True):
        h[a] = _i16(h[a] + w)
    step = 1
    while step < size:
        for base in range(0, size, 2 * step):
            for pos in range(base, base + step):
                x, y = h[pos], h[pos + step]
                h[pos], h[pos + step] = _i16(x + y), _i16(x - y)
        step *= 2
    diff = [_i16(h[0] - x) for x in h]
    _require(not any(x & 1 for x in diff), "odd Walsh numerator")
    return [x // 2 for x in diff]


def _verify(name, left, right, allowed, columns, project, target, expected_counts):
    """The row generators supply two 128-bit masks. Check every address pair."""
    _require(len(left) == len(right) == 256 and left[0] == right[0] == 0, name)
    axes = left + right
    signatures = {sum((v >> j & 1) << i for i, v in enumerate(axes))
                  for j in range(128)}
    _require(0 not in signatures and len(signatures) == 128, "duplicate columns")
    rows = []
    for x, y in product(range(256), repeat=2):
        _require(allowed(x, y) == (left[x] & right[y] == 0), "forbidden", x, y)
        if allowed(x, y):
            rows.append((x, y, left[x] | right[y]))
    _require(len(rows) == len({v for _, _, v in rows}) == target, name)
    _require(sorted(j for group in columns for j in group) == list(range(128)),
             "partition")
    counts = []
    for group in columns:
        mask = sum(1 << j for j in group)
        counts.append(len({v & mask for _, _, v in rows}))
    _require(counts == expected_counts and max(counts) <= 256,
             "four-table construction", counts)
    mixed = sum(1 << j for group in columns[2:] for j in group)
    mixed_count = len({v & mixed for _, _, v in rows})
    _require(mixed_count > 256, "mixed patterns", mixed_count)

    # A unit input tests both tables independently. This verifies every
    # coefficient on the full grid using the disjointness check above.
    for j in range(128):
        b = [0] * 128
        b[j] = 1
        a, c = project(b)
        _require(a == [(v >> j) & 1 for v in left], "left basis", j)
        _require(c == [(v >> j) & 1 for v in right], "right basis", j)

    # Compute each direct dot product independently via signed bit planes.
    stream = _stream(20261228)
    rhs = [(-128, 127, (next(stream) & 255) - 128, (next(stream) & 255) - 128)
           for _ in range(128)]
    for lane, values in enumerate(zip(*rhs)):
        a, c = project(values)
        planes = [(sum(((b >> i) & 1) << j for j, b in enumerate(values)), w)
                  for i, w in enumerate((1, 2, 4, 8, 16, 32, 64, -128))]
        for x, y, v in rows:
            direct = sum((v & bits).bit_count() * w for bits, w in planes)
            _require(_i16(a[x] + c[y]) == direct, "direct product", lane, x, y)
    print(f"{name}: {len(rows)} rows, four raw tables {counts}, "
          f"mixed {mixed_count}, 128 unit inputs and 4 signed lanes OK")
    return mixed_count


def _missing_bound(s):
    # k isolated edges. Each other component has at most 3/2 vertices per edge.
    best = 0
    for k in range(s + 1):
        vertices = (3 * s + k) // 2
        a = vertices // 2
        b = vertices - a
        best = max(best, (a + 1) * (b + 1) - s - k * (k + 1) // 2)
    return best


def _spectrum(signal, t):
    """Unnormalized character coefficient, evaluated directly on one axis."""
    return sum((1 - 2*_dot(x, t)) * bit for x, bit in enumerate(signal))


def _check_minor(axes, indices, recover):
    """Certify L A[:,indices] = 256 I with an integer linear left multiplier."""
    for pos, j in enumerate(indices):
        strips = [[(mask >> j) & 1 for mask in axis] for axis in axes]
        got = recover(*strips)
        expected = [0] * len(indices)
        expected[pos] = 256
        _require(got == expected, "projection lower bound", pos, j)


def _check_general():
    labels = _labels(39, 30)
    diff = [sum(_dot(d, t) << i for i, t in enumerate(labels))
            for d in range(1, 256)]
    w = min(x.bit_count() for x in diff)
    _require(w == 10 and all(x & y for x, y in combinations(diff, 2)),
             "two proper subspaces", w)
    # Average the number outside over all nonzero orthogonal directions.
    cap = [min(2**r - 1, len(labels) - 2*w + (w >> (7-r))) for r in range(8)]
    most = max(sum(cap[r] for r in t)
               for t in combinations_with_replacement(range(1, 8), 3)
               if sum(t) <= 11)
    _require(most == 29 < len(labels), "three proper subspaces", cap, most)
    # Independently enumerate the rank triples still possible on either side.
    choices = [t for t in product(range(9), repeat=3)
               if 8 in t or (min(t) and sum(cap[r] for r in t) >= len(labels))]
    for a, b in product(choices, repeat=2):
        ranks = [x + y for x, y in zip(a, b)]
        if max(ranks) <= 8:
            _require(sum(r < 8 for r in ranks) <= 1, "two mixed groups", a, b)
    upper = max(map(_missing_bound, range(20)))
    _require(upper == 242 and _missing_bound(20) == 268, "upper bound", upper)
    print(f"general: min weight {w}, capacities {cap}, maximum {most}/30, "
          f"mixed upper bound for <=19 missing {upper}")

    # Raw columns 0..53, 54..107 are pure. The last 20 are mixed.
    pairs = [(i, i % 17 + 1) for i in range(1, 18)]
    pairs += [(i, i + 2) for i in range(1, 8)]
    stars = [(9 + i, 12 + 2*i + j) for i in range(3) for j in range(2)]
    edges = [(i, i) for i in range(1, 5)] + stars
    edges += [(i, i) for i in range(5, 9)] + [(j, i) for i, j in stars]
    missing = set(edges)

    def mask(x, side):
        pure = sum(_dot(x, t) << i for i, t in enumerate(labels))
        pure |= sum(int(x in pair) << (30+i) for i, pair in enumerate(pairs))
        extra = sum(int(e[side] == x) << (108+i) for i, e in enumerate(edges))
        return (pure << (54*side)) | extra

    def project(b):
        tables = []
        for side in range(2):
            base = 54*side
            marker = [0] * 18  # only 1..17 store projected terms
            for k, pair in enumerate(pairs):
                for i in pair:
                    marker[i] = _i16(marker[i] + b[base + 30 + k])
            for e, z in zip(edges, b[108:], strict=True):
                marker[e[side]] = _i16(marker[e[side]] + z)
            table = _walsh(labels, b[base:base+30], 256)
            for x in range(1, 18):
                table[x] = _i16(table[x] + marker[x])
            tables.append(table)
        return tables

    def recover_side(signal):
        # Cancel the 17 marker positions with unused frequencies having
        # the same low five bits. Recover 128 times each parity coefficient.
        pure = []
        for t in labels:
            other = next(z for z in range(1, 256) if z % 32 == t % 32 and z not in labels)
            pure.append(_spectrum(signal, other) - _spectrum(signal, t))
        markers = [128*signal[i] - sum(w for w, t in zip(pure, labels) if _dot(i, t))
                   for i in range(1, 18)]
        cycle = [sum((-1)**h * markers[(i-h) % 17] for h in range(17))
                 for i in range(17)]
        return [2*w for w in pure] + cycle

    axes = [[mask(x, side) for x in range(256)] for side in range(2)]
    indices = [54*side + i for side in range(2) for i in range(47)]
    _check_minor(axes, indices, lambda l, r: recover_side(l) + recover_side(r))
    groups = [range(54), range(54, 108), range(108, 118), range(118, 128)]
    mixed = _verify("general", *axes,
                    lambda x, y: (x, y) not in missing, groups, project, 65516,
                    [256, 256, 68, 68])
    _require(mixed == _missing_bound(20), "sharpness")


def _check_parity():
    # Check the non-star estimate for affine bits. Translate the addresses
    # to normalize the first two independent forms on each side to x0, x1.
    # The third form needs at most one new coordinate and an affine offset.
    best = 0
    for a, b, c, d in product(range(1, 8), range(1, 8), range(2), range(2)):
        if c == d == 0 and (a, b) in ((1, 1), (2, 2)):
            continue
        valid = sum(not (x & y & 3) and not ((_dot(a, x) ^ c) and (_dot(b, y) ^ d))
                    for x, y in product(range(8), repeat=2))
        best = max(best, valid)
    _require(best == 32, "three mixed columns", best)

    xlabels = [1 << j for j in range(7)] + [15, 51, 85]
    rlabels = _labels(2, 59)
    _require(all(_rank(c) == 4 for c in combinations(xlabels, 4)), "x labels")
    tagged = rlabels + [r | 256 for r in rlabels]
    detect = [sum(_dot(a, r) << j for j, r in enumerate(tagged))
              for a in range(1, 512)]

    def forced_rank(m):
        # Drop the tag. Repetitions of the same label need only be kept once.
        m = (m | (m >> 59)) & ((1 << 59) - 1)
        return _rank(rlabels[i] for i in range(59) if m >> i & 1)

    minima = [8, 8, 8]
    for d, e in combinations_with_replacement(range(1, 512), 2):
        tags = (d >> 8) + (e >> 8)
        rank = forced_rank(detect[d-1] & detect[e-1])
        minima[tags] = min(minima[tags], rank)
    _require(minima == [5, 8, 7], "tag-specific ranks", minima)
    print(f"parity: third column bound {best}/64, 130816 difference pairs, "
          f"minimum forced rank {min(minima)}")

    def project(b):
        first = _walsh(xlabels, b[:10], 128)
        extra = _i16(sum(b[69:]))
        first += [_i16(x + extra) for x in first]
        values = [_i16(x + y) for x, y in zip(b[10:69], b[69:], strict=True)]
        return first, _walsh(rlabels, values, 256)

    left = [sum(_dot(u, a) << i for i, a in enumerate(xlabels))
            | ((u >> 7) * ((1 << 59) - 1) << 69) for u in range(256)]
    right = [sum(_dot(y, a) << (i+10) for i, a in enumerate(tagged))
             for y in range(256)]

    def recover(first, second):
        # The last selected column is the first mixed column, with label R_0.
        extra = first[128]
        x = [-4 * _spectrum(first[:128], t) for t in xlabels]
        y = [-2 * _spectrum(second, t) for t in rlabels]
        y[0] -= 256 * extra
        return x + y + [256 * extra]

    _check_minor([left, right], range(70), recover)
    groups = [range(10), range(10, 69)]
    groups += [[i+69 for i, r in enumerate(rlabels) if r & 1 == t] for t in (0, 1)]
    mixed = _verify("parity", left, right, lambda u, y: u < 128 or not y,
                    groups, project, 32896, [128, 256, 129, 256])
    _require(mixed == 257, "mixed parity count", mixed)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true", required=True)
    cli.parse_args()
    _check_general()
    _check_parity()
    print("integer certificates: 256 I on 94 and 70 input columns")
