"""Change the order of old-old sums, keeping their per-row assignments."""
from argparse import ArgumentParser
from collections import Counter, defaultdict, deque
from dataclasses import replace
from itertools import combinations, permutations
from random import Random

from emit_fixed import cases, assignment, profile, solve, verify


def bits(x):
    while x:
        lo = x&-x
        yield lo.bit_length()-1
        x ^= lo


class Job:
    """Zero-based internal edge IDs, old labels 0..254, outputs 255+j."""
    def __init__(self, masks, edges, m):
        self.m = m
        self.edges = tuple(edges)
        self.occ = tuple(masks)
        self.left, self.usage = assignment(masks, edges)
        self.n = len(edges)
        self.T = (1<<self.n)-1
        self.A = [(1<<(u-1)) | (1<<(v-1)) for u, v in edges]
        self.old = sum(1<<i for i, x in enumerate(self.left[1:]) if x)
        self.all = self.old | (self.T<<255)
        self.initial = sum(bool(x) for x in masks)
        labels = self.left[1:] + self.usage
        self.F = [sum(1<<i for i, x in enumerate(labels) if x&use) for use in self.usage]
        self.B = [f|a for f, a in zip(self.F, self.A)]
        self.support = [0]*len(labels)
        for j, b in enumerate(self.B):
            for i in bits(b):
                self.support[i] |= 1<<j
        assert all(not f&a for f, a in zip(self.F, self.A))

    def lower(self):
        return sum(bool(s) for s in self.support)-self.n

    def fixed(self, order, capacity=255):
        """Direct unions, first the ASAP heights, then the latest necessary stops."""
        assert sorted(order)==list(range(self.n))
        suffix = future = 0
        after = [0]*self.n
        pending = [0]*self.n
        for j in reversed(order):
            after[j] = future
            future |= self.A[j]
            suffix |= self.F[j]
            pending[j] = suffix
        peak = self.initial
        last = self.all
        flushes = []
        for t, j in enumerate(order):
            remaining = self.n-t-1
            peak = max(peak, (pending[j]|after[j]).bit_count()-remaining)
            if (last|after[j]).bit_count()-remaining>capacity:
                flushes.append(t)
                last = pending[j]
        flushes.append(self.n)
        return peak, tuple(flushes) if peak<=capacity else ()

    def reordered(self, order):
        if not order:
            return (), ()
        return tuple(self.edges[j] for j in order), tuple(self.usage[j] for j in order)

    def replay(self, order):
        """Are there any rows where greedy replay would change the assignment?"""
        left = list(self.occ)
        wrong = 0
        for j in order:
            a, b = self.edges[j]
            hit = left[a]&left[b]
            wrong += int(hit!=self.usage[j])
            left[a] ^= hit
            left[b] ^= hit
        return wrong

    def blockers(self):
        """Keep every earlier conflicting consumer, a sufficient partial order."""
        prev = [0]*self.n
        for j, (a, b) in enumerate(self.edges):
            lost = (self.occ[a]&self.occ[b])&~self.usage[j]
            for k, (u, v) in enumerate(self.edges[:j]):
                if (a in (u, v) or b in (u, v)) and lost&self.usage[k]:
                    prev[j] |= 1<<k
        return prev

    def forward(self, prev):
        unit = [0]+[10**9//(r*r) for r in range(1, self.n+1)]
        scores = [0]*self.n
        T = self.T
        for c in self.support:
            for j in bits(c):
                scores[j] += unit[c.bit_count()]
        result = []
        while T:
            j = max((k for k in bits(T) if not prev[k]&T), key=lambda k:(scores[k],-k))
            result.append(j)
            T ^= 1<<j
            for i in bits(self.B[j]):
                rest = self.support[i]&T
                r = rest.bit_count()
                inc = unit[r]-unit[r+1]
                for k in bits(rest):
                    scores[k] += inc
        return tuple(result)

    def backward(self, prev):
        nexts = [0]*self.n
        for j, c in enumerate(prev):
            for k in bits(c):
                nexts[k] |= 1<<j
        T = self.T
        have = 0
        suffix = []
        while T:
            j = min((k for k in bits(T) if not nexts[k]&T),
                    key=lambda k:((self.B[k]&~have).bit_count(),-self.B[k].bit_count(), k))
            have |= self.B[j]
            suffix.append(j)
            T ^= 1<<j
        return tuple(reversed(suffix))


def reject(g, h, capacity=255):
    """Positive result means infeasible. Zero means inconclusive."""
    need = g.lower()+h-capacity
    if h>g.n or need<=0:
        return 0
    nodes = 0
    def possible(taken, left, target):
        nonlocal nodes
        nodes += 1
        if target==0:
            return True
        # A discarded label can never be contained after adding more supports.
        left = [c for c in left if (taken|c).bit_count()<=h]
        while len(left)>=target:
            c = left.pop()
            if possible(taken|c, left, target-1):
                return True
        return False
    # Equal support sets still represent distinct labels.
    options = sorted((c for c in g.support if 0<c.bit_count()<=h), key=int.bit_count)
    return 0 if possible(0, options, need) else nodes


def blocked(g, capacity=255):
    for h in (1, 2, 24):
        nodes = reject(g, h, capacity)
        if nodes:
            return h, nodes
    return None


def unassigned(supports, weights, n, cost):
    """Place label budgets on their required edges. Each edge holds <=cost."""
    source = n+len(supports)
    sink = source+1
    adj = [[] for _ in range(sink+1)]
    def edge(i, j, w):
        a = [j, w, None]
        b = [i, 0, a]
        a[2] = b
        adj[i].append(a)
        adj[j].append(b)
    for j in range(n):
        edge(j, sink, cost)
    total = 0
    for i, (s, w) in enumerate(zip(supports, weights, strict=True)):
        total += w
        edge(source, n+i, w)
        for j in bits(s):
            edge(n+i, j, w)
    while True:
        layer = [-1]*len(adj)
        layer[source] = 0
        todo = deque([source])
        while todo:
            i = todo.popleft()
            for j, c, _ in adj[i]:
                if c and layer[j]<0:
                    layer[j] = layer[i]+1
                    todo.append(j)
        if layer[sink]<0:
            return total
        head = [0]*len(adj)
        def send(i, q):
            if i==sink:
                return q
            while head[i]<len(adj[i]):
                e = adj[i][head[i]]
                if e[1] and layer[e[0]]==layer[i]+1:
                    pushed = send(e[0], min(q, e[1]))
                    if pushed:
                        e[1] -= pushed
                        e[2][1] += pushed
                        return pushed
                head[i] += 1
            return 0
        while sent:=send(source, 10**6):
            total -= sent


def two_stages(g, capacity=255, reward=10, price=19):
    """Upper bound the number of final labels retired at the first flush."""
    D = [0]*255
    for j, mask in enumerate(g.A):
        for i in bits(mask):
            D[i] |= 1<<j
    final = [g.support[i] if i>=255 else g.support[i]&~D[i] for i in bits(g.all)]
    dead = [x for i, x in enumerate(D) if x and not g.old>>i&1]
    score = [reward]*len(final)+[price]*len(dead)
    slack = unassigned(final+dead, score, g.n, price)
    assert g.initial==len(dead)+g.old.bit_count()
    upper = (price*(capacity-g.initial)+slack)//reward
    return upper, len(final)-capacity, slack


def order_choices(g):
    free = [0]*g.n
    prev = g.blockers()
    return {"forward":g.forward(free), "backward":g.backward(free),
            "replay_forward":g.forward(prev), "replay_backward":g.backward(prev)}


def charge(n):
    return 13+35*(n//4)+(0, 12, 21, 29)[n%4] if n else 0


def brute(g, order, capacity):
    """Enumerate all flush subsets. Count live labels directly from pending rows."""
    last = [0]*g.m
    for pos, j in enumerate(order, 1):
        for r in bits(g.usage[j]):
            last[r] = pos
    peak = 10**6
    count = 10**6
    for schedule in range(1<<g.n):
        pending = (1<<g.m)-1
        high = g.initial
        stops = 0
        for pos, j in enumerate(order):
            if schedule>>pos&1:
                old = pending
                pending = sum(1<<r for r in bits(pending) if last[r]>pos)
                stops += old!=pending
            old = {u for k in order[pos+1:] for u in g.edges[k]}
            old |= {v for v, x in enumerate(g.left) if pending&x}
            created = sum(bool(g.usage[k]&pending) for k in order[:pos+1])
            high = max(high, len(old)+created)
        peak = min(peak, high)
        if high<=capacity:
            count = min(count, stops+int(bool(pending)))
    return peak, count if peak<=capacity else 0


def checks():
    rng = Random(162442)
    orders = schedules = tested = 0
    for _ in range(36):
        d, m = rng.randint(4, 7), rng.randint(4, 9)
        occ = [0]+[rng.getrandbits(m) for _ in range(d)]+[0]*(255-d)
        remain = occ.copy()
        pairs = list(combinations(range(1, d+1), 2))
        rng.shuffle(pairs)
        edges = []
        for a, b in pairs:
            hit = remain[a]&remain[b]
            if hit:
                edges.append((a, b))
                remain[a] ^= hit
                remain[b] ^= hit
                if len(edges)==5:
                    break
        g = Job(occ, edges, m)
        capacity = rng.randint(d, d+2)
        best = 10**6
        for order in permutations(range(g.n)):
            peak, count = brute(g, order, capacity)
            claimed, stops = g.fixed(order, capacity)
            assert (claimed, len(stops))==(peak, count)
            if count:
                best = min(best, count)
            orders += 1
            schedules += 1<<g.n
        for h in range(1, g.n+1):
            if reject(g, h, capacity):
                assert best==10**6
        upper, need, _ = two_stages(g, capacity)
        if upper<need:
            assert best>2
        for key, order in order_choices(g).items():
            if key.startswith("replay"):
                assert not g.replay(order)
        tested += 1
    print("checked", tested, "small cases, ", orders, "orders, ", schedules, "flush subsets")


def fixtures(verbose=False):
    stats = defaultdict(Counter)
    for c in cases():
        g = Job(c.masks, c.edges, c.m)
        original = tuple(range(g.n))
        peak, stops = g.fixed(original)
        original_profile = profile(g.m, g.left, g.edges, g.usage)
        assert (peak, stops)==(original_profile.peak, original_profile.stops)
        summary = Counter(cases=1, n=g.n, m=g.m)
        if stops:
            # One stage is optimal. Two need a lower bound on the final table.
            assert len(stops)==1 or (len(stops)==2 and g.all.bit_count()>255)
            summary.update(fixed=1, minimum=len(stops), maximum=len(stops), solved=1)
            if verbose:
                print(c.name, "fixed", peak, stops)
        elif cert:=blocked(g):
            summary.update(impossible=1, nodes=cert[1])
            if verbose:
                print(c.name, "impossible", peak, "h, nodes", cert)
        else:
            upper, need, slack = two_stages(g)
            assert upper<need
            candidates = order_choices(g)
            plans = {}
            if verbose:
                print(c.name, "search", peak, "bound", upper, need, slack)
            for key, order in candidates.items():
                edges, hits = g.reordered(order)
                peak2, ends = g.fixed(order)
                prof = profile(g.m, g.left, edges, hits)
                assert (peak2, ends)==(prof.peak, prof.stops)
                mismatch = g.replay(order)
                if key.startswith("replay"):
                    assert not mismatch
                if ends and not mismatch:
                    plans[(len(ends), peak2, key)] = order
                if verbose:
                    print(key, peak2, ends, "changed", mismatch)
            (count, new_peak, key), order = min(plans.items())
            reordered = replace(c, edges=g.reordered(order)[0])
            sol = solve(reordered)
            assert sol.n==g.n and sol.peak==new_peak
            check = verify(reordered, sol)
            assert all(u.bit_count()>=11 for u in g.usage)
            chosen = tuple(s.stop for s in sol.stages)
            assert chosen==g.fixed(order)[1]
            charges = sum(charge(b-a) for a, b in zip((0,)+chosen, chosen))
            print(c.name, key, new_peak, chosen, "rows", tuple(len(s.rows) for s in sol.stages),
                  "setup", charges, "single", charge(g.n), "reused", check["reused"])
            if count>3:
                from emit_bound import TARGET, certify, labels
                assert count==4 and c.name==TARGET
                certify(labels(g))
            summary.update(moved=1, minimum=count, maximum=count, solved=1)
        if not summary["impossible"]:
            summary.update(fit=1, terms=sum(x.bit_count() for x in g.left+g.usage),
                           saved=sum(x.bit_count() for x in g.usage))
        stats[c.band].update(summary)
        stats["all"].update(summary)
    for band, cnt in stats.items():
        print(band, dict(cnt))
    t = stats["all"]
    assert (t["cases"], t["fixed"], t["moved"], t["impossible"])==(42, 24, 2, 16)
    assert (t["solved"],t["minimum"],t["maximum"])==(26,33,33)


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures", action="store_true", help="read all 42 saved inputs")
    parser.add_argument("--verbose", action="store_true", help="also show per-input certificates")
    args = parser.parse_args()
    checks()
    if args.fixtures:
        fixtures(args.verbose)
