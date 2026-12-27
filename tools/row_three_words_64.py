"""Check the 766-row, 64-column one-bit boundary for three 256-word tables."""

from argparse import ArgumentParser
from itertools import combinations, permutations, product


FULL = (1 << 64) - 1
TOP = 1 << 63
LOW = TOP - 1
K = 256
PER_TABLE = K - 1
ORDINARY = 3 * PER_TABLE


def require(condition, detail):
    if not condition:
        raise AssertionError(detail)


def add(x, y):
    """GF(9) encoded by u+3v, with field element u+v*t and t^2=-1."""
    return (x % 3 + y % 3) % 3 + 3 * ((x // 3 + y // 3) % 3)


def mul(x, y):
    u, v = x % 3, x // 3
    s, t = y % 3, y // 3
    return (u * s - v * t) % 3 + 3 * ((u * t + v * s) % 3)


def polynomial(a, b, c):
    word = 0
    for x in range(7):
        y = add(a, mul(x, add(b, mul(c, x))))
        word |= 1 << (9 * x + y)
    return word


def extra(i, j):
    # These translations are cyclic shifts of column numbers, not field sums.
    first = sum(1 << (9 * i + (x + j) % 9) for x in (0, 1, 3, 4))
    second = sum(1 << (9 * j + (x + i) % 9) for x in (5, 6, 7))
    return first | second


def all_markers():
    basic = [polynomial(*abc) for abc in product(range(9), repeat=3)]
    more = [extra(i, j) for i, j in permutations(range(7), 2)]
    return basic + more


def inputs(markers):
    return [x if i < PER_TABLE else x | TOP for i, x in enumerate(markers)] + [TOP]


def plan(markers, bit=0):
    """Special row TOP|bit. An optional extra slot is appended to table 0."""
    tables = [[TOP], [0], [0]]
    ids = []
    for i, x in enumerate(markers):
        t = i // PER_TABLE
        indices = [0, 0, 0]
        indices[t] = len(tables[t])
        ids.append(tuple(indices))
        tables[t].append(x)
    if bit:
        tables[0].append(TOP | bit)
    ids.append((K if bit else 0, 0, 0))
    return tables, ids


def combine(words):
    value = 0
    for word in words:
        require(0 <= word <= FULL and not (word & value), "overlapping masks")
        value |= word
    return value


def verify_plan(markers, rows, bit):
    tables, ids = plan(markers, bit)
    require(list(map(len, tables)) == [K + bool(bit), K, K], "table sizes")
    for t, table in enumerate(tables):
        require(len(set(table)) == len(table), "duplicate within a table")
        require({r[t] for r in ids} == set(range(len(table))), "unused slot")
    for row, refs in zip(rows, ids, strict=True):
        require(combine(tables[t][i] for t, i in enumerate(refs)) == row, "wrong row")


def check():
    pool = all_markers()
    require(len(pool) == 729 + 42, "marker count")
    require(all(0 < w <= LOW and w.bit_count() == 7 for w in pool), "marker weight")
    require(all((a & b).bit_count() <= 2 for a, b in combinations(pool, 2)),
            "a triple is shared")

    # Exhaust assignments of any seven marked positions to three operands.
    for owners in product(range(3), repeat=7):
        require(max(owners.count(t) for t in range(3)) >= 3, "no private operand")

    markers = pool[:ORDINARY]
    rows = inputs(markers)
    require(len(rows) == len(set(rows)) == 766 and 0 not in rows, "ordinary rows")
    require([r & LOW for r in rows] == markers + [0], "marker projection")
    verify_plan(markers, rows, 0)

    # 765 distinct private slots leave exactly one slot per table for the
    # special row. Each of the three remaining slots is used on 511 rows.
    require(ORDINARY + 3 == 3 * K, "slot count")
    mandatory = len(rows) - PER_TABLE
    require(mandatory == 511, "reuse count")
    frequencies = []
    for j in range(63):
        bit = 1 << j
        require(sum(bool(w & bit) for w in pool[:729]) == 81, "field balance")
        freq = sum(bool(r & bit) for r in rows[:-1])
        frequencies.append(freq)
        require(81 <= freq <= 117 and freq + 1 < mandatory, "flag frequency")
        changed = rows[:-1] + [TOP | bit]
        require(len(set(changed)) == 766 and rows[-1] ^ changed[-1] == bit, "one bit")
        require(all((changed[-1] & w).bit_count() <= 2 for w in markers),
                "special row could use a private slot")
        verify_plan(markers, changed, bit)

    # An edit to an ordinary row can instead update its single-use slot.
    tables, ids = plan(markers)
    accepted = 0
    for i, (x, refs) in enumerate(zip(rows[:-1], ids[:-1], strict=True)):
        t = i // PER_TABLE
        require(sum(r[t] == refs[t] for r in ids) == 1, "slot is not single-use")
        words = [tables[u][slot] for u, slot in enumerate(refs)]
        for j in range(64):
            bit = 1 << j
            if not x & bit:
                new = words.copy()
                new[t] |= bit
                require(combine(new) == x | bit, "private edit")
                accepted += 1
    require(accepted == 43095, "ordinary edit count")
    print(f"markers={len(pool)} used={ORDINARY} rows={len(rows)} columns=64")
    print(f"flag occurrences before={min(frequencies)}..{max(frequencies)} "
          f"required after={mandatory}")
    print(f"0->1 edits: {accepted} fit in 256, {len(frequencies)} require 257")


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true", required=True)
    cli.parse_args()
    check()
