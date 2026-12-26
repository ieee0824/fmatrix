"""Independent binary matrix generator and exact acceptance/correction ledger."""
from array import array
from fractions import Fraction
from math import lcm
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
import row_groups
import row_match
import row_projection

SIZES = (1027, 8193, 65539, 131101)
FAMILIES = ("eight4", "eight5", "six6", "grid36")
CHANGES = ("clean", "dirty", "near", "mixed")
P = 8191


def windows(m):
    return [j*(m-64)//7 for j in range(8)]


def seed(m, family, kind):
    return 202701050000+100*m+4*FAMILIES.index(family)+CHANGES.index(kind)


def different(row, family):
    if family == "grid36":
        return any(tuple(sum(6*i+j in cells for j in range(6)) for i in range(6)) != row_projection.COUNTS
                   for cells in (row, {6*(x % 6)+x//6 for x in row}))
    w = {"eight4": 4, "eight5": 5, "six6": 6}[family]
    counts = row_projection.COUNTS if w == 6 else (2,)*8
    return any(sum(x//w == i for x in row) != number for i, number in enumerate(counts))


def modify(rng, row, family, n, far):
    if far:
        while True:
            alt = set(rng.sample(range(n), 16))
            if different(alt, family):
                return alt
    width = {"eight4": 4, "eight5": 5, "six6": 6, "grid36": 1}[family]
    while True:
        a = rng.choice(sorted(row))
        b = rng.randrange(n)
        if b in row:
            continue
        if a//width != b//width:
            return (row-{a}) | {b}


def rref(rows, length, prime=P):
    # Row reduction by columns. All pivots at once, including the affine
    # constant column. This is independent of the incremental Go update.
    matrix = [list(v) for v in rows]
    pivots = []
    for j in range(length):
        p = len(pivots)
        loc = next((i for i in range(p, len(matrix)) if matrix[i][j]), None)
        if loc is None:
            continue
        matrix[loc], matrix[p] = matrix[p], matrix[loc]
        inv = pow(matrix[p][j], -1, prime)
        matrix[p] = a = [(x*inv) % prime for x in matrix[p]]
        for i, b in enumerate(matrix):
            if p != i and b[j]:
                matrix[i] = [(v-b[j]*u) % prime for u, v in zip(a, b)]
        pivots.append(j)
    return dict(zip(pivots, matrix[:len(pivots)], strict=True))


def kernel(basis, length):
    for k in range(length):
        if k not in basis:
            row = [0]*length
            row[k] = 1
            for j, values in basis.items():
                row[j] = (-values[k]) % P
            yield row


def samples(rows, n):
    result = []
    for i in windows(len(rows)):
        matrix = [[int(j in row) for j in range(n)]+[1] for row in rows[i:i+64]]
        result.append(list(kernel(rref(matrix, n+1), n+1)))
    return result


def recover(eq, n):
    if n in eq:
        return None
    free = [i for i in range(n) if i not in eq]
    coefs = []
    for j in free:
        row = [0]*n
        row[j] = 1
        for p, v in eq.items():
            row[p] = -v[j] % P
        coefs.append(row)
    return free, coefs


def chart(rows, constraints, n, bounds=None):
    # Lift each coefficient through an independently enumerated table.
    small = {a*pow(b, -1, P) % P: Fraction(a, b) for b in range(1, 32) for a in range(-127, 128)}
    eq = rref(constraints, n+1)
    if n in eq:
        return None, "inconsistent", -1
    free, coefs = recover(eq, n)
    q = len(free)
    if q > 32:
        return None, "rank", q
    first = next((row for row in rows if all((b[n]+sum(b[j] for j in row)) % P == 0 for b in eq.values())), None)
    if first is None:
        return None, "anchor", q
    for _ in range(65):
        pivot = None
        for i, vs in enumerate(coefs):
            for j, v in enumerate(vs):
                if v not in small:
                    return None, "lift", q
                if small[v].denominator % 2 == 0:
                    pivot = i, j
                    break
            if pivot:
                break
        if pivot is None:
            break
        i, j = pivot
        a = coefs[i]
        inv = pow(a[j], -1, P)
        coefs[i] = a = [v*inv % P for v in a]
        for l, b in enumerate(coefs):
            if l != i and b[j]:
                coefs[l] = [(v-b[j]*u) % P for u, v in zip(a, b)]
        free[i] = j
    else:
        return None, "exchanges", q

    # No uint64 overflow test here. Use exact integers and mixed radices
    # larger than twice each row bound, so any candidate binary row is
    # recognized without a collision. This also tests the Go zero test.
    terms, width, factor, const = q, 0, 1, 0
    weight = [0]*n
    for j in range(n):
        if j in free:
            continue
        a = [small[v[j]] for v in coefs]
        den = lcm(*(x.denominator for x in a))
        if den > 65536:
            return None, "denominator", q
        w = [int(x*den) for x in a]
        offset = den*int(j in first)-sum(x for x, k in zip(w, free) if k in first)
        bound = den+abs(offset)+sum(map(abs, w))
        if bounds is not None:
            bounds.append(bound)
        width += bound.bit_length()
        terms += int(offset != 0)+sum(x != 0 for x in w)
        weight[j] += den*factor
        for k, x in zip(free, w):
            weight[k] -= factor*x
        const -= offset*factor
        factor *= 2*bound+1
    return (weight, const, terms, width), ("wide" if width > 64 else "ok"), q


def profile(rows, constraints, n):
    data, reason, q = chart(rows, constraints, n)
    result = dict(status=reason, q=q, terms=0, check_bits=0, swaps=0, rewrites=0, gaps=0)
    if data is None:
        return result
    weights, const, result["terms"], result["check_bits"] = data
    if reason != "ok":
        return result
    last = 0
    for i, row in enumerate(rows):
        z = const+sum(weights[j] for j in row)
        if z == 0:
            continue
        absent = {w for j, w in enumerate(weights) if j not in row}
        if any(weights[x]-z in absent for x in row):
            result["swaps"] += 1
            result["gaps"] += (i-last)//65536
            last = i+1
        else:
            result["rewrites"] += 1
        if result["swaps"]+result["rewrites"] > len(rows)//4:
            result["status"] = "budget"
            return result
    return result


def make(m, family, kind):
    s = seed(m, family, kind)
    rng = Random(s)
    n, dim = row_projection.FAMILIES[family]
    image = rng.sample(range(128), n)
    order = {x: j for j, x in enumerate(sorted(image))}
    remap = [order[x] for x in image]
    b = array("b", (rng.randrange(-128, 128) for _ in range(512)))
    far, change = set(), set()
    if kind == "dirty":
        change = set(windows(m))
    elif kind == "near":
        change = set(rng.sample(range(m), m//16))
    elif kind == "mixed":
        shuffled = rng.sample(range(m), m//8)
        change, far = set(shuffled), set(shuffled[::4])
    a = array("b", [0])*(128*m)
    rows = []
    for i in range(m):
        src = set(row_projection.select(rng, family))
        require(len(src) == 16 and not different(src, family), "invalid normal row")
        if i in change:
            src = modify(rng, src, family, n, i in far)
            require(different(src, family) and len(src) == 16, "preserved an intended constraint")
        rows.append(tuple(sorted(remap[z] for z in src)))
        for j in src:
            a[128*i+image[j]] = 1
    require(set().union(*rows) == set(range(n)), "inactive column")
    name = f"repair-{family}-{kind}-{m}"
    p = Problem(name, m, 128, 4, a, b)
    raw, inputs, answer = row_groups.raw_input(p)
    row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
    path = row_match.FIXTURES/(name+".pmm1")
    if path.exists():
        require(raw == path.read_bytes(), "conflicting fixture "+name)
    else:
        path.write_bytes(raw)
    frames = samples(rows, n)
    dims = [n-len(eq) for eq in frames]
    union = [v for frame in frames for v in frame]
    smallest = max(frames, key=len)
    result = dict(suite=family+"-"+kind, case=name, seed=s, m=m, k=128, n=4, degree=16,
                  live=n, normal_q=dim, changed=len(change), resampled=len(far),
                  min_q=min(dims), max_q=max(dims), inputs=inputs, answer=answer)
    for key, eq in (("single", smallest), ("common", union)):
        result.update({key+"_"+field: v for field, v in profile(rows, eq, n).items()})
    return result


def roster():
    for m in SIZES:
        for family in FAMILIES:
            for kind in CHANGES:
                yield m, family, kind


def generate():
    for i, (m, family, kind) in enumerate(roster(), 1):
        record = make(m, family, kind)
        print(i, record["case"], record["single_status"], record["common_status"],
              record["common_q"], record["common_swaps"], record["common_rewrites"], flush=True)
        yield record
