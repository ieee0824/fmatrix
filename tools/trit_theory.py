"""Column centers and whole-row signs for reusable ternary x int8 products.

The wire image, integer products and ARM instruction estimates are computed
independently. No timing or device access. Run with -B, --fixtures for the
shared development set.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from dataclasses import dataclass
from itertools import combinations_with_replacement, product
from math import isqrt
from struct import pack, unpack_from

from trit_pilot import cases, make


@dataclass(frozen=True)
class Data:
    rows: tuple
    m: int
    k: int
    rp: tuple
    rn: tuple
    cp: tuple
    cn: tuple
    freq: tuple
    active: tuple
    z: int


def flags(row, target):
    return sum(1 << j for j, value in enumerate(row) if value == target)


def prepare(rows):
    m, k = len(rows), len(rows[0])
    assert 1 <= m <= 16384 and 1 <= k <= 128
    assert all(len(row) == k and set(row) <= {-1, 0, 1} for row in rows)
    rp = tuple(flags(row, 1) for row in rows)
    rn = tuple(flags(row, -1) for row in rows)
    cp, cn = [], []
    for col in zip(*rows, strict=True):
        cp.append(flags(col, 1))
        cn.append(flags(col, -1))
    freq = tuple((p | n).bit_count() for p, n in zip(cp, cn))
    active = tuple(j for j, f in enumerate(freq) if 2*f > m)
    return Data(rows, m, k, rp, rn, tuple(cp), tuple(cn), freq, active, sum(freq))


@dataclass(frozen=True)
class Fit:
    cost: int
    neg: int
    strict: int
    gaps: tuple


def nearest(d, c):
    """Best Hamming orientation. A tie uses the original row."""
    pos, neg = flags(c, 1), flags(c, -1)
    support = pos | neg
    r = support.bit_count()
    value = flip = strict = 0
    gaps = []
    for i, (a, b) in enumerate(zip(d.rp, d.rn)):
        same = ((a & pos) | (b & neg)).bit_count()
        diff = ((a & neg) | (b & pos)).bit_count()
        value += ((a | b) & ~support).bit_count() + r - max(same, diff)
        if same < diff:
            flip |= 1 << i
        if same != diff:
            strict |= 1 << i
        gaps.append(abs(same-diff))
    return Fit(value, flip, strict, tuple(gaps))


def modes(d, flip):
    """Column minimization with s fixed. Prefer zero on ties."""
    c = [0]*d.k
    for j in d.active:
        p, n = d.cp[j], d.cn[j]
        plus = (p ^ (flip & (p | n))).bit_count()
        minus, zero = d.freq[j]-plus, d.m-d.freq[j]
        if max(plus, minus) > zero:
            c[j] = 1 if plus > minus else -1
    return tuple(c)


def search(d, rounds=12):
    """Deterministic in-sample seeds. Only a coordinate optimum is sought."""
    if not d.active:
        return (0,)*d.k, 0
    seeds = [0]
    for i in (0, d.m//3, 2*d.m//3):
        seeds.append(nearest(d, d.rows[i]).neg)
    for j in sorted(d.active, key=lambda j: -d.freq[j])[:2]:
        seeds.append(d.cn[j])
    seen = set()
    answer = (d.z, 0, (0,)*d.k)
    for flip in seeds:
        for _ in range(rounds):
            c = modes(d, flip)
            if c in seen:
                break
            seen.add(c)
            best = nearest(d, c)
            flip = best.neg
            if 2*flip.bit_count() > best.strict.bit_count():
                c = tuple(-x for x in c)
                negs = (best.strict ^ flip).bit_count()
            else:
                negs = flip.bit_count()
            answer = min(answer, (best.cost, negs, c))
    return answer[2], len(seen)


def bounds(d):
    """Two lower bounds for the unrestricted signed Hamming center."""
    marginal = sum(min(p, d.m-p) for p in d.freq)
    if not d.active:
        return marginal, marginal
    gram = list(d.freq)
    edges = []
    for a, j in enumerate(d.active):
        for l in d.active[:a]:
            equal = ((d.cp[j] & d.cp[l]) | (d.cn[j] & d.cn[l])).bit_count()
            opposite = ((d.cp[j] & d.cn[l]) | (d.cn[j] & d.cp[l])).bit_count()
            gain = min(2*d.freq[j]-d.m, 2*d.freq[l]-d.m, equal, opposite)
            if gain:
                edges.append((gain, j, l))
            gram[j] += abs(equal-opposite)
            gram[l] += abs(equal-opposite)
    pair = marginal
    used = set()
    for gain, j, l in sorted(edges, reverse=True):
        if j not in used and l not in used:
            pair += gain
            used.update((j, l))
    extra = sorted((3*d.freq[j]-2*d.m for j in d.active), reverse=True)
    weight = sorted((gram[j] for j in d.active), reverse=True)
    upper = x = y = 0
    for g, h in zip(extra, weight):
        x += g
        y += h
        upper = max(upper, (x+isqrt(d.m*y))//2)
    return pair, d.z-upper


# IMPLICIT has no stored origin. SLOT stores the origin in place of one
# unused code. BEFORE puts the origin immediately before the 2k words.
IMPLICIT, SLOT, BEFORE = range(3)


@dataclass(frozen=True)
class Plan:
    center: tuple
    neg: int
    mode: int
    hole: int
    terms: int


def fit(d, c, budget, ref=None):
    """Exact for fixed c. Allow repetitions, but only of a unit residual."""
    assert budget in (2*d.k, 2*d.k+1)
    best = ref if ref is not None else nearest(d, c)
    if budget == 2*d.k+1:
        return Plan(c, best.neg, BEFORE, 0, best.cost)
    # Weighted row flips for a zero-center column. Bit planes convert
    # every possible column penalty to at most eight intersections.
    planes = [0]*max(best.gaps).bit_length()
    for i, gap in enumerate(best.gaps):
        while gap:
            bit = gap & -gap
            planes[bit.bit_length()-1] |= 1 << i
            gap ^= bit

    def weighted(mask):
        return sum((plane & mask).bit_count() << j for j, plane in enumerate(planes))

    choices = []
    for j, v in enumerate(c):
        p, n = d.cp[j], d.cn[j]
        toggle = best.neg & (p | n)
        neg, pos = n ^ toggle, p ^ toggle
        if v == 0:
            # Forbid either direct residual. Flip exactly its users.
            for b, users in enumerate((neg, pos)):
                new = best.neg ^ users
                choices.append((weighted(users), new.bit_count(), 2*j+b, new))
        else:
            # Forbid a doubled residual. Prefer flipping a tied row to
            # duplicating its unit word. For a strict row the cost is one.
            opposite = neg if v > 0 else pos
            new = best.neg ^ (opposite & ~best.strict)
            choices.append(((opposite & best.strict).bit_count(), new.bit_count(), 2*j, new))
            # If the column never vanishes, its unit word is already dead.
            if d.freq[j] == d.m:
                choices.append((0, best.neg.bit_count(), 2*j+1, best.neg))
    loss, _, hole, flip = min(choices)
    return Plan(c, flip, SLOT, hole, best.cost+loss)


def baseline(d, budget):
    return Plan((0,)*d.k, 0, BEFORE if budget > 2*d.k else IMPLICIT, 0, d.z)


def selectors(row, c, sign, mode, hole):
    ids = bytearray()
    for j, x in enumerate(row):
        y, v = sign*x, c[j]
        if y == v:
            continue
        b = int(y > 0) if not v else int(y == 0)
        code = 2*j+b
        copies = 1
        if mode == SLOT and code == hole:
            assert not b and v and y == -v
            code += 1
            copies = 2
        if mode == SLOT and code == 0:
            code = hole
        ids.append(code)
        if copies > 1:
            ids.append(code)
    assert len(ids) <= 128
    return bytes(ids)


def encode(d, plan, positions=None):
    present = int(any(plan.center))
    head = bytearray(pack("<H6B", d.m, d.k, plan.mode, plan.hole, 0, 0, present))
    if present:
        flags2 = sum((1 if v < 0 else 2 if v else 0) << (2*j)
                     for j, v in enumerate(plan.center))
        head.extend(flags2.to_bytes(4*((d.k+15)//16), "little"))
    bins = [defaultdict(list), defaultdict(list)]
    terms = 0
    for i, row in enumerate(d.rows):
        rev = (plan.neg >> i) & 1
        ids = selectors(row, plan.center, 1-2*rev, plan.mode, plan.hole)
        terms += len(ids)
        bins[rev][len(ids)].append((i if positions is None else positions[i], ids))
    assert terms == plan.terms
    tail = bytearray()
    for rev, by in enumerate(bins):
        for t, rows in sorted(by.items()):
            for start in range(0, len(rows), 256):
                group = rows[start:start+256]
                head[5+rev] += 1
                tail.extend((128-t, len(group)-1))
                for i, ids in group:
                    if t in (1, 2):
                        head.extend(ids)
                        head.extend(bytes(2-t))
                        head.extend(pack("<H", i))
                    else:
                        head.extend(bytes(-t % 4))
                        head.extend(ids)
                        tail.extend(pack(">H", i))
    return bytes(head+tail[::-1])


def build_right(c, b, mode, hole):
    """Independently build the two residuals for each column, in code order."""
    origin = [0]*4
    table = []
    # A table word carries its mathematical column only for the audit.
    for j, (v, vec) in enumerate(zip(c, b, strict=True)):
        for k in range(4):
            origin[k] += v*vec[k]
        for coeff in ((-2*v, -v) if v else (-1, 1)):
            table.append((j, coeff, tuple(coeff*y for y in vec)))
    bias = (-1, 0, tuple(origin))
    if mode == BEFORE:
        table.insert(0, bias)
    elif mode == SLOT:
        table[hole] = table[0]
        table[0] = bias
    else:
        assert mode == IMPLICIT and not any(c)
    return table


def right_price(c, mode):
    """A32 issue positions. Payload and proposed control counted separately."""
    k, minus, plus = len(c), c.count(-1), c.count(1)
    fixed = 2  # push including link, return
    if minus+plus:
        payload = 6*k + 2*minus + 4*plus
        # Three zero registers, counter, eight control positions per
        # column, three more per nonzero orientation, and final placement.
        ctl = fixed + 4 + 8*k + 3*(minus+plus)
    else:
        payload = 6*k
        ctl = fixed + 2 + 2*k
        if mode != IMPLICIT:
            ctl += 2  # zero the two lanes of the stored origin
    ctl += (0, 6, 2)[mode]
    return payload, ctl


def group_price(t, n, rev, implicit):
    """Split emitFour's baseline into tags/control, body, position, output."""
    ids = n*(4*t+(t+3)//4)
    pos = n if t != 1 else 0
    write = 6*n if t else 2*n+4
    sign = 3*rev*(n if t else 1)
    group = 15 if not t else 12 if t <= 3 else 13
    ctl = group + (3*n if t else 2*n-4)
    extra = int(implicit)*((n if t else 1)+int(t >= 4))
    base = (5, 14, 19, 23)[t] if t <= 3 else 10+4*t+(t+3)//4
    assert ids+pos+write+ctl == n*base+group
    return Counter(body=ids, position=pos, output=write, sign=sign, control=ctl+extra)


def decode(raw, b, extent=None):
    """Consume the actual image, reconstruct every coefficient and product."""
    m, k, mode, hole, positive, negative, present = unpack_from("<H6B", raw)
    assert 1 <= m <= 16384 and 1 <= k <= 128 and mode <= 2
    lo, hi = 8+4*((k+15)//16)*present, len(raw)
    bits = int.from_bytes(raw[8:lo], "little")
    center = tuple((0, -1, 1)[(bits >> (2*j)) & 3] for j in range(k))
    assert bool(any(center)) == bool(present)
    table = build_right(center, b, mode, hole)
    offset = int(mode == BEFORE)
    base = (0, 0, 0, 0) if mode == IMPLICIT else table[0][2]
    payload, setup = right_price(center, mode)
    extent = m if extent is None else extent
    assert 1 <= m <= extent <= 16384
    a = [None]*extent
    output = [None]*extent
    count = Counter(rhs=payload, setup=setup, left=len(raw), right=8*len(table),
                    groups=positive+negative, centered=sum(bool(v) for v in center))
    for rev, groups in enumerate((positive, negative)):
        if groups:
            count["control"] += 14
        prev_width = prev_pos = -1
        for _ in range(groups):
            hi -= 2
            t, n = 128-raw[hi+1], 1+raw[hi]
            assert 0 <= t <= 128 and prev_width <= t
            if prev_width != t:
                prev_pos = -1
            prev_width = t
            count.update(group_price(t, n, rev, mode == IMPLICIT))
            count["terms"] += t*n
            count["reverse_rows"] += rev*n
            for _ in range(n):
                if t in (1, 2):
                    ids = raw[lo:lo+t]
                    assert t == 2 or raw[lo+1] == 0
                    pos = unpack_from("<H", raw, lo+2)[0]
                    lo += 4
                else:
                    hi -= 2
                    pos = unpack_from("<H", raw, hi)[0]
                    lo += (-t) % 4
                    ids = raw[lo:lo+t]
                    lo += t
                assert lo <= hi and not lo % 4 and prev_pos < pos < extent and a[pos] is None
                prev_pos = pos
                v = list(center)
                w, x, y, z = base
                for idx in ids:
                    j, coeff, term = table[offset+idx]
                    assert j >= 0
                    v[j] += coeff
                    assert -1 <= v[j] <= 1
                    w += term[0]
                    x += term[1]
                    y += term[2]
                    z += term[3]
                if rev:
                    v = [-q for q in v]
                    w, x, y, z = -w, -x, -y, -z
                a[pos] = tuple(v)
                output[pos] = (w, x, y, z)
    assert lo == hi and sum(row is not None for row in a) == m
    count["scan"] = sum(count[f] for f in ("body", "position", "output", "sign", "control"))
    count["total"] = count["rhs"]+count["setup"]+count["scan"]
    return tuple(a), tuple(output), count


def check_case(case, d, p):
    raw = encode(d, p)
    a, output, cost = decode(raw, case.b)
    assert a == case.rows and output == case.expected
    assert cost["right"] <= (4096 if p.mode == BEFORE else 2048)
    assert cost["terms"] == p.terms
    return cost


def example(u):
    """A 128-column near-equality instance. Only used to check the bound."""
    c = (1,)*16 + (0,)*112
    rows = [c]*(496*u+17)
    for j in range(16):
        rows.extend([c[:j]+(-1,)+c[j+1:]]*(16*u))
    for j in range(16, 128):
        for bit in (-1, 1):
            rows.extend([c[:j]+(bit,)+c[j+1:]]*u)
    rows.append((0,)*128)
    return make("near", "edge", rows, 3001), c


def mixed_example(case, c):
    """Outside the lower-bound model: one extra word can cancel the bias."""
    origin = tuple(sum(x*y for x, y in zip(c, col)) for col in zip(*case.b))
    table = [origin]
    for j in range(16):
        table.append(tuple(-2*y for y in case.b[j]))
    for j in range(16, 128):
        for sign in (-1, 1):
            table.append(tuple(sign*y for y in case.b[j]))
    table.append(tuple(-x for x in origin))
    assert len(table) == 242
    # A zero byte denotes just the origin, a positive byte adds that ID.
    data = bytearray()
    for row in case.rows:
        if row == c:
            data.append(0)
        elif not any(row):
            data.append(241)
        else:
            j, = (i for i in range(128) if c[i] != row[i])
            data.append(1+j if j < 16 else 17+2*(j-16)+int(row[j] > 0))
    for idx, target in zip(data, case.expected, strict=True):
        assert tuple(origin[k]+(table[idx][k] if idx else 0) for k in range(4)) == target
    return len(data)-data.count(0)


def distances(d, center):
    """Per-row Hamming cost and orientation for either prototype."""
    p, n = flags(center, 1), flags(center, -1)
    r = (p | n).bit_count()
    costs, flip = [], 0
    for i, (x, y) in enumerate(zip(d.rp, d.rn)):
        yes = ((p & x) | (n & y)).bit_count()
        no = ((p & y) | (n & x)).bit_count()
        costs.append(r + ((x | y) & ~(p | n)).bit_count() - max(yes, no))
        if no > yes:
            flip |= 1 << i
    return costs, flip


def group_mode(d, members, flip):
    c = []
    size = members.bit_count()
    for x, y in zip(d.cp, d.cn):
        p, n = x & members, y & members
        plus = (p ^ (flip & (p | n))).bit_count()
        both = (p | n).bit_count()
        minus, zero = both-plus, size-both
        c.append(0 if zero >= max(plus, minus) else 1 if plus > minus else -1)
    return tuple(c)


def split(d, center, rounds=8):
    """Two deterministic initializations, then assignment and column modes."""
    assert d.m >= 2
    all_rows = (1 << d.m)-1
    price, flip = distances(d, center)
    far = max(range(d.m), key=price.__getitem__)
    candidates = [(center, d.rows[far])]
    parts = []
    for p, n in zip(d.cp, d.cn):
        swap = flip & (p | n)
        parts.extend((p ^ swap, n ^ swap, p | n))
    group = min(parts, key=lambda v: abs(2*v.bit_count()-d.m))
    if not group or group == all_rows:
        group = (1 << (d.m//2))-1
    candidates.append((group_mode(d, all_rows ^ group, flip), group_mode(d, group, flip)))
    # Always give each bank a nonempty segment, even on constant inputs.
    best = (sum(price), group, center, center)
    seen = set()
    for c, e in candidates:
        for _ in range(rounds):
            if (c, e) in seen:
                break
            seen.add((c, e))
            a, sa = distances(d, c)
            b, sb = distances(d, e)
            right = sum(1 << i for i, (x, y) in enumerate(zip(a, b)) if y < x)
            if not right or right == all_rows:
                break
            total = sum(min(x, y) for x, y in zip(a, b))
            if total < best[0]:
                best = total, right, c, e
            c, e = group_mode(d, all_rows ^ right, sa), group_mode(d, right, sb)
    return best


def dual(d, center):
    """Two slot-limited dictionaries. A bank label is implicit in the segment."""
    ref, right, c, e = split(d, center)
    segments = []
    total = 0
    for bank, v in enumerate((c, e)):
        indices = [i for i in range(d.m) if (right >> i) & 1 == bank]
        part = prepare(tuple(d.rows[i] for i in indices))
        p = fit(part, v, 2*d.k)
        # Preserve term count when choosing the cheaper global polarity.
        if 2*p.neg.bit_count() > part.m:
            alt = fit(part, tuple(-x for x in v), 2*d.k)
            if alt.neg.bit_count() < p.neg.bit_count():
                p = alt
        total += p.terms
        segments.append(encode(part, p, indices))
    assert ref <= total and (d.k != 128 or 30*total <= 31*ref)
    x, y = segments
    return pack("<I", len(x))+x+bytes(-len(x) % 4)+y


def decode_dual(raw, b):
    length, = unpack_from("<I", raw)
    second = (4+length+3) & ~3
    assert not any(raw[4+length:second])
    m = unpack_from("<H", raw, 4)[0]+unpack_from("<H", raw, second)[0]
    rows, values = [None]*m, [None]*m
    counts = Counter()
    for segment in (raw[4:4+length], raw[second:]):
        a, out, cost = decode(segment, b, m)
        for i, row in enumerate(a):
            if row is not None:
                assert rows[i] is None
                rows[i], values[i] = row, out[i]
        counts.update(cost)
    assert None not in rows and counts["right"] == 4*len(b)*8
    counts["left"] = len(raw)
    # Read first length, add three, clear low bits and advance to bank 2.
    counts["setup"] += 4
    counts["total"] += 4
    return tuple(rows), tuple(values), counts


def check_dual(case, d, center):
    a, output, cost = decode_dual(dual(d, center), case.b)
    assert a == case.rows and output == case.expected
    return cost


def brute_lines(k):
    """Independent fixed-dictionary costs. Enumerate both signs and all holes."""
    states = list(product((-1, 0, 1), repeat=k))
    tables = {}
    for c in states:
        per_hole = []
        for hole in range(-1, 2*k):
            allowed = []
            for j, v in enumerate(c):
                values = sorted(set((-1-v, -v, 1-v)) - {0})
                if hole >= 0 and j == hole//2:
                    values.pop(hole % 2)
                costs = {0: 0}
                for x, y in product([0]+values, repeat=2):
                    price = int(x != 0) + int(y != 0)
                    costs[x+y] = min(costs.get(x+y, 999), price)
                allowed.append(costs)
            per_hole.append([min(sum(allowed[j].get(sign*x-c[j], 999)
                                     for j, x in enumerate(row)) for sign in (-1, 1))
                             for row in states])
        tables[c] = per_hole
    return states, tables


def small():
    count = checks = 0
    for k in (1, 2, 3):
        states, tables = brute_lines(k)
        for m in (1, 2, 3):
            for ids in combinations_with_replacement(range(len(states)), m):
                d = prepare(tuple(states[i] for i in ids))
                smallest = 999
                count += 1
                for c in states:
                    checks += 1
                    ref = nearest(d, c)
                    plain, *limited = (sum(costs[i] for i in ids) for costs in tables[c])
                    compact = min(limited)
                    assert ref.cost == plain
                    assert fit(d, c, 2*k, ref).terms == compact
                    r = sum(v != 0 for v in c)
                    if r <= 2:
                        assert compact == plain
                    else:
                        assert (compact-plain)*(r*r+2*(k-r)) <= r*plain
                    smallest = min(smallest, plain)
                assert max(bounds(d)) <= smallest
                assert (smallest == d.z) == (not d.active)

    # A local search may miss the global signed center.
    d = prepare(((-1, -1, 0), (-1, 1, -1), (1, -1, -1), (1, 1, -1)))
    center, _ = search(d)
    assert nearest(d, center).cost == 4
    assert min(nearest(d, c).cost for c in states) == 3

    # Scalar edge distributions and widths/positions around word boundaries.
    for k in (1, 2, 3, 7, 16, 127, 128):
        for n in (1, 255, 256, 257):
            rows = [tuple(-1 if j < i % (k+1) else 0 for j in range(k)) for i in range(n)]
            case = make("edges", "test", rows, n+k)
            d = prepare(case.rows)
            for b in (2*k, 2*k+1):
                for p in (baseline(d, b), fit(d, (1,)*k, b)):
                    check_case(case, d, p)
    # Force a direct fixed-orientation -2 correction in all 128 columns.
    case = make("limits", "test", [(-1,)*128, (1,)*128, (0,)*128], 17)
    d = prepare(case.rows)
    check_case(case, d, Plan((1,)*128, 0, BEFORE, 0, 256))
    assert case.expected[0][2] == 16384 and case.expected[1][2] == -16384
    print("small", count, "matrices", checks, "fixed centers; wire boundaries and +/-16384 OK")
    case, c = example(1)
    d = prepare(case.rows)
    a = check_case(case, d, fit(d, c, 256))
    f = check_case(case, d, fit(d, c, 257))
    assert (a["terms"], f["terms"], max(bounds(d))) == (512, 496, 496)
    # Outside the theorem: the last all-zero row can use one mixed -c
    # word instead of the sixteen otherwise unused unit corrections.
    assert all(all(x == 1 or x == -1 for x in row[:16]) for row in case.rows[:-1])
    assert not any(case.rows[-1])
    assert mixed_example(case, c) == f["terms"]-16+1 == 481
    check_dual(case, d, c)
    tiny = make("constant", "test", [(0,)]*2, 7)
    check_dual(tiny, prepare(tiny.rows), (0,))
    print("sharp u=1", len(case.rows), "rows", a["terms"], f["terms"],
          "terms; allowing mixed -center gives", f["terms"]-15)


FIELDS = ("terms", "left", "right", "rhs", "setup", "body", "position", "output",
          "sign", "control", "scan", "total", "reverse_rows", "groups")


def fixtures(verbose=False):
    totals = defaultdict(Counter)
    metadata = defaultdict(Counter)
    names = ("zero2", "hole2", "turn2", "zero4", "mode4", "turn4", "dual4")
    for case in cases():
        d = prepare(case.rows)
        c, visits = search(d)
        ref = nearest(d, c)
        pair, gram = bounds(d)
        lb = max(pair, gram)
        assert lb <= ref.cost <= d.z and d.k == 128
        modal = modes(d, 0)
        modal_terms = sum(x != y for row in d.rows for x, y in zip(row, modal))
        plans = [baseline(d, 256), fit(d, (0,)*d.k, 256), fit(d, c, 256, ref),
                 baseline(d, 257), Plan(modal, 0, BEFORE, 0, modal_terms), fit(d, c, 257, ref)]
        assert 30*plans[2].terms <= 31*plans[5].terms
        result = {"dual4": check_dual(case, d, c)}
        for name, p in zip(names[:-1], plans, strict=True):
            result[name] = check_case(case, d, p)
        for key in (case.band, "all"):
            below = result["dual4"]["terms"] < lb
            dearer = result["dual4"]["total"] > result["turn4"]["total"]
            metadata[key].update(cases=1, rows=d.m, lower=lb, exact=int(lb == ref.cost),
                                 screened=int(not d.active), centers=visits,
                                 dual_below=int(below), below_but_costly=int(below and dearer),
                                 nonzero=int(any(c)), supported=sum(x != 0 for x in c))
            for name in names:
                row = result[name]
                group = totals[key, name]
                group.update(row)
                group["max_right"] = max(group["max_right"], row["right"])
                old = result["turn4" if name == "dual4" else "zero"+name[-1]]
                group.update(win=int(row["total"] < old["total"]),
                             tie=int(row["total"] == old["total"]),
                             lose=int(row["total"] > old["total"]))
        if verbose:
            print(case.name, "lower", lb, "center", sum(v != 0 for v in c), "visits", visits)
            for name in names:
                print(" ", name, *(result[name][field] for field in FIELDS))
    assert metadata["all"]["cases"] == 26 and metadata["all"]["rows"] == 34738
    print("method", *FIELDS, "win tie lose")
    for key in ("difference", "light", "middle", "uniform", "sign", "group", "echo", "all"):
        print(key, dict(metadata[key]))
        for name in names:
            v = totals[key, name]
            print(name, *(v["max_right"] if field == "right" else v[field]
                          for field in FIELDS+("win", "tie", "lose")))


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures", action="store_true", help="also replay the 26 pilot panels")
    parser.add_argument("--verbose", action="store_true", help="show each individual panel")
    args = parser.parse_args()
    small()
    if args.fixtures:
        fixtures(args.verbose)
