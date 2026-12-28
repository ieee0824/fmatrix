"""Disjoint signed column pairs before/after taking ternary row differences.

No timing or ARM execution. --fixtures uses only the shared 26 pilot inputs.
"""
from argparse import ArgumentParser
from collections import Counter
from itertools import product

from trit_joint_pipe import price, update_cost
from trit_pilot import cases, make, require


def median(x, y):
    """Median of 0, x, y. Coefficient of one signed pair after orienting y."""
    return min(x, y) if min(x, y) > 0 else max(x, y) if max(x, y) < 0 else 0


def block(a, b, z):
    return abs(a-z) + abs(b-z) + abs(z)


def local_test():
    # Independent breadth-first distances on the triangular grid.
    reached = {(0, 0): 0}
    layer = set(reached)
    steps = ((1, 0), (-1, 0), (0, 1), (0, -1), (1, 1), (-1, -1))
    for n in range(1, 5):
        layer = {(x+i, y+j) for x, y in layer for i, j in steps} - reached.keys()
        reached.update(dict.fromkeys(layer, n))
    loss = Counter()
    for a, b, c, d in product(range(-1, 2), repeat=4):
        x, y = a-c, b-d
        old, new = median(a, b)-median(c, d), median(x, y)
        n = block(x, y, new)
        require(reached[x, y] == n == (abs(x)+abs(y)+abs(x-y))//2, "block distance")
        require(all(block(x, y, z) > n for z in range(-5, 6) if z != new), "uniqueness")
        before = block(x, y, old)
        require(before-n == int(old != new) and before <= 2*n, "order regret")
        loss[before-n] += 1
    require(loss == {0: 61, 1: 20}, "local classifications")
    print("one signed pair: 61 exact and 20 one-term losses out of 81")


def columns(rows):
    """A signed unit and a signed second unit at the same row use distinct bits."""
    m = len(rows)
    def split(values):
        p = n = 0
        for i, v in enumerate(values):
            if v:
                mask = 1 << i
                if abs(v) == 2:
                    mask |= 1 << (i+m)
                if v > 0:
                    p |= mask
                else:
                    n |= mask
        return p, n
    return tuple(split(col) for col in zip(*rows, strict=True))


def saving(cols, i, j, sign):
    p, n = cols[i]
    a, b = cols[j]
    if sign < 0:
        a, b = b, a
    return ((p & a) | (n & b)).bit_count()


def graph(cols):
    """One preferred orientation per unordered pair, including zero edges."""
    w = {}
    for i, (p, n) in enumerate(cols):
        for j in range(i+1, len(cols)):
            a, b = cols[j]
            same = ((p & a) | (n & b)).bit_count()
            diff = ((p & b) | (n & a)).bit_count()
            w[i, j] = (same, 1) if same >= diff else (diff, -1)
    return w


def greedy(w):
    used = set()
    out = []
    for (i, j), (gain, sign) in sorted(w.items(), key=lambda r: (-r[1][0], r[0])):
        if i not in used and j not in used:
            out.append((gain, i, j, sign))
            used.update((i, j))
    return out


def l1(cols):
    return sum((p | n).bit_count() for p, n in cols)


def certificates(t, w, g):
    """Upper bounds on best savings by matching size, no matching solver."""
    maxima = Counter()
    edge = []
    for (i, j), (x, _) in w.items():
        maxima[i] = max(maxima[i], x)
        maxima[j] = max(maxima[j], x)
        edge.append(x)
    edge.sort(reverse=True)
    vertex = sorted(maxima.values(), reverse=True)
    caps = [0]
    gain = 0
    for h, (last, *_) in enumerate(g, 1):
        gain += last
        bound = (t+3*gain-h*last)//4
        caps.append(min(bound, sum(vertex[:2*h])//2, sum(edge[:h]), t//2))
        require(caps[-1] >= gain, "matching certificate")
    return caps


def cheapest(edges, dual):
    """All prefixes, including the zero-command option and partial blocks."""
    best = (0, 0)
    gain = 0
    for h, (w, *_) in enumerate(edges, 1):
        gain += w
        best = min(best, (update_cost(h, dual)-4*gain, h))
    return edges[:best[1]]


def labels(row, pairs):
    """Unique shortest signed label vector in this one-level dictionary."""
    x = list(row)
    for _, i, j, sign in pairs:
        z = median(x[i], sign*x[j])
        x[i] -= z
        x[j] -= sign*z
        x.append(z)
    return x


def masks(values):
    a = b = c = d = 0
    for i, x in enumerate(values):
        if x > 0:
            a |= 1 << i
            if x == 2:
                b |= 1 << i
        elif x < 0:
            c |= 1 << i
            if x == -2:
                d |= 1 << i
    return a, b, c, d


def differences(rows, modes):
    prev = (0,)*len(rows[0])
    out = []
    for row, s in zip(rows, modes, strict=True):
        out.append(tuple(v-s*x for v, x in zip(row, prev, strict=True)))
        prev = row
    return out


def events(steps, data, pairs):
    out = []
    for (dest, mode), r in zip(steps, data, strict=True):
        a, b, c, d = masks(labels(r, pairs))
        p = a.bit_count()+b.bit_count()
        n = c.bit_count()+d.bit_count()
        require(p+n <= 128, "joint width")
        out.append(((p, n, mode, len(dest)), dest, (a, b, c, d)))
    return out


def result(case, entries, pairs, dual, verify):
    rows = [e[0] for e in entries]
    d, peak = len(pairs), case.k+len(pairs)
    out = price(rows, d, source="route", dual=dual, slots=peak)
    if verify:
        from trit_joint_review import pack_left, verify_left
        program = [(i, j, case.k+r, sign < 0) for r, (_, i, j, sign) in enumerate(pairs)]
        wire = pack_left(entries, program, True, dual)
        require(len(wire) == out["left"], "left image length")
        verify_left(case, wire, d, peak, True, dual)
    return out


def compare(c, verify=True):
    """Fixed mix2 route. Hold original-row atoms, or choose new ones on deltas."""
    from trit_joint_review import path
    steps = path(c)
    rows = [c.rows[dest[0]] for dest, _ in steps]
    delta = differences(rows, [mode for _, mode in steps])
    cols = columns(delta)
    t = l1(cols)
    w = graph(cols)
    match = greedy(w)
    caps = certificates(t, w, match)
    direct = greedy(graph(columns(rows)))
    result_set = {}
    for dual in (False, True):
        # Only atoms that paid for themselves collectively on the direct rows
        # are available here. Allow the best subset of these on the new stream.
        previous = cheapest(direct, dual)
        held = [(saving(cols, i, j, s), i, j, s) for _, i, j, s in previous]
        held.sort(key=lambda e: -e[0])
        for name, pool in (("hold", held), ("match", match)):
            pairs = cheapest(pool, dual)
            entries = events(steps, delta, pairs)
            out = result(c, entries, pairs, dual, verify)
            require(out["terms"] == t-sum(e[0] for e in pairs), "predicted savings")
            fixed = out["total"]-4*out["terms"]-update_cost(len(pairs), dual)
            lower = fixed+min(4*(t-v)+update_cost(h, dual) for h, v in enumerate(caps))
            require(lower <= out["total"], "price lower bound")
            if name == "match":
                require(3*out["total"] <= 4*lower, "net prefix bound")
            out.update(lower=lower, direct=t, groups=len(rows), refs=sum(s != 0 for _, s in steps))
            result_set[name+("4" if dual else "2")] = out
    return result_set


def edge(i, j):
    return (i, j) if i < j else (j, i)


def pairings(ids):
    """All matchings, including nonmaximal ones, for independent small checks."""
    if not ids:
        yield ()
        return
    a, *rest = ids
    for m in pairings(rest):
        yield m
    for i, b in enumerate(rest):
        for m in pairings(rest[:i]+rest[i+1:]):
            yield ((a, b),)+m


def check_charge(t, w, selected, optimum):
    """Follow the charging proof, including common edges and unmatched orphans."""
    h = len(selected)
    require(h == len(optimum) > 0, "equal cardinality")
    last = selected[-1][0]
    best = sum(w[e][0] for e in optimum)
    counts, sums = [0]*3, [0]*3
    unmatched = set(optimum)
    # Each virtual edge is charged only at the first later contact.
    orphan = set()
    for weight, i, j, _ in selected:
        ends = {i, j}
        hit = {e for e in unmatched if ends.intersection(e)}
        spent = {e for e in orphan if ends.intersection(e)}
        k = len(hit)
        require(len(spent) <= 2-k and all(w[e][0] <= weight for e in spent | hit),
                "greedy order or charge multiplicity")
        counts[k] += 1
        sums[k] += weight
        orphan -= spent
        unmatched -= hit
        if k == 2:
            a, b = (set().union(*hit)-ends)
            orphan.add(edge(a, b))
    n0, n1, n2 = counts
    g0, g1, g2 = sums
    require(len(unmatched) == n0-n2 and
            all(w[e][0] <= last for e in unmatched | orphan), "unspent tail")
    require(best <= 2*g2+g1+(n0-n2)*last, "charge to chosen edges")
    require(g2 <= t-2*best+n2*last+g1-n1*last+2*(g0-n0*last), "rescue charge")
    require(3*(t-sum(sums)) <= 4*(t-best)-h*last, "strengthened ratio")


def small_matchings():
    all4 = list(pairings(list(range(4))))
    all6 = list(pairings(list(range(6))))
    counts = Counter()
    for k, choices, m in ((4, all4, 2), (6, all6, 1)):
        # Enumerate every ordered pair of original rows and all three
        # modes on four columns, and every one-row residual on six.
        for data in product(range(-1, 2), repeat=k*m):
            for mode in ((0, 1, -1) if m == 2 else (0,)):
                rows = [data[:k]]
                if m == 2:
                    rows.append(tuple(y-mode*x for x, y in zip(data[:k], data[k:])))
                t = sum(abs(x) for r in rows for x in r)
                w = graph(columns(rows))
                # Scalar distance formula, independent of the packed intersections.
                for (i, j), (score, sign) in w.items():
                    gains = [(sum(abs(r[i])+abs(r[j])-abs(r[i]-s*r[j])
                                  for r in rows)//2, s) for s in (1, -1)]
                    require((score, sign) == max(gains), "signed frequency")
                g = greedy(w)
                caps = certificates(t, w, g)
                for assignment in choices:
                    h = len(assignment)
                    if h == 0:
                        continue
                    profit = sum(w[e][0] for e in assignment)
                    require(profit <= caps[h], "matching bound")
                    check_charge(t, w, g[:h], assignment)
                    counts["comparisons"] += 1
                counts["inputs"] += 1
    # Both paths and cycles attaining the full 128 vertices or 127.
    even = list(range(128))
    w = graph(columns([tuple([1]*128)]))
    g = greedy(w)
    shift = tuple(zip(even[1::2], even[2::2]))
    check_charge(128, w, g, shift+((0, 127),))
    check_charge(128, w, g[:-1], shift)
    # Put B,C,A,D in numerical order so the tie goes to BC.
    sharp = [(1,1,1,0), (1,1,0,1), (1,0,1,0), (0,1,0,1)]
    for extra in (0, 1):
        data = sharp*7 + [(1,1,0,0)]*extra
        w = graph(columns(data))
        g = greedy(w)
        t = l1(columns(data))
        best = max(sum(w[e][0] for e in q) for q in all4)
        require(t-sum(e[0] for e in g) == 56+extra and t-best == 42+2*extra,
                "four-column sharp example")
    print("bounded search", dict(counts), "plus 128-cycle, 127-path and 4/3 witness")


def hard_case(r):
    """Orthogonal sign patterns, two groups of r bits; 8r active columns."""
    require(2 <= r <= 8, "small generated witness")
    q = 2 << (r-1).bit_length()
    rows, modes = [], []
    for free in (0, 1):
        for l in range(q):
            start = l & 1
            for index in range(1 << r):
                gray = index ^ (index >> 1)
                row = []
                for block_id in (0, 1):
                    for j in range(r):
                        code = block_id*(q//2)+j
                        spin = 1-2*((l & code).bit_count() & 1)
                        bit = start
                        if block_id == free:
                            bit ^= (gray >> j) & 1
                            p = n = 1
                        else:
                            p = 2*bit-1
                            n = -p
                        row.extend((spin*bit, spin*p, spin*(bit-1), spin*n))
                rows.append(tuple(row)+(0,)*(128-len(row)))
                modes.append(int(index > 0))
    require(len(rows) == len(set(rows)), "repeated row")
    return make("joint-witness", "proof", rows, 1189), modes, q


def check_order(r):
    c, modes, q = hard_case(r)
    d = 4*r
    s = 2*q
    raw = graph(columns(c.rows))
    direct = greedy(raw)[:d]
    require(all(x == c.m//2 and (i,j) == (2*k, 2*k+1) and sign == (-1)**k
                for k, (x, i, j, sign) in enumerate(direct)), "direct matching")
    require(max(k[0] for k in raw.values()) == c.m//2, "direct optimum")
    delta = differences(c.rows, modes)
    w = graph(columns(delta))
    # The special literal pairs are disjoint. Every other edge has gain
    # <= q. Adding one anchor pair per variable realizes that upper bound.
    special = {(i, i+2) for i in range(0, 8*r, 4)}
    upper = sum(w[e][0] for e in special)+2*r*q
    require(min(w[e][0] for e in special) >= q and
            max(v[0] for e, v in w.items() if e not in special) <= q, "residual edge cap")
    chosen = [(w[i,j][0], i, j, 1) for i,j in sorted(special)]
    chosen += [(q, i+1, i+3, 1) for i in range(0, 8*r, 4)]
    require(sum(e[0] for e in greedy(w)[:d]) == upper, "residual greedy optimum")
    steps = [((i,), mode) for i, mode in enumerate(modes)]
    before = differences([labels(x, direct) for x in c.rows], modes)
    chains = (events(steps, before, ()), events(steps, delta, direct), events(steps, delta, chosen))
    row_cost = (4, 2, 1)
    start_cost = (4*r, 4*r, 5*r)
    terms = []
    for k, profile in enumerate(chains):
        ops = chosen if k == 2 else direct
        require(all(p+n == (row_cost[k] if mode else start_cost[k])
                    for (p, n, mode, _), _, _ in profile), "per-transition cost")
        expected = s*start_cost[k]+(c.m-s)*row_cost[k]
        for dual in (False, True):
            out = result(c, profile, ops, dual, True)
            require(out["terms"] == expected, "decoded witness")
        terms.append(expected)
    require(terms[2] == l1(columns(delta))-upper, "residual optimum")
    print("order witness", r, c.m, "distinct rows", d, "commands", *terms)


def deep_chain():
    # Column 0 is the first child in every merged prefix. The two labels
    # are disjoint even though the residual is one negative singleton.
    for k in range(3, 129):
        table = [1 << j for j in range(k)]
        for j in range(1, k):
            table.append((table[-1] if j > 1 else table[0]) | table[j])
        x, y = (1 << k)-1, (1 << k)-2
        require(table[-1] == x and sum(table[1:k]) == y and
                all(z & 1 for z in table[k:]) and x-y == 1, "hierarchical example")
    print("nested prefix counterexample: 128 versus 1 on the last transition")


def rounded_path():
    """Giving up one atom can require a 17-edge alternating exchange."""
    rows = []
    for j in range(17):
        for _ in range(11+j%2):
            x = [0]*128
            x[j] = x[j+1] = 1
            x[18+len(rows)//2] = 1-2*(len(rows) % 2)
            rows.append(tuple(x))
    w = graph(columns(rows))
    require(len(set(rows)) == len(rows) == 195, "unique tagged rows")
    for (i, j), (score, _) in w.items():
        if i+1 == j < 18:
            require(score == 11+i%2, "path edge")
        else:
            require(score <= 1, "unexpected profitable edge")

    def solutions(j):
        if j >= 17:
            yield ()
            return
        yield from solutions(j+1)
        for tail in solutions(j+2):
            yield (j,)+tail

    # Off-path edges cannot pay even the unrounded command cost.
    options = [(sum(w[j,j+1][0] for j in ids), len(ids), ids) for ids in solutions(0)]
    def best(cost):
        ranked = sorted((4*gain-cost(h), ids) for gain, h, ids in options)
        require(ranked[-1][0] > ranked[-2][0], "unique optimum")
        return ranked[-1]
    large, small = tuple(range(0, 17, 2)), tuple(range(1, 17, 2))
    require(best(lambda h: 11*h) == (297, large) and best(lambda h: 13*h) == (280, small),
            "linear command prices")
    require(best(update_cost) == (284, small) and 4*99-update_cost(9) == 283,
            "one-position reversal")
    print("rounded price", len(options), "path matchings: 9 to 8 atoms needs a 17-edge swap")


def fixtures(detail):
    summary = {}
    for num, c in enumerate(cases(), 1):
        results = compare(c)
        for key, data in results.items():
            for band in ("all", c.band):
                s = summary.setdefault((band, key), Counter())
                s.update({k:v for k,v in data.items() if k != "table"})
                s["table"] = max(s["table"], data["table"])
                against = results[("match" if key.startswith("hold") else "hold")+key[-1]]
                change = data["total"]-against["total"]
                s["win" if change < 0 else "loss" if change > 0 else "tie"] += 1
            if detail:
                print(c.name, key, data)
    require(num == 26, "pilot roster")
    fields = "terms left table commands right scan total lower direct win tie loss".split()
    print("band method", *fields)
    for (band, key), s in summary.items():
        print(band, key, *(s[f] for f in fields))


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures", action="store_true")
    parser.add_argument("--detail", action="store_true")
    args = parser.parse_args()
    local_test()
    small_matchings()
    deep_chain()
    rounded_path()
    for r in (2, 3, 7):
        check_order(r)
    if args.fixtures:
        fixtures(args.detail)
