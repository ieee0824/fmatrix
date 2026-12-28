"""2 KiB in-place sums. Replay and count, without timers or a solver."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from hashlib import sha256
from heapq import heappop, heappush
from itertools import combinations
from random import Random

from pair_ceiling import bits, cases, decode
from pairs512_review import p4
from reclaim_limit import row_masks


def prefix(occ, edges):
    """Keep the source order until blocked. Price the first missing slot."""
    left = occ.copy()
    free = 255-sum(bool(x) for x in occ)
    for j, (u, v) in enumerate(edges):
        both = left[u]&left[v]
        assert both.bit_count()>=11
        dies = (both==left[u])+(both==left[v])
        if not free and not dies:
            return edges[:j], both.bit_count()
        left[u] ^= both
        left[v] ^= both
        free += dies-1
    return edges, 0


def skip(occ, edges):
    """Keep the original order. Consider each pair exactly once."""
    left = occ.copy()
    free = 255-sum(bool(x) for x in occ)
    taken = []
    for u, v in edges:
        both = left[u]&left[v]
        dies = (both==left[u])+(both==left[v])
        if both.bit_count()<11 or (not free and not dies):
            continue
        taken.append((u, v))
        left[u] ^= both
        left[v] ^= both
        free += dies-1
    return taken


def initial_extra(occ, edges):
    """All initial inclusions with >=11 hits, outside the supplied graph.

    A four-row sample only rejects pairs. A full check certifies every survivor.
    """
    f = [x.bit_count() for x in occ]
    known = set(edges)
    added = []
    probes = 0
    for u, mask in enumerate(occ):
        if f[u]<11:
            continue
        rest = mask
        for _ in range(4):
            rest &= rest-1
        sample = mask^rest
        for v, other in enumerate(occ):
            if (f[u], u)>=(f[v], v) or other&sample!=sample:
                continue
            pair = (min(u, v), max(u, v))
            if pair in known:
                continue
            probes += 1
            if mask&other==mask:
                added.append(pair)
    return added, probes


def greedy(occ, edges, price, seed=()):
    """Rank by live counts. None means all old pairs. IDs here are zero-based."""
    rows = occ.copy()
    result = list(seed)
    for u, v in seed:
        both = rows[u]&rows[v]
        assert both.bit_count()>=11
        rows[u] ^= both
        rows[v] ^= both
    f = [x.bit_count() for x in rows]
    free = 255-sum(bool(x) for x in rows)-len(seed)
    assert free>=0
    adj = [set() for _ in rows]
    queues = [[], []]  # costs one slot, or recovers at least one operand
    version = [0]*len(rows)
    probes = 0

    def refresh(u, v):
        nonlocal probes
        if v<u:
            u, v = v, u
        if min(f[u], f[v])>=11:
            probes += 1
            q = (rows[u]&rows[v]).bit_count()
            if q>=11:
                d = (q==f[u])+(q==f[v])
                key = (-q-price*d, min(f[u], f[v]), max(f[u], f[v]), u, v,
                       version[u], version[v])
                heappush(queues[int(d>0)], key)
                adj[u].add(v)
                adj[v].add(u)
                return
        adj[u].discard(v)
        adj[v].discard(u)

    if edges is None:
        edges = combinations((i for i, q in enumerate(f) if q>=11), 2)
    for u, v in edges:
        refresh(u, v)
    while True:
        heads = []
        for j, queue in enumerate(queues):
            if j==0 and not free:
                continue
            while queue:
                _, _, _, u, v, a, b = queue[0]
                if version[u]==a and version[v]==b:
                    heads.append((queue[0], j))
                    break
                heappop(queue)
        if not heads:
            return result, probes
        _, j = min(heads)
        _, _, _, u, v, _, _ = heappop(queues[j])
        both = rows[u]&rows[v]
        q = both.bit_count()
        assert q>=11
        free += (q==f[u])+(q==f[v])-1
        assert free>=0
        result.append((u, v))
        for i in (u, v):
            version[i] += 1
            f[i] -= q
            rows[i] ^= both
        adj[u].remove(v)
        adj[v].remove(u)
        for i in (u, v):
            for j in list(adj[i]):
                refresh(i, j)


def pack(occ, program, m):
    """Dedicate each new physical slot once. Reads precede the store."""
    history = occ.copy()
    free = {i for i, x in enumerate(occ) if not x}
    triples = bytearray()
    gain = 0
    outputs = set()
    for u, v in program:
        assert 0<=u<v<len(occ) and not {u, v}&outputs
        hit = history[u]&history[v]
        assert hit.bit_count()>=11
        gain += hit.bit_count()
        history[u] ^= hit
        history[v] ^= hit
        free.update(x for x in (u, v) if not history[x])
        z = min(free)
        free.remove(z)
        assert not history[z] and z not in outputs
        outputs.add(z)
        history[z] = hit
        triples.extend((u+1, v+1, z+1))
    assert len(triples)<=3*254
    # Independently decode bytes. Expand each resulting slot to old IDs.
    cells = list(range(len(occ)))
    selectors = occ.copy()
    for i in range(0, len(triples), 3):
        u, v, z = (x-1 for x in triples[i:i+3])
        assert cells[u]==u and cells[v]==v and cells[z]==z
        hit = selectors[u]&selectors[v]
        selectors[u] &= ~hit
        selectors[v] &= ~hit
        assert not selectors[z]
        selectors[z] = hit
        cells[z] = (u, v)
    rebuilt = [0]*len(occ)
    for cell, rows in zip(cells, selectors):
        for u in (cell if isinstance(cell, tuple) else (cell,)):
            assert not rebuilt[u]&rows
            rebuilt[u] |= rows
    assert rebuilt==occ and history==selectors
    widths = bytearray(m)
    for t, rows in row_masks(selectors, (1<<m)-1).items():
        for i in bits(rows):
            widths[i] = t
    assert sum(widths)+gain==sum(x.bit_count() for x in occ)
    scan, body = p4(widths)
    n = len(program)
    setup = 13+35*(n//4)+(0, 12, 21, 29)[n%4] if n else 0
    header = (18+2*(len(occ)-128)+len(triples)+3)&~3
    one, two = widths.count(1), widths.count(2)
    return Counter(n=n, gain=gain, scan=scan, setup=setup, work=scan+setup,
                   left=header+body, body=body, top_work=scan+setup-one-2*two,
                   top_left=header+body+2*one+two), bytes(triples)


def slow(occ, edges=None, price=0, slots=None, cap=256):
    """Direct rescoring. With slots=None this is unconstrained lexicographic order."""
    left = occ.copy()
    if edges is None:
        edges = list(combinations(range(len(occ)), 2))
    free = slots-sum(bool(x) for x in occ) if slots else None
    taken = []
    while len(taken)<cap:
        best = None
        for u, v in edges:
            both = left[u]&left[v]
            q = both.bit_count()
            if q<11:
                continue
            d = (both==left[u])+(both==left[v])
            if free==0 and not d:
                continue
            a, b = sorted((left[u].bit_count(), left[v].bit_count())) if slots else (0, 0)
            key = (-q-price*d, a, b, u, v)
            if best is None or key<best:
                best = key
        if best is None:
            break
        u, v = best[-2:]
        both = left[u]&left[v]
        left[u] ^= both
        left[v] ^= both
        if slots:
            free += (not left[u])+(not left[v])-1
        taken.append((u, v))
    return taken, left


def counterexample():
    """Actual 128-column lift of the 4-label, 5-slot counterexample."""
    primary = [1, 3, 5, 6, 14, 15]  # a ab ac bc bcd abcd
    masks = primary*11 + [1<<i for i in range(4, 128)]
    pairs = [(1<<(4+j))|(1<<(4+(j+1)%124)) for j in range(124)]
    masks += (pairs+[(1<<4)|(1<<6), (1<<9)|(1<<11)|(1<<13)])*44
    occ = [sum(1<<i for i, row in enumerate(masks) if row>>u&1) for u in range(128)]
    assert all(2*x.bit_count()<len(masks) for x in occ)
    # Every dummy pair is unique to a 44-row pattern. A triple needs two sums.
    # Build one valid maximum-frequency sequence without rescanning every step.
    for u, v in ([(4+j, 4+(j+1)%124) for j in range(124)]+[(4, 6), (9, 11), (13, 253)]):
        hit = occ[u]&occ[v]
        assert hit.bit_count()==44
        occ[u] ^= hit
        occ[v] ^= hit
        occ.append(hit)
    assert len(occ)==255 and sum(bool(x) for x in occ)==254
    all_old, _ = slow(occ)
    seed, price = prefix(occ, all_old)
    plan, _ = greedy(occ, None, price)
    assert all_old==[(1, 2), (0, 1), (0, 2), (0, 3)]
    assert price==11 and plan==[(1, 3), (0, 2)]
    assert [pack(occ, p, len(masks))[0]["gain"] for p in (seed, plan)]==[55, 44]
    print("counterexample", len(masks), "rows, prefix saves 55, priced saves 44")


def checks():
    rng = Random(9137)
    for _ in range(100):
        n = rng.randint(4, 10)
        m = rng.randint(25, 100)
        occ = [rng.getrandbits(m) for _ in range(n)]
        # Distinct one-row labels fill otherwise empty slots and never co-occur.
        occ += [1<<(m+i) for i in range(255-n-rng.randrange(4))]
        edges = list(combinations(range(n), 2))
        fixed = rng.sample(edges, rng.randint(0, len(edges)))
        # Only the first n can have >=11 hits.
        add, _ = initial_extra(occ, fixed)
        direct = {e for e in edges if (both:=occ[e[0]]&occ[e[1]]).bit_count()>=11
                  and both in (occ[e[0]], occ[e[1]])}
        assert set(add)==direct-set(fixed)
        for candidates in (fixed, edges):
            price = rng.randrange(60)
            result, _ = greedy(occ, candidates, price)
            assert result==slow(occ, candidates, price, slots=255)[0]
    print("checked 200 candidate schedules by complete rescoring")
    counterexample()


def fixtures(verbose=False):
    names = ("base", "skip", "tail", "narrow", "price", "initial0", "initial", "all", "wide")
    totals = defaultdict(Counter)
    bands = defaultdict(Counter)
    digests = {name:sha256() for name in names}
    extra_stats = Counter()
    if verbose:
        print("name p initial_new", *names, "guarded (gain/work vs base)")
    for row, label in cases():
        occ, edges, _, _, _ = decode(row, label)
        m = int(row["m"])
        seed, price = prefix(occ, edges)
        todo = {"base": (seed, 0)}
        added = []
        if price:
            added, checks_n = initial_extra(occ, edges)
            extra_stats.update(blocked=1, added=len(added), checks=checks_n)
            todo.update(skip=(skip(occ, edges), len(edges)), tail=greedy(occ, edges, 0, seed),
                        narrow=greedy(occ, edges, 0),
                        price=greedy(occ, edges, price),
                        initial0=greedy(occ, edges+added, 0),
                        initial=greedy(occ, edges+added, price),
                        all=greedy(occ, None, 0),
                        wide=greedy(occ, None, price))
            extra_stats.update(changed=int(todo["narrow"][0]!=todo["price"][0]))
        specs = {}
        cache = {}
        for name in names:
            prog, probes = todo.get(name, (seed, 0))
            key = tuple(prog)
            if key not in cache:
                cache[key] = pack(occ, prog, m)
            stats, triples = cache[key]
            digests[name].update(triples)
            result = stats.copy()
            result.update(probes=probes, outside=len(set(prog)-set(edges)))
            specs[name] = result
        base = specs["base"]
        specs["guarded"] = min((specs[k] for k in ("base", "price", "initial", "wide")),
                               key=lambda r:(r["work"], r["left"]))
        band = row["band"]
        if band.startswith("piece"):
            band = "pieces"
        elif band not in ("public", "columns"):
            band = "other"
        for name, result in specs.items():
            delta = base["work"]-result["work"]
            result = result.copy()
            result.update(cases=1, wins=int(delta>0), losses=int(delta<0), difference=delta)
            if name=="guarded":
                result["probes"] = sum(specs[k]["probes"] for k in ("price", "initial", "wide"))
            totals[name].update(result)
            bands[band, name].update(result)
        if verbose:
            print(row["source"], price, len(added),
                  *(f'{z["gain"]-base["gain"]}/{base["work"]-z["work"]}' for z in specs.values()))
    for name in totals:
        print(name, dict(totals[name]))
    print("initial", dict(extra_stats))
    for band in ("public", "columns", "pieces", "other"):
        for name in ("base", "price", "initial", "wide", "guarded"):
            r = bands[band, name]
            print(band, name, r["cases"], r["n"], r["gain"], r["work"], r["left"],
                  r["difference"], r["wins"], r["losses"])
    for name in ("base", "initial", "wide"):
        print("program SHA256", name, digests[name].hexdigest())
    assert digests["base"].hexdigest()=="48a438a13582ee2b4e921214d84c09b38d61cdde7042673cef87175fe25b4861"
    assert [totals[n]["gain"] for n in totals]==[
        122075, 123178, 123311, 123863, 123863, 124747, 125007, 124928, 125652, 125655]
    assert (totals["base"]["work"], totals["guarded"]["work"])==(12312998, 12298161)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures", action="store_true", help="inspect 42 saved inputs")
    parser.add_argument("--verbose", action="store_true", help="show per-input deltas")
    args = parser.parse_args()
    checks()
    if args.fixtures:
        fixtures(args.verbose)
