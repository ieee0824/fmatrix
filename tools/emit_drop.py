"""Spend some future pair uses to release a 2 KiB table slot.

All original matches are computed once in the stored order. An early output
consumes all of its current selectors and gives up its future matches.
The right table never spills or regenerates a value. No timings or writes.
"""
from argparse import ArgumentParser
from collections import Counter
from dataclasses import dataclass, replace
from heapq import heappop, heappush
from itertools import combinations, combinations_with_replacement, product
from struct import iter_unpack, pack
from types import SimpleNamespace

from emit_fixed import Plan, Stage, assignment, cases, distribute, profile, require, solve
from reclaim_limit import row_masks
from reclaim_review import phase_charge, table_cost


def add(bits, mask):
    j = 0
    while mask:
        if j == len(bits):
            bits.append(0)
        bits[j], mask = bits[j] ^ mask, bits[j] & mask
        j += 1


def subtract(bits, mask):
    j = 0
    while mask:
        bits[j], mask = bits[j] ^ mask, ~bits[j] & mask
        j += 1


def score(bits, mask):
    return sum((mask & plane).bit_count() << j for j, plane in enumerate(bits))


@dataclass(frozen=True)
class Picks:
    ids: tuple
    hits: tuple
    events: int = 0
    lost: int = 0
    probes: int = 0


def trim(c, hits, k=1, threshold=11, by_rows=False, capacity=255):
    """Post-consume masks before a blocked write give all slot choices."""
    need = []
    for h in hits:
        add(need, h)
    old = list(c.masks)
    live = (1 << c.m)-1
    indices, used, new = [], [], []
    events = lost = probes = 0

    for j,h in enumerate(hits):
        x,y = c.edges[j]
        take = h & live
        if take.bit_count() >= threshold:
            # Current rows of each live value after consuming this pair.
            old[x] ^= take
            old[y] ^= take
            planes = old + new
            if sum(map(bool, planes)) >= capacity:
                due = 0
                for v in need:
                    due |= v
                # Ready rows cannot lose another match. Consume them
                # before considering sacrifices, as in the fixed profile.
                active = [v & due for v in planes if v]
                emit = live & ~due
                if all(active):
                    blocked = 0
                    options = []
                    for v in set(active):
                        probes += 1
                        if (take & ~v).bit_count() < threshold:
                            continue
                        cost = score(need, v)
                        count = v.bit_count()
                        key = (count, cost) if by_rows else (cost, count)
                        options.append((key, v))
                    for _, v in sorted(options):
                        if v & ~blocked and (take & ~(blocked | v)).bit_count() >= threshold:
                            blocked |= v
                            if sum(not (q & ~blocked) for q in active) >= k:
                                break
                    # In particular either input's post-consume set is
                    # disjoint from take and can be cleared on its own.
                    require(blocked,"no releasable input")
                    emit |= blocked
                    events += 1
                    lost += score(need, blocked)
                live ^= emit
                old = [v & live for v in old]
                new = [v & live for v in new]
                take &= live
                require(take.bit_count() >= threshold and
                        sum(map(bool, old))+sum(map(bool,new)) < capacity, "failed release")
            indices.append(j)
            used.append(take)
            new.append(take)
        subtract(need, h)
    require(not any(need), "residual demand")
    return Picks(tuple(indices), tuple(used), events, lost, probes)


def final_masks(c, picks, capacity=255):
    """Rebuild every terminal mask from the original rows, not the cut trace."""
    left = list(c.masks)
    edges = tuple(c.edges[j] for j in picks.ids)
    for (x,y),h in zip(edges, picks.hits, strict=True):
        require(h and h == (h & left[x] & left[y]), "overlapping assignment")
        left[x] ^= h
        left[y] ^= h
    p = profile(c.m, left, edges, picks.hits, capacity)
    require(p.peak <= capacity and p.stops, "infeasible profile")
    return left, edges, p


def rowbytes(t):
    return (2,4,4)[t] if t < 3 else 2+4*((t+3)//4)


def recover(c, hits, chosen, capacity=255):
    """Latest possible row for each prefix of the accepted matches.

    A missing future pair is still available as two old values until the
    command that reads both of them. A row can wait until a permanent old
    value or an already formed pair it needs would be overwritten.
    """
    left, edges, p = final_masks(c,chosen,capacity)
    program, _ = distribute(c.m,left,edges,chosen.hits,p,capacity)
    keep = list(c.masks)
    for j in chosen.ids:
        x,y = c.edges[j]
        keep[x] ^= hits[j]
        keep[y] ^= hits[j]
    blocked = start = 0
    actual = []
    for stop in p.stops:
        for i in range(start,stop):
            z = program[i][2]
            blocked |= keep[z]
            keep[z] = hits[chosen.ids[i]]
        for i in range(start,stop):
            use = hits[chosen.ids[i]] & ~blocked
            require(not chosen.hits[i] & ~use, "lost a previous match")
            actual.append(use)
        start = stop
    return Picks(chosen.ids,tuple(actual),chosen.events,chosen.lost,chosen.probes)


def reopen(c, hits, chosen, threshold=11, capacity=255):
    """Maximize the number of available pairs independently in each row.

    Keep the first threshold existing users of each sum. Other users may
    replace an expired sum by its two original inputs. All intervals are
    measured in output stages, after that stage's table writes.
    """
    left, edges, p = final_masks(c,chosen,capacity)
    program, _ = distribute(c.m,left,edges,chosen.hits,p,capacity)
    n = len(p.stops)
    now = list(range(capacity+1))
    last = [n-1]*(len(now)+len(program))
    begin, born = 0, []
    for k,stop in enumerate(p.stops):
        for i in range(begin,stop):
            z = program[i][2]
            last[now[z]] = k-1
            now[z] = len(now)+i
            born.append(k)
        begin = stop
    begin_at = [[] for _ in range(n)]
    end_at = [[] for _ in range(n+1)]
    dead = [0]*(n+1)
    pinned = [0]*(n+1)
    direct = list(c.masks)
    best = []
    for i,j in enumerate(chosen.ids):
        x,y = c.edges[j]
        pool = hits[j]
        direct[x] ^= pool
        direct[y] ^= pool
        end = last[len(now)+i]
        old = min(last[x],last[y])
        require(old >= born[i]-1 and end >= born[i], "disconnected intervals")
        dead[1+max(old,end)] |= pool
        begin_at[born[i]].append(pool)
        end_at[end+1].append(pool)
        uses = chosen.hits[i]
        add(best,uses)
        lock = uses
        for _ in range(threshold):
            lock &= lock-1
        lock ^= uses
        pinned[born[i]] |= lock
        dead[1+end] |= lock
    for i,v in enumerate(direct):
        dead[1+last[i]] |= v
    for k in range(n-1,-1,-1):
        pinned[k] |= pinned[k+1]

    # Bit-sliced counts over all rows. When two bits differ the higher
    # differing bit determines the result, independent of lower bits.
    active, improve = [], []
    valid = (1<<c.m)-1
    for k in range(n):
        valid &= ~dead[k]
        for v in end_at[k]:
            subtract(active,v)
        for v in begin_at[k]:
            add(active,v)
        active.extend([0]*(len(best)-len(active)))
        best.extend([0]*(len(active)-len(best)))
        greater = 0
        for a,b in zip(active,best,strict=True):
            greater = (a & ~b) | (greater & ~(a ^ b))
        better = greater & valid & ~pinned[k+1]
        improve.append(better)
        for j,a in enumerate(active):
            best[j] ^= better & (best[j] ^ a)

    suffix = [0]*(n+1)
    for k in range(n-1,-1,-1):
        suffix[k] = suffix[k+1] | improve[k]
    result = []
    for i,j in enumerate(chosen.ids):
        during = suffix[born[i]] ^ suffix[last[len(now)+i]+1]
        use = (chosen.hits[i] & ~suffix[0]) | (hits[j] & during)
        require(use.bit_count()>=threshold, "minimum use")
        result.append(use)
    require(sum(v.bit_count() for v in result)==score(best,(1<<c.m)-1),"row maximum")
    return Picks(chosen.ids,tuple(result),chosen.events,chosen.lost,chosen.probes)


def charge(hist, count):
    work = phase_charge(hist)
    table = table_cost(count)
    groups = sum((n+255)//256 for n in hist.values())
    body = sum(rowbytes(t)*n for t,n in hist.items())
    extra = (3*count+3)&~3
    return Counter(work=work+table, scan=work, setup=table, stages=1, groups=groups,
                   pairs=count, left=body+2*groups+2+extra, rows=sum(hist.values()),
                   terms=sum(t*n for t,n in hist.items()))


def estimate(c, picks, capacity=255):
    left, edges, p = final_masks(c, picks, capacity)
    full = (1 << c.m)-1
    widths = row_masks(left+list(picks.hits), full)
    suffix = [0]*(len(edges)+1)
    for j in range(len(edges)-1,-1,-1):
        suffix[j] = suffix[j+1] | picks.hits[j]
    total = Counter(left=((18+2*c.d+3)&~3)+2, matrices=1)
    pending, start = full, 0
    for stop in p.stops:
        now = pending & ~suffix[stop]
        hist = {t:n for t,mask in widths.items() if (n := (mask & now).bit_count())}
        require(hist and stop-start <= 254, "empty or long stage")
        total.update(charge(hist, stop-start))
        pending ^= now
        start = stop
    require(not pending and total["rows"] == c.m, "missed row")
    total.update(events=picks.events, probes=picks.probes, lost=picks.lost)
    return total


def pack_intervals(requests, size=256):
    """All requests have the same row width, ready <= stage <= last."""
    heap = []
    chosen = []
    for stage, arrivals in enumerate(requests):
        for item in arrivals:
            heappush(heap, item)
        while heap and heap[0][0] == stage:
            chosen.append((stage, tuple(heappop(heap) for _ in range(min(size, len(heap))))))
    require(not heap, "missed deadline")
    return chosen


def reschedule(program, stages):
    """Keep physical writes and stage boundaries. Minimize groups exactly."""
    if len(stages) == 1:
        return stages
    n = len(stages)
    deadlines = [n-1]*256
    pending = {}
    for k in range(n-1,-1,-1):
        for i,ids in stages[k].rows:
            due = min((deadlines[v] for v in ids), default=n-1)
            require(due >= k, "premature overwrite")
            t = len(ids)
            if t not in pending:
                pending[t] = [[] for _ in stages]
            pending[t][k].append((due, i, ids))
        begin = stages[k-1].stop if k else 0
        for _,_,z in program[begin:stages[k].stop]:
            deadlines[z] = k-1
    revised = [[] for _ in stages]
    for requests in pending.values():
        for k,group in pack_intervals(requests):
            revised[k].extend((i,ids) for _,i,ids in group)
    require(all(revised), "empty stage")
    return tuple(Stage(s.stop,tuple(sorted(rows))) for s,rows in zip(stages,revised,strict=True))


def measure(c, picks, capacity=255):
    left, edges, p = final_masks(c,picks,capacity)
    program, first = distribute(c.m,left,edges,picks.hits,p,capacity)
    stages = reschedule(program,first)
    counts = Counter(left=((18+2*c.d+3)&~3)+2, matrices=1)
    begin = 0
    for s in stages:
        counts.update(charge(Counter(len(ids) for _,ids in s.rows),s.stop-begin))
        begin = s.stop
    rough = estimate(c,picks,capacity)
    require(rough['work'] >= counts['work'] and rough['left'] >= counts['left'] and
            rough['terms'] == counts['terms'], "worse after interval packing")
    counts.update(events=picks.events,probes=picks.probes,lost=picks.lost,
                  saving=rough["work"]-counts["work"], merged=rough["groups"]-counts["groups"])
    return counts, program, stages


def plan(c, k=4, threshold=11):
    """Export a chosen schedule for the other scanners. H is the full peak."""
    orig, hits = assignment(c.masks,c.edges)
    full = profile(c.m,orig,c.edges,hits)
    chosen = (Picks(tuple(range(len(hits))),hits) if full.peak<=255
              else trim(c,hits,k,threshold))
    left, edges, p = final_masks(c,chosen)
    program, first = distribute(c.m,left,edges,chosen.hits,p)
    stages = reschedule(program,first)
    terms = sum(map(len,c.old))-sum(h.bit_count() for h in chosen.hits)
    return Plan(full.peak,len(edges),p.peak,terms,program,stages)


def reordered(c):
    """Forward order subject to all replay dependencies, before any cuts."""
    from emit_order import Job
    g = Job(c.masks,c.edges,c.m)
    order = g.forward(g.blockers())
    edges,hits = g.reordered(order)
    require(not g.replay(order),"changed full assignment")
    return replace(c,edges=edges),hits


def advanced(c):
    """A separate experiment. plan(c) stays in the original order."""
    orig, hits = assignment(c.masks,c.edges)
    full = profile(c.m,orig,c.edges,hits)
    if full.peak<=255:
        return plan(c)
    c,hits = reordered(c)
    chosen = reopen(c,hits,trim(c,hits,4))
    left, edges, p = final_masks(c,chosen)
    program, first = distribute(c.m,left,edges,chosen.hits,p)
    stages = reschedule(program,first)
    terms = sum(map(len,c.old))-sum(h.bit_count() for h in chosen.hits)
    return Plan(full.peak,len(edges),p.peak,terms,program,stages)


def verify(c, program, stages, expected):
    """Replay overwrites using real signed lanes and the original row IDs."""
    def number(row):
        return sum(x << (20*i) for i,x in enumerate(row))
    right = [number(r) for r in iter_unpack("<4b",c.right)]
    answer = [number(r) for r in iter_unpack("<4i",c.answer)]
    bias = sum(x for i,x in enumerate(right) if c.origin>>i & 1)
    table = [bias]+[-x if c.origin>>i & 1 else x for i,x in enumerate(right)]
    for x,y in c.base:
        table.append(table[x]+table[y])
    labels = [(v,) for v in range(len(table))]
    done = bytearray(c.m)
    start = words = 0
    for s in stages:
        for x,y,z in program[start:s.stop]:
            require(1<=x<y<=255 and 1<=z<=255 and labels[x]==(x,) and labels[y]==(y,),
                    "overwritten input")
            table[z] = table[x]+table[y]
            labels[z] = (x,y)
        for i,ids in s.rows:
            require(not done[i] and bytes(sorted(v for z in ids for v in labels[z]))==c.old[i],
                    "term partition")
            require(bias+sum(table[z] for z in ids)==answer[i], "signed result")
            done[i] = 1
            words += len(ids)
        start = s.stop
    require(all(done) and start==len(program) and words==expected, "incomplete")


def test_intervals():
    """Compare deadline-first groups to all assignments on three stages."""
    intervals = list(combinations_with_replacement(range(3),2))
    checked = 0
    for n in range(1,8):
        for data in combinations_with_replacement(intervals,n):
            requests = [[],[],[]]
            for i,(a,b) in enumerate(data):
                requests[a].append((b,i))
            got = pack_intervals(requests,2)
            used = set()
            for s,group in got:
                require(0<len(group)<=2,"group capacity")
                for last,i in group:
                    require(i not in used and data[i][0]<=s<=last==data[i][1],"interval")
                    used.add(i)
            best = min(sum((r.count(k)+1)//2 for k in range(3))
                       for r in product(*(range(a,b+1) for a,b in data)))
            require(len(used)==n and len(got)==best,"group optimum")
            checked += 1
    return checked


def example(rows, cap):
    """Greedy most frequent residual old pair, lexicographic ties."""
    old = [0]+[sum(1<<i for i,r in enumerate(rows) if r>>j&1) for j in range(cap)]
    left = old.copy()
    edges = []
    while True:
        w,x,y = min((-(left[x]&left[y]).bit_count(),x,y)
                    for x,y in combinations(range(1,cap+1),2))
        if not w:
            break
        h = left[x]&left[y]
        left[x] ^= h
        left[y] ^= h
        edges.append((x,y))
    return SimpleNamespace(m=len(rows),masks=tuple(old),edges=tuple(edges),d=127)


def nonempty(mask):
    subset = mask
    while subset:
        yield subset
        subset = (subset-1)&mask


def test_reopen(c, hits, chosen, after, cap):
    """Explicit table snapshots, independent of lifetime intervals."""
    left,edges,p = final_masks(c,chosen,cap)
    program, _ = distribute(c.m,left,edges,chosen.hits,p,cap)
    labels = list(range(cap+1))
    best = [-1]*c.m
    start = 0
    for stop in p.stops:
        for j in range(start,stop):
            x,y,z = program[j]
            require(labels[x]==x and labels[y]==y,"source gone")
            labels[z] = cap+1+j
        active = set(labels)
        for r in range(c.m):
            needed = {x for x,u in enumerate(c.masks) if u>>r&1}
            used = 0
            for i,j in enumerate(chosen.ids):
                if not hits[j]>>r&1:
                    continue
                if cap+1+i in active:
                    needed.difference_update(c.edges[j])
                    used += 1
                elif chosen.hits[i]&-chosen.hits[i] == 1<<r:
                    break
            else:
                if needed <= active:
                    best[r] = max(best[r],used)
        start = stop
    actual = [sum(v>>r&1 for v in after.hits) for r in range(c.m)]
    require(actual==best,"different snapshot optimum")


def test_minimal():
    """Four old values, all pair choices in frequency order, small multisets."""
    kinds = [w for w in range(16) if w.bit_count()>=2]
    counts = []
    for m in range(1,5):
        total = blocked = wins = 0
        for data in combinations_with_replacement(kinds,m):
            total += 1
            c = example(data,4)
            left,hits = assignment(c.masks,c.edges)
            if profile(m,left,c.edges,hits,4).peak<=4:
                continue
            blocked += 1
            prefix = 0
            for end in range(1,len(hits)):
                used,mask = assignment(c.masks,c.edges[:end])
                if profile(m,used,c.edges[:end],mask,4).peak>4:
                    break
                prefix += hits[end-1].bit_count()
            for kept in product(*(nonempty(v) for v in hits)):
                if sum(v.bit_count() for v in kept) <= prefix:
                    continue
                old = list(c.masks)
                for (x,y),h in zip(c.edges,kept,strict=True):
                    old[x] ^= h
                    old[y] ^= h
                if profile(m,old,c.edges,kept,4).peak<=4:
                    wins += 1
                    break
            chosen = trim(c,hits,1,1,capacity=4)
            revised = reopen(c,hits,chosen,1,4)
            test_reopen(c,hits,chosen,revised,4)
        counts.append((total,blocked,wins))
    require(counts==[(11,0,0),(66,0,0),(286,10,0),(1001,136,7)],"witness roster")
    return counts


def test_full_width():
    """Lift AB,AB,ACD,BCD to the actual 128 columns and 255 slots."""
    ring = [tuple(sorted((5+i,5+(i+1)%124))) for i in range(124)]
    targets = ring+[(5,7),(6,8),(7,9)]
    raw = [((1,2),129),((1,3,4),1),((2,3,4),1)]
    for j,pair in enumerate(targets):
        single = (5+(j+62)%124,) if j<124 else ()
        raw.append(((3,4)+pair+single,1))
        raw.append((pair,129))
    m = sum(n for _,n in raw)
    columns = Counter()
    for row,n in raw:
        columns.update({v:n for v in row})
    require(m==16641 and max(columns.values())*2<m,"zero center")
    live = [set(row) for row,n in raw]

    def winner():
        counts = Counter()
        for row,(_,n) in zip(live,raw,strict=True):
            for e in combinations(sorted(row),2):
                counts[e] += n
        v = min(counts,key=lambda e:(-counts[e],e))
        for row in live:
            if v[0] in row and v[1] in row:
                row.difference_update(v)
                row.add(129+len(base))
        return v,counts[v]

    base = []
    for j in range(127):
        v,count = winner()
        require(count==130 and v==sorted(targets)[j],"base winner")
        base.append(v)
    old, masks = [], [0]*256
    right = bytes((17*j+41*k)&255 for j in range(128) for k in range(4))
    values = list(iter_unpack("<4b",right))
    answers = bytearray()
    for ids,(row,n) in zip(live,raw,strict=True):
        for v in ids:
            masks[v] |= ((1<<n)-1)<<len(old)
        old.extend([bytes(sorted(ids))]*n)
        answers.extend(pack("<4i",*(sum(values[v-1][k] for v in row) for k in range(4)))*n)
    require(all(masks[1:]),"all old cells must be occupied")
    c = SimpleNamespace(m=m,d=127,masks=tuple(masks),edges=((1,2),(3,4)),
                        old=tuple(old),base=tuple(base),right=right,answer=answers,origin=0)
    left,hits = assignment(c.masks,c.edges)
    final = sorted((-(masks[x]&masks[y]).bit_count(),x,y)
                   for x,y in combinations(range(1,256),2))
    require(final[:2]==[(-129,1,2),(-129,3,4)] and final[2][0]>-11,"extension order")
    fixed = solve(c)
    require(fixed.n==1 and fixed.H==256 and profile(m,left,c.edges,hits).peak==256,
            "full-table obstruction")
    original = estimate(c,Picks((0,),hits[:1]))
    one = trim(c,hits,1)
    result,program,stages = measure(c,one)
    verify(c,program,stages,result["terms"])
    require([v.bit_count() for v in one.hits]==[129,128] and
            original["terms"]-result["terms"]==128 and len(stages)==2 and
            stages[0].rows==((129,bytes((1,3,4))),) and
            tuple(program)==((1,2,1),(3,4,3)),"one sacrificed use")
    return original["work"],result["work"]


def checks():
    print("interval multisets",test_intervals())
    print("four-slot multisets / blocked / strict improvement",test_minimal())
    c = example([3]*22+[13]*11+[14]*11,4)
    old,hits = assignment(c.masks,c.edges)
    require(c.edges==((1,2),(3,4)) and profile(c.m,old,c.edges,hits,4).peak==5,
            "AB CD peak")
    prefix = estimate(c,Picks((0,),hits[:1]),4)
    one = measure(c,trim(c,hits,1,capacity=4),4)[0]
    four = measure(c,trim(c,hits,4,capacity=4),4)[0]
    require((prefix['work'],one['work'],four['work'])==(933,910,933),"cut prices")
    print("AB CD x11: prefix, one, four",prefix['work'],one['work'],four['work'])
    print("128 columns, 255 cells, 16641 rows: prefix, one",*test_full_width())


def audit(c, picks, threshold=11):
    result, program, stages = measure(c,picks)
    verify(c,program,stages,result["terms"])
    require(all(h.bit_count()>=threshold for h in picks.hits),"infrequent edge")
    require(result["terms"]+sum(h.bit_count() for h in picks.hits)==sum(map(len,c.old)),
            "merge accounting")
    return result


def experiment(c, sweep=False, order=False):
    _,hits = assignment(c.masks,c.edges)
    fixed = solve(c)
    base = Picks(tuple(range(fixed.n)),hits[:fixed.n])
    ref = estimate(c,base)
    require(ref["terms"] == fixed.terms,"fixed prefix")
    result = {"prefix":ref}
    rest = fixed.H>255
    four = trim(c,hits,4) if rest else base
    result["four"] = audit(c,four)
    trial = result["four"]
    result["later"] = audit(c,recover(c,hits,four)) if rest else trial
    result["reopen"] = audit(c,reopen(c,hits,four)) if rest else trial
    if sweep:
        for k,f,rows,label in ((1,11,False,"one"),(2,11,False,"two"),(4,11,True,"rows"),
                                (8,11,False,"eight"),(16,11,False,"sixteen"),
                                (8,4,False,"eight_min4"),(8,1,False,"eight_min1")):
            result[label] = audit(c,trim(c,hits,k,f,rows),f) if rest else trial
    if order:
        if rest:
            other,usage = reordered(c)
            selected = trim(other,usage,4)
            result["forward"] = audit(other,selected)
            result["advanced"] = audit(other,reopen(other,usage,selected))
        else:
            result["forward"] = result["advanced"] = trial
    return result


def fixtures(sweep=False, order=False, detail=False):
    totals = {}
    for c in cases():
        data = experiment(c,sweep,order)
        for label,r in data.items():
            for group in (c.band,"all"):
                totals.setdefault((label,group),Counter()).update(r)
        if detail:
            print(c.name," ".join(f"{k}={v['work']}" for k,v in data.items()),flush=True)
    keys = ("matrices","work","scan","setup","left","terms","pairs","stages","groups",
            "saving","merged","events","lost","probes")
    print("rule band"," ".join(keys))
    for (label,group),r in totals.items():
        if group=="all" or label in ("prefix","four","reopen","advanced"):
            print(label,group,*(r[k] for k in keys))
    expected_rows = [("prefix",(12024473,2955890,2147785,120)),
                     ("four",(11189600,2755862,1927913,629)),
                     ("reopen",(11172887,2752082,1923681,628))]
    if order:
        expected_rows.append(("advanced",(11070340,2726960,1897992,673)))
    for label, expected in expected_rows:
        r = totals[label,"all"]
        require((r["work"],r["left"],r["terms"],r["stages"])==expected,label+" fixtures")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures",action="store_true",help="audit stored 42 PMM1 inputs")
    cli.add_argument("--sweep",action="store_true",help="vary retirement count and minimum use")
    cli.add_argument("--order",action="store_true",help="also try a replay-preserving order")
    cli.add_argument("--detail",action="store_true",help="report every input")
    args = cli.parse_args()
    checks()
    if args.fixtures or args.sweep or args.order:
        fixtures(args.sweep,args.order,args.detail)
