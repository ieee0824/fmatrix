"""Controls for 256-row stable length grouping. No timers or hardware access.

permutation(lengths, mode) maps a new physical row to the input row. Applying
that same index vector to A and the expected output preserves every coefficient.
"""
import argparse
from collections import Counter, defaultdict, deque
from itertools import product


def _tile(widths, mode):
    """One tile, local positions. All orderings are stable within a width."""
    n = len(widths)
    if mode == "original" or n < 2:
        return list(range(n))
    if mode == "near":
        return sorted(range(n), key=widths.__getitem__)

    p = n//2
    freq = Counter(widths)
    labels = sorted(widths)
    last = {w: i for i, w in enumerate(labels)}
    options = sorted(freq) if n % 2 else [None]
    best, skip = -1, None
    for omit in options:
        # In an odd tile, the unpaired row is physically last. It must be
        # the final occurrence of its own width in stable rank order.
        g = max(k-(w == omit) for w, k in freq.items())
        d = max(0, g-p)
        x = p-d
        if omit is None:
            score = p*p-d*d+d
        else:
            rank = last[omit]
            # Sum of the x largest minus the x smallest surviving ranks.
            # Removing an extreme occurrence moves that many ranks inward.
            score = x*(n-x)-max(0, x-rank)-max(0, rank-(n-x-1))+d
        if score > best:
            best, skip = score, omit

    if skip is not None:
        labels.pop(last[skip])
    mid = labels[p-1]
    first, middle, final = [], [], []
    for a, b in zip(labels[:p], labels[p:], strict=True):
        if a == mid < b:
            first.extend((a, b))
        elif a < mid == b:
            final.extend((a, b))
        else:
            middle.extend((a, b))
    target = first+middle+final
    if skip is not None:
        target.append(skip)
    queues = defaultdict(deque)
    for i, w in enumerate(widths):
        queues[w].append(i)
    order = [queues[w].popleft() for w in target]
    assert distance(target)[0] == best
    return order


def permutation(lengths, mode="far"):
    """New row -> old row; pass the *selected dictionary's* lengths.

    mode='near' makes every grouped write sequential. 'far' maximizes the
    sum of processing-rank gaps for logical row pairs (0,1),(2,3),...
    'original' is the identity. Ties in the construction use the smaller width.
    """
    if mode not in ("original", "near", "far"):
        raise ValueError("unknown row-order control")
    widths = list(lengths)
    if any(not isinstance(w, int) or not 0 <= w <= 128 for w in widths):
        raise ValueError("expected row widths in 0..128")
    return [base+i for base in range(0, len(widths), 256)
            for i in _tile(widths[base:base+256], mode)]


def distance(widths):
    """Sum of rank gaps and number equal to one, for a single tile."""
    order = sorted(range(len(widths)), key=widths.__getitem__)
    rank = [0]*len(widths)
    for j, pos in enumerate(order):
        rank[pos] = j
    gaps = [abs(left-right) for left, right in zip(rank[::2], rank[1::2])]
    return sum(gaps), gaps.count(1)


def check():
    tested = cases = 0
    for alphabet, last in ((4, 8), (3, 9), (2, 12)):
        for n in range(1, last+1):
            maxima = {}
            for seq in product(range(alphabet), repeat=n):
                key = tuple(sorted(seq))
                maxima[key] = max(maxima.get(key, 0), distance(seq)[0])
                tested += 1
            for arr, best in maxima.items():
                for mode, expected in (("near", n//2), ("far", best)):
                    perm = permutation(arr, mode)
                    out = [arr[j] for j in perm]
                    assert distance(out)[0] == expected
                    assert sorted(perm, key=arr.__getitem__) == list(range(n))
                    cases += 1
    for n in (0, 1, 2, 127, 128, 129, 253, 254, 255, 256, 257, 511, 512, 513):
        for arr in (bytes(n), bytes(i % 129 for i in range(n)),
                    bytes(i % 31 if i % 7 == 0 else 8 for i in range(n))):
            stable = permutation(arr, "near")
            for mode in ("near", "far", "original"):
                perm = permutation(arr, mode)
                assert sorted(perm) == list(range(n))
                assert all(i//256 == j//256 for i, j in enumerate(perm))
                assert sorted(perm, key=lambda j: (j//256, arr[j])) == stable
    print("enumerated", tested, "width sequences and", cases, "extrema")


def live_slots(edges, surviving):
    """Exact minimum peak through the *extra* stage, excluding the initial sum.

    Old values that will be used by the product survive. Others are live up
    to and including the last ADD that reads them; a destination may alias one
    of its two sources. Each produced output remains available to the scanner.
    """
    incidence = defaultdict(list)
    for i, (a, b) in enumerate(edges):
        incidence[a].append(i)
        incidence[b].append(i)
    pool = set(incidence)
    start = len(pool | surviving)
    end = len(edges)+len(surviving)
    trees, closed, rooted = [], [], []
    grows = False
    while pool:
        # Any connected edge traversal rooted at a survivor when possible.
        roots = pool & surviving
        root = min(roots or pool)
        pool.remove(root)
        queue, touched, walk = [root], set(), []
        for x in queue:
            for i in incidence[x]:
                if i in touched:
                    continue
                touched.add(i)
                walk.append(i)
                a, b = edges[i]
                y = a ^ b ^ x
                if y in pool:
                    pool.remove(y)
                    queue.append(y)
        if root in surviving:
            grows |= len(walk) > len(set(queue)-surviving)
            rooted.extend(walk[::-1])
        elif len(walk) < len(queue):
            trees.extend(walk[::-1])
        else:
            closed.extend(walk[::-1])
    peak = max(start, end+int(bool(closed) and not grows))
    order = trees+closed+rooted
    assert actual_peak(edges, surviving, order) == peak
    return peak, order


def actual_peak(edges, surviving, order):
    todo = Counter(x for edge in edges for x in edge)
    busy = set(todo) | surviving
    peak = len(busy)
    for j, i in enumerate(order, 1):
        for v in edges[i]:
            todo[v] -= 1
            if not todo[v] and v not in surviving:
                busy.remove(v)
        peak = max(peak, len(busy)+j)
    assert busy == surviving
    return peak


def brute_peak(edges, surviving):
    """Minimum bottleneck over all reorderings, via all processed-edge subsets."""
    full = (1 << len(edges))-1
    dp = [0]*(full+1)
    for done in range(full+1):
        live = set(surviving)
        pred = 10**6 if done else 0
        for i, edge in enumerate(edges):
            if done >> i & 1:
                pred = min(pred, dp[done ^ (1 << i)])
            else:
                live.update(edge)
        dp[done] = max(pred, len(live)+done.bit_count())
    return dp[-1]


def lay_out(edges, surviving, order, old_count):
    """Old positions 1..old_count stay put; zero is the reserved initial sum."""
    refs = Counter(v for pair in edges for v in pair)
    free = set(range(1, old_count+1))-set(refs)-surviving
    destinations = [None]*len(edges)
    prev = {v: v for v in range(1, old_count+1)}
    for i in order:
        a, b = edges[i]
        assert prev[a] == a and prev[b] == b
        for v in (a, b):
            refs[v] -= 1
            if not refs[v] and v not in surviving:
                free.add(v)
        slot = min(free)
        free.remove(slot)
        prev[slot] = (a, b)
        destinations[i] = slot
    assert all(prev[x] == x for x in surviving)
    assert all(prev[v] == edges[i] for i, v in enumerate(destinations))
    return destinations


def checked_graphs():
    # Four vertices with every possible edge set and survival status.
    from itertools import combinations
    total = 0
    for n in range(1, 5):
        pairs = list(combinations(range(1, n+1), 2))
        for mask in range(1 << len(pairs)):
            edges = [p for i, p in enumerate(pairs) if mask >> i & 1]
            for keep in range(1 << n):
                live = {i+1 for i in range(n) if keep >> i & 1}
                peak, order = live_slots(edges, live)
                assert peak == brute_peak(edges, live)
                lay_out(edges, live, order, max(n, peak))
                total += 1
    # Five to nine vertices, including multiple disjoint closed components.
    from random import Random
    rng = Random(512256)
    for n in range(5, 10):
        pairs = list(combinations(range(1, n+1), 2))
        for _ in range(60):
            edges = rng.sample(pairs, rng.randint(2, 9))
            live = {v for v in range(1, n+1) if rng.randrange(4)==0}
            peak, order = live_slots(edges, live)
            assert peak == brute_peak(edges, live)
            lay_out(edges, live, order, max(n, peak))
            total += 1
    print("verified", total, "live-slot instances versus unrestricted subset DP")


def prefix_plan(edges, frequencies, surviving):
    """Longest feasible prefix; retain both child IDs until their final use."""
    counts = Counter()
    for (a, b), n in zip(edges, frequencies, strict=True):
        counts[a] += n
        counts[b] += n
    counts.update(surviving)
    active = set(counts)
    simple = best = 0
    high = len(active)
    end = {}
    for h, (pair, n) in enumerate(zip(edges, frequencies, strict=True), 1):
        for v in pair:
            counts[v] -= n
            if not counts[v]:
                active.remove(v)
        after = len(active)+h
        high = max(high, after)
        if high <= 255:
            simple = h
        if after <= 255:
            end[h] = set(active)
    best = simple
    for h in sorted(end, reverse=True):
        if h <= best:
            break
        if live_slots(edges[:h], end[h])[0] <= 255:
            best = h
            break
    return simple, best


def usage(rows, edges):
    # An omitted extra is replaced by its original two operands.
    counts = Counter(v for row in rows for v in row)
    surviving = {v for v in counts if v <= 255}
    frequencies = [counts[256+i] for i in range(len(edges))]
    assert all(a >= 11 for a in frequencies)
    assert all(a >= b for a, b in zip(frequencies, frequencies[1:]))
    return surviving, frequencies


def component_options(edges, fees, live):
    """For each component, least loss per reference freed by omitting labels.

    Only vertices absent from all final old references have to be paid for
    when an edge is omitted. Edges meeting only permanent vertices form one
    independent item list. Do not link components through permanent vertices.
    """
    dead_sets = [set(e)-live for e in edges]
    pool = set().union(*dead_sets)
    clusters = [(set(), [i for i, s in enumerate(dead_sets) if not s])]
    while pool:
        queue = [pool.pop()]
        members = set()
        for v in queue:
            for i, src in enumerate(dead_sets):
                if v in src:
                    members.add(i)
                    for u in sorted(src & pool):
                        queue.append(u)
                        pool.remove(u)
        clusters.append((set(queue), sorted(members)))

    for vertices, indices in clusters:
        if len(vertices) > 12:
            raise ValueError("large component needs an independent certificate")
        bits = {v: 1 << i for i, v in enumerate(sorted(vertices))}
        choices = sorted((fees[i], i, sum(bits[x] for x in dead_sets[i])) for i in indices)
        best = {0: (0, 0)}
        for allowed in range(1 << len(bits)):
            cost = mask = charged = 0
            for weight, i, hit in choices:
                if hit & ~allowed:
                    continue
                cost += weight
                mask |= 1 << i
                charged |= hit
                gain = mask.bit_count()-charged.bit_count()
                if gain > 0 and (gain not in best or (cost, mask) < best[gain]):
                    best[gain] = (cost, mask)
        yield best


def bipartite_drop(edges, fees, live, short):
    """For a uniform bipartite instance prove the lowest possible loss."""
    assert len(set(fees)) == 1
    left, right = map(set, zip(*edges))
    assert not left & right and not (left | right) & live and len(set(edges)) == len(edges)
    # h omitted edges with v endpoints satisfy h<=floor(v^2/4).  Need h-v>=short.
    v = next(v for v in range(1, 256) if (v*v)//4-v >= short)
    h = short+v
    degree = Counter(x for edge in edges for x in edge)
    take = lambda side, k: set(sorted(side, key=lambda x: (-degree[x], x))[:k])
    for a in range(1, v):
        lo, hi = take(left, a), take(right, v-a)
        selected = [i for i, (x, y) in enumerate(edges) if x in lo and y in hi]
        if len(selected) >= h:
            return sum(1 << i for i in selected[:h])
    raise AssertionError("no witness for the bipartite lower bound")


def best_subset(edges, fees, live, limit=255):
    """Exact terminal-capacity relaxation. The executable peak is checked later."""
    short = len(live)+len(edges)-limit
    if short <= 0:
        return 0
    # This case has a small sharp counting proof, but many equivalent choices.
    if edges and len(set(fees)) == 1 and len(set().union(*map(set, edges))-live) > 12:
        return bipartite_drop(edges, fees, live, short)
    dp = {0: (0, 0)}
    for choices in component_options(edges, fees, live):
        nxt = {}
        for x, (cost, mask) in dp.items():
            for y, (extra, add) in choices.items():
                space, candidate = min(short, x+y), (cost+extra, mask | add)
                if space not in nxt or candidate < nxt[space]:
                    nxt[space] = candidate
        dp = nxt
    return dp[short][1]


def subset_audit():
    from random import Random
    from itertools import combinations
    rng = Random(248256)
    for _ in range(250):
        n = rng.randint(3, 9)
        pairs = list(combinations(range(1, n+1), 2))
        edges = rng.sample(pairs, rng.randint(1, min(9, len(pairs))))
        live = {v for v in range(1, n+1) if rng.randrange(4) == 0}
        fees = [rng.randrange(1, 30) for _ in edges]
        limit = rng.randint(n, n+3)

        def cost(mask):
            users, value = set(live), 0
            for i, e in enumerate(edges):
                if mask >> i & 1:
                    users.update(e)
                    value += fees[i]
            return value if len(users)+len(edges)-mask.bit_count() <= limit else float("inf")

        result = best_subset(edges, fees, live, limit)
        assert cost(result) == min(map(cost, range(1 << len(edges))))
    print("checked 250 subset choices against all omissions")


def recover(rows, edges, drop):
    live, freq = usage(rows, edges)
    retained = []
    for i, (x, y) in enumerate(edges):
        if drop >> i & 1:
            live.update((x, y))
        else:
            retained.append(i)
    kept = [edges[i] for i in retained]
    peak, order = live_slots(kept, live)
    assert peak <= 255
    dest = lay_out(kept, live, order, 255)
    mapping = {256+i: (v,) for i, v in zip(retained, dest)}
    words = {i: (i,) for i in range(1, 256)}
    for i, pair in enumerate(edges):
        if drop >> i & 1:
            mapping[256+i] = pair
    for i, j in enumerate(dest):
        words[j] = kept[i]
    labels, original = [], []
    cache = {}
    for row in rows:
        if row not in cache:
            old = tuple(sorted(v for j in row for v in ((j,) if j <= 255 else edges[j-256])))
            ids = tuple(v for j in row for v in ((j,) if j <= 255 else mapping[j]))
            assert len(set(ids)) == len(ids) and all(1 <= v <= 255 for v in ids)
            assert tuple(sorted(v for q in ids for v in words[q])) == old
            cache[row] = (bytes(ids), bytes(old))
        newrow, oldrow = cache[row]
        labels.append(newrow)
        original.append(oldrow)
    assert sum(map(len, original))-sum(map(len, labels)) == sum(freq[i] for i in retained)
    return labels, original, len(kept), peak, order


def p4(widths):
    """Body including 9 instructions per scanner invocation, no table setup."""
    scan, payload = 9, 0
    for i in range(0, len(widths), 256):
        c = Counter(widths[i:i+256])
        scan += 4+13*len(c)+2*(0 in c)-sum(t in c for t in (1, 2, 3))
        payload += 1+2*len(c)
        for t, count in c.items():
            scan += count*(10-5*(t==0)+4*t+(t+3)//4+(t == 2))
            payload += count*((t if t < 3 else 4*((t+3)//4))+(t != 3))
    return scan, payload



def prefix_program(old, edges):
    """Greedy first feasible stream in the original extra order.

    Selector numbers are 1-based. A triple (x,y,z) reads x and y, then writes z.
    The row recipe must be the same as the one defining `old` (or recertified).
    During extension the host already knows each q. Rebuilding the bitsets
    here is an independent replay, not a proposal to rerun the search.
    """
    n = len(old)
    bits = [bytearray((n+7)//8) for _ in range(256)]
    for i, row in enumerate(old):
        for v in row:
            bits[v][i//8] |= 1 << (i%8)
    occ = [int.from_bytes(b, "little") for b in bits]
    free = {v for v in range(1, 256) if not occ[v]}
    output = []
    for x, y in edges:
        merged = occ[x] & occ[y]
        assert merged
        reusable = {v for v in (x, y) if occ[v] == merged}
        if not free and not reusable:
            break
        free.update(reusable)
        z = min(free)
        free.remove(z)
        occ[x] ^= merged
        occ[y] ^= merged
        assert occ[z] == 0
        occ[z] = merged
        output.append((x, y, z))
    return output, occ


def prefix_verify(old, full, edges, k):
    """Check both the physical 1-byte IDs and the unchanged row assignments."""
    program, final = prefix_program(old, edges)
    assert len(program) == k
    move = {256+i: (z,) for i, (_, _, z) in enumerate(program)}
    for i in range(k, len(edges)):
        move[256+i] = edges[i]
    cells = {v: (v,) for v in range(1, 256)}
    for a, b, c in program:
        assert cells[a] == (a,) and cells[b] == (b,)
        cells[c] = (a, b)
    rebuilt = [bytearray((len(old)+7)//8) for _ in range(256)]
    sizes = []
    cache = {}
    for i, (orig, done) in enumerate(zip(old, full, strict=True)):
        if done not in cache:
            seq = bytes(y for v in done for y in move.get(v, (v,)))
            assert len(set(seq)) == len(seq)
            assert bytes(sorted(j for v in seq for j in cells[v])) == orig
            cache[done] = seq
        result = cache[done]
        sizes.append(len(result))
        for j in result:
            rebuilt[j][i//8] |= 1 << (i%8)
    assert [int.from_bytes(b, "little") for b in rebuilt] == final
    return sizes



def prefix_scans(old_widths, rows, h):
    """Exact P4 scan after each feasible prefix, without packing each variant.

    'rows' retain the saved assignment; final added labels are strictly
    increasing, so the p-th accepted replacement in a row always moves
    width t-p+1 to t-p. The histograms are updated in ascending width.
    """
    intervals = [Counter() for _ in range(h)]
    tiles = [Counter(old_widths[i:i+256]) for i in range(0, len(rows), 256)]
    for i, (t, row) in enumerate(zip(old_widths, rows, strict=True)):
        for j in row:
            if j < 256:
                continue
            if j >= 256+h:
                break
            assert t >= 2
            intervals[j-256][i//256, t] += 1
            t -= 1
    scans = [p4(old_widths)[0]]
    for histogram in intervals:
        scan = scans[-1]
        for (tile, t), q in sorted(histogram.items()):
            width = tiles[tile]
            assert 0 < q <= width[t]
            scan -= q*(4+(t % 4 == 1)+(t == 2)-(t == 3))
            if not width[t-1]:
                scan += 12+(t >= 5)
            width[t-1] += q
            width[t] -= q
            if not width[t]:
                scan -= 12+(t >= 4)
        scans.append(scan)
    return scans


def contrast(widths):
    """Count P3 minus P4 using shared lengths. Excludes setup and code layout."""
    c = Counter(widths)
    w3 = sum(n*((t+2)//3) for t, n in c.items())
    w4 = sum(n*((t+3)//4) for t, n in c.items())
    g3 = g4 = p3 = ordinary = 0
    for i in range(0, len(widths), 256):
        tile = Counter(widths[i:i+256])
        g3 += 3 in tile
        g4 += sum(t >= 4 for t in tile)
        p3 += 1+2*len(tile)
        ordinary += 4
        for t, count in tile.items():
            p3 += count*(4*((t+2)//3)+(t not in (1, 2)))
            ordinary += (15 if t == 0 else 12 if t < 3 else 19)
            ordinary += count*(10-5*(t==0)+4*t+(t+2)//3)
    a, payload = p4(widths)
    delta = 1+7*g3+6*g4+w3-w4-c[2]
    size = 4*(w3-w4)+2*c[1]+c[2]+c[3]
    assert a+delta == 10+ordinary and payload+size == p3
    return Counter(delta=delta, read=w3-w4, entry=7*g3+6*g4, N2=c[2],
                   short_top=c[1]+c[2], size=size, p3_payload=p3, G3=g3, G4=g4)


def controls(widths):
    """Compare physical row addresses, while proving identical stable streams."""
    distances = Counter()
    for pos in range(0, len(widths), 256):
        arr = widths[pos:pos+256]
        stable = _tile(arr, "near")
        for mode in ("original", "near", "far"):
            perm = _tile(arr, mode)
            assert sorted(perm, key=arr.__getitem__) == stable
            target = [arr[i] for i in perm]
            gap, adjacent = distance(target)
            distances[mode] += gap
            distances[mode+"_adj"] += adjacent
            if mode == "near":
                assert gap == len(arr)//2
    assert distances["near"] <= distances["original"] <= distances["far"]
    return distances




def save_near(rows):
    """A contiguous-output control for save8. Width alone does not suffice.

    The stable subsequence for every (t,h) is prefix of its own bank followed
    by its own suffix in the catch-all group. Replaying in actual store order
    preserves that subsequence, so the grouped code sees identical selectors.
    """
    from pair_stream import groups
    order = []
    for pos in range(0, len(rows), 256):
        tile = rows[pos:pos+256]
        expected = list(groups(tile, "save8"))
        perm = [i for _, block in expected for i, _ in block]
        changed = [tile[i] for i in perm]
        check = [(tag, [(perm[i], row) for i, row in block])
                 for tag, block in groups(changed, "save8")]
        assert check == expected
        order.extend(pos+i for i in perm)
    return order


def group_counterexample():
    """One 11-use addition. Only the order of the input rows changes."""
    from itertools import combinations, islice
    # Four columns of a 23-ary orthogonal array, each mapped to one-hot.
    ordinary = [tuple(23*g+1+(i//23+g*(i%23)) % 23 for g in range(4))
                for i in range(11*255)]
    same = [(1+i, 24+i, 93, 94) for i in range(11)]
    seeds = list(islice(combinations(range(111, 129), 2), 127))
    training = ordinary+same+[p for p in seeds for _ in range(12)]
    assert 2*max(Counter(v for row in training for v in row).values()) < len(training)
    use = Counter(e for row in training for e in combinations(row, 2))
    assert {e for e, n in use.items() if n >= 12} == set(seeds)
    assert min(use[e] for e in seeds) == 12
    assert [e for e, n in use.items() if n == 11] == [(93, 94)]
    # No seed is part of any other row, so a seed replacement cannot
    # introduce further co-occurrences. Lower frequencies remain unchanged.
    seed_terms = [(129+i,) for i in range(127) for _ in range(12)]
    spread = [r for i in range(11)
              for r in [same[i]]+ordinary[255*i:255*(i+1)]]
    packed = same+ordinary
    assert Counter(spread) == Counter(packed)
    deltas = []
    for train in (packed, spread):
        old = train+seed_terms
        program, final = prefix_program(old, [(93, 94)])
        assert len(program) == 1
        widths = [len(row) for row in old]
        updated = [len(row)-int(93 in row and 94 in row) for row in old]
        assert sum(x.bit_count() for x in final) == sum(updated)
        deltas.append(p4(updated)[0]-p4(widths)[0])
    assert deltas == [-32, 88]
    print("same 11 merges in one tile vs eleven; P4 scan deltas", deltas)


def batch_reserve(m, terms):
    """Recheck the per-tile slack payment, independently of the Go packer."""
    tiles = (m+255)//256
    lengths = list(range(129))
    base = [4*((t+2)//3)+(t not in (1, 2)) for t in lengths]
    # Each next distinct length consumes at least j more terms. The last
    # tile cannot buy j if its row count is no larger than j.
    left, groups = terms, 0
    for t in lengths:
        count = tiles-int(t >= m-256*(tiles-1))
        if t:
            count = min(count, left//t)
        left -= count*t
        groups += count
    limits = []
    for a,b,bound in ((3,9,12), (7,5,19), (11,4,339), (519,0,12)):
        slack = [a+b*t-3*base[t] for t in lengths]
        assert min(slack) >= 0 and sum(max(0, 6-s) for s in slack) == bound
        limits.append(a*m+b*terms+min(6*groups, bound*tiles))
    return tiles+min(limits)//3


def audit_plans(plan, old, wide, d):
    """Frozen Go plans. Scans exclude the common setup and call sites."""
    m = len(old)
    assert m == len(wide)
    four, payload = p4(old)
    prefix = lambda n: (18+2*n+3) & ~3
    d0 = min(d, 127)
    c = contrast(old)
    wc = contrast(wide)
    t = sum(wide)
    groups = [set(wide[i:i+256]) for i in range(0, m, 256)]
    g = sum(map(len, groups))
    g0 = sum(0 in x for x in groups)
    triples = p4(wide)[0]+wc["delta"]
    top = triples-wc["short_top"]
    old3 = four+c["delta"]
    half = 7+4*len(groups)+11*g+g0+10*m-5*wide.count(0)+4*t
    stats = {
        "four": (four, prefix(d0)+payload),
        "old3": (old3, prefix(d0)+c["p3_payload"]),
        "empty3": (old3, prefix(d)+c["p3_payload"]),
        "oldtop": (old3-c["short_top"], prefix(d0)+c["p3_payload"]),
        "serial": (6+11*m+4*t, 18+2*d+m+2*t),
        "half": (half, 18+2*d+m+2*t+2*g+len(groups)),
        "triple": (triples, prefix(d)+wc["p3_payload"]),
        "top": (top, prefix(d)+wc["p3_payload"]),
        "batch": (top, prefix(d)+wc["p3_payload"]),
    }
    for method, (scan, left) in stats.items():
        row = plan[method]
        assert (scan, left) == (int(row["scan"]), int(row["left_B"])), (method, scan, left)
    assert plan["top"]["sha256"] == plan["batch"]["sha256"]
    assert int(plan["batch"]["backing_B"]) == prefix(d)+batch_reserve(m,t)
    if d <= 127:
        assert plan["old3"]["sha256"] == plan["triple"]["sha256"]
        assert plan["oldtop"]["sha256"] == plan["top"]["sha256"]


def fixtures(verbose):
    from pair_stream import fixtures as inputs, SAVED, records
    extras = {r["case"]: bytes.fromhex(r["hex"]) for r in records(SAVED/"extra.csv")}
    plans = defaultdict(dict)
    for r in records(SAVED/"plans.csv"):
        plans[r["case"]][r["method"]] = r
    summary, contrasts = defaultdict(Counter), defaultdict(Counter)
    order_stats = defaultdict(Counter)
    from fractions import Fraction
    price = defaultdict(Counter)
    limits = defaultdict(list)
    variants = defaultdict(set)
    for key, band, d, rows in inputs():
        raw = extras[key]
        edges = [(x+1, y+1) for x, y in zip(raw[::2], raw[1::2])]
        surviving, freq = usage(rows, edges)
        simple, best = prefix_plan(edges, freq, surviving)
        peak = live_slots(edges, surviving)[0]
        omitted = best_subset(edges, freq, surviving)
        narrow, original, count, need, order = recover(rows, edges, omitted)
        old_widths = bytes(map(len, original))
        wide_widths = bytes(map(len, rows))
        audit_plans(plans[key], old_widths, wide_widths, d)
        a, left = p4(old_widths)
        pref_widths = prefix_verify(original, rows, edges, simple)
        pref_scan, pref_payload = p4(pref_widths)
        scans = prefix_scans(old_widths, rows, simple)
        assert scans[-1] == pref_scan and scans[0] == a
        assert sum(old_widths)-sum(pref_widths) == sum(freq[:simple])
        cmp = contrast(old_widths)
        old_control = controls(old_widths)
        wide_control = controls(wide_widths)
        variants[(band, len(rows))].add((old_widths, wide_widths))
        bank_order = save_near(rows)
        stable = permutation(wide_widths, "near")
        changed = sum(a != b for a, b in zip(bank_order, stable, strict=True))
        b, after = p4(list(map(len, narrow)))
        before, kept = sum(map(len, original)), sum(map(len, narrow))
        stats = Counter(cases=1, m=len(rows), before=before, kept=kept, wide=sum(map(len, rows)),
                        all_add=len(edges), n_add=count, prefix_add=best, simple_add=simple,
                        prefix=sum(freq[:best]), simple=sum(freq[:simple]), gain=before-kept,
                        p4=a, n4=b, old_payload=left, new_payload=after, fits=int(peak<=255),
                        prefix_scan=pref_scan, prefix_payload=pref_payload,
                        no_extra=int(not edges), full_extra=int(len(edges)==256),
                        changed_save_cases=int(bool(changed)), changed_save_visits=changed)
        for tag in (band, "all"):
            if simple:
                limits[tag].append(min((Fraction(scan-pref_scan, simple-h), key, h, simple)
                                       for h, scan in enumerate(scans[:-1])))
            for k in (0, 12, 16, 24, 32):
                best_cost, h_star = min((scan+k*h, h) for h, scan in enumerate(scans))
                price[tag, k].update(full=pref_scan+k*simple, best=best_cost,
                                     changed=int(h_star != simple),
                                     gains=pref_scan+k*simple-best_cost,
                                     selected=h_star,
                                     extra_loss=int(pref_scan+k*simple>a))
            summary[tag].update(stats)
            contrasts[tag].update(cmp)
            order_stats[tag, "old"].update(old_control)
            order_stats[tag, "wide"].update(wide_control)
        if verbose:
            print(key.removeprefix("pairs512-"), len(edges), len(surviving), peak, simple, best,
                  count, sum(freq[:best]), sum(freq), before-kept,
                  wide_control["near"], wide_control["original"], wide_control["far"])
    for group, totals in summary.items():
        print(group, dict(totals))
        print(group, "old3-four", dict(contrasts[group]))
        if limits[group]:
            print(group, "slope limit", min(limits[group]))
        for k in (0, 12, 16, 24, 32):
            print(group, "price", k, dict(price[group, k]))
        for stage in ("old", "wide"):
            print(group, stage, dict(order_stats[group, stage]))
    print("piece length patterns", {m: len(v) for (band,m), v in variants.items() if band == "pieces"})



def recorded():
    """Audit existing QEMU counts. Do not start an emulator or collect timing."""
    import csv
    from pathlib import Path
    base = Path(__file__).resolve().parents[1]/"results/row-order/pairs512"
    def records(filename):
        with (base/filename).open(newline="") as stream:
            return list(csv.DictReader(stream))
    plans = records("plans.csv")
    log = records("arm/counts.csv")
    offset = dict(four=0, half=0, serial=0, save8=0, top=0, triple=1, batch=2,
                  old3=2, empty3=2, oldtop=2, join8=2)
    cases = sorted({r["case"] for r in plans})
    raw = {(r["case"], r["method"], r["phase"]):r for r in log}
    assert len(raw) == len(log)
    assert {r["method"] for r in plans} == set(offset)
    assert len(plans) == len(cases)*len(offset)
    for r in plans:
        key, method, d = r["case"], r["method"], int(r["pairs"])
        full = raw[key,method,"full"]
        assert int(full["insns"]) == (int(r["scan"])+1625+24*(d>0)+14*d+offset[method])
        assert int(full["work_B"]) == 8*(129+d)
        assert full["left_B"] == r["left_B"]
        assert int(full["allocated_B"]) == 0

    wins = defaultdict(Counter)
    turns = []
    for case in cases:
        setup = {n: int(raw[case,n,"setup"]["insns"]) for n in offset}
        product = {n: int(raw[case,n,"full"]["insns"]) for n in offset}
        for horizon in ("product", 1, 82, 128):
            costs = product if horizon == "product" else {
                n: setup[n]+horizon*product[n] for n in offset}
            winner, = [n for n in offset if costs[n] == min(costs.values())]
            wins[horizon][winner] += 1
        for n in offset:
            if n == "batch":
                continue
            extra = setup[n]-setup["batch"]
            saved = product["batch"]-product[n]
            assert extra > 0
            if saved > 0 and extra <= 128*saved:
                turns.append((extra//saved+1, case, n, extra, saved))
    print("recorded QEMU", len(log), "rows,", len(plans), "scan decompositions")
    for horizon in wins:
        print("least instructions", horizon, dict(wins[horizon]))
    for item in sorted(turns):
        print("first strict crossover against batch", *item)



def forced(rows, targets):
    """For each target, only rows reading the modified slot force its bit."""
    ones = zeros = 0
    for i, (src, add) in enumerate(targets):
        active = src & rows
        if active & add:
            ones |= 1 << i
        if active & ~add:
            zeros |= 1 << i
    assert not ones & zeros
    return ones, zeros


def absorb(path, targets):
    """Merge entire stages served by an existing state. Never create a new code."""
    codes = [code for code, _ in path]
    masks = [mask for _, mask in path]
    by_bit = [sum(1 << i for i, code in enumerate(codes) if code >> j & 1)
              for j in range(len(targets))]
    alive = sum(1 << i for i, mask in enumerate(masks) if mask)
    for i in sorted(range(len(path)), key=lambda i: masks[i].bit_count()):
        if not masks[i]:
            continue
        available = alive ^ (1 << i)
        must, forbid = forced(masks[i], targets)
        active = must | forbid
        while available and active:
            bit = active & -active
            matches = by_bit[bit.bit_length()-1]
            available &= matches if bit & must else ~matches
            active ^= bit
        if available:
            j = (available & -available).bit_length()-1
            masks[j] |= masks[i]
            masks[i] = 0
            alive ^= 1 << i
    result = [(code, mask) for code, mask in zip(codes, masks) if mask]
    if result[-1][0]:
        result.append((0, 0))
    return result


def refresh(requirements):
    code = 0
    out = []
    for ones, zeros, rows in requirements:
        code = (code & ~zeros) | ones
        out.append((code, rows))
    assert out[-1][0] == 0
    return out


def flips(path):
    last = count = 0
    for p, _ in path:
        count += (last ^ p).bit_count()
        last = p
    assert not last
    return count


def improve_once(seq):
    """Best single reversal with wildcard bits filled optimally, last stage fixed."""
    suffix = [0]*len(seq)
    for i in range(len(seq)-2, -1, -1):
        ones, zeros, _ = seq[i+1]
        suffix[i] = (suffix[i+1] & ~zeros) | ones
    a = saving = 0
    pair = None
    for i in range(len(seq)-2):
        b = c = mask = 0
        for j in range(i, len(seq)-1):
            ones, zeros, _ = seq[j]
            b |= ones & ~mask
            c = (c & ~zeros) | ones
            mask |= ones | zeros
            d = suffix[j]
            # An active bit contributes either +2, -2 or 0; only bits
            # where both outside and inside endpoints differ can matter.
            changed = mask & (a ^ d) & (b ^ c)
            gain = 4*((a ^ b) & changed).bit_count()-2*changed.bit_count()
            if gain > saving:
                saving, pair = gain, (i,j)
        ones, zeros, _ = seq[i]
        a = (a & ~zeros) | ones
    if pair is not None:
        i,j = pair
        seq[i:j+1] = reversed(seq[i:j+1])
    return saving


def reverse_path(path, targets, rounds=None):
    seq = [(*forced(mask, targets), mask) for _, mask in path]
    assert path[-1][0] == 0 and seq[-1][0] == 0
    seq[-1] = (0, (1 << len(targets))-1, path[-1][1])
    cost = flips(refresh(seq))
    assert cost <= flips(path)
    # Each strict improvement saves an even positive number of flips.
    for _ in range(1+cost//2 if rounds is None else rounds):
        saving = improve_once(seq)
        if not saving:
            break
        cost -= saving
        assert flips(refresh(seq)) == cost
    return refresh(seq)


def reversal_audit():
    """Independent two-state DP over each bit and all admissible reversals."""
    from random import Random
    rng = Random(14294)
    for _ in range(500):
        k = rng.randint(1, 5)
        n = rng.randint(3, 12)
        seq = []
        for i in range(n-1):
            ones = rng.getrandbits(k)
            zeros = rng.getrandbits(k) & ~ones
            seq.append((ones, zeros, 1 << i))
        seq.append((0, (1 << k)-1, 0))

        def cost(arr):
            total = 0
            for bit in range(k):
                dp = (0, 10**6)
                for x, y, _ in arr:
                    u,v = dp
                    dp = (10**6 if x >> bit & 1 else min(u, v+1),
                          10**6 if y >> bit & 1 else min(u+1, v))
                total += dp[0]
            return total

        start = cost(seq)
        best = min(cost(seq[:i]+seq[i:j+1][::-1]+seq[j+1:])
                   for i in range(n-1) for j in range(i, n-1))
        assert start-flips(refresh(seq)) == 0
        assert improve_once(seq) == start-best
        assert cost(seq) == best
    # Equal-size source and donor, with rows 01, 10, *0, **, **.
    targets = [(0b00011, 0b00110), (0b00111, 0b11001)]
    three = [(0, 0b11100), (1, 0b00010), (2, 0b00001), (0, 0)]
    for code,rows in three:
        yes,no = forced(rows, targets)
        assert code & yes == yes and not code & no
    two = absorb(three, targets)
    assert sum(bool(rows) for _,rows in two) == 2
    assert sum(rows for _,rows in two) == 31
    assert flips(two) <= flips(three)
    print("checked 500 wildcard reversal problems against a two-state DP")


def phase_values(row, left, program, chosen, path):
    """Use actual signed four-lane values and counts, no old-ID support algebra."""
    from struct import iter_unpack
    from pair_ceiling import RAW
    m = int(row["m"])
    assert 0 < m <= 32640
    source = (RAW/(row["case"]+".pmm1")).read_bytes()
    b = 64+128*m
    book = b+512+((16*m+31)&~31)
    flip = int.from_bytes(source[book+546:book+562], "little")
    right = list(iter_unpack("<4b", source[b:b+512]))
    # Exact signed lanes represented in base 2^20. Each true component
    # is within [-16384,16384], hence no cross-lane cancellation at equality.
    def number(values):
        return sum(x << (20*i) for i, x in enumerate(values))
    values = [number(r) for r in right]
    bias = sum(x for i,x in enumerate(values) if flip>>i & 1)
    table = [bias]+[-x if flip>>i & 1 else x for i,x in enumerate(values)]
    answer = [number(r) for r in iter_unpack("<4i", source[b+512:b+512+16*m])]
    for x,y in iter_unpack("BB", source[book+562:book+562+254]):
        table.append(table[x+1]+table[y+1])
    planes = [0]+list(left)
    assert len(table) == len(planes) == 256
    for (x,y), z, active in program:
        table[z] = table[x]+table[y]
        assert not planes[z]
        planes[z] = active
    assert len({v for edge in chosen for v in edge}) == 2*len(chosen)
    for u,v in chosen:
        planes[v+1] &= ~planes[u+1]
    before = table.copy()
    lists = [bytearray() for _ in range(m)]
    for j,mask in enumerate(planes):
        for i,byte in enumerate(mask.to_bytes((m+7)//8, "little")):
            while byte:
                lists[8*i+(byte & -byte).bit_length()-1].append(j)
                byte &= byte-1
    seen = previous = work = pos = 0
    size = 2
    for code, assigned in path:
        assert not seen & assigned
        seen |= assigned
        diff = code ^ previous
        work += 13
        size += 2+4*diff.bit_count()
        for i,(u,v) in enumerate(chosen):
            if diff>>i & 1:
                table[u+1] += table[v+1] * (1 if code >> i & 1 else -1)
        previous = code
        hist = Counter()
        while assigned:
            i = (assigned & -assigned).bit_length()-1
            assigned &= assigned-1
            ids = lists[i]
            assert bias+sum(table[v] for v in ids) == answer[i]
            t = len(ids)
            hist[t] += 1
            work += (5, 15, 20, 24)[t] if t <= 3 else 10+4*t+(t+3)//4
            size += (2,4,4)[t] if t <= 2 else 2+4*((t+3)//4)
        groups = 0
        for t,n in hist.items():
            q = (n+255)//256
            groups += q
            work += q*(15 if not t else 12 if t < 4 else 13)
            size += 2*q
        assert groups <= 255
        pos += groups
    assert seen == (1 << m)-1 and table == before
    return Counter(work=work, size=size, groups=pos, flips=flips(path), stages=len(path))



def close_case_floor():
    """Check the closest reported lower bound by branching on edges, not vertices."""
    from functools import lru_cache
    from pair_stream import fixtures as inputs, SAVED, records
    name = "pairs512-held-cloud-509"
    _, _, _, rows = next(inputs({name}))
    raw = next(bytes.fromhex(x["hex"]) for x in records(SAVED/"extra.csv")
               if x["case"] == name)
    edges = [(a+1,b+1) for a,b in zip(raw[::2], raw[1::2], strict=True)]
    conflicts = [sum(1 << i for i,(x,y) in enumerate(edges) if a in (x,y) or b in (x,y))
                 for a,b in edges]

    @lru_cache(None)
    def match(available):
        if not available:
            return 0
        first = available & -available
        touching = conflicts[first.bit_length()-1] & available
        take = 1+match(available ^ touching)
        return take if first == touching else max(take, match(available ^ first))

    widths = Counter()
    isolates = Counter()
    for row in rows:
        original = {v for j in row for v in ((j,) if j <= 255 else edges[j-256])}
        pool = sum(1 << i for i,(x,y) in enumerate(edges) if x in original and y in original)
        widths[len(original)-match(pool)] += 1
        full = pool
        while pool:
            bit = pool & -pool
            i = bit.bit_length()-1
            # Test isolation against all incident edges, including earlier ones.
            if conflicts[i] & full == bit:
                isolates[i] += 1
            pool ^= bit
    body = sum(n*(10-5*(t==0)+4*t+(t+3)//4+(t==2)) for t,n in widths.items())
    # Minimize 12 paid per length group and 2 per displaced row explicitly.
    groups = sum(min(12*g+2*max(0, n-256*g) for g in range(n//256+2))
                 for n in widths.values())
    price = sum(min(2,q) for q in isolates.values())
    half = next(int(r["scan"]) for r in records(SAVED/"plans.csv")
                if r["case"] == name and r["method"] == "half")
    floor, reference = 9+body+groups+price, half+14*len(edges)
    print("closest P4 floor", name, body, groups, price, floor, reference, floor-reference)
    assert (floor, reference) == (32502, 32469)


def phase_fixtures(verbose):
    """Only global positions. Static selection and initial states from the other solver."""
    from reclaim_limit import cases, decode, static, phase_plan, choose
    totals = defaultdict(Counter)
    for row, label in cases():
        if not int(row["extra"]):
            continue
        m = int(row["m"])
        occ, edges, *_ = decode(row, label)
        _, left, used, omitted, program = static(occ, edges)
        trials = phase_plan(left, used, omitted, m)
        stats, chosen, path = choose(trials, 16)
        targets = [(left[u], left[v]) for u,v in chosen]
        merged = absorb(path, targets)
        quick = reverse_path(merged, targets, 8)
        revised = reverse_path(quick, targets)
        first = phase_values(row, left, program, chosen, path)
        assert all(stats[k] == v for k,v in first.items())
        second = phase_values(row, left, program, chosen, revised)
        assert second["work"] <= first["work"] and second["flips"] <= first["flips"]
        assert second["size"] <= first["size"]
        delta = first["work"]-second["work"]+16*(first["flips"]-second["flips"])
        changes = Counter(cases=1, m=m, selected=int(bool(chosen)), changes=int(delta>0),
                          base=trials[0][0]["work"], stages=first["stages"],
                          drop=first["stages"]-second["stages"],
                          before=first["flips"], merged=flips(merged), quick=flips(quick),
                          after=second["flips"],
                          save=delta, space=first["size"]-second["size"],
                          gain=trials[0][0]["work"]-first["work"]-16*first["flips"])
        totals["all"].update(changes)
        totals[row["band"]].update(changes)
        if verbose:
            print(row["source"], dict(changes))
    for band,c in totals.items():
        print("phase", band, dict(c))


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check", action="store_true")
    cli.add_argument("--fixtures", action="store_true")
    cli.add_argument("--verbose", action="store_true")
    cli.add_argument("--recorded", action="store_true")
    cli.add_argument("--phases", action="store_true")
    args = cli.parse_args()
    if args.check or not (args.fixtures or args.recorded or args.phases):
        check()
        checked_graphs()
        subset_audit()
        group_counterexample()
        reversal_audit()
    if args.fixtures:
        fixtures(args.verbose)
    if args.recorded:
        recorded()
    if args.phases:
        phase_fixtures(args.verbose)
        close_case_floor()
