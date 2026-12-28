"""Exact tails of a ternary signed CSE trace at a full, non-releasable table.

Unit multiplicities only. This does not search the prefix or change its rows.
Optional --fixtures uses only trit_pilot's 26 development inputs.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict, deque
from dataclasses import dataclass
from functools import lru_cache
from itertools import combinations, combinations_with_replacement, product

from trit_joint_pipe import update_cost
from trit_pilot import cases, require


def flip(v, height):
    return (v >> height) | ((v & ((1 << height)-1)) << height)


def rank2(columns, height):
    """Rank over F2 is sufficient, not necessary, for rational independence."""
    pivots = {}
    mask = (1 << height)-1
    for col in columns:
        x = (col | (col >> height)) & mask
        while x:
            p = x.bit_length()
            if p not in pivots:
                pivots[p] = x
                break
            x ^= pivots[p]
    return len(pivots)


@dataclass(frozen=True)
class Arc:
    x: int       # exhausted input, also destination of the new signed sum
    y: int       # surviving input, loses rows
    minus: bool
    rows: int    # upper bound on the removed rows in y's own signs


def closure(columns, height):
    """Overapproximate moves up to and including the first release.

    Return None if the proof cannot rule out a release. A failed test is
    not a certificate that a release is attainable.
    """
    n = len(columns)
    require(all(v and not ((v >> height) & v) and v.bit_length() <= 2*height
                for v in columns), "need nonempty signed columns of multiplicity one")
    inv = tuple(flip(v, height) for v in columns)
    mandatory = list(columns)
    pending = deque(range(n))
    dirty = set(pending)
    allowed = {}
    independent = None
    while pending:
        i = pending.popleft()
        dirty.remove(i)
        must = mandatory[i]
        for minus, possible in enumerate((columns, inv)):
            for j, y in enumerate(possible):
                if i == j or must & y != must or (i, j, minus) in allowed:
                    continue
                overlap = columns[i] & y
                if not overlap:
                    continue
                if (j, i, minus) in allowed:
                    if independent is None:
                        independent = rank2(columns, height) == n
                    if not independent:
                        return None
                rows = flip(overlap, height) if minus else overlap
                allowed[i, j, minus] = Arc(i, j, bool(minus), rows)
                if mandatory[j] & rows:
                    mandatory[j] &= ~rows
                    if j not in dirty:
                        pending.append(j)
                        dirty.add(j)
    return tuple(allowed.values())


def profiles(columns, height, budget=3072):
    """More expensive release certificate using possible column values and ancestry."""
    starts = list(enumerate(columns))
    ids = {p:i for i,p in enumerate(starts)}
    parent = [set() for _ in starts]
    events = defaultdict(int)
    for a, (i, x) in enumerate(starts):
        if len(starts) > budget:
            return None
        inv = flip(x, height)
        for b in range(a):
            j, y = starts[b]
            if i == j:
                continue
            for minus, sx in enumerate((x, inv)):
                if sx == y:
                    continue
                if sx & y == sx:
                    entry = (j, y ^ sx)
                    events[i, j, bool(minus)] |= sx
                elif sx & y == y:
                    cut = flip(y, height) if minus else y
                    entry = (i, x ^ cut)
                    events[j, i, bool(minus)] |= cut
                else:
                    continue
                if entry not in ids:
                    ids[entry] = len(starts)
                    starts.append(entry)
                    parent.append(set())
                parent[ids[entry]].update((a,b))
    same = defaultdict(list)
    for j, (_, v) in enumerate(starts):
        same[min(v, flip(v, height))].append(j)
    pairs = Counter()
    for options in same.values():
        for x,y in combinations(options, 2):
            anc = {x,y}
            todo = list(anc)
            while todo:
                prev = parent[todo.pop()]
                todo.extend(prev-anc)
                anc.update(prev)
            roots = tuple(columns[p] for p in anc if p < len(columns))
            if rank2(roots, height) < len(roots):
                return None
            pairs[len(roots)] += 1
    moves = tuple(Arc(i,j,s,r) for (i,j,s),r in events.items())
    return moves, len(starts), dict(pairs)


def relevant(arcs):
    """Keep all ancestors able to change a source of a potentially paying move."""
    parents = defaultdict(list)
    for e in arcs:
        parents[e.y].append(e)
    keep = {e for e in arcs if e.rows.bit_count() >= 3}
    todo = list(keep)
    while todo:
        e = todo.pop()
        for a in parents[e.x]:
            if a not in keep:
                keep.add(a)
                todo.append(a)
    return tuple(e for e in arcs if e in keep)




def components(arcs):
    """Independent sets of instructions, including disjoint writes to one y."""
    adj = [set() for _ in arcs]
    for i, j in combinations(range(len(arcs)), 2):
        a, b = arcs[i], arcs[j]
        if (a.x == b.y or a.y == b.x or
                (a.y == b.y and (a.x == b.x or a.rows & b.rows))):
            adj[i].add(j)
            adj[j].add(i)
    seen = set()
    for i in range(len(arcs)):
        if i in seen:
            continue
        todo = [i]
        seen.add(i)
        comp = []
        while todo:
            v = todo.pop()
            comp.append(arcs[v])
            todo.extend(adj[v]-seen)
            seen.update(adj[v])
        yield tuple(comp)


def saving(hits, count, before, dual):
    return 4*hits - (update_cost(before+count, dual)-update_cost(before, dual))


def upper(columns, arcs, before, dual):
    """Clip each target's largest weight sequence by the total removable rows."""
    incoming = defaultdict(list)
    for e in arcs:
        if e.rows.bit_count() >= 3:
            incoming[e.y].append(e.rows)
    values = []
    for j, sets in incoming.items():
        union = 0
        for rows in sets:
            union |= rows
        remaining = min(columns[j].bit_count()-1, union.bit_count())
        for size in sorted((x.bit_count() for x in sets), reverse=True):
            w = min(remaining, size)
            if w <= 2:
                break
            remaining -= w
            values.append(w)
    best = hits = 0
    for d, w in enumerate(sorted(values, reverse=True), 1):
        hits += w
        best = max(best, saving(hits, d, before, dual))
    return best


def legal_greedy(columns, height, arcs, before, dual, cap):
    """Prefer maximum legal hits, even when a higher-scoring move needs a hole."""
    cur = list(columns)
    path = []
    hits = 0
    best = (0, 0, ())
    while before+len(path) < cap:
        chosen = None
        for e in arcs:
            x = cur[e.x]
            if x.bit_count() < 3:
                continue
            u = flip(x,height) if e.minus else x
            if u & cur[e.y] != u:
                continue
            key = (-u.bit_count(), e.x, e.y, e.minus, u)
            if chosen is None or key < chosen:
                chosen = key
        if chosen is None:
            break
        neg, x, y, minus, cut = chosen
        cur[y] ^= cut
        require(cur[y], "greedy release")
        hits -= neg
        path.append((x, y, minus, x, -neg))
        best = max(best, (saving(hits,len(path),before,dual), hits, tuple(path)))
    return best


class Limit(Exception):
    pass


def join(a, b):
    """Best hit count for every combined length. Costs are charged only at the end."""
    new = {}
    for d, (s, path) in a.items():
        for k, (t, tail) in b.items():
            if d+k not in new or s+t > new[d+k][0]:
                new[d+k] = s+t, path+tail
    return new


def component_dp(columns, height, arcs, budget, minimum=1):
    """Enumerate inner moves only. Pack moves into terminal columns afterwards."""
    sources = sorted({e.x for e in arcs})
    index = {x:i for i, x in enumerate(sources)}
    inner = tuple(e for e in arcs if e.y in index)
    outer = tuple(e for e in arcs if e.y not in index)
    calls = 0

    def charged():
        nonlocal calls
        calls += 1
        if calls > budget:
            raise Limit

    def command(e):
        return e.x, e.y, e.minus, e.x, e.rows.bit_count()

    def include(best, e, tail):
        f = e.rows.bit_count()
        for d, (h, path) in tail.items():
            if d+1 not in best or f+h > best[d+1][0]:
                best[d+1] = f+h, (command(e),)+path

    @lru_cache(maxsize=None)
    def pack(choices):
        """All nonconflicting subsets at one terminal, best reward by size."""
        charged()
        if not choices:
            return {0:(0, ())}
        e = choices[0]
        rest = choices[1:]
        best = dict(pack(rest))
        include(best, e, pack(tuple(b for b in rest if not e.rows & b.rows)))
        return best

    def signed(state, e):
        x = state[index[e.x]]
        return flip(x, height) if e.minus else x

    def extend(state, choices):
        mask = set(choices)
        for e in outer:
            v = signed(state, e)
            if v & columns[e.y] == v and v.bit_count() >= minimum:
                mask.add(Arc(e.x, e.y, e.minus, v))
        return tuple(sorted(mask, key=lambda a: (a.y, a.x, a.minus, a.rows)))

    @lru_cache(maxsize=None)
    def visit(state, choices):
        charged()
        by_target = defaultdict(list)
        for e in choices:
            by_target[e.y].append(e)
        best = {0:(0, ())}
        for opts in by_target.values():
            best = join(best, pack(tuple(opts)))
        for e in inner:
            v = signed(state, e)
            j = index[e.y]
            if v & state[j] != v or v.bit_count() < minimum:
                continue
            require(v != state[j], "unexpected release")
            after = state[:j] + (state[j] ^ v,) + state[j+1:]
            include(best, Arc(e.x, e.y, e.minus, v), visit(after, extend(after, choices)))
        return best

    def restore(path):
        # A surviving source shrinks strictly on any change. Its size
        # therefore uniquely identifies its profile along this path.
        count = {x:columns[x].bit_count() for x in sources}
        ends = defaultdict(list)
        body = []
        for op in path:
            x, y, _, _, f = op
            if y in index:
                body.append(op)
            else:
                ends[x, f].append(op)
        out = []
        for x in sources:
            out.extend(ends.pop((x, count[x]), ()))
        for op in body:
            out.append(op)
            y = op[1]
            count[y] -= op[-1]
            out.extend(ends.pop((y, count[y]), ()))
        require(not ends, "terminal profile missing")
        return tuple(out)

    try:
        start = tuple(columns[i] for i in sources)
        result = visit(start, extend(start, ()))
        return {d:(h, restore(p)) for d, (h, p) in result.items()}, calls
    finally:
        visit.cache_clear()
        pack.cache_clear()


def optimize(columns, height, before, dual=False, budget=12000, minimum=1, cap=640):
    """Only for a saturated table. Expose the reason for refusing a certificate."""
    require(len(columns) >= 1 and all(columns), "full table")
    require(0 <= before <= cap and minimum in (1, 3), "search restrictions")
    arcs = closure(columns, height)
    rooms, pairs = 0, {}
    if arcs is None:
        proof = first_release(columns, height)
        if proof:
            return dict(status="release")
        exact = profiles(columns, height)
        if not exact:
            return dict(status="unresolved")
        arcs, rooms, pairs = exact
    active = relevant(tuple(e for e in arcs if e.rows.bit_count() >= minimum))
    bound = upper(columns, active, before, dual)
    stats = dict(allowed=len(arcs), relevant=len(active), upper=bound, states=0, pieces=0,
                 largest=0, initial=0, profiles=rooms, pairs=pairs)
    greedy = legal_greedy(columns, height, active, before, dual, cap) if bound else (0,0,())
    stats["greedy"] = greedy[0]

    def limited():
        value, hits, path = greedy
        require(0 <= value <= bound, "fallback upper bound")
        return dict(status="limited", gain=value, hits=hits, path=path, **stats)

    for e in arcs:
        if columns[e.x].bit_count() == e.rows.bit_count():
            stats["initial"] += 1
    if len(active) > 512 and bound > 0:
        return limited()
    frontier = {0:(0, ())}
    if bound:
        for part in components(active):
            stats["pieces"] += 1
            stats["largest"] = max(stats["largest"], len(part))
            if len(part) > 80:
                return limited()
            try:
                result, states = component_dp(columns, height, part, budget-stats["states"], minimum)
            except (Limit, RecursionError):
                stats["states"] = budget
                return limited()
            stats["states"] += states
            frontier = join(frontier, result)
    value, hits, path = max((saving(h, n, before, dual), h, seq)
                            for n, (h, seq) in frontier.items() if n+before <= cap)
    require(0 <= stats["greedy"] <= value <= bound, "invalid upper bound")
    return dict(status="exact", gain=value, hits=hits, path=path, **stats)


def apply(columns, height, path):
    """Replay the physical profile updates, checking support and orientation."""
    cur = list(columns)
    for i, j, minus, dest, expected in path:
        x, y = cur[i], cur[j]
        hit = x & (flip(y, height) if minus else y)
        require(hit.bit_count() == expected > 0, "wrong number of matches")
        cur[i] ^= hit
        cur[j] ^= flip(hit, height) if minus else hit
        if dest == len(cur):
            cur.append(0)
        require(cur[dest] == 0, "overwriting a live slot")
        cur[dest] = hit
    return tuple(cur)


def twins(columns, height, before, dual, cap=640):
    """Optimal equal-profile merges plus at most one final distinct-profile step."""
    representatives = {}
    repeats = []
    for j, v in enumerate(columns):
        key = min(v, flip(v, height))
        i = representatives.setdefault(key, j)
        if i != j:
            repeats.append((i, j, v != columns[i], i, v.bit_count()))
    repeats.sort(key=lambda a: -a[-1])
    held = free = None
    for i, j in combinations(representatives.values(), 2):
        for minus, signed in enumerate((columns[j], flip(columns[j], height))):
            h = (columns[i] & signed).bit_count()
            if h < 3:
                continue
            if not free or h > free[-1]:
                free = (i, j, bool(minus), None, h)
            if h == min(columns[i].bit_count(), signed.bit_count()) and (
                    not held or h > held[-1]):
                target = i if h == columns[i].bit_count() else j
                held = (i, j, bool(minus), target, h)
    best = (0, 0, ())
    hits = 0
    for k in range(min(cap-before, len(repeats))+1):
        if k:
            hits += repeats[k-1][-1]
        path = tuple(repeats[:k])
        best = max(best, (saving(hits, k, before, dual), hits, path))
        end = free if k else held
        if end and k+before < cap:
            if k:
                end = (*end[:3], repeats[0][1], end[-1])
            h = hits+end[-1]
            best = max(best, (saving(h, k+1, before, dual), h, path+(end,)))
    return best, len(repeats)


def first_release(columns, height):
    """A sufficient witness in one or two steps. Longer paths are not ruled out."""
    found = {}
    for j, v in enumerate(columns):
        key = min(v, flip(v, height))
        if key in found:
            i = found[key]
            return ((i, j, columns[i] != v, i, v.bit_count()),)
        found[key] = j
    for i, x in enumerate(columns):
        for j, y in enumerate(columns):
            if i == j:
                continue
            for minus, z in enumerate((x, flip(x,height))):
                if z & y == z:
                    rem = y ^ z
                    k = found.get(min(rem, flip(rem,height)))
                    if k is not None:
                        return ((i, j, bool(minus), i, x.bit_count()),
                                (k, j, columns[k] != rem, k, rem.bit_count()))
    return ()


def brute(matrix, weights):
    """Independent scalar search up to first release. No pruning or bitsets."""
    @lru_cache(maxsize=None)
    def walk(cur):
        best = {0:0}
        for x, a in enumerate(cur):
            for y, b in enumerate(cur):
                if x == y:
                    continue
                for sign in (1, -1):
                    if not all(not p or p == sign*q for p, q in zip(a, b)):
                        continue
                    nxt = tuple(q-sign*p for p, q in zip(a, b))
                    if not any(nxt):
                        return None
                    later = walk(cur[:y]+(nxt,)+cur[y+1:])
                    if later is None:
                        return None
                    hits = sum(w for p, w in zip(a, weights) if p)
                    for n, h in later.items():
                        best[n+1] = max(best.get(n+1, 0), h+hits)
        return best
    return walk(matrix)


def brute_twins(mat, weights, cap, before, dual):
    """Scalar enumeration of equal merges followed by one arbitrary move."""
    @lru_cache(maxsize=None)
    def walk(cur):
        n = before + len(mat) - len(cur)
        if n == cap:
            return 0
        best = 0
        for i,j in combinations(range(len(cur)),2):
            a,b = cur[i],cur[j]
            for sign in (1,-1):
                pairs = tuple(p and p == sign*q for p,q in zip(a,b))
                eq = all(p == sign*q for p,q in zip(a,b))
                if n == before and not (all(not p or hit for p,hit in zip(a,pairs))
                                        or all(not q or hit for q,hit in zip(b,pairs))):
                    continue
                h = sum(w for w,ok in zip(weights,pairs) if ok)
                if not h:
                    continue
                later = walk(cur[:j]+cur[j+1:]) if eq else 0
                best = max(best, saving(h,1,n,dual)+later)
        return best
    return walk(mat)


def small():
    """All profiles up to column signs and permutations, plus price examples."""
    for k, weights in ((3,(1,2,4,8)), (4,(1,2,4))):
        profiles = tuple(v for v in product((-1,0,1), repeat=len(weights))
                         if next((x for x in v if x), 0) == 1)
        m = sum(weights)
        enc = {}
        for v in profiles:
            mask = 0
            for i, (a, f) in enumerate(zip(v, weights)):
                if a:
                    mask |= ((1 << f)-1) << (sum(weights[:i])+(a < 0)*m)
            enc[v] = mask
        counts = Counter()
        for i, mat in enumerate(combinations_with_replacement(profiles, k)):
            cols = tuple(enc[x] for x in mat)
            dual = bool((i//4) & 1)
            before = (0,1,7,8)[i%4]
            cap = before+2 if i%5 == 0 else 640
            oracle = brute(mat, weights)
            ans = optimize(cols, m, before, dual, cap=cap)
            if ans["status"] in ("unresolved", "release"):
                require(ans["status"] != "release" or oracle is None, "witness validity")
                (gain, _, path), _ = twins(cols, m, before, dual, cap)
                require(gain == brute_twins(mat, weights, cap, before, dual), "twin optimum")
                apply(cols, m, path)
                counts["release" if oracle is None else "undecided"] += 1
                counts["witness"] += ans["status"] == "release"
                continue
            require(ans["status"] == "exact" and oracle is not None, "release test")
            def fee(t):
                return (10+dual+11*t+2*((t+7)//8)) if t else 0
            best = max(4*h+fee(before)-fee(before+n)
                       for n, h in oracle.items() if n+before <= cap)
            require(best == ans["gain"], "exhaustive price")
            end = apply(cols, m, ans["path"])
            require(sum(c.bit_count() for c in end)+ans["hits"] ==
                    sum(c.bit_count() for c in cols), "exhaustive replay")
            counts["exact"] += 1
            counts["improved"] += best > 0
            counts["dependent_mod_2"] += rank2(cols,m) < k
        print("small", k, weights, dict(counts))

    # AB eight times, AC once, B once. C+A costing one hit unlocks A+B.
    cols = (511, 767, 256)
    for dual in (False, True):
        fit = optimize(cols, 10, 0, dual)
        require(fit["gain"] == 2-dual and [a[-1] for a in fit["path"]] == [1,8] and
                optimize(cols,10,0,dual,minimum=3)["gain"] == 0, "unprofitable ancestor")
    # Same supports, different signs. Rank over F2 alone misses this case.
    require(rank2((3,9),2) == 1 and not closure((3,9),2), "mixed signs")
    # CD coincide; the first command frees one slot for a non-contained AB.
    cols = (511, 767, 1024, 1024)
    require(closure(cols,11) is None and
            apply(cols,11,((2,3,False,2,1),(0,1,False,3,8))) ==
            (256,512,1024,255), "first release")
    # The next two independent triples pay 11+13 or 13+11.
    cols = (7,15,112,240)
    require(optimize(cols,8,7)["gain"] == 1 and optimize(cols,8,8)["gain"] == 0,
            "batch boundary")
    print("examples ok")


def fixtures():
    """Check the 26 development cases, with no new source or held-out rows."""
    from trit_joint_basis import discover, prefix, prepare, residual, run_plan

    seqs = (("pdual2",128,True), ("plain2",256,False),
            ("pdual4",256,True), ("plain4",512,False))
    stats = defaultdict(Counter)
    count = 0
    for c in cases():
        count += 1
        r = residual(c, tuple(((i,), 0) for i in range(c.m)))
        trace = discover(r, False)
        target = None
        for name, cap, dual in seqs:
            st = stats[name]
            pref = prefix(trace, cap, dual)
            d = len(pref)
            cols = apply(r.columns, c.m, pref)
            t = sum(v.bit_count() for v in cols)
            z = sum(not any(x) for x in c.rows)
            right = (616 if dual else 315) + update_cost(d, dual)
            scan = 4+4*t+(11*c.m-z if dual else 15*c.m)
            left = 4*d+2*t+(2-int(dual))*c.m
            st.update(original=right+scan, left=left, right=right, scan=scan, terms=t)
            if len(cols) < cap or not all(cols):
                st["vacancy"] += 1
                continue
            require(len(cols) == cap, "capacity")
            independent = rank2(cols,c.m) == cap
            st["rank"] += independent
            ans = optimize(cols, c.m, d, dual)
            st[ans["status"]] += 1
            if ans.get("profiles"):
                print(name, c.name, "profiles", ans["profiles"], "pairs", ans["pairs"])
            if ans["status"] in ("release", "unresolved"):
                witness = first_release(cols,c.m)
                if witness:
                    require(not all(apply(cols,c.m,witness)), "release witness")
                st["witness"+str(len(witness))] += 1
                (gain, hits, path), ndup = twins(cols,c.m,d,dual)
                print(name, c.name, ans["status"], "steps", len(witness),
                      "twins", ndup, "gain", gain, "extra", len(path), "hits", hits)
                if gain:
                    apply(cols, c.m, path)
                    if target is None:
                        target = prepare(c)
                    alt = run_plan(c, target, r, pref+path, compact=False, route=False, dual=dual)
                    require(alt["total"] == right+scan-gain and alt["terms"] == t-hits and
                            alt["table"] == cap*8*(1+dual) and
                            alt["left"] == left+4*len(path)-2*hits, "twin result")
                    st.update(twin_gain=gain, twin_hits=hits, twin_extra=len(path),
                              twin_improved=1, twin_verified=c.m)
                continue
            st["allowed"] += ans["allowed"]
            st["relevant"] += ans["relevant"]
            st["states"] += ans["states"]
            st["initial"] += ans["initial"]
            st["greedy"] += ans["greedy"]
            if ans["upper"] == 0:
                st["bounded"] += 1
                continue
            st["bound"] += ans["upper"]
            path, gain, hits = ans["path"], ans["gain"], ans["hits"]
            if ans["status"] == "limited":
                st["fallback"] += gain
                min3 = 0
            else:
                alt = optimize(cols, c.m, d, dual, minimum=3)
                require(alt["status"] == "exact" and gain >= alt["gain"], "threshold")
                min3 = alt["gain"]
            if gain <= 0:
                continue
            print(name, c.name, ans["status"], "prefix", d, "states", ans["states"],
                  "greedy", ans["greedy"],
                  "upper", ans["upper"], "gain", gain,
                  "min3", min3 if ans["status"] == "exact" else "?",
                  "extra", len(path), "hits", hits, "f<3", sum(a[-1]<3 for a in path))
            require(all(apply(cols,c.m,path)), "released a slot")
            if target is None:
                target = prepare(c)
            new = run_plan(c, target, r, pref+path, compact=False, route=False, dual=dual)
            require(new["total"] == right+scan-gain and new["terms"] == t-hits and
                    new["table"] == cap*8*(1+dual) and
                    new["left"] == left+4*len(path)-2*hits, "wire, price or table")
            st.update(gain=gain, min3=min3, extra=len(path), hits=hits,
                      improved=1, extra_right=new["right"]-right, verified=c.m)
    require(count == 26, "development panels")
    for name, total in (("pdual2",8566730),("plain2",4185040),
                        ("pdual4",4053098),("plain4",3151988)):
        st = stats[name]
        require(st["original"] == total and st["gain"] == 4*st["hits"]-st["extra_right"],
                "R16 pricing")
        st["final"] = total-st["gain"]-st["twin_gain"]
        st["final_left"] = st["left"]+4*(st["extra"]+st["twin_extra"])-2*(st["hits"]+st["twin_hits"])
        print(name, dict(st))


if __name__ == "__main__":
    opts = ArgumentParser(description=__doc__)
    opts.add_argument("--fixtures", action="store_true")
    args = opts.parse_args()
    small()
    if args.fixtures:
        fixtures()
