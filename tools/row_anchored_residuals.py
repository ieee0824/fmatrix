"""Check the saturated-class test in docs/ANCHORED_RESIDUALS.md."""

from argparse import ArgumentParser
from collections import Counter
from functools import reduce
from itertools import combinations, product
from operator import and_, or_


def require(ok, why):
    if not ok:
        raise AssertionError(why)


def anchored(classes, capacity, required=None):
    """One prototype per fixed class, at most capacity distinct residuals.

    Rows and mandatory prototype bits are nonnegative integer masks.
    Return (prototypes, dictionary, number of assignments), or None if
    impossible. A full class is required unless some class already overflows.
    The first table has space for one entry per class.
    """
    if not classes or capacity < 1:
        raise ValueError("need classes and positive capacity")
    if required is None:
        required = [0] * len(classes)
    if len(required) != len(classes):
        raise ValueError("wrong mandatory mask count")

    common, residuals = [], []
    for group, must in zip(classes, required):
        if not group or min(group) < 0 or must < 0:
            raise ValueError("need nonempty classes of nonnegative masks")
        a = reduce(and_, group)
        if must & ~a:
            raise ValueError("mandatory bits must be common to the class")
        common.append(a)
        residual = set()
        for row in group:
            residual.add(row ^ a)
            if len(residual) > capacity:
                return None
        residuals.append(residual)
    dictionary = max(residuals, key=len)
    if len(dictionary) < capacity:
        raise ValueError("no saturated class")

    # A bit common to all rows and mandatory nowhere can be transferred
    # between tables globally. Normalize it to the first table for now.
    free = reduce(and_, common) & ~reduce(or_, required)
    count = 1 << free.bit_count()
    prototypes = []
    for a, must, residual in zip(common, required, residuals):
        votes = Counter()
        for word in dictionary:
            if not (word & must) and (word & ~a) in residual:
                votes[word & a] += 1
        valid = [t for t, hits in votes.items() if hits == len(residual)]
        if not valid:
            return None
        prototypes.append(a ^ min(valid))
        count *= len(valid)
    return prototypes, dictionary, count


def check_assignment(classes, required, result, capacity):
    prototypes, dictionary, count = result
    seen = set()
    require(count > 0 and len(dictionary) == capacity, "dictionary size")
    for group, must, p in zip(classes, required, prototypes, strict=True):
        require(p & must == must, "missing mandatory bit")
        for row in group:
            q = row ^ p
            require(p & q == 0 and p + q == row, "non-disjoint reconstruction")
            seen.add(q)
    require(seen == dictionary, "residual dictionary")


def exhaustive():
    # Enumerate the original prototypes, without fixing a dictionary or a
    # normalization. Equal rows in different classes are allowed.
    cases = possible = 0
    for limit in (2, 3):
        groups = [rows for size in range(1, limit + 1)
                  for rows in combinations(range(8), size)]
        for cls in product(groups, repeat=2):
            if max(map(len, cls)) != limit:
                continue
            for required in ((0, 0), (reduce(and_, cls[0]) & 3, reduce(and_, cls[1]) & 6)):
                choices = [[p for p in range(8) if p & mask == mask
                            and all(p & x == p for x in rows)]
                           for rows, mask in zip(cls, required)]
                expected = 0
                for ps in product(*choices):
                    words = {row - p for rows, p in zip(cls, ps) for row in rows}
                    expected += len(words) <= limit
                result = anchored(cls, limit, required)
                require((result[2] if result else 0) == expected, (cls, required))
                if result:
                    check_assignment(cls, required, result, limit)
                    possible += 1
                cases += 1
    require(anchored([[0, 1, 2]], 2) is None, "overfull")
    repeated = [[1, 1, 3], [1, 3, 3]]
    require(anchored(repeated, 2)[2] == 2, "repeated rows and free common bit")
    try:
        anchored([[0, 1], [0, 2]], 3)
    except ValueError as error:
        require(str(error) == "no saturated class", "unexpected exception")
    else:
        raise AssertionError("cannot anchor on a non-full class")
    print(f"small: {cases} calls, {possible} feasible, exact assignment counts")


def check_prefix(name, cls, next_bit, expected, first):
    # Low eight bits represent the first eight columns. The next column
    # may be moved to this position by a fixed permutation of columns.
    must = [group[0] & 255 for group in cls]
    common = [reduce(and_, group) for group in cls]
    require(len(cls) == len(set(must)) == 256, "prefix classes")
    require(all(row & 255 == p for group, p in zip(cls, must) for row in group),
            "within-class prefix")
    longer = {row & (255 | next_bit) for group in cls for row in group}
    require(len(longer) > 256, "prefix can be extended")
    result = anchored(cls, 256, must)
    require(result and result[0] == first and result[2] == 1, "unique middle choice")
    check_assignment(cls, must, result, 256)
    sizes = [len({row ^ p for group, p in zip(cls, ps) for row in group})
             for ps in (must, common, first)]
    require(sizes == expected, "residual cardinalities")
    print(f"{name}: {sum(map(len, cls))} rows, next prefix {len(longer)}, "
          f"prefix/AND/anchored {sizes}")


def triples():
    def spread(x):
        return sum(1 << (8 + 3*j) for j in range(8) if x >> j & 1)

    cls = [[] for _ in range(256)]
    for a in product(range(3), repeat=8):
        x = sum((q == 1) << j for j, q in enumerate(a))
        y = sum((q == 2) << j for j, q in enumerate(a))
        row = x | spread(y) | (spread(255 ^ y) << 1) | (spread(x + y) << 2)
        cls[x].append(row)
    first = [x | (spread(x) << 2) for x in range(256)]
    check_prefix("triples", cls, 1 << 8, [6561, 6561, 256], first)


def mixed():
    # Same 30 labels and marker graph as MIXED_LINEAR_SPLIT section 2.
    # Column 54 follows the eight-bit prefix. Keep original bit positions.
    labels = [133, 161, 235, 249, 173, 13, 199, 152, 228, 227, 77, 101,
              1, 104, 23, 118, 148, 41, 70, 160, 8, 53, 139, 154, 128,
              90, 224, 47, 223, 155]
    stars = [(9+j//2, 12+j) for j in range(6)]
    edges = [(i, i) for i in range(1, 5)] + stars
    edges += [(i, i) for i in range(5, 9)] + [(v, u) for u, v in stars]
    pairs = [(i, 1+i%17) for i in range(1, 18)] + [(i, i+2) for i in range(1, 8)]

    def axis(x, side):
        parity = sum(((x & t).bit_count() % 2) << j for j, t in enumerate(labels))
        flags = sum((x in p) << (30+j) for j, p in enumerate(pairs))
        return ((parity | flags) << (54*side)) | sum(
            (x == e[side]) << (108+j) for j, e in enumerate(edges))

    left, right = [[axis(i, side) for i in range(256)] for side in range(2)]
    require(len({v & 255 for v in left}) == 256, "first eight labels")
    require(len({v >> 8 for v in left}) == 256, "remaining labels")
    bit = 1 << 54
    require(len({v & ~bit for v in right}) == 256, "right labels")
    cls = [[a | b for b in right if not (a & b) and (u != 200 or b & bit)]
           for u, a in enumerate(left)]
    require(sum(map(len, cls)) == 65536 - 148, "holes")
    check_prefix("mixed", cls, bit, [65388, 384, 256], left)
    counts = [len({(row >> j) & ((1 << width)-1) for g in cls for row in g})
              for j, width in ((0, 54), (54, 54), (108, 10), (118, 10), (108, 20))]
    require(counts == [256, 256, 68, 68, 268], "raw tables")
    print("mixed: four raw groups and all mixed columns", counts)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", required=True)
    parser.parse_args()
    exhaustive()
    triples()
    mixed()
