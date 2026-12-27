"""Exact two-by-b membership at b+1 rows and one-bit boundary examples."""

from argparse import ArgumentParser
from collections import Counter
from itertools import combinations, product
from math import comb


def require(ok, detail):
    if not ok:
        raise AssertionError(detail)


def bits(mask):
    while mask:
        bit = mask & -mask
        yield bit
        mask ^= bit


def omissions(rows):
    live = 0
    for x in rows:
        live |= x
    missing_together = {}
    for x in rows:
        absent = live ^ x
        for bit in bits(absent):
            missing_together[bit] = missing_together.get(bit, 0) | absent
    return missing_together


def compatible(a, b, missing_together):
    return all(not missing_together[bit] & b for bit in bits(a))


def sharing_pair(rows):
    """Find two rows that can share their right slot, or return None."""
    missing_together = omissions(rows)
    for i, j in combinations(range(len(rows)), 2):
        u, v = rows[i], rows[j]
        if compatible(u & ~v, v & ~u, missing_together):
            return i, j
    return None


def minimum_right(rows):
    """Group all pairs by their two differences, then build an optimal table."""
    unique = list(dict.fromkeys(rows))
    missing_together = omissions(unique)
    counts = Counter()
    for x, y in combinations(unique, 2):
        a, b = x & ~y, y & ~x
        counts[max(a, b), min(a, b)] += 1
    saved, left = 0, (0, 0)
    for (a, b), count in counts.items():
        if count > saved and compatible(a, b, missing_together):
            saved, left = count, (a, b)
    # Prefer the nonempty left term if the other one is empty.
    right = set()
    for x in rows:
        word = left[0] if not left[0] & ~x else left[1]
        residual = x ^ word
        require(not word & residual and word | residual == x, "wrong optimum sum")
        right.add(residual)
    require(len(right) == len(unique) - saved, "wrong matching size")
    return len(right)


def construct(rows, pair):
    i, j = pair
    u, v = rows[i], rows[j]
    left = [u & ~v, v & ~u]
    right = [u & v]
    refs = [None] * len(rows)
    refs[i], refs[j] = (0, 0), (1, 0)
    for r, x in enumerate(rows):
        if r == i or r == j:
            continue
        side = int(bool(left[0] & ~x))
        require(not left[side] & ~x, "missing left term")
        refs[r] = (side, len(right))
        right.append(x ^ left[side])
    require(len(right) == len(rows) - 1, "slot count")
    for x, (p, q) in zip(rows, refs, strict=True):
        require(not left[p] & right[q] and left[p] | right[q] == x, "wrong sum")
    return left, right, refs


def fits_three(rows):
    return any(not x & ~(rows[(i + 1) % 3] | rows[(i + 2) % 3])
               for i, x in enumerate(rows))


def fits_four(rows):
    if len(set(rows)) < 4:
        unique = list(set(rows))
        return len(unique) <= 2 or fits_three(unique)
    # Compare both the OR and AND for integer, carry-free equality per column.
    for i in range(1, 4):
        a, b = rows[0], rows[i]
        c, d = [rows[j] for j in range(1, 4) if j != i]
        if a | b == c | d and a & b == c & d:
            return True
    return False


def wirings(m, b):
    """All row address maps modulo independent renaming of each table."""
    def visit(refs, used_left, used_right):
        if len(refs) == m:
            yield refs
            return
        for i in range(min(2, used_left + 1)):
            for j in range(min(b, used_right + 1)):
                yield from visit(refs + [(i, j)], max(i + 1, used_left),
                                 max(j + 1, used_right))

    yield from visit([], 0, 0)


def signatures(m, b):
    """Independent brute force. Bit c-1 stands for a nonzero column pattern c."""
    answers = set()
    for refs in wirings(m, b):
        allowed = 0
        for slots in product((0, 1), repeat=2 + b):
            pattern = 0
            for r, (i, j) in enumerate(refs):
                value = slots[i] + slots[2 + j]
                if value > 1:
                    break
                pattern |= value << r
            else:
                if pattern:
                    allowed |= 1 << (pattern - 1)
        answers.add(allowed)
    return answers


def families(m, b):
    feasible = bytearray(1 << ((1 << m) - 1))
    for allowed in signatures(m, b):
        s = allowed
        while s:
            feasible[s] = 1
            s = (s - 1) & allowed
    feasible[0] = 1
    return feasible


def check_all_patterns(m):
    by_size = [None] + [families(m, b) for b in range(1, m)]
    row_bits = [sum(1 << (c - 1) for c in range(1, 1 << m) if c >> i & 1)
                for i in range(m)]
    for s, ok in enumerate(by_size[2]):
        rows = [s & mask for mask in row_bits]
        minimum = minimum_right(rows)
        for b in range(1, m):
            require((minimum <= b) == by_size[b][s], ("minimum", m, b, s))
        pair = sharing_pair(rows)
        require((pair is not None) == by_size[m - 1][s], ("pair", m, s))
        if pair is not None:
            construct(rows, pair)
        test = fits_three if m == 3 else fits_four
        require(test(rows) == ok, ("square", m, s))
        if m == 3 and ok:
            # Keep the old pattern as well, as if that column had a duplicate.
            for bit in bits(s):
                pattern = bit.bit_length()
                for i in range(m):
                    if not pattern >> i & 1:
                        new_pattern = pattern | (1 << i)
                        require(by_size[2][s | (1 << (new_pattern - 1))], "active addition")
    for b in range(1, m):
        feasible = by_size[b]
        print(f"2 x {b}, m={m}: feasible {sum(feasible)}/{len(feasible)} pattern families")


def check_five_rows():
    choices = signatures(5, 4)
    count = 0
    for rows in combinations(range(16), 5):
        s = 0
        for col in range(4):
            pattern = sum(((x >> col) & 1) << i for i, x in enumerate(rows))
            if pattern:
                s |= 1 << (pattern - 1)
        require(any(not s & ~p for p in choices), "five rows on four columns")
        require(sharing_pair(rows) is not None, "no shared pair")
        count += 1
    require(count == 4368, "number of five-row sets")
    print(f"2 x 4, m=5: all {count} distinct five-row sets on four columns fit")


def check_square():
    a, b, c = 1, 2, 4
    old = [a, b, a | c, b | c]
    require(fits_four(old) and fits_three(old[:3]), "original square")
    new = [a, b | a, a | c, b | c]
    require(not fits_four(new) and len(set(new)) == 4, "adding to a square")
    require(not fits_three([a, b, c]), "removing from the third row")
    require(not fits_four([a, b, c, a | b | c]), "even counts do not suffice")


def minimum_width(m):
    d = 1
    while comb(d, d // 2) < m:
        d += 1
    return 5 if m == 5 else d


def thin_example(m):
    """Return the impossible instance, its edited row index and added bit."""
    if m in (4, 5):
        return [1, 6, 10, 12, 24][:m], 1, 4
    d = minimum_width(m)
    k = d // 2
    core = [sum(1 << j for j in xs) for xs in combinations(range(k + 2), k)]
    require(len(core) <= m, "core size")
    rows = core.copy()
    for xs in combinations(range(d), k):
        if len(rows) == m:
            break
        if xs[-1] >= k + 2:
            rows.append(sum(1 << j for j in xs))
    return rows, 0, 1


def marker_example(b):
    a, z, e = 1, 2, 4
    rows = [z | 8] + [a | (1 << (3 + i)) | (e if i == 1 else 0)
                      for i in range(1, b)]
    return rows + [a | z | e], b, e


def check_example(m, width, original):
    rows, idx, edit = original
    require(len(rows) == m and rows[idx] & edit and edit.bit_count() == 1, "edit")
    before = rows.copy()
    before[idx] ^= edit
    for samples in (before, rows):
        live = 0
        for x in samples:
            live |= x
        require(live == (1 << width) - 1, "active columns")
        require(len(set(samples)) == m and 0 not in samples, "distinct nonzero rows")
    pair = sharing_pair(before)
    require(pair is not None, "original should fit")
    construct(before, pair)
    require(sharing_pair(rows) is None, "edited should fail")
    require(minimum_right(before) == m - 1 and minimum_right(rows) == m, "minimum sizes")


def check_deletion(b):
    a, c = 1, 2
    h = [1 << (j + 2) for j in range(b)]
    before = [x | y for x in h for y in (a, c)]
    after = [h[0]] + before[1:]
    require(minimum_right(before) == b, "complete rectangle")
    require(minimum_right(after) == 2 * b - 1, "deletion jump")
    if b != 3:
        return
    # Inspect every actual pair, testing the two differences against every row.
    for rows, expected in ((before, (10, (a, c), 3)), (after, (13, (0, c), 1))):
        counts = Counter(tuple(sorted((x & ~y, y & ~x))) for x, y in combinations(rows, 2))
        colors, only, freq = expected
        require(len(counts) == colors and sum(counts.values()) == 15, "color totals")
        missing = omissions(rows)
        for (u, v), count in counts.items():
            ok = all(not (u & ~x) or not (v & ~x) for x in rows)
            require(ok == compatible(u, v, missing) == ((u, v) == only), "color check")
            if ok:
                require(count == freq, "eligible color count")
    # Independent test of the impossibility of using just four right words.
    s = 0
    for col in range(5):
        pattern = sum(((x >> col) & 1) << i for i, x in enumerate(after))
        s |= 1 << (pattern - 1)
    require(all(s & ~allowed for allowed in signatures(6, 4)), "four-word obstruction")
    print("deletion for b=3: all 15 pairs checked, 10 -> 13 colors, minimum 3 -> 5")


def check():
    check_square()
    for m in (3, 4):
        check_all_patterns(m)
    check_five_rows()
    for b in (3, 4, 5, 6, 9, 10, 11, 19, 20, 35, 64, 128, 251, 252, 256):
        m = b + 1
        check_example(m, b + 3, marker_example(b))
        check_example(m, minimum_width(m), thin_example(m))
        units = [1 << j for j in range(m)]
        require(minimum_right([3] + units[1:]) == b and minimum_right(units) == m,
                "active deletion at b+1 rows")
    require(minimum_width(257) == 11, "257-row width")
    print("active 0->1 examples passed, including 2 x 256 at 257 rows, 11 columns")
    for b in (3, 4, 5, 6, 8, 16, 32):
        check_deletion(b)


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true", required=True)
    cli.parse_args()
    check()
