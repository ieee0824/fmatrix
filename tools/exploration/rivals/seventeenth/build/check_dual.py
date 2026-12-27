"""Independent small checks for build/DUAL.md. No flow solver is needed."""

from argparse import ArgumentParser
from functools import lru_cache
from itertools import product


TRI = (-1, 0, 1)


def ceildiv(x, y):
    return (x + y - 1) // y


@lru_cache(None)
def low_place(bits, offsets):
    # A unit of low cost never outweighs a unit of error, even at full price.
    return min((sum(abs(x - o - low) for x, o in zip(bits, offsets)), abs(low))
               for low in TRI)


def direct(rows, p):
    """Enumerate H with no sign restriction. Eliminate L one position at a time."""
    words = [tuple(row[j] for row in rows if j < len(row))
             for j in range(len(rows[0]))]
    records = set()
    for h in product(TRI, repeat=len(rows)):
        offsets = tuple(p + v for v in h)
        errors = terms = 0
        for word in words:
            e, w = low_place(word, offsets[:len(word)])
            errors += e
            terms += w
        records.add((sum(map(abs, h)), terms, errors))
    return tuple(records)


def stats(rows):
    x, y = rows
    n = len(y)
    a, b = sum(x[:n]), sum(y)
    return len(x), n, a, sum(x[n:]), b - a, sum(j != k for j, k in zip(x, y))


def closed(rows, p):
    if len(rows) == 1:
        n, w = len(rows[0]), sum(rows[0])
        return [(p, w, 0), (1 - p, n - w, 0)]
    q, n, a, f, delta, d = stats(rows)
    ones = f + (2 * a + delta - d) // 2
    choices = [(2 * p, ones, d), (2 - 2 * p, q - d - ones, d),
               (1, f, n - delta), (1, q - n - f, n + delta)]
    choices.append((1, q - a - f, n - delta) if p else (1, a + f, n + delta))
    return choices


def best(records, c, num, den):
    return min((den * (high + c * e) + num * low, e) for high, low, e in records)


def add(left, right):
    return left[0] + right[0], left[1] + right[1]


def matching(rows, c):
    dp = [0, 0]
    for i in range(2, len(rows) + 1):
        _, n, _, _, delta, d = stats(rows[i - 2:i])
        dp.append(max(dp[-1], dp[-2] + min(c * d, 1 + c * (n - abs(delta)))))
    return dp[-1]


def divided(rows, c):
    den = len(rows)
    both = []
    for p in (0, 1):
        dp = [(p * den, 0)]
        for i in range(1, den + 1):
            dp.append(max(add(dp[i - j], best(closed(rows[i - j:i], p), c, j, den))
                          for j in range(1, min(2, i) + 1)))
        both.append(dp[-1])
    unit, err = min(both)
    return ceildiv(unit, den), 0 if unit % den else err


def two_rows(rows, c):
    q, n, a, f, delta, d = stats(rows)
    w = 2 * a + delta + f
    twice = min(w + f, 2 + 2 * q - w - f) + (2 * c - 1) * d
    assert twice % 2 == 0
    return min((twice // 2, d),
               (min(1 + f, 2 + q - a - f) + c * (n - delta), n - delta),
               (min(1 + q - n - f, 1 + a + f) + c * (n + delta), n + delta))


def bounds(m, b, d, r, h, c):
    cap = (2 << (b // 2)) + (2 << ((b - 1) // 2)) - 2
    small = ceildiv(max(0, d - cap), b)
    x = max(0, d - 2 * b + 1)
    large = max(0, min(ceildiv(c * x, b), ceildiv((r + h) * x, m + x - 1)) - h)
    return small, large


@lru_cache(None)
def check_group(rows, den):
    for p in (0, 1):
        actual = direct(rows, p)
        choices = closed(rows, p)
        for c in (3, 11):
            for num in range(den + 1):
                assert best(actual, c, num, den) == best(choices, c, num, den)


def check_column(x, q):
    m = len(x)
    rows = tuple(x[i:i + q] for i in range(0, m, q))
    for i in range(len(rows)):
        check_group(rows[i:i + 1], len(rows))
        if i:
            check_group(rows[i - 1:i + 1], len(rows))
    records = [(p + hi, lo, err) for p in (0, 1) for hi, lo, err in direct(rows, p)]
    err0 = min(e for _, _, e in records)
    windows = [(b, len({x[t:t + b] for t in range(m - b + 1)})) for b in range(2, m + 1)]
    blocks = [(size // 2, sum(min(sum(row), len(row) - sum(row))
                              for row in (x[t:t + size] for t in range(0, m, size))))
              for size in range(1, min(8, m) + 1)]
    for c in (3, 11):
        optimum = best(records, c, 1, 1)
        lower = divided(rows, c)
        assert matching(rows, c) <= lower[0] and lower <= optimum
        if len(rows) == 2:
            assert lower == two_rows(rows, c) == optimum
        for b, d in windows:
            if q >= b:
                assert d <= q + 2 * b - 1 + b * err0
            for h, r in blocks:
                small, large = bounds(m, b, d, r, h, c)
                if q < b:
                    assert small <= err0
                else:
                    assert large <= optimum[0]


def main():
    parser = ArgumentParser()
    parser.add_argument("--all", action="store_true", help="exhaustive through nine rows")
    args = parser.parse_args()
    assert bounds(8192, 15, 6900, 2850, 4, 3) == (426, 1298)
    assert bounds(65535, 19, 55400, 19000, 4, 3) == (2809, 8699)
    count = 0
    for m in range(3, 10 if args.all else 8):
        for x in product((0, 1), repeat=m):
            for q in range(2, m):
                check_column(x, q)
                count += 1
    for word, q in (("001100110011", 4), ("0111", 3), ("01111", 4),
                    ("1111001000", 3), ("011100100", 3), ("000111", 3),
                    ("00010101001111", 7), ("11100001010101111", 4)):
        check_column(tuple(map(int, word)), q)
        count += 1
    print("PASS build dual", count)


if __name__ == "__main__":
    main()
