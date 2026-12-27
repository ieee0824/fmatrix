"""Finite checks for DUAL.md. The small checker may read every cell."""

from argparse import ArgumentParser
from collections import Counter
from itertools import product


TRI = (-1, 0, 1)


def atom(word):
    return min(sum(word), 1 + len(word) - sum(word))


def projection(x, q):
    b = len(x) // q
    return max(atom(x[::q]), max(atom(x[i*q:i*q+q]) for i in range(b)))


def fixed(p, axis, groups):
    """For a fixed side the other positions minimize (E,W) independently."""
    errors, terms = 0, p + sum(map(abs, axis))
    for col, count in groups.items():
        if count:
            e, w = min((sum(abs(t - p - h - l) for t, h in zip(col, axis)),
                        abs(l)) for l in TRI)
            errors += e * count
            terms += w * count
    return errors, terms


def direct(x, q):
    a = (len(x) + q - 1) // q
    if a <= q:
        groups = Counter(x[j::q] for j in range(q))
    else:
        groups = Counter(x[i:i+q] for i in range(0, len(x), q))
    for p in (0, 1):
        for axis in product(TRI, repeat=min(a, q)):
            yield fixed(p, axis, groups)


def score(records, c):
    return min(((w + c*e, e) for e, w in records), default=None)


def margins(m, q, weights, c):
    """Best price over every arrangement with these row sums."""
    b, rem = divmod(m, q)
    best = (10**9, 0)
    for p, sign in product((0, 1), (-1, 1)):
        w = [(q if i < b else rem) - v if p else v
             for i, v in enumerate(weights)]
        for t in range(q+1):
            terms, errors = p+t, 0
            for i, v in enumerate(w):
                n = q if i < b else rem
                left, right = max(0, t-q+n), min(t, n)
                choices = []
                for h in TRI:
                    z = sign*(v-n*h)
                    err = max(0, left-z, z-right)
                    choices.append((err, abs(h)))
                err, extra = min(choices)
                if i < b:
                    d = abs(t-v) if sign == 1 else t+v
                    assert (err, extra) == (min(d, abs(q-d)), int(2*d > q))
                terms += extra
                errors += err
            best = min(best, (terms + c*errors, errors))

    # Circular and folded lower bounds, using just complete rows.
    def distance(d):
        return min(d, q-d)

    def circle(t):
        err = sum(distance(abs(w-t)) for w in weights[:b])
        return distance(t) + c*err, err

    circular = min(circle(t) for t in (0,) + weights[:b])
    assert circular == min(circle(t) for t in range(q))
    s = sorted(distance(w) for w in weights[:b])
    z = s[(b-1)//2]
    err = sum(abs(z-v) for v in s)
    assert (z + c*err, err) <= circular <= best
    return best


def sparse_groups(x, q, dirty, level, tail, e):
    """level=None means all complete high positions are equal.

    In that case tail is the signed last shift. Otherwise level is a binary
    column of length b, and tail is the predicted last bit of clean columns.
    """
    b, rem = divmod(len(x), q)
    bad = dirty.copy()
    if rem:
        bad.update(j for j in range(rem)
                   if x[b*q+j] != tail + (x[j] if level is None else 0))
    if len(bad) > e:
        return None
    out = Counter(x[j::q] for j in bad)
    for left, right, long in ((0, rem, True), (rem, q, False)):
        count = right - left - sum(left <= j < right for j in bad)
        if level is None:
            ones = sum(x[left:right]) - sum(x[j] for j in bad if left <= j < right)
            for bit, num in ((0, count - ones), (1, ones)):
                if num:
                    word = (bit,)*b + ((tail + bit,) if long else ())
                    out[word] += num
        elif count:
            out[level + ((tail,) if long else ())] += count
    # Verification only. The fast algorithm never enumerates all q column words.
    assert out == Counter(x[j::q] for j in range(q))
    return out


def proposals(x, q, e):
    b, rem = divmod(len(x), q)
    assert max(b, q) > e
    last = tuple((v,) for v in TRI) if rem else ((),)
    if q <= e:
        rows = Counter(x[i*q:(i+1)*q] for i in range(b))
        groups = rows.copy()
        if rem:
            groups[x[b*q:]] += 1
        for p in (0, 1):
            yield fixed(p, (0,)*q, groups)
            for row, n in rows.items():
                if n >= b - e and 0 < sum(row) < q:
                    for offset in (0, 1):
                        yield fixed(p, tuple(t - offset for t in row), groups)
        return

    fast = q > 2*e
    if fast:
        # Simulate LCE skips for the complete rows and rank/select for deviations.
        diffs = [i for i in range((b-1)*q) if x[i] != x[i+q]]
        dirty = {i % q for i in diffs}
        majority = tuple(int(sum(x[i:i+q])*2 > q) for i in range(0, b*q, q))
        anchors = (majority,)
    else:
        cols = Counter(x[j:j+b*q:q] for j in range(q))
        anchors = tuple(z for z, n in cols.items() if n >= q - e)
        full = Counter(x[j::q] for j in range(q))

    if not fast or len(diffs) <= 2*e:
        for h in TRI:
            for g in last:
                shift = g[0] - h if rem else 0
                groups = sparse_groups(x, q, dirty, None, shift, e) if fast else full
                if groups is not None:
                    for p in (0, 1):
                        yield fixed(p, (h,)*b + g, groups)

    for anchor in anchors:
        if sum(anchor) in (0, b):
            continue
        if fast:
            dirty = {i % q for i in range(b*q) if x[i] != anchor[i//q]}
            if len(dirty) > e:
                continue
        for offset in (0, 1):
            h = tuple(t - offset for t in anchor)
            for g in last:
                tail = g[0] + offset if rem else 0
                groups = sparse_groups(x, q, dirty, anchor, tail, e) if fast else full
                if groups is not None:
                    for p in (0, 1):
                        yield fixed(p, h + g, groups)


def check_case(x, q, totals=None):
    b = len(x) // q
    a = projection(x, q)
    records = tuple(direct(x, q))
    e0, w0 = min(records)
    assert all(e+w >= a for e, w in records)
    assert w0 <= a + e0 + 1, (x, q, a, e0, w0)
    best = {c: score(records, c) for c in (3, 11)}
    for c, (_, opt_e) in best.items():
        assert (c-1)*opt_e <= (c+1)*e0 + 1
        if totals is not None:
            key = q, tuple(sum(x[i:i+q]) for i in range(0, len(x), q)), c
            totals[key] = min(best[c], totals.get(key, best[c]))
    count = 0
    for cap in range(max(q, b)):
        candidates = tuple(proposals(x, q, cap))
        if e0 <= cap:
            assert min(candidates) == (e0, w0), (x, q, cap)
        for c in (3, 11):
            h = score(candidates, c)
            lower = (max(c*(cap+1), a+(c-1)*(cap+1)), cap+1)
            assert h is None or best[c] <= h
            if best[c][1] <= cap or (h is not None and h <= lower):
                assert h == best[c], (x, q, cap, c, best[c], h)
            assert min(h, lower) <= best[c] if h is not None else lower <= best[c]
        count += 1
    return count


def main():
    ap = ArgumentParser()
    ap.add_argument("--all", action="store_true", help="extend exhaustive inputs to m=9")
    args = ap.parse_args()
    cases = caps = 0
    for m in range(3, 10 if args.all else 8):
        totals = {}
        for x in product((0, 1), repeat=m):
            for q in range(2, m):
                caps += check_case(x, q, totals)
                cases += 1
        for (q, weights, c), optimum in totals.items():
            assert margins(m, q, weights, c) == optimum, (m, q, weights, c)
    for bits, q in (("0110111", 3), ("1111001000", 3), ("011100100", 3),
                    ("0001110001110", 3), ("10110000111010", 5),
                    ("0011010111110010", 4)):
        caps += check_case(tuple(map(int, bits)), q)
        cases += 1
    print("dual shapes", cases, "caps", caps)


if __name__ == "__main__":
    main()
