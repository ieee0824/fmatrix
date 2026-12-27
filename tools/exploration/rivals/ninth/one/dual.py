"""Exact affine row exceptions by rational basis coordinates and dual signatures.

Research reference, Python >=3.10. Binary rows are nonnegative bit masks.
Fitted.deleted uses original row numbers, including for repeated masks.
"""
from dataclasses import dataclass
from fractions import Fraction
from math import comb, gcd, lcm


@dataclass(frozen=True)
class Fitted:
    deleted: tuple[int, ...]
    choices: int
    delta: int
    stage: str


def primitive(values):
    """Representative of a rational line, and zero for the zero vector."""
    values = tuple(values)
    g = gcd(*values)
    if not g:
        return values
    if next(v for v in values if v) < 0:
        g = -g
    return tuple(v // g for v in values)


def basis(rows, k, indices, stop=None):
    """Greedy actual row IDs, pivot columns. Intercept is always column 0."""
    ids, pivots, vectors = [], [], []
    for i in indices:
        mask = 1 | (rows[i] << 1)
        x = tuple((mask >> j) & 1 for j in range(k + 1))
        for p, v in zip(pivots, vectors):
            u = x[p]
            if u:
                x = primitive(v[p] * s - u * t for s, t in zip(x, v))
        if not any(x):
            continue
        ids.append(i)
        pivots.append(next(j for j, a in enumerate(x) if a))
        vectors.append(x)
        if len(ids) == k + 1 or len(ids) == stop:
            break
    return ids, pivots


def inverse_table(rows, ids, pivots):
    """Return D and integer rows of G=D*(B[:,pivots])^-1."""
    n = len(ids)
    work = []
    for a, i in enumerate(ids):
        mask = 1 | (rows[i] << 1)
        work.append([Fraction((mask >> j) & 1) for j in pivots]
                    + [Fraction(int(a == b)) for b in range(n)])
    for j in range(n):
        p = next(i for i in range(j, n) if work[i][j])
        work[p], work[j] = work[j], work[p]
        scale = work[j][j]
        work[j] = [x / scale for x in work[j]]
        for i in range(n):
            if i != j and work[i][j]:
                t = work[i][j]
                work[i] = [a - t * b for a, b in zip(work[i], work[j])]
    inv = [row[n:] for row in work]
    den = lcm(*(x.denominator for row in inv for x in row))
    return den, [tuple(int(den * x) for x in row) for row in inv]


def coordinates(mask, pivots, inverse):
    """D times the coefficients of (1,mask) in the selected row basis."""
    answer = list(inverse[0])
    for p, row in zip(pivots[1:], inverse[1:]):
        if mask & (1 << (p - 1)):
            for j, x in enumerate(row):
                answer[j] += x
    return tuple(answer)


def narrow_votes(rows, ids, pivots, inverse, delta, slack):
    """Find all optimal choices at cost delta or delta+1 without storing Y."""
    n = len(ids)
    fixed = set(ids)
    first = [0] * n
    support = [-1] * n         # first physical nonzero index, -2 if at least two
    labels = [0] * n
    for i, mask in enumerate(rows):
        if i in fixed:
            continue
        v = coordinates(mask, pivots, inverse)
        if slack == 0:
            for j, a in enumerate(v):
                if a:
                    first[j] = 1
            if n - sum(first) < delta:
                return None
            continue
        names = {}
        for j, a in enumerate(v):
            if a:
                if first[j] == 0:
                    first[j], support[j] = a, i
                else:
                    support[j] = -2
                g = gcd(a, first[j])
                if first[j] < 0:
                    g = -g
                pair = (a // g, first[j] // g)
            else:
                pair = (0, 1)
            key = (labels[j], *pair)
            labels[j] = names.setdefault(key, len(names))
    zero = [ids[j] for j in range(n) if first[j] == 0]
    if len(zero) >= delta:
        return Fitted(tuple(sorted(zero)[:delta]), comb(len(zero), delta),
                      delta, "zero")
    if slack == 0:
        return None
    classes = {}
    for j, a in enumerate(first):
        if a:
            members = classes.setdefault(labels[j], [])
            if not members and support[j] >= 0:
                members.append(support[j])  # the corresponding unit column
            members.append(ids[j])
    count, best = 0, None
    need = delta + 1
    for members in classes.values():
        if len(zero) + len(members) < need:
            continue
        count += comb(len(zero) + len(members), need)
        chosen = tuple(sorted(zero + members)[:need])
        if best is None or chosen < best:
            best = chosen
    return None if best is None else Fitted(best, count, delta, "line")


def thin(rows, k, ids, r, e):
    """Mutable IDs K, frozen external basis T, or None for a proved rejection."""
    chosen = list(ids)
    seen = set(ids)
    score = excess = len(ids) - r
    while score < e:
        layer, _ = basis(rows, k, (i for i in range(len(rows)) if i not in seen))
        if not layer:
            break
        chosen.extend(layer)
        seen.update(layer)
        excess += max(0, len(layer) - r)
        if excess > e:
            return None
        score += max(1, len(layer) - r)
    frozen, _ = basis(rows, k, (i for i in range(len(rows)) if i not in seen))
    if excess + max(0, len(frozen) - r) > e:
        return None
    return chosen, frozen


def signatures(rows, ids, pivots, inverse, chosen, frozen):
    """C restricted to mutable IDs. The R basis columns are rescaled by -D."""
    n = len(ids)
    assert chosen[:n] == ids
    extra = chosen[n:]
    y = [coordinates(rows[i], pivots, inverse) for i in extra + frozen]
    cols = [primitive(row[j] for row in y) for j in range(n)]
    cols.extend(tuple(int(i == j) for i in range(len(y)))
                for j in range(len(extra)))
    return cols


def flats(cols, d):
    """Enumerate masks of all rank-d flats exactly once by quotienting."""
    zero = 0
    classes = {}
    for i, col in enumerate(cols):
        if any(col):
            classes[col] = classes.get(col, 0) | (1 << i)
        else:
            zero |= 1 << i
    if d == 0:
        yield zero
        return
    if d > len(classes) or d > len(cols[0]):
        return
    if d == 1:
        for mask in classes.values():
            yield zero | mask
        return
    for v, mask in classes.items():
        first = mask & -mask
        p = next(j for j, a in enumerate(v) if a)
        projected = [primitive(v[p] * a - x[p] * v[j]
                               for j, a in enumerate(x) if j != p)
                     for x in cols]
        for sub in flats(projected, d - 1):
            live = sub & ~zero
            if (live & -live) == first:
                yield sub


def fit(rows, k, target_q, e):
    """Optimal feasible exceptions and their multiplicity. None means infeasible.

    Costs for d>=2 grow rapidly with slack. This reference has no hidden timeout.
    """
    if not rows or k < 0 or target_q < 0 or e < 0:
        raise ValueError("nonempty rows and nonnegative k, target_q, e required")
    if any(x < 0 or x.bit_length() > k for x in rows):
        raise ValueError("row outside declared width")
    e = min(e, len(rows) - 1)
    r = target_q + 1
    ids, pivots = basis(rows, k, range(len(rows)), r + e + 1)
    delta = len(ids) - r
    if delta <= 0:
        return Fitted((), 1, 0, "full")
    if delta > e:
        return None
    _, inverse = inverse_table(rows, ids, pivots)
    slack = e - delta
    quick = narrow_votes(rows, ids, pivots, inverse, delta, slack)
    if quick is not None or slack <= 1:
        return quick
    reduced = thin(rows, k, ids, r, e)
    if reduced is None:
        return None
    chosen, frozen = reduced
    cols = signatures(rows, ids, pivots, inverse, chosen, frozen)
    for d in range(2, min(slack, len(cols[0]), len(chosen) - delta) + 1):
        count, best = 0, None
        need = delta + d
        for mask in flats(cols, d):
            n = mask.bit_count()
            if n < need:
                continue
            count += comb(n, need)
            picked = tuple(sorted(x for i, x in enumerate(chosen)
                                  if mask >> i & 1)[:need])
            if best is None or picked < best:
                best = picked
        if best is not None:
            return Fitted(best, count, delta, f"flat-{d}")
    return None
