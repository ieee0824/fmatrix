"""Additional finite checks for docs/IMPLICIT_ZERO.md.

Run the original row_relaxed_prefix.py --check separately for its certificates.
This supplement needs only the deterministic generated masks, not a device.
"""

from argparse import ArgumentParser
from collections import Counter

from row_relaxed_prefix import E, generate, require, words


Y = 255 << 8
COLORS = 15 << 16
SINGLE = 1 << 16
FREE = {0} | {1 << j for j in range(128) if j != 16}
REIMBURSE = {word ^ Y for word in FREE}


def check_carriers(case):
    fields = case.carrier
    gap = min((x & ~y).bit_count()
              for i, x in enumerate(fields) for j, y in enumerate(fields) if i != j)
    frequency = min(sum(h >> bit & 1 for h in fields) for bit in range(51))
    require(gap >= 2 and frequency >= 2, "every free word is shared, its partner private")
    return gap, frequency


def check_prices(n):
    # Third-rule products in units of 1/256. Allow both exceptional rows
    # even if they cannot occur together for a particular owner.
    for m in range(1, n + 1):
        exceptional = min(m, 2) if n == 8 else 0
        product = 32 * exceptional + min(8 * 8, 8 * 5, 6 * 6) * (m - exceptional)
        require(n * n * product > 256 * m * m, "strict AM-GM bound")
        lost = min(m, n - m)
        require(n + (n - m - lost) + 2 * m >= 2 * n, "first half")
        if m >= n // 2:
            require(n + 2 * m >= 2 * n, "nonzero private Y or second-half fixed color")


def check_facts(case, masks):
    n = case.n
    first = Counter(y for i, y in case.origins if i < 128)
    require(len(FREE) == len(REIMBURSE) == 128 and FREE.isdisjoint(REIMBURSE),
            "distinct compensation words")
    by_label = {}
    for word in FREE | REIMBURSE:
        z = (word & Y) >> 8
        by_label.setdefault(z, []).append(word)
        carrier = (word & 255) | ((word >> 21 & ((1 << 43) - 1)) << 8)
        require(carrier.bit_count() <= 1, "small projection")
        if word in REIMBURSE:
            require(first[z] == n // 2 and z.bit_count() >= 7, "paid complement capacity")
    if n == 8:
        labels = {y for i, y in case.origins if i == 165}
        require({y for y in labels if y & 170 == 170} == {234, 235}, "owner 165")
        require(labels.isdisjoint(by_label) and 170 not in by_label,
                "no special credit at owner 165")
    rows = [{} for _ in range(256)]
    for (i, y), x in masks.items():
        rows[i][y] = x
        require(x & Y == y << 8, "label")
    for i, block in enumerate(rows):
        if i >= 128:
            colors = Counter(x & COLORS for x in block.values())
            require(colors == Counter({1 << c: n // 4 for c in range(16, 20)}), "color counts")
        for y, x in block.items():
            for word in by_label.get(y, ()):
                if word & ~x:
                    continue
                private = x ^ word
                if i < 128:
                    require(block[255 - y] ^ private == word ^ Y, "same private on complement")
                else:
                    require(private & COLORS and
                            sum(w & private == private for w in block.values()) <= n // 4,
                            "second-half private coverage")
    require(0 in rows[0] and not rows[0][0] & E, "unchanged zero-label witness")
    require({0, 3, 252, 255} <= rows[128].keys() and 3 not in by_label,
            "equality witnesses")
    if masks[128, 0] & E:
        require(all(not x & E for y, x in rows[128].items() if y), "one intervention")
        require(masks[128, 0] & SINGLE and not (masks[128, 3] | masks[128, 252]) & SINGLE,
                "a private containing column 16 misses both witnesses")


def construction(case, masks, flip):
    left, right = {}, set()
    for (i, y), x in masks.items():
        word = (y << 8) | (1 << (16 + min(y, 255 - y) % 4))
        if flip and (i, y) == (128, 0):
            word |= E
        p = left.setdefault(i, x ^ word)
        require(not (p & word) and p | word == x, "sum")
        right.add(word)
    paid = set(left.values()) | right
    require(len(paid) == 512 + int(flip) and 0 not in paid, "paid pool")
    require(not paid & FREE, "construction needs no free word apart from the optional 16")
    require({x for x in paid if x.bit_count() == 1} == {SINGLE}, "one raw column")
    require(len(set(left.values())) == 256 and len(right - {SINGLE}) == 255 + int(flip),
            "left and paid right")
    return len(paid), len(paid) - 1


def check():
    for n in (8, 32, 64):
        case = generate(256, n)
        gap, frequency = check_carriers(case)
        check_prices(n)
        sizes = []
        for flip in (False, True):
            masks = words(case, flip)
            check_facts(case, masks)
            sizes.append(construction(case, masks, flip))
        print(f"n={n} gap={gap} frequency={frequency} raw-column={case.columns[16]} "
              f"original={sizes[0]} changed={sizes[1]}")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", required=True)
    parser.parse_args()
    check()
