"""Proof bounds for 256 nonrecursive dictionary pairs. No solver or timers."""
from argparse import ArgumentParser
from collections import Counter
from csv import DictReader
from hashlib import sha256
from heapq import heapify, heappop, heappush
from itertools import combinations, permutations
from pathlib import Path
from random import Random
from struct import iter_unpack, unpack_from

from arbored_pairs_rival import endpoint_bound

ROOT = Path(__file__).resolve().parents[1]
RAW = ROOT/"build/row-groups-inputs"
SAVED = ROOT/"results/row-order/pairs512"
K = 256


def bits(mask):
    while mask:
        b = mask & -mask
        yield b.bit_length()-1
        mask ^= b


def cases():
    with (SAVED/"extra.csv").open() as stream:
        labels = {row["case"]:row for row in DictReader(stream)}
    with (SAVED/"cases.csv").open() as stream:
        records = list(DictReader(stream))
    for row in records:
        label = labels[row["case"]]
        yield row, label


def decode(row, label):
    m = int(row["m"])
    frame = (RAW/(row["case"]+".pmm1")).read_bytes()
    end = 64+128*m
    assert sha256(frame[64:end+512]).hexdigest()==row["inputs"]
    offset = end + 512 + ((16*m+31)&~31)
    book = frame[offset:offset+4*272]
    assert sha256(book).hexdigest()==row["recipe_sha"]
    before,after,e = unpack_from("<IIH",book)
    assert (before,after,e)==tuple(int(row[k]) for k in ("hint","after","extra"))
    d = book[544]
    assert d==int(label["base"]) and d<=127 and (d==127 or e==0)
    extra = book[10:10+2*e]
    assert extra.hex()==label["hex"] and e<=K
    edges = list(iter_unpack("BB",extra))
    flip = int.from_bytes(book[546:562],"little")
    full = (1 << m)-1
    table = bytes([48,49])+bytes([63])*254
    occ = [int(frame[64+i:end:128].translate(table)[::-1],2) ^
           (full if flip>>i & 1 else 0) for i in range(128)]
    supports = [1 << i for i in range(128)]
    for x,y in iter_unpack("BB",book[562:562+2*d]):
        assert x<y<len(occ) and not supports[x]&supports[y]
        both = occ[x]&occ[y]
        occ[x] ^= both
        occ[y] ^= both
        occ.append(both)
        supports.append(supports[x]|supports[y])
    assert sum(v.bit_count() for v in occ)==before
    rest = occ.copy()
    prefix = []
    saved = 0
    for x,y in edges:
        assert x<y<len(occ) and not supports[x]&supports[y]
        both = rest[x]&rest[y]
        n = both.bit_count()
        assert n>=11
        prefix.append(2*saved+K*n)
        saved += n
        rest[x] ^= both
        rest[y] ^= both
    assert saved==before-after
    if len(edges)<K:
        prefix.append(2*saved+K*10)
    odd = 0
    for v in occ:
        odd ^= v
    return occ,edges,saved,(before-odd.bit_count())//2,min(prefix)


def offers(occ, cutoff=1):
    live = [i for i,x in enumerate(occ) if x.bit_count()>=cutoff]
    return sorted((-w,i,j) for i,j in combinations(live,2)
                  if (w:=(occ[i]&occ[j]).bit_count())>=cutoff)


def check_greedy(occ,events,edges):
    """Verify the prefix bound's assumption that the chosen count is a current maximum."""
    queue = [v for v in events if -v[0]>=11]
    heapify(queue)
    remaining = occ.copy()
    cursor = 0
    while queue and cursor<K:
        neg,i,j = heappop(queue)
        both = remaining[i]&remaining[j]
        count = both.bit_count()
        if count!= -neg:
            if count>=11:
                heappush(queue,(-count,i,j))
            continue
        assert edges[cursor]==(i,j)
        remaining[i] ^= both
        remaining[j] ^= both
        cursor += 1
    assert cursor==len(edges)


def baseline(occ, events, cap, prefix):
    threshold = [v for v in events if -v[0]>=11]
    price = -threshold[K-1][0] if len(threshold)>=K else 10
    old = min(endpoint_bound(occ, threshold, K, t)
              for t in {price,max(10,price//2)})
    top = sum(-n for n,i,j in events[:K])
    return top,min(cap,prefix,old)


BITS = [tuple(bits(x)) for x in range(256)]


def apply(occ, edges, order):
    unused = occ.copy()
    loads = []
    for e in order:
        x,y = edges[e]
        both = unused[x]&unused[y]
        unused[x] ^= both
        unused[y] ^= both
        loads.append(both.bit_count())
    return sum(loads),min(loads,default=0)


class Matching:
    def __init__(self, occ, edges):
        self.edges = edges
        adj = self.adj = [0]*len(occ)
        masks = self.masks = []
        edge_id = self.edge_id = {}
        active = [0]*len(occ)
        self.occ = occ
        for j,(u,v) in enumerate(edges):
            mask = (1 << u)|(1 << v)
            masks.append(mask)
            edge_id[mask] = j
            adj[u] |= 1 << v
            adj[v] |= 1 << u
            both = occ[u]&occ[v]
            active[u] |= both
            active[v] |= both
        length = (max(active).bit_length()+7)//8
        rows = [0]*(length*8)
        for u,mask in enumerate(active):
            bit = 1 << u
            for i,byte in enumerate(mask.to_bytes(length,"little")):
                if byte:
                    j = 8*i
                    for k in BITS[byte]:
                        rows[j+k] |= bit
        self.counts = Counter()
        for row,n in Counter(rows).items():
            for c in self.components(row):
                self.counts[c] += n
        self.memo = {}
        self.edges_cache = {}
        self.maximum = sum(n*self.match(c) for c,n in self.counts.items())

    def components(self, s):
        while s:
            c = front = s & -s
            s ^= c
            while front:
                expand = 0
                for v in bits(front):
                    expand |= self.adj[v]
                front = expand&s
                s ^= front
                c |= front
            if c&(c-1):
                yield c

    def match(self,s):
        """Any non-isolated vertex can be covered by some maximum matching."""
        if s in self.memo:
            return self.memo[s]
        m = s
        best = 0
        while m:
            minimum = 256
            for u in bits(m):
                near = self.adj[u]&m
                if not near:
                    m ^= 1<<u
                    break
                if not near&(near-1):
                    m ^= (1<<u)|near
                    best += 1
                    break
                if near.bit_count()<minimum:
                    minimum,v,neighbors = near.bit_count(),u,near
            else:
                inner = 0
                for u in bits(neighbors):
                    inner = max(inner,1+self.match(m^(1<<u)^(1<<v)))
                    if inner==m.bit_count()//2:
                        break
                best += inner
                break
        self.memo[s] = best
        return best

    def options(self, c):
        if c not in self.edges_cache:
            result = []
            if c in self.edge_id:
                result.append((self.edge_id[c],0))
            else:
                cand = c
                for v in bits(c):
                    cand ^= 1<<v
                    for u in bits(self.adj[v]&cand):
                        m = (1<<v)|(1<<u)
                        penalty = self.match(c)-1-self.match(c^m)
                        assert penalty in (0,1)
                        result.append((self.edge_id[m],penalty))
            self.edges_cache[c] = result
        return self.edges_cache[c]

    def sequence(self, threshold=11):
        """Greedy over the actual unavoidable loss if the next label is fixed."""
        n = len(self.edges)
        load,bad = [0]*n,[0]*n
        alive = {i:set() for i in range(n)}
        copies = Counter()
        remaining = self.occ.copy()
        def change(c,count):
            copies[c] += count
            for i,loss in self.options(c):
                load[i] += count
                bad[i] += count*loss
                if count>0:
                    alive[i].add(c)
                else:
                    alive[i].remove(c)
        for c,count in self.counts.items():
            change(c,count)
        result = []
        total = paid = 0
        touching = [[j for j,t in enumerate(self.masks) if i!=j and s&t]
                    for i,s in enumerate(self.masks)]
        while alive:
            def order(i):
                return bad[i],-load[i],i
            for i in sorted(alive,key=order):
                x,y = self.edges[i]
                both = remaining[x]&remaining[y]
                assert both.bit_count()==load[i]
                if load[i]<threshold or any(load[j]-(both & remaining[other]).bit_count()<threshold
                         for j in touching[i] if j in alive
                         for other in self.edges[j] if other!=x and other!=y):
                    continue
                break
            else:
                return None
            result.append(i)
            total += load[i]
            paid += bad[i]
            remaining[x] ^= both
            remaining[y] ^= both
            for c in list(alive[i]):
                count = copies[c]
                change(c,-count)
                for sub in self.components(c^self.masks[i]):
                    change(sub,count)
            assert not alive[i]
            del alive[i]
        assert total+paid==self.maximum
        assert apply(self.occ,self.edges,result)[0]==total
        return total,result


def rank_maps(occ, events, low, depth=3, cap=24):
    """Upper profiles for net vertex coverage, valid for all prices >= low.

    Candidates below low have nonpositive net gain. Sort at each stage by
    marginal coverage *within the prefix*. Branch on the first chosen one.
    At the cutoff overcount by ignoring all further overlaps.
    """
    neighbors = [[] for _ in occ]
    for neg,u,v in events:
        if -neg<=low:
            break
        neighbors[u].append((-neg,v))
        neighbors[v].append((-neg,u))
    result = []
    queries = 0
    for u, adjacent in enumerate(neighbors):
        if not adjacent:
            continue
        best = [0]*(len(adjacent)+1)
        size = occ[u].bit_count()

        def descend(prefix,covered,free,items):
            nonlocal queries
            if not items:
                return
            if prefix>=depth or (prefix and len(items)>cap):
                for j,(w,_) in enumerate(items,prefix+1):
                    covered = min(covered+w,size)
                    if covered>best[j]:
                        best[j] = covered
                    if covered==size:
                        break
                return
            for j,(w,v) in enumerate(items):
                new = covered+w
                if new>best[prefix+1]:
                    best[prefix+1] = new
                if new==size:
                    break
                available = free&~occ[v]
                queries += len(items)-1-j
                rest = sorted(((c,i) for _,i in items[j+1:]
                              if (c:=(available&occ[i]).bit_count())>low),reverse=True)
                descend(prefix+1,new,available,rest)

        descend(0,0,occ[u],adjacent)
        while len(best)>1 and not best[-1]:
            best.pop()
        result.append((u,best))
    return result,queries


def upper_cost(profiles, low, budget=K):
    def charge(t):
        return 2*budget*t+sum(max(n-d*t for d,n in enumerate(f)) for f in profiles)
    left,right = low,max((f[1] for f in profiles),default=low)
    while left<right:
        middle = (left+right)//2
        if charge(middle)>charge(middle+1):
            left = middle+1
        else:
            right = middle
    return charge(left)//2,left


def vertex_cap(occ, events):
    """Count only vertices that can be used by some globally frequent label."""
    active = [0]*len(occ)
    for _,x,y in events:
        both = occ[x]&occ[y]
        active[x] |= both
        active[y] |= both
    odd = 0
    for x in active:
        odd ^= x
    return (sum(x.bit_count() for x in active)-odd.bit_count())//2


def appended(occ, edges, order):
    """What remains possible if we just append new greedy labels?"""
    if len(edges)==K:
        return 0
    rest = occ.copy()
    for i in order:
        x,y = edges[i]
        both = rest[x]&rest[y]
        rest[x] ^= both
        rest[y] ^= both
    saved = 0
    for _ in range(K-len(edges)):
        found = offers(rest,11)
        if not found:
            break
        neg,x,y = found[0]
        both = rest[x]&rest[y]
        saved -= neg
        rest[x] ^= both
        rest[y] ^= both
    return saved


def analyze(row, label):
    occ,edges,g,cap,prefix = decode(row,label)
    counts = Counter(cases=1,before=int(row["hint"]),greedy=g)
    if len(occ)<255:
        assert not edges and g==0
        return counts,()
    matcher = Matching(occ,edges)
    maximum = matcher.maximum
    if maximum==g:
        order = list(range(len(edges)))
    else:
        result = matcher.sequence()
        assert result is not None
        _,order = result
    assert sorted(order)==list(range(len(edges)))
    new,smallest = apply(occ,edges,order)
    assert new==maximum and (not edges or smallest>=11) and g<=new<=cap
    extra = appended(occ, edges, order)
    counts.update(matches=maximum, appended=extra)

    all_pairs = offers(occ)
    check_greedy(occ,all_pairs,edges)
    top,old = baseline(occ,all_pairs,cap,prefix)
    frequent = [e for e in all_pairs if -e[0]>=11]
    min_use = min(old,vertex_cap(occ,frequent),sum(-e[0] for e in frequent[:K]))
    if len(frequent)<=K:
        min_use = min(min_use,Matching(occ,[(x,y) for _,x,y in frequent]).maximum)

    bound = min(old,top)
    queries = 0
    if bound>maximum+extra:
        kth = -all_pairs[K-1][0] if len(all_pairs)>=K else 0
        low = 3*kth//5
        depth = 1 if not low else 3
        profiles,queries = rank_maps(occ,all_pairs,low,depth)
        value,_ = upper_cost([a for u,a in profiles],low)
        bound = min(bound,value)
        if min_use>maximum+extra:
            if low<10:
                profiles,q = rank_maps(occ,frequent,low,depth)
                queries += q
            limited = [a[:1+occ[u].bit_count()//11] for u,a in profiles
                       if occ[u].bit_count()>=11]
            min_use = min(min_use, upper_cost(limited,low)[0])
    min_use = min(min_use,bound)
    assert maximum+extra<=min_use<=bound<=old
    counts.update(cap=cap,top=top,old=old,upper=bound,strict=min_use,queries=queries)
    return counts,[edges[i] for i in order]


def fixtures():
    totals = {}
    digest = sha256()
    print("case greedy fixed appended old upper strict")
    for row,label in cases():
        band = row["band"]
        if band.startswith("piece"):
            band = "pieces"
        elif band not in ("public","columns"):
            band = "other"
        c,edges = analyze(row,label)
        digest.update(row["case"].encode()+b"\0"+len(edges).to_bytes(2,"little"))
        digest.update(bytes(i for e in edges for i in e))
        totals.setdefault(band,Counter()).update(c)
        print(row["source"],*(c[key] for key in ("greedy","matches","appended","old","upper","strict")),flush=True)
    all_counts = sum(totals.values(),Counter())
    for key,c in totals.items():
        print(key,dict(c))
    print("TOTAL",dict(all_counts))
    print("order SHA256",digest.hexdigest())
    assert all_counts["cases"]==42 and all_counts["before"]==2315302
    assert all_counts["greedy"]==693490 and all_counts["old"]==921146
    assert all_counts["matches"]==702742 and all_counts["appended"]==78
    assert all_counts["upper"]==819595 and all_counts["strict"]==815178
    assert digest.hexdigest()=="0bfde026e71f735b19ef7d77fc1f8a358558771d0dc0bfb53e70322bdab59f88"


def brute(occ,edges):
    """For every matching size, enumerate its possible witnesses in all rows."""
    total = 0
    for k in range(1,len(edges)+1):
        possible = 0
        for selected in combinations(edges,k):
            vertices = {u for edge in selected for u in edge}
            if len(vertices)==2*k:
                common = -1
                for u in vertices:
                    common &= occ[u]
                possible |= common
        total += possible.bit_count()
    return total


def small():
    cycle = [(0,1),(1,2),(2,3),(3,4),(0,4)]
    rows = [31^(1<<i) for i in range(5)]+[(1<<u)|(1<<v) for u,v in cycle]*11
    occ = [sum(1<<j for j,r in enumerate(rows) if r&(1<<u)) for u in range(5)]
    assert Matching(occ,cycle).maximum==brute(occ,cycle)==65
    results = [apply(occ,cycle,p) for p in permutations(range(5))]
    assert max(a for a,b in results)==64 and min(b for a,b in results)>=11

    rng = Random(301)
    for trial in range(40):
        n = 4+trial%3
        occ = [rng.getrandbits(12) for _ in range(n)]
        edges = list(combinations(range(n),2))
        events = offers(occ)
        budget = 3
        target = max(brute(occ,p) for p in combinations(edges,budget))
        chosen = rng.sample(edges,min(len(edges),7))
        assert Matching(occ,chosen).maximum==brute(occ,chosen)
        for low in range(4):
            for depth,cap in ((1,1),(2,3),(3,24)):
                profiles,_ = rank_maps(occ,events,low,depth,cap)
                upper,_ = upper_cost([a for u,a in profiles],low,budget)
                assert target<=upper
    print("cycle: best shared order 64 vs independent 65; 480 small upper bounds checked")


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures",action="store_true")
    small()
    if parser.parse_args().fixtures:
        fixtures()
