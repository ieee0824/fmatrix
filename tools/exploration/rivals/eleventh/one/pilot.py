"""Window proposals only. Use an exact check on all rows before multiplication."""
from dataclasses import dataclass

P = 8191


def insert(pivots, row):
    """Incremental RREF, mirroring sampleSpace.add in repair_space.go."""
    v = list(row)
    for p, base in pivots.items():
        if v[p]:
            a = v[p]
            v = [(x - a * y) % P for x, y in zip(v, base)]
    if not any(v):
        return False
    j = next(i for i, x in enumerate(v) if x)
    inv = pow(v[j], -1, P)
    v = tuple(x * inv % P for x in v)
    for p, old in pivots.items():
        if old[j]:
            a = old[j]
            pivots[p] = tuple((x - a * y) % P for x, y in zip(old, v))
    pivots[j] = v
    return True


def span(rows):
    pivots = {}
    for row in rows:
        insert(pivots, row)
    return tuple(pivots[j] for j in sorted(pivots))


def dependent(rows):
    """The cheap proposal. Collect the original rows that fail to extend."""
    pivots = {}
    return tuple(row for row in rows if not insert(pivots, row))


def dual(window):
    """Return original rank and C_j for each physical row j via transpose."""
    cols = {}
    for column in zip(*window):
        insert(cols, column)
    free = tuple(j for j in range(len(window)) if j not in cols)
    signatures = []
    for j in range(len(window)):
        if j in cols:
            signatures.append(tuple((-cols[j][f]) % P for f in free))
        else:
            signatures.append(tuple(int(f == j) for f in free))
    return tuple(sorted(cols)), free, tuple(signatures)


@dataclass(frozen=True)
class Pilot:
    basis: tuple
    rank: int
    lost: int
    zero: tuple
    pairs: tuple


def core(window, budget=1):
    """Exact intersection of spans after <= budget deletions, for budget 1 or 2.

    Window vectors include a final homogeneous coordinate.
    A nonzero direction contributes a weighted sum at budget 2.
    """
    if not window or budget not in (1, 2):
        raise ValueError("nonempty window and budget 1 or 2 required")
    pivots, _, signatures = dual(window)
    rank = len(pivots)
    zero = []
    groups = {}
    generators = []
    for j, col in enumerate(signatures):
        scale = next((x for x in col if x), 0)
        if not scale:
            zero.append(j)
        elif budget == 1:
            generators.append(window[j])
        else:
            inv = pow(scale, -1, P)
            key = tuple(x * inv % P for x in col)
            groups.setdefault(key, []).append((j, scale))
    repeats = []
    for entries in groups.values():
        if len(entries) == 1:
            generators.append(window[entries[0][0]])
            continue
        repeats.append(tuple(j for j, _ in entries))
        generators.append(tuple(sum(scale * window[j][h] for j, scale in entries) % P
                                for h in range(len(window[0]))))
    lost = len(zero) + sum(len(e) - 1 for e in repeats)
    basis = span(generators)
    assert len(basis) + lost == rank
    return Pilot(basis, rank, lost, tuple(zero), tuple(repeats))


def joint(windows, budget=1):
    """Union the required subspaces. Validate the returned proposal separately."""
    return span(row for window in windows for row in core(window, budget).basis)


def sparse_planes(window, allowance):
    """Codimension-one candidates with <= 2 exceptions among basis rows.

    Yield exceptions as ordered physical row numbers. Each complement has
    rank R-1. Every such hyperplane spanned by its inliers is represented.
    """
    pivots, free, sig = dual(window)
    for a, i in enumerate(pivots):
        x = sig[i]
        support = [free[k] for k, t in enumerate(x) if t]
        if 1 + len(support) <= allowance:
            yield tuple(sorted([i] + support))
        if allowance < 2:
            continue
        for j in pivots[a + 1:]:
            y = sig[j]
            active = 0
            ratios = {}
            for u, v in zip(x, y):
                if u or v:
                    active += 1
                if u and v:
                    # The functional takes 1 at pivot i and ratio at j.
                    z = (-u * pow(v, -1, P)) % P
                    ratios[z] = ratios.get(z, 0) + 1
            for z, hits in ratios.items():
                if 2 + active - hits > allowance:
                    continue
                lost = [free[k] for k, (u, v) in enumerate(zip(x, y))
                        if (u + z * v) % P]
                yield tuple(sorted([i, j] + lost))
