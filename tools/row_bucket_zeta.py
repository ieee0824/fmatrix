"""Check a fused upper zeta transform for all projection cardinalities."""

from argparse import ArgumentParser
from collections import Counter
from dataclasses import dataclass
from itertools import combinations_with_replacement, product
from random import Random

from armprobe.report import require


@dataclass
class Work:
    split_rows: int = 0
    small: int = 0
    butterflies: int = 0
    pruned_masks: int = 0
    pruned_by_small: int = 0


def histogram(rows, n, mask):
    """Direct oracle. Bit j selects column j, including for the empty mask."""
    cols = [j for j in range(n) if mask >> j & 1]
    return Counter(tuple(row[j] for j in cols) for row in rows)


def agreement(x, y, d):
    return sum(1 << j for j in range(d) if x[j] == y[j])


def bucket_zeta(rows, n, *, cap=None, modulus=None, audit=False):
    """Return Q (or min(Q, cap)) in mask order, together with operation counts.

    Rows are sequences of n hashable symbols. The optional modulus is strictly
    larger than the number of rows, even if the requested counts are capped.
    """
    require(0 <= n <= 16 and all(len(row) == n for row in rows), "shape")
    require(cap is None or cap > 0, "positive cap")
    require(modulus is None or modulus > len(rows), "modulus must exceed m")
    h = [0] * (1 << n)
    work = Work()

    def reduce(x):
        return x if modulus is None else x % modulus

    def add(i, c):
        h[i] = reduce(h[i] + c)

    def emit(base, d, bucket):
        # All rows agree on the selected high bits. Count their distinct
        # suffixes by inclusion-exclusion, using at most two earlier rows.
        add(base + (1 << d) - 1, len(bucket))
        if len(bucket) >= 2:
            ab = agreement(bucket[0], bucket[1], d)
            add(base + ab, -1)
        if len(bucket) == 3:
            ac = agreement(bucket[0], bucket[2], d)
            bc = agreement(bucket[1], bucket[2], d)
            add(base + ac, -1)
            add(base + bc, -1)
            add(base + (ac & bc), 1)

    def visit(base, d, done, buckets):
        # High bits are fixed to base. The low d bits have not been processed.
        # 'done' counts projections onto base from previously emitted buckets.
        end = base + (1 << d)
        q = done + len(buckets)
        if audit:
            require(reduce(sum(h[base:end])) == done, "slice sum")
            require(len(histogram(rows, n, base)) == q, "prefix cardinality")
        if cap is not None and q >= cap:
            # This whole slice is isolated from all later sibling updates.
            work.pruned_masks += end - base
            if d and done >= cap:
                work.pruned_by_small += 1
            for i in range(base, end):
                h[i] = cap
            return
        if not d:
            add(base, len(buckets))
            return

        large = []
        for bucket in buckets:
            if len(bucket) <= 3:
                emit(base, d, bucket)
                work.small += 1
                done += 1
            else:
                large.append(bucket)

        # Fuse the first pending zeta axis of all earlier and new terms.
        half = 1 << (d - 1)
        right = 0
        for i in range(base, base + half):
            value = h[i + half]
            right = reduce(right + value)
            add(i, value)
        work.butterflies += half
        visit(base, d - 1, done, large)

        # Only the child selecting column d-1 refines the live partitions.
        children = []
        for bucket in large:
            work.split_rows += len(bucket)
            by_value = {}
            for row in bucket:
                by_value.setdefault(row[d - 1], []).append(row)
            children.extend(by_value.values())
        visit(base + half, d - 1, right, children)

    visit(0, n, 0, [rows] if rows else [])
    return h, work


def check_case(rows, n, cap):
    expected = []
    splits = butterflies = 0
    for mask in range(1 << n):
        freq = histogram(rows, n, mask)
        expected.append(len(freq))
        if len(freq) < cap:
            u = (mask & -mask).bit_length() - 1 if mask else n
            splits += u * sum(v for v in freq.values() if v >= 4)
            butterflies += (1 << u) - 1
    mod = 1 << max(1, len(rows).bit_length())
    full, work = bucket_zeta(rows, n, audit=True)
    require(full == expected, "uncapped reference")
    require(work.butterflies == n * (1 << n) // 2, "fused zeta cost")
    limited = [min(cap, q) for q in expected]
    for limit, ring in ((None, mod), (cap, None), (cap, mod)):
        got, stats = bucket_zeta(rows, n, cap=limit, modulus=ring, audit=True)
        require(got == (expected if limit is None else limited), "oracle mismatch")
        if limit is not None:
            require(stats.pruned_masks == sum(q >= cap for q in expected), "pruning")
            require(stats.split_rows == splits, "split row count")
            require(stats.butterflies == butterflies, "pruned zeta cost")
    return work


def verify():
    # Exhaust all multisets of at most five ternary rows on two columns.
    cases = 0
    for m in range(6):
        for rows in combinations_with_replacement(product(range(3), repeat=2), m):
            check_case(rows, 2, 3)
            cases += 1
    print("ternary multisets", cases)
    for rows in ([], [()], [()] * 5):
        check_case(rows, 0, 1)
    # All three pair agreements differ. The common intersection is empty.
    check_case([(0, 0, 1), (0, 1, 0), (2, 0, 0)], 3, 2)
    rng = Random(20261228)
    for _ in range(96):
        n, m = rng.randrange(1, 10), rng.randrange(1, 45)
        sizes = [rng.choice((1, 2, 3, 7, 256)) for _ in range(n)]
        rows = [bytes(rng.randrange(s) for s in sizes) for _ in range(m)]
        check_case(rows, n, rng.randrange(1, m + 2))
    print("random matrices", 96)

    # The last eight columns already give 256 different projections.
    # A ninth takes this to 257, leaving the low bit free when pruning.
    rows = [(0, 0) + bits for bits in product(range(2), repeat=8)]
    rows += [(1, 1) + (0,) * 8, (0, 1) + (0,) * 8]
    check_case(rows, 10, 257)
    full, _ = bucket_zeta(rows, 10)
    capped, work = bucket_zeta(rows, 10, cap=257, modulus=512)
    masks = (1020, 1022, 1023)
    require([full[i] for i in masks] == [256, 257, 258], "boundary")
    require([capped[i] for i in masks] == [256, 257, 257], "capped boundary")
    require(work.pruned_by_small > 0, "cut from earlier emissions alone")
    print("boundary 256 257 258 -> 256 257 257, pruned masks", work.pruned_masks)

    # 85 triples give 255 distinct values. Adding the size of one more
    # triple temporarily gives 258, before the -3+1 correction lands at 256.
    rows = list(product(range(85), range(3)))
    rows = [(low, high) for high, low in rows] + [(0, 85)] * 3
    check_case(rows, 2, 257)
    got, _ = bucket_zeta(rows, 2, cap=257, modulus=512)
    require(got[3] == 256, "do not saturate signed intermediate coefficients")

    n = 9
    rows = [tuple(int(i == j) for j in range(n)) for i in range(n)]
    work = check_case(rows, n, 257)
    require(work.split_rows >= n * (1 << (n - 3)), "skew lower bound")
    print("identity matrix", n, "split row visits", work.split_rows,
          "zeta additions", work.butterflies)


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true", required=True)
    cli.parse_args()
    verify()
