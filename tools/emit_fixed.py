"""Output completed rows early on a fixed extension order and assignment.

IDs 1..255 refer to the original table. Logical ID 256+j is the j-th
extension (j zero-based). A stage.stop counts extensions already issued.
No timing, external inputs, or modifications to the stored fixtures.
"""
from argparse import ArgumentParser
from bisect import bisect_left
from csv import DictReader
from dataclasses import dataclass
from hashlib import sha256
from collections import Counter
from functools import lru_cache
from itertools import accumulate, combinations, combinations_with_replacement, permutations
from pathlib import Path
from struct import iter_unpack, pack, unpack_from

ROOT = Path(__file__).resolve().parents[1]
SAVED = ROOT / "results/row-order/pairs512"
RAW = ROOT / "build/row-groups-inputs"
BIN = bytes([48,49])+bytes([63])*254
POSITIONS = tuple(tuple(i for i in range(8) if b>>i&1) for b in range(256))


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


@dataclass(frozen=True)
class Case:
    name: str
    band: str
    m: int
    d: int
    old: tuple           # ascending one-based old IDs, one bytes object per row
    edges: tuple         # one-based old endpoints
    masks: tuple         # masks[0] = 0, masks[1..255] before any extension
    base: tuple          # one-based old pairs in construction order
    origin: int
    right: bytes
    answer: bytes


@dataclass(frozen=True)
class Stage:
    stop: int
    rows: tuple          # (zero-based row, sorted selectors, bytes when fitting)


@dataclass(frozen=True)
class Plan:
    H: int               # minimum live slots for the entire sequence
    n: int               # longest fitting prefix
    peak: int            # minimum live slots for that prefix
    terms: int
    program: tuple       # one-based triples
    stages: tuple


@dataclass(frozen=True)
class Profile:
    peak: int
    stops: tuple         # empty if the specified budget is infeasible
    heights: tuple       # earliest-output occupancy after each write
    source: tuple        # last use as source by physical old ID
    release: tuple       # last row release by logical ID (-1 for unused)


def members(mask):
    for k,b in enumerate(mask.to_bytes((mask.bit_length()+7)//8,"little")):
        if b:
            for j in POSITIONS[b]:
                yield 8*k+j


def records(path):
    with path.open() as f:
        return list(DictReader(f))


def cases():
    """Read the saved frame directly and replay the center on bit planes."""
    extra = records(SAVED/"extra.csv")
    roster = records(SAVED/"cases.csv")
    require(len(roster)==len(extra)==42,"fixture roster")
    for rec,er in zip(roster,extra,strict=True):
        name,m = rec["case"],int(rec["m"])
        raw = (RAW/(name+".pmm1")).read_bytes()
        end = 64+128*m
        at = end+512+((16*m+31)&~31)
        book = raw[at:at+4*272]
        right = raw[end:end+512]
        answer = raw[end+512:end+512+16*m]
        require(m>0 and rec["k"]=="128" and len(book)==4*272 and
                sha256(raw[64:end+512]).hexdigest()==rec["inputs"] and
                sha256(answer).hexdigest()==rec["answer"] and
                sha256(book).hexdigest()==rec["recipe_sha"],name+" digest")
        before,after,n = unpack_from("<IIH",book)
        d = book[544]
        require((before,after,n)==tuple(int(rec[k]) for k in ("hint","after","extra"))
                and d<=127 and not book[545] and n<=256 and (not n or d==127)
                and er["case"]==name and int(er["base"])==d and int(er["count"])==n
                and er["hex"]==book[10:10+2*n].hex(),name+" recipe")
        origin = int.from_bytes(book[546:562],"little")
        planes = [0]
        all_rows = (1<<m)-1
        for j in range(128):
            v = int(raw[64+j:end:128].translate(BIN)[::-1],2)
            planes.append(v ^ (all_rows if origin>>j&1 else 0))
        base = tuple((x+1,y+1) for x,y in iter_unpack("BB",book[562:562+2*d]))
        for x,y in base:
            require(1<=x<y<len(planes),name+" invalid center")
            hit = planes[x]&planes[y]
            planes[x] ^= hit
            planes[y] ^= hit
            planes.append(hit)
        planes.extend([0]*(256-len(planes)))
        rows = [bytearray() for _ in range(m)]
        for v,mask in enumerate(planes):
            for i in members(mask):
                rows[i].append(v)
        require(sum(map(len,rows))==before,name+" old term count")
        edges = tuple((x+1,y+1) for x,y in iter_unpack("BB",book[10:10+2*n]))
        _,full_hits = assignment(planes,edges)
        require(before-sum(v.bit_count() for v in full_hits)==after,name+" full term count")
        band = rec["band"]
        band = "pieces" if band.startswith("piece") else band if band in ("public","columns") else "held"
        yield Case(name,band,m,d,tuple(map(bytes,rows)),edges,tuple(planes),base,origin,right,answer)


def assignment(masks, edges):
    """Materialize the specified prefix before scheduling any output."""
    left = list(masks)
    hits = []
    for x,y in edges:
        require(1<=x<y<len(left),"edge endpoints")
        v = left[x]&left[y]
        require(v,"unused extension")
        hits.append(v)
        left[x] ^= v
        left[y] ^= v
    return tuple(left),tuple(hits)


def profile(m, old_masks, edges, edge_masks, capacity=255):
    """old_masks[1:] are final direct uses, edge_masks are fixed row sets.

    Return exact occupancy under earliest possible outputs, then delay
    each flush to obtain the minimum number of nonempty output stages.
    The bit mask of row i is 1 << i. A dummy slot zero is required.
    """
    n = len(edges)
    require(m>=1 and len(old_masks)>=1 and old_masks[0]==0 and len(edge_masks)==n,
            "dimensions")
    suffix = [0]*(n+2)
    suffix[0] = (1<<m)-1
    source = [0]*len(old_masks)
    ends = [[] for _ in range(n+1)]
    for j in range(n,0,-1):
        hit = edge_masks[j-1]
        require(hit>0 and hit.bit_length()<=m,"edge row set")
        suffix[j] = suffix[j+1]|hit
        for x in edges[j-1]:
            if not source[x]:
                source[x] = j
                ends[j].append(x)

    def last(v):
        if not v:
            return -1
        lo,hi = 0,n+1
        while hi-lo>1:
            mid = (hi+lo)//2
            if v & suffix[mid]:
                lo = mid
            else:
                hi = mid
        return lo

    release = tuple(map(last,old_masks))+tuple(map(last,edge_masks))
    change = [0]*(n+2)
    for v,s in enumerate(source):
        change[0] += 1
        change[max(s,release[v]+1)] -= 1
    for j in range(1,n+1):
        change[j] += 1
        change[release[len(source)+j-1]+1] -= 1
    heights = tuple(accumulate(change[:-1]))
    peak = max(heights)
    stops = []
    if peak<=capacity:
        count = heights[0]
        boundary = -1
        for j in range(1,n+1):
            count += 1-sum(release[v]<=boundary for v in ends[j])
            if count>capacity:
                boundary = j-1
                stops.append(boundary)
                count = heights[j]
        stops.append(n)
    return Profile(peak,tuple(stops),heights,tuple(source),release)


def distribute(m, old_masks, edges, hits, info, capacity=255):
    """Choose the smallest free physical slot. Both sources are read first."""
    stops = info.stops
    n = len(edges)
    require(stops and stops[-1]==n and capacity>=1,"infeasible table")
    free = (1<<(capacity+1))-2
    freed = [0]*(n+2)

    def after_output(v):
        r = info.release[v]
        return 0 if r<0 else stops[bisect_left(stops,r)]+1

    for v,s in enumerate(info.source):
        death = max(s,after_output(v))
        if death:
            require(1<=v<=capacity,"old ID outside physical table")
            free &= ~(1<<v)
            freed[death] |= 1<<v
    prog = []
    rows = [bytearray() if capacity<=255 else [] for _ in range(m)]
    ready = [0]*m
    for v,mask in enumerate(old_masks):
        for r in members(mask):
            rows[r].append(v)
    for j,(x,y) in enumerate(edges,1):
        free |= freed[j]
        slot = free&-free
        require(slot,"no free destination")
        free ^= slot
        z = slot.bit_length()-1
        prog.append((x,y,z))
        freed[after_output(len(old_masks)+j-1)] |= slot
        for r in members(hits[j-1]):
            rows[r].append(z)
            ready[r] = j
    groups = [[] for _ in stops]
    for r,row in enumerate(rows):
        ids = sorted(row)
        groups[bisect_left(stops,ready[r])].append((r,bytes(ids) if capacity<=255 else tuple(ids)))
    require(all(groups),"empty output stage")
    return tuple(prog),tuple(Stage(b,tuple(g)) for b,g in zip(stops,groups,strict=True))


def solve(c, capacity=255, *, max_stages=None):
    """Find the longest fitting fixed prefix and its latest minimum-stage plan."""
    require(max_stages is None or max_stages>=1,"invalid stage cap")

    def fits(q):
        return q.peak<=capacity and (max_stages is None or len(q.stops)<=max_stages)

    def trial(n):
        edges = c.edges[:n]
        left,hits = assignment(c.masks,edges)
        return profile(c.m,left,edges,hits,capacity),left,hits

    n = len(c.edges)
    info,left,hits = trial(n)
    H = info.peak
    if not fits(info):
        # An extra edge only delays row availability. If a previously
        # direct old use disappears, it becomes a future source instead.
        lo,hi = 0,n
        while hi-lo>1:
            k = (hi+lo)//2
            q,_,_ = trial(k)
            if fits(q):
                lo = k
            else:
                hi = k
        n = lo
        info,left,hits = trial(n)
    program,stages = distribute(c.m,left,c.edges[:n],hits,info,capacity)
    terms = sum(v.bit_count() for v in left)+sum(v.bit_count() for v in hits)
    return Plan(H,n,info.peak,terms,program,stages)

def direct_heights(m,left,edges,hits):
    """Independent check from pending row sets, with no lifetime counters."""
    n = len(edges)
    future = set()
    pending = 0
    out = [0]*(n+1)
    for i in range(n,-1,-1):
        pending = pending|hits[i-1] if i else (1<<m)-1
        old = future | {v for v,u in enumerate(left) if u & pending}
        out[i] = len(old)+sum(bool(u&pending) for u in hits[:i])
        if i:
            future.update(edges[i-1])
    return tuple(out)


def add(a,b):
    return tuple(x+y for x,y in zip(a,b,strict=True))


def initial(c,capacity):
    """Four signed lanes, with no packing into a wider scalar."""
    values = [(0,)*4]*(capacity+1)
    supports = [0]*(capacity+1)
    for i,row in enumerate(iter_unpack("<4b",c.right)):
        if c.origin>>i&1:
            values[0] = add(values[0],row)
            row = tuple(-x for x in row)
        values[i+1] = row
        supports[i+1] = 1<<i
    for v,(x,y) in enumerate(c.base,129):
        require(not supports[x]&supports[y],"overlapping original support")
        values[v] = add(values[x],values[y])
        supports[v] = supports[x]|supports[y]
    return values,supports


def verify(c,p,capacity=255,*,max_stages=None):
    """Run all generated moves and emissions, including aliased writes."""
    edges = c.edges[:p.n]
    left,hits = assignment(c.masks,edges)
    heights = direct_heights(c.m,left,edges,hits)
    require(max(heights)==p.peak<=capacity and len(p.program)==p.n,"peak")
    require(not p.n or p.peak<=255+p.n-1,"final sources bound")
    require(max_stages is None or len(p.stages)<=max_stages,"stage cap")
    if p.n<len(c.edges):
        longer = c.edges[:p.n+1]
        rem,used = assignment(c.masks,longer)
        if max(direct_heights(c.m,rem,longer,used))<=capacity:
            q = profile(c.m,rem,longer,used,capacity)
            require(max_stages is not None and len(q.stops)>max_stages,"prefix not maximal")
    table,supports = initial(c,capacity)
    active = list(c.masks[:capacity+1])+[0]*max(0,capacity-255)
    labels = list(range(capacity+1))
    pending = (1<<c.m)-1
    pos = emitted = terms = alias_x = alias_y = reuse = 0
    peak_seen = live = sum(map(bool,active))
    total = live
    for stage in p.stages:
        stop = stage.stop
        require(pos<=stop<=p.n and stage.rows,"invalid output stage")
        if stop<p.n:
            # Without a flush in (previous stop, stop] these values must
            # coexist at the next write. These intervals are disjoint.
            future = {v for e in edges[stop+1:] for v in e}
            old = future|{v for v,u in enumerate(left) if u&pending}
            need = len(old)+sum(bool(u&pending) for u in hits[:stop+1])
            require(need>capacity,"no independent lower bound for this stage")
        while pos<stop:
            x,y,z = p.program[pos]
            require((x,y)==edges[pos] and labels[x]==x and labels[y]==y,"lost old value")
            require(1<=z<=capacity and not supports[x]&supports[y],"target or support")
            hit = active[x]&active[y]
            require(hit==hits[pos],"changed assignment")
            value = add(table[x],table[y])
            support = supports[x]|supports[y]
            active[x] ^= hit
            active[y] ^= hit
            live -= (not active[x])+(not active[y])
            require(not active[z],"overwrote live slot")
            alias_x += z==x
            alias_y += z==y
            reuse += labels[z]>=256
            labels[z] = 256+pos
            active[z],table[z],supports[z] = hit,value,support
            live += 1
            peak_seen = max(peak_seen,live)
            pos += 1
        flush = 0
        seen = [0]*(capacity+1)
        for r,ids in stage.rows:
            bit = 1<<r
            require(bit&pending and not bit&flush,"duplicate destination")
            flush |= bit
            a,b,d,e = table[0]
            last = 0
            for j in ids:
                require(last<j<=capacity,"duplicate or invalid physical selector")
                seen[j] |= bit
                x,y,z,w = table[j]
                a += x
                b += y
                d += z
                e += w
                last = j
            require((a,b,d,e)==unpack_from("<4i",c.answer,16*r),"wrong output")
            emitted += 1
            terms += len(ids)
        future_rows = 0
        for hit in hits[stop:]:
            future_rows |= hit
        require(flush==pending&~future_rows,"not all completed rows emitted")
        pending ^= flush
        for j,u in enumerate(active):
            require(seen[j]==u&flush,"wrong selectors for this row")
            active[j] ^= seen[j]
        live = sum(map(bool,active))
    require(pos==p.n and not pending and not live and emitted==c.m and
            terms==p.terms and p.peak<=peak_seen<=capacity,"incomplete simulation")
    return dict(rows=emitted,terms=terms,alias_x=alias_x,alias_y=alias_y,reused=reuse,
                peak_seen=peak_seen,initial=total)


def fixtures(verbose=False):
    totals = {}
    frontier = {}
    digest = sha256()
    worst = (0,"")
    for c in cases():
        p = solve(c)
        v = verify(c,p)
        digest.update(c.name.encode()+b"\x00"+pack("<HH",p.n,len(p.stages)))
        for command in p.program:
            digest.update(bytes(command))
        for stage in p.stages:
            digest.update(pack("<HH",stage.stop,len(stage.rows)))
            for i,ids in stage.rows:
                digest.update(pack("<HB",i,len(ids))+ids)
        # Check the full assignment as well. When it cannot use bytes,
        # allocate exactly H physical non-bias slots for this check only.
        if p.H>255:
            full = solve(c,p.H)
            require(full.n==len(c.edges) and full.peak==p.H,"full feasibility")
            verify(c,full,p.H)
        else:
            full = p
        worst = max(worst,(p.H,c.name))
        points = budgets(c)
        require(points[16]==(p.n,p.terms,len(p.stages)),"16-stage regression")
        for b,(n,terms,s) in points.items():
            t = frontier.setdefault(b,Counter())
            t.update(kept=n,terms=terms,stages=s)
            if c.band=="public":
                t.update(public_n=n,public_terms=terms,public_stages=s)
        if c.name=="pairs512-held-iid-12289":
            left,hits = assignment(c.masks,c.edges)
            pending = hits[-2]|hits[-1]
            q = profile(c.m,left,c.edges,hits,511)
            require(pending.bit_count()==596 and all(v&pending for v in left[1:]) and
                    all(v&pending for v in hits[:-1]) and q.heights[-4:]==(508,509,510,483),
                    "sharp peak example")
        if verbose:
            print(c.name,"H",p.H,"prefix",p.n,"of",len(c.edges),
                  "peak",p.peak,"terms",p.terms,"stops",*(s.stop for s in p.stages))
        for name in (c.band,"all"):
            total = totals.setdefault(name,Counter())
            total.update(cases=1,rows=c.m,edges=len(c.edges),all_fit=int(p.H<=255),
                         kept=p.n,before=sum(map(len,c.old)),after=p.terms,
                         extended=full.terms,stages=len(p.stages),many=int(len(p.stages)>1),
                         alias_x=v["alias_x"],alias_y=v["alias_y"],reused=v["reused"])
    for band in ("public","columns","pieces","held","all"):
        print(band,dict(totals[band]))
    for b,t in frontier.items():
        print("stage cap",b,dict(t))
    require((frontier[1]["kept"],frontier[1]["terms"])==(1211,2193227),"single-stage replay")
    require(digest.hexdigest()=="c11b99a393d1f3018098acdaa98218f618a0f1691c41c6923c87d1a558dca6ca",
            "unexpected physical program or output assignment")
    print("programs and rows",digest.hexdigest())
    print("largest full H",*worst)
    return totals


def budgets(c,limits=(1,2,3,4,8,16),capacity=255):
    """Largest prefix for each stage cap. The one-stage case is static."""
    limits = sorted(limits)
    require(limits and limits[0]>=1,"stage cap")

    @lru_cache(None)
    def trial(n):
        e = c.edges[:n]
        left,hits = assignment(c.masks,e)
        q = profile(c.m,left,e,hits,capacity)
        count = len(q.stops) if q.stops else limits[-1]+1
        terms = sum(x.bit_count() for x in left)+sum(x.bit_count() for x in hits)
        return count,terms

    result = {}
    lo = 0
    for limit in limits:
        hi = len(c.edges)+1
        while hi-lo>1:
            n = (lo+hi)//2
            if trial(n)[0]<=limit:
                lo = n
            else:
                hi = n
        stages,terms = trial(lo)
        require(stages<=limit and (lo==len(c.edges) or trial(lo+1)[0]>limit),"budget boundary")
        result[limit] = lo,terms,stages
    return result


def enumerate_slots(d,rows,edges,capacity):
    """Tiny physical oracle. Try every store address and every subset
    of completed rows, without computing deadlines or reserving slots.
    Tokens 1..d are old. Result j is token d+j for j=1..n.
    """
    n = len(edges)
    inf = n+2

    @lru_cache(None)
    def visit(i,cells,pending):
        available = set(cells)
        ready = sum(1<<r for r,row in enumerate(rows)
                    if pending>>r&1 and row<=available)
        if i==n:
            return int(bool(pending)) if ready==pending else inf
        x,y = edges[i]
        if cells[x-1]!=x or cells[y-1]!=y:
            return inf
        best = inf
        output = ready
        while True:
            for z in range(capacity):
                updated = cells[:z]+(d+i+1,)+cells[z+1:]
                best = min(best,int(bool(output))+visit(i+1,updated,pending^output))
            if not output:
                return best
            output = (output-1)&ready

    cost = visit(0,tuple(range(1,d+1))+(0,)*(capacity-d),(1<<len(rows))-1)
    visit.cache_clear()
    return None if cost==inf else cost


def small(d,rows,edges):
    """Independent scalar assignment; all original slots active."""
    m = len(rows)
    direct = [0]*(d+1)
    used = [0]*len(edges)
    final = []
    for r,row in enumerate(rows):
        labels = set(row)
        for j,(x,y) in enumerate(edges):
            if x in labels and y in labels:
                labels.remove(x)
                labels.remove(y)
                labels.add(d+j+1)
                used[j] |= 1<<r
        for v in labels:
            if v<=d:
                direct[v] |= 1<<r
        final.append(labels)
    if not all(used):
        return None
    heights = direct_heights(m,direct,edges,used)
    peak = max(heights)
    feasible = False
    for cap in range(d,d+len(edges)+1):
        oracle = enumerate_slots(d,final,edges,cap)
        q = profile(m,direct,edges,used,cap)
        require(q.heights==heights and q.peak==peak,"height mismatch")
        require((oracle is not None)==(peak<=cap) and (oracle or 0)==len(q.stops),
                ("physical oracle",d,rows,edges,cap,q,oracle))
        feasible |= oracle is not None
    require(feasible,"even maximum allocation failed")
    return peak


def checks():
    instances = capacities = 0
    for d in range(5):
        vertices = tuple(range(1,d+1))
        possible = tuple(combinations(vertices,2))
        labels = [tuple(v for v in vertices if mask>>(v-1)&1) for mask in range(1<<d)]
        for m in range(1,4):
            for rows in combinations_with_replacement(labels,m):
                if len(set().union(*rows))<d:
                    continue
                peaks = {}
                for n in range(min(3,len(possible))+1):
                    for edges in permutations(possible,n):
                        if n and edges[:-1] not in peaks:
                            continue
                        h = small(d,rows,edges)
                        if h is not None:
                            if n:
                                require(peaks[edges[:-1]]<=h,"nonmonotone prefix")
                            peaks[edges] = h
                            instances += 1
                            capacities += n+1
    # A triangle cannot build its first edge in three slots, even
    # though immediately outputting that row would then release it.
    tri = ((1,2),(2,3),(1,3))
    require(small(3,tri,tri)==4,"triangle")
    # Each of the first two edges meets two future edges. The sole hole
    # (slot 5) is used twice when the first row is emitted at stage 1.
    square = ((1,2),(3,4),(1,3),(2,4))
    require(small(4,square,square)==5,"reused result")
    q = profile(4,[0]*5,square,(1,2,4,8),5)
    prog,stages = distribute(4,[0]*5,square,(1,2,4,8),q,5)
    require(q.stops==(1,4) and prog[0][2]==prog[1][2]==5 and len(stages)==2,"recycling")
    # Stage zero can be necessary; outputting after every edge is not.
    line = ((1,2),(2,3))
    rows = ((1,),(2,),(3,))+line
    require(small(3,rows,line)==3,"initial output")
    q = profile(5,[0,1,2,4],line,(8,16),3)
    require(q.stops==(0,2),"delay the second flush")
    # Keeping both substitutions on every eligible row costs five slots.
    # A different design can consume the row (1,3,4) directly.
    fixed = ((1,2),(1,2),(1,3,4),(2,3,4))
    require(small(4,fixed,((1,2),))==4 and small(4,fixed,((1,2),(3,4)))==5,
            "fixed assignments constrain early output")
    print(instances,"tiny fixed assignments,",capacities,"physical table sizes, 4 targeted cases")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",help="exhaustive physical-slot oracle")
    cli.add_argument("--fixtures",action="store_true",help="verify all 42 saved cases")
    cli.add_argument("--verbose",action="store_true",help="one line per fixture")
    args = cli.parse_args()
    if not (args.check or args.fixtures):
        cli.error("specify --check and/or --fixtures")
    if args.check:
        checks()
    if args.fixtures:
        fixtures(args.verbose)

