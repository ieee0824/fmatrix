"""Check residual keys, shifted decoding and wrapping four-lane repair."""
from itertools import combinations

MASK = (1 << 64) - 1
MOD = 1 << 16


def signed(x):
    return (x + 32768) % MOD - 32768


def pack(values, shifts):
    return sum(x << s for x, s in zip(values, shifts)) & MASK


def verify(n, degree, free, pivot, rules):
    # rules[j] = (denominator, constant, free coefficients)
    omitted = sorted(rules)
    assert sorted([*free, pivot, *omitted]) == list(range(n))
    rhs = [[((67*i + 97*j) & 255) - 128 for j in range(4)] for i in range(n)]
    coeff = []
    for j in omitted:
        den, const, a = rules[j]
        row = [0] * n
        for k, v in zip(free, a):
            row[k] = -v
        row[j] = den
        coeff.append((row, const))
    results = []
    for regular in (False, True):
        bounds = []
        for v, offset in coeff:
            if regular:
                low = sum(sorted(v)[:degree]) - offset
                high = sum(sorted(v)[-degree:]) - offset
            else:
                low = sum(x for x in v if x < 0) - offset
                high = sum(x for x in v if x > 0) - offset
            assert low <= 0 <= high
            bounds.append((low, (high - low).bit_length()))
        shifts = [sum(w for _, w in bounds[:i]) for i in range(len(bounds))]
        width = sum(w for _, w in bounds)
        assert width <= 64
        seed = pack([-offset for _, offset in coeff], shifts)
        keys = [pack([v[j] for v, _ in coeff], shifts) for j in range(n)]
        bias = pack([low for low, _ in bounds], shifts)
        seen = {}
        for subset in combinations(range(n), degree):
            f = (seed + sum(keys[t] for t in subset)) & MASK
            u = (f - bias) & MASK
            decoded = tuple(low + ((u >> s) & ((1 << w) - 1))
                            for (low, w), s in zip(bounds, shifts))
            actual = tuple(sum(v[t] for t in subset) - offset for v, offset in coeff)
            assert decoded == actual
            assert (f == 0) == (not any(actual))
            assert seen.setdefault(f, actual) == actual
            pred = [0] * n
            for k in free:
                pred[k] = int(k in subset)
            for j in omitted:
                den, const, a = rules[j]
                pred[j] = (const + sum(v * pred[k] for k, v in zip(free, a))) * pow(den, -1, MOD) % MOD
            pred[pivot] = degree - sum(pred)
            for lane in range(4):
                proxy = signed(sum(pred[j] * rhs[j][lane] for j in range(n)))
                changes = signed(sum(x * pow(rules[j][0], -1, MOD) * (rhs[j][lane] - rhs[pivot][lane])
                                     for x, j in zip(decoded, omitted)))
                assert signed(proxy + changes) == sum(rhs[j][lane] for j in subset)
        results.append((width, len(seen)))
    assert results[0][1] == results[1][1] and results[0][0] >= results[1][0]
    print("columns", n, "all/degree width and keys", results)


if __name__ == "__main__":
    verify(8, 4, (0, 1, 2, 4, 5, 6), 7, {3: (1, 2, (-1, -1, -1, 0, 0, 0))})
    anchor = (0, 1, 5, 8)
    rules = {}
    for j, den in enumerate((3, 5, 7, 11), 5):
        values = tuple((17*j + 11*k) % 47 - 23 for k in range(5))
        const = den * int(j in anchor) - sum(values[k] for k in (0, 1))
        rules[j] = den, const, values
    verify(10, 4, (0, 1, 2, 3, 4), 9, rules)
    # A signed interpretation of the main pass does not remove final wrap.
    assert signed(127 - 259*127) + signed(259*127) == -65409
    assert signed(-65409) == 127
    print("OK")
