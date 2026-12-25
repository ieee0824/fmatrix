"""Paid zero padding for shared signed coefficient sequences, with exact small oracles."""
from argparse import ArgumentParser
from array import array
from collections import Counter, defaultdict, deque
from dataclasses import dataclass
from functools import cache
from hashlib import sha256
from heapq import heapify, heappop, heappush
from itertools import combinations_with_replacement, product
from pathlib import Path
from struct import pack, unpack_from, iter_unpack
import csv
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
LIM = 65536
# A plan contains at most 2^32 slots. Minimize bytes first, then slots.
M = LIM**2 + 1
SLOT = 2*M + 1
NZ = re.compile(rb"[^\x00]")


@dataclass(frozen=True)
class Bag:
    hist: tuple  # (raw nonzero byte, count), in increasing byte order
    ids: tuple
    n: int

    @property
    def limit(self):
        # Splitting this class off costs 4+n and saves 2*w*(L-n).
        # At equality we prefer fewer dummy slots.
        return min(LIM, self.n + (self.n+3)//(2*len(self.ids)))


def classes(a, m, k):
    groups = defaultdict(list)
    for i in range(m):
        row = a[i*k:(i+1)*k].replace(b"\x00", b"")
        groups[tuple(sorted(Counter(row).items()))].append(i)
    empty = tuple(groups.pop((), []))
    bags = [Bag(h, tuple(ids), sum(c for _, c in h)) for h, ids in groups.items()]
    return sorted(bags, key=lambda x: (x.n, x.hist)), empty


def extend(env, bag):
    delta = 0
    for v, n in bag.hist:
        old = env.get(v, 0)
        if n > old:
            env[v] = n
            delta += n-old
    return delta


def envelope(group):
    env = {}
    for bag in group:
        extend(env, bag)
    return env


def cost(length, rows):
    return (4+length)*M + SLOT*length*rows


def score(plan):
    return sum(cost(sum(envelope(g).values()), sum(len(x.ids) for x in g)) for g in plan)


def charged(plan, z):
    s = score(plan)
    return s + (4*M if s % M > z else 0)


def same(bags, cap=None):
    if cap is None:
        return [(b,) for b in bags]
    return [(Bag(b.hist, b.ids[i:i+cap], b.n),)
            for b in bags for i in range(0, len(b.ids), cap)]


def is_chain(bags):
    env, length = {}, 0
    for b in bags:
        length += extend(env, b)
        if length != b.n:
            return False
    return True


def recover(bags, prev):
    j, out = len(bags), []
    while j:
        i = prev[j]
        out.append(tuple(bags[i:j]))
        j = i
    return out[::-1]


def chain(bags):
    """Exact for componentwise chains. Lines are (prefix weight, cost, index)."""
    hull = deque([(0, 0, 0)])
    prev, w = [0], 0

    def value(line, x):
        return line[1] - line[0]*x

    for j, bag in enumerate(bags, 1):
        w += len(bag.ids)
        x = SLOT*bag.n
        while len(hull) >= 2 and value(hull[0], x) >= value(hull[1], x):
            hull.popleft()
        dp = cost(bag.n, w) + value(hull[0], x)
        prev.append(hull[0][2])
        while len(hull) >= 2:
            a, b = hull[-2], hull[-1]
            if (b[1]-a[1])*(w-b[0]) < (dp-b[1])*(b[0]-a[0]):
                break
            hull.pop()
        hull.append((w, dp, j))
    return recover(bags, prev)


def contiguous(bags, cap=None):
    """Exact for this order. Uncapped search only uses admissible intervals."""
    best, prev = [0], [0]
    for j in range(1, len(bags)+1):
        env, length, w, limit = {}, 0, 0, LIM
        answer = None
        for i in range(j-1, -1, -1):
            b = bags[i]
            w += len(b.ids)
            if cap is not None:
                if w > cap:
                    break
            else:
                limit = min(limit, b.limit)
            length += extend(env, b)
            if length > limit:
                break
            v = best[i] + cost(length, w)
            if answer is None or v < answer[0]:
                answer = v, i
        best.append(answer[0])
        prev.append(answer[1])
    return recover(bags, prev)


def nested(bags):
    """Exact for two counts ordered by x increasing, y decreasing, including ties."""
    n = len(bags)
    w = [len(b.ids) for b in bags]
    best, cut = {}, {}

    def interior(i, j, length, trace):
        # Each inner class either joins the outer group or starts a disjoint forest.
        f, choices = {j: 0}, {}
        for a in range(j-1, i, -1):
            f[a], choices[a] = SLOT*length*w[a]+f[a+1], a
            for b in range(a, j):
                v = best[a, b] + f[b+1]
                if v < f[a]:
                    f[a], choices[a] = v, b+1
        return choices if trace else f[i+1]

    for size in range(1, n+1):
        for i in range(n-size+1):
            j = i+size-1
            length = sum(envelope((bags[i], bags[j])).values())
            opts = [(best[i, t]+best[t+1, j], t) for t in range(i, j)]
            if length <= LIM:
                outer = cost(length, w[i] + (w[j] if j != i else 0))
                if j > i:
                    outer += interior(i, j, length, False)
                opts.append((outer, j))
            best[i, j], cut[i, j] = min(opts)

    def build(i, j):
        split = cut[i, j]
        if split < j:
            return build(i, split) + build(split+1, j)
        if i == j:
            return [(bags[i],)]
        length = sum(envelope((bags[i], bags[j])).values())
        choices = interior(i, j, length, True)
        outer, inner, a = [bags[i], bags[j]], [], i+1
        while a < j:
            if choices[a] == a:
                outer.append(bags[a])
                a += 1
            else:
                inner += build(a, choices[a]-1)
                a = choices[a]
        return [tuple(outer)] + inner

    return build(0, n-1)


def subsets(bags):
    """Unordered exact search on distinct histograms only."""
    def members(mask):
        return tuple(b for j, b in enumerate(bags) if mask >> j & 1)

    @cache
    def group(mask):
        g = members(mask)
        length = sum(envelope(g).values())
        if length <= min(x.limit for x in g):
            return cost(length, sum(len(x.ids) for x in g))
        return None

    @cache
    def solve(mask):
        if not mask:
            return 0, 0
        unit = mask & -mask
        rest = mask ^ unit
        best = group(unit) + solve(rest)[0], unit
        part = rest
        while part:
            value = group(part | unit)
            if value is not None:
                best = min(best, (value + solve(rest ^ part)[0], part | unit))
            part = (part-1) & rest
        return best

    out, left = [], (1 << len(bags))-1
    while left:
        piece = solve(left)[1]
        out.append(members(piece))
        left ^= piece
    return out


def components(bags):
    """Discard incompatible pairs without materializing adjacency lists."""
    parent = list(range(len(bags)))
    limits = [b.limit for b in bags]

    def root(i):
        while parent[i] != i:
            parent[i] = parent[parent[i]]
            i = parent[i]
        return i

    for i, a in enumerate(bags):
        env = dict(a.hist)
        for j in range(i):
            if root(i) == root(j):
                continue
            limit = min(limits[i], limits[j])
            if a.n > limit:  # sorted by n
                continue
            length = a.n
            for v, count in bags[j].hist:
                length += max(0, count-env.get(v, 0))
                if length > limit:
                    break
            if length <= limit:
                parent[root(j)] = root(i)
    out = defaultdict(list)
    for i, b in enumerate(bags):
        out[root(i)].append(b)
    return out.values()

def two_cover(bags, coords):
    """A feasible dual bill and a greedy feasible cover for two counts."""
    fixed = [4+b.n for b in bags]
    y = fixed.copy()
    offers = []
    incidence = [[] for b in bags]
    clients = [(x, z, b.limit, b.n, len(b.ids)) for b, (x, z) in zip(bags, coords)]
    for a, b in product(*[sorted(set(v)) for v in zip(*coords)]):
        length = a+b
        if not 0 < length <= LIM:
            continue
        possible = [(i, 2*w*(length-n)) for i, (x, z, limit, n, w) in enumerate(clients)
                    if length <= limit and x <= a and z <= b]
        if not possible:
            continue
        # At any uniform charge r, the largest payments correspond to
        # the cheapest padding. Check every prefix to obtain feasible r.
        fee = 4 + length
        total, bound = fee, max(fixed)
        for k, pad in enumerate(sorted(p for _, p in possible), 1):
            total += pad
            bound = min(bound, total//k)
        for i, pad in possible:
            y[i] = min(y[i], bound)
            incidence[i].append((len(offers), pad))
        offers.append((fee, possible))

    slack = [fee-sum(max(0, y[i]-pad) for i, pad in members) for fee, members in offers]
    for i in sorted(range(len(bags)), key=lambda j: len(incidence[j])):
        new = min([fixed[i]]+[max(pad, y[i])+slack[j] for j, pad in incidence[i]])
        for j, pad in incidence[i]:
            slack[j] -= max(0, new-pad) - max(0, y[i]-pad)
        y[i] = new
    assert all(t <= s for t, s in zip(y, fixed))
    assert all(sum(max(0, y[i]-p) for i, p in offer) <= fee for fee, offer in offers)

    # Open the most profitable envelope for the remaining singleton classes.
    # Lazily recompute each saving only after its old upper bound wins.
    queue = [(fee-sum(fixed[i]-p for i, p in g), j)
             for j, (fee, g) in enumerate(offers)]
    heapify(queue)
    active = set(range(len(bags)))
    plan = []
    while queue and queue[0][0] < 0:
        old, j = heappop(queue)
        fee, g = offers[j]
        current = fee-sum(fixed[i]-pad for i, pad in g if i in active)
        if current != old:
            heappush(queue, (current, j))
            continue
        ids = [i for i, _ in g if i in active]
        plan.append(tuple(bags[i] for i in ids))
        active.difference_update(ids)
    plan.extend((bags[i],) for i in sorted(active))
    return sum(y), plan


def orientations(bags, coords):
    # A small deterministic menu for the large, non-monotone components.
    yield bags
    axes = list(zip(coords, bags))
    for order in (0, 1):
        for width in (1, 4, 8):
            def key(pair):
                x, y = pair[0][order], pair[0][1-order]
                stripe = x//width
                return stripe, y if stripe % 2 == 0 else -y, x
            yield [b for xy, b in sorted(axes, key=key)]


def occurrence_masks(rows):
    """Bit (v,t) records whether byte v occurs at least t times."""
    offset, extent = {}, 0
    for v, count in sorted(envelope(rows).items()):
        offset[v] = extent
        extent += count
    if extent > 8192:
        return None
    return [sum(((1 << n)-1) << offset[v] for v, n in row.hist) for row in rows]


def pair_bound(rows, masks):
    # At width L, a class cannot share with a class whose two-way union
    # exceeds L. Divide the header by this upper bound on group size.
    result = 0
    limits = [b.limit for b in rows]
    for i, a in enumerate(masks):
        choices = Counter()
        for j, b in enumerate(masks):
            length = (a | b).bit_count()
            if length <= limits[i] and length <= limits[j]:
                choices[length] += 1
        x = rows[i]
        count, best = 0, 4+x.n
        for length, number in sorted(choices.items()):
            count += number
            best = min(best, 2*len(x.ids)*(length-x.n)+(4+length)//count)
        result += best
    return result


def prove_alone(rows, masks):
    # If no profitable pair and no admissible triple exist, every
    # optimal group can be replaced by singleton classes.
    limits = [b.limit for b in rows]
    for i, x in enumerate(rows):
        for j in range(i):
            y = rows[j]
            pair = masks[i] | masks[j]
            length = pair.bit_count()
            lim = min(limits[i], limits[j])
            if length > lim:
                continue
            if cost(length, len(x.ids)+len(y.ids)) < cost(x.n, len(x.ids))+cost(y.n, len(y.ids)):
                return False
            for h in range(j):
                if (pair | masks[h]).bit_count() <= min(lim, limits[h]):
                    return False
    return True


def grow(rows, masks, reverse):
    """Repeatedly take the best profitable one-class extension, then freeze."""
    live = set(range(len(rows)))
    limits = [x.limit for x in rows]
    sizes = [len(x.ids) for x in rows]
    out = []
    for start in sorted(live, reverse=reverse):
        if start not in live:
            continue
        live.remove(start)
        group, mask = [rows[start]], masks[start]
        total, limit = sizes[start], limits[start]
        length = rows[start].n
        while live:
            best, take = 0, -1
            for j in live:
                b = rows[j]
                larger = (mask | masks[j]).bit_count()
                if larger > limit or larger > limits[j]:
                    continue
                saving = (4+length+b.n-larger - 2*total*(larger-length)
                          - 2*sizes[j]*(larger-b.n))
                if saving > best or (0 < best == saving and j < take):
                    best, take = saving, j
            if take == -1:
                break
            live.remove(take)
            group.append(rows[take])
            mask |= masks[take]
            total += sizes[take]
            limit = min(limit, limits[take])
            length = mask.bit_count()
        out.append(tuple(group))
    return out


def unrestricted(bags):
    """Return the plan and a certified lower bound excluding IDs, real indices and scratch."""
    def solve(rows):
        base = 2*sum(x.n*len(x.ids) for x in rows)
        if is_chain(rows):
            p = chain(rows)
            return p, score(p)//M-base
        alphabet = sorted({v for x in rows for v, _ in x.hist})
        if len(alphabet) == 2:
            coords = [tuple(dict(x.hist).get(v, 0) for v in alphabet) for x in rows]
            order = sorted(range(len(rows)), key=lambda i: (coords[i][0], -coords[i][1]))
            if len(rows) <= 48 and all(coords[i][1] >= coords[j][1] for i, j in zip(order, order[1:])):
                p = nested([rows[i] for i in order])
                return p, score(p)//M-base
        if len(rows) <= 12:
            p = subsets(rows)
            return p, score(p)//M-base
        # One exact member at most per opened envelope. Each other member
        # buys at least one dummy position for each of its copies.
        lower = max(max(4+x.n for x in rows), sum(min(4+x.n, 2*len(x.ids)) for x in rows))
        plans = [contiguous(rows), contiguous(sorted(rows, key=lambda b: b.hist))]
        masks = occurrence_masks(rows)
        if masks is not None:
            if len(rows) <= 128 and prove_alone(rows, masks):
                p = same(rows)
                return p, score(p)//M-base
            lower = max(lower, pair_bound(rows, masks))
            for direction in (False, True):
                seed = grow(rows, masks, direction)
                plans.append(contiguous([b for g in seed for b in g]))
        if len(alphabet) == 2:
            plans.extend(contiguous(o) for o in orientations(rows, coords))
            nx, ny = (len(set(axis)) for axis in zip(*coords))
            if len(rows)*nx*ny <= 5_000_000:
                dual, greedy = two_cover(rows, coords)
                plans += [greedy, contiguous([b for g in greedy for b in g])]
                lower = max(dual, lower)
        return min(plans, key=score), lower

    if not bags or is_chain(bags):
        return solve(bags)
    plan, lower = [], 0
    for comp in components(bags):
        piece, bill = solve(comp)
        plan += piece
        lower += bill
    return plan, lower


def capped(bags, cap):
    """A row-level DP, so identical classes may be split at a capacity boundary."""
    def split(sequence):
        return [Bag(b.hist, (i,), b.n) for b in sequence for i in b.ids]

    order = split(bags)
    plans = [contiguous(order, cap)]
    if not is_chain(bags):
        plans.append(contiguous(split(sorted(bags, key=lambda x: x.hist)), cap))
    return min(plans, key=score)


def select(bags, k, z, cap=None):
    equal = same(bags, cap)
    if k == LIM:
        return equal, score(equal)//M
    if cap is None:
        plan, bound = unrestricted(bags)
        lower = min(score(equal)//M, 2*z+bound+4)
    else:
        plan = capped(bags, cap)
        lower = None
    return min([equal, plan], key=lambda p: charged(p, z)), lower


def encode(a, k, plan, empty):
    data = bytearray()
    for group in plan:
        env = sorted(envelope(group).items())
        rows = [i for x in group for i in x.ids]
        data += pack("<HH", len(rows)-1, sum(c for v, c in env)-1)
        data += b"".join(bytes([v])*n for v, n in env)
        for i in rows:
            row = a[i*k:i*k+k]
            loc = defaultdict(list)
            for match in NZ.finditer(row):
                loc[row[match.start()]].append(match.start())
            indices = array("H", [i])
            for v, count in env:
                cols = loc[v]
                indices.extend(cols)
                indices.extend([k]*(count-len(cols)))
            if sys.byteorder != "little":
                indices.byteswap()
            data += indices.tobytes()
    for i in empty:
        data += pack("<H", i)
    return data


def verify(a, b, c, m, k, data):
    """Decode independently, reconstruct A bit-for-bit and check all four outputs."""
    right = list(iter_unpack("<bbbb", b))
    answer = [None]*m
    blanks = pos = done = 0

    def check_row(i, row, result):
        assert i < m and answer[i] is None and a[i*k:(i+1)*k] == row
        answer[i] = pack("<iiii", *result)

    # An empty row takes just its output ID. Groups precede the empty IDs.
    while len(data)-pos > (m-done)*2:
        size, last = unpack_from("<HH", data, pos)
        pos += 4
        coeff = memoryview(data)[pos:pos+last+1].cast("b")
        pos += last+1
        for _ in range(size+1):
            i = unpack_from("<H", data, pos)[0]
            pos += 2
            indices = iter_unpack("<H", memoryview(data)[pos:pos+2*len(coeff)])
            pos += 2*len(coeff)
            row = bytearray(k)
            s, t, u, v = 0, 0, 0, 0
            for value, (j,) in zip(coeff, indices, strict=True):
                assert value and j <= k
                if j == k:
                    if not blanks:
                        right.append((0, 0, 0, 0))
                    blanks += 1
                else:
                    assert row[j] == 0
                    row[j] = value & 255
                x, y, z, w = right[j]
                s += value*x
                t += value*y
                u += value*z
                v += value*w
            check_row(i, row, (s, t, u, v))
            done += 1
    for _ in range(m-done):
        i = unpack_from("<H", data, pos)[0]
        check_row(i, bytes(k), (0, 0, 0, 0))
        pos += 2
    assert pos == len(data) and b"".join(answer) == c
    return blanks


def read_fixture(info):
    m, k, n, z = (int(info[key]) for key in ("m", "k", "n", "nnz"))
    assert 0 < k <= LIM and 0 < m <= LIM and n == 4
    name = info["case"]
    assert name == Path(name).name
    raw = (ROOT/"build"/"factor-inputs"/(name+".pmm1")).read_bytes()
    assert unpack_from("<13I", raw) == (0x314d4d50, len(raw), 1, 0, 0, 0, 0, 0,
                                       len(raw)-32, m, k, n, 0)
    b0 = 64 + ((m*k+31) & ~31)
    c0 = b0 + ((4*k+31) & ~31)
    assert len(raw) == c0 + ((16*m+31) & ~31)
    a, b, c = raw[64:64+m*k], raw[b0:b0+4*k], raw[c0:c0+16*m]
    digest = sha256(a)
    digest.update(b)
    assert digest.hexdigest() == info["inputs"] and sha256(c).hexdigest() == info["answer"]
    assert z == m*k-a.count(0)
    return a, b, c, m, k, z


def experiment(info, verify_controls=False):
    a, b, c, m, k, z = read_fixture(info)
    bags, empty = classes(a, m, k)
    exact = same(bags)
    plan, low = select(bags, k, z)
    variants = [select(bags, k, z, cap)[0] for cap in (2, 3, 4)]
    data = encode(a, k, plan, empty)
    blanks = verify(a, b, c, m, k, data)
    assert len(data) == 2*m + score(plan)//M and score(plan)%M == z+blanks
    def price(p):
        return 2*m + charged(p, z)//M

    if verify_controls:
        for ctrl in [exact]+variants:
            buf = encode(a, k, ctrl, empty)
            dummy = verify(a, b, c, m, k, buf)
            assert len(buf)+4*int(dummy > 0) == price(ctrl) and dummy == score(ctrl)%M-z
    total = price(plan)
    assert 2*m+low <= total <= price(exact)
    for i, groups in enumerate(variants, 2):
        assert all(sum(len(x.ids) for x in group) <= i for group in groups)
        assert price(groups) <= price(same(bags, i))
    alphabet = {v for x in bags for v, _ in x.hist}
    units = alphabet <= {1, 255} and (alphabet <= {1} or k <= 32768)
    return dict(case=info["case"], classes=len(bags), empty=len(empty), csr3_B=4*m+3*z,
                unit_B=4*m+2*z if units else None,
                same_B=price(exact), b2_B=price(variants[0]), b3_B=price(variants[1]),
                b4_B=price(variants[2]), padded_B=total, lower_B=2*m+low, groups=len(plan),
                dummy=blanks, work_B=4*int(blanks>0), steps=z+blanks)

@cache
def partitions(n):
    """Restricted growth by labeled rows. Do not merge equal histograms."""
    if n == 0:
        return ((),)
    out, new = [], 1 << (n-1)
    for old in partitions(n-1):
        out.append(old+(new,))
        for j, x in enumerate(old):
            out.append(old[:j]+(x|new,)+old[j+1:])
    return tuple(out)


def oracle(coords):
    n = len(coords)
    population, z = 1 << n, sum(sum(v) for v in coords)
    prices, sizes = [0]*population, [0]*population
    for mask in range(1, population):
        rows = [v for i, v in enumerate(coords) if mask >> i & 1]
        l = sum(max(col) for col in zip(*rows))
        sizes[mask] = len(rows)
        prices[mask] = (4+l+2*l*len(rows))*M + l*len(rows)
    best = [None]*(n+1)
    for groups in partitions(n):
        cap = max(sizes[g] for g in groups)
        value = sum(prices[g] for g in groups)
        best[cap] = value if best[cap] is None else min(best[cap], value)
    raw = min(best[1:])
    for t in range(1, n+1):
        if t > 1:
            best[t] = min(best[t], best[t-1])
    # The no-padding plan need not minimize the raw bill.
    for t in range(1, n+1):
        same_cost = sum((4+sum(v))*((f+t-1)//t) for v, f in Counter(coords).items())
        equal = (same_cost+2*z)*M + z
        best[t] = min(equal, best[t]+4*M*int(best[t]%M > z))
    return raw, best


def sample(coords):
    by_type = defaultdict(list)
    for i, xy in enumerate(coords):
        by_type[xy].append(i)
    bags = [Bag(tuple((j+1, v) for j, v in enumerate(xy) if v), tuple(ids), sum(xy))
            for xy, ids in by_type.items()]
    return sorted(bags, key=lambda x: (x.n, x.hist))


def selftest():
    counts = Counter()
    alphabet = [(0, 3), (1, 2), (2, 1), (3, 0), (1, 3), (4, 3), (3, 4), (5, 4)]
    for n in range(1, 7):
        for coords in combinations_with_replacement(alphabet, n):
            z = sum(sum(v) for v in coords)
            bags = sample(coords)
            raw, exact = oracle(coords)
            p, low = select(bags, 16, z)
            assert charged(p, z) == exact[n] and low == exact[n]//M
            assert score(subsets(bags)) == raw
            masks = occurrence_masks(bags)
            assert pair_bound(bags, masks) <= raw//M-2*z
            if prove_alone(bags, masks):
                assert score(same(bags)) == raw
            axes = [tuple(dict(b.hist).get(v, 0) for v in (1, 2)) for b in bags]
            dual, greedy = two_cover(bags, axes)
            assert 2*z+dual <= raw//M <= score(greedy)//M
            order = sorted(range(len(bags)), key=lambda i: (axes[i][0], -axes[i][1]))
            if all(axes[i][1] >= axes[j][1] for i, j in zip(order, order[1:])):
                assert score(nested([bags[i] for i in order])) == raw
                counts["nested"] += 1
            ordered = is_chain(bags)
            for cap in (2, 3, 4):
                choice, _ = select(bags, 16, z, cap)
                assert charged(choice, z) >= exact[min(n, cap)]
                if ordered:
                    assert charged(choice, z) == exact[min(n, cap)]
                    counts["chain_capped"] += 1
                elif charged(choice, z) != exact[min(n, cap)]:
                    counts["capped_miss"] += 1
            counts["cases"] += 1
            counts["partitions"] += len(partitions(n))

    # An expensive middle class can make disjoint intervals suboptimal.
    coords = [(14, 2)]+[(15, 1)]*12+[(16, 0)]
    bags = sample(coords)
    inside = nested(bags)
    split = contiguous(bags)
    assert charged(inside, 224)//M+28 == 530 and charged(split, 224)//M+28 == 536
    assert charged(select(bags, 16, 224)[0], 224) == charged(inside, 224)

    # At a cap of three, the best triples need not be contiguous in either order.
    coords = [(0, 3), (1, 2), (2, 1), (1, 3)]
    oracle3 = oracle(coords)[1][3]
    trial3 = charged(select(sample(coords), 16, 13, 3)[0], 13)
    assert (oracle3//M+8, trial3//M+8) == (57, 60)

    # Exercise both count-minus-one boundaries, and the largest real index.
    for m, k in ((LIM, 1), (1, LIM)):
        a, b = b"\x80"*(m*k), b"\x80\x7f\x00\x01"*k
        expected = pack("<4i", 16384*k, -16256*k, 0, -128*k)*m
        bags, empty = classes(a, m, k)
        p, _ = select(bags, k, m*k)
        assert verify(a, b, expected, m, k, encode(a, k, p, empty)) == 0
    print("selftest", dict(counts), file=sys.stderr)


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--verify-controls", action="store_true", help="also roundtrip all four sharing controls")
    which = parser.add_mutually_exclusive_group()
    which.add_argument("--all", action="store_true", help="replay the price manifest")
    which.add_argument("--case", action="append", help="named PMM1 case, may repeat")
    args = parser.parse_args()
    if not __debug__:
        parser.error("assertions must be enabled")
    if not args.all and not args.case:
        selftest()
        return
    path = ROOT/"results"/"chain-price"/"controls.csv"
    with path.open() as f:
        manifest = list(csv.DictReader(f))
    assert len({r["case"] for r in manifest}) == len(manifest)
    if args.case:
        missing = set(args.case)-{r["case"] for r in manifest}
        if missing:
            parser.error("unknown cases "+str(sorted(missing)))
        manifest = [r for r in manifest if r["case"] in args.case]
    rows = [experiment(r, args.verify_controls) for r in manifest]
    writer = csv.DictWriter(sys.stdout, fieldnames=rows[0].keys(), lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
    comparison = Counter()
    for row in rows:
        x = row["padded_B"]
        comparison["certified"] += x == row["lower_B"]
        for key in ("same_B", "csr3_B", "unit_B", "b2_B", "b3_B", "b4_B"):
            if row[key] is None:
                continue
            outcome = "smaller" if x < row[key] else "larger" if x > row[key] else "equal"
            comparison[key+"_"+outcome] += 1
    print("replay", len(rows), "cases,", sum(int(r["m"])*4 for r in manifest), "outputs,",
          dict(comparison), file=sys.stderr)


if __name__ == "__main__":
    main()
