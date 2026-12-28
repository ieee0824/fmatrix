"""Independent one-way emission audit for a 255-slot table of positive sums.

A fixed prefix assigns logical IDs on the left. Physical writes may reuse an
older sum once its users have all been emitted. No timing or device access.
"""
import argparse
from collections import Counter, defaultdict
from hashlib import sha256
from itertools import combinations, islice
from struct import pack
from random import Random

from reclaim_review import (assignment, cases, load_frame, original, phase_charge, lists_from_columns,
                            schedule, table_cost)
from reclaim_limit import row_masks


def fixed_rows(old, edges, order=None):
    """The left assignment is frozen before the right instructions move."""
    final, hits = assignment(old, edges)
    assert all(hits)
    if order is not None:
        assert sorted(order) == list(range(len(edges)))
        edges = [edges[i] for i in order]
        hits = [hits[i] for i in order]
    return final, edges, hits


def inventory(old, edges, m, order=None):
    """Peak width after the next write and before any new output.

    Old items with future reads stay live. At a checkpoint output every
    row that needs no future result. A prior checkpoint of -1 means that
    even rows of completion time zero have not yet been emitted.
    """
    final, edges, hits = fixed_rows(old,edges,order)
    n = len(edges)
    children = [0]*len(old)
    for j,(x,y) in enumerate(edges,1):
        children[x] = children[y] = j
    suffix = [0]*(n+1)
    for j in reversed(range(n)):
        suffix[j] = suffix[j+1] | hits[j]
    allrows = (1<<m)-1
    def need(h,j):
        assert -1 <= h < j <= n
        pending = allrows if h<0 else suffix[h]
        cut = max(0,h)
        old_count = sum(bool(last>j or users & pending)
                        for users,last in zip(final,children,strict=True))
        return old_count + sum(bool(users & pending) for users in hits[:cut]) + j-cut
    return final, edges, hits, children, suffix, need


def staged(old, edges, m, *, order=None, few=False, check=False, brute=False,
           proposal=None, trace=None, allowed=None):
    """One-way staged emission. Return None if even earliest output fails.

    No spill slots or re-computation. Every sum is materialized, including
    the value consumed immediately after the store. Positions are global.
    """
    final,edges,hits,last,suffix,need = inventory(old,edges,m,order)
    used = final+hits
    n, cap = len(edges),len(old)-1
    deadline = last+[0]*n
    live = {i:i for i in range(1,cap+1)}
    available = set()
    assignment_slots = []
    written = set()
    pending = (1<<m)-1
    stops = []
    batches = []
    rows_early = 0
    changed = 0
    previous = -1
    work = 0
    if check:
        widths = row_masks(used,pending)
    def emit(j, rows):
        nonlocal pending,rows_early,previous,work
        assert rows and rows & pending == rows and not rows & suffix[j]
        assert j > previous
        if check:
            # All logical IDs requested by this batch still have a physical cell.
            restored = [0]*len(old)
            for u,users in enumerate(used):
                take = users & rows
                if not take:
                    continue
                assert u in live
                if u < len(old):
                    assert live[u]==u
                    ids = (u,)
                else:
                    assert live[u]==assignment_slots[u-len(old)]
                    ids = edges[u-len(old)]
                for v in ids:
                    assert not restored[v] & take
                    restored[v] |= take
            assert restored == [mask & rows for mask in old]
            hist = {t:(bits&rows).bit_count() for t,bits in widths.items() if bits&rows}
            work += phase_charge(hist)+table_cost(j-max(0,previous))
        stops.append(j)
        if trace is not None:
            batches.append(rows)
        rows_early += rows.bit_count() if j<n else 0
        pending ^= rows
        previous = j

    def retire(j):
        free = [u for u in live if deadline[u]<=j and not (used[u] & pending)]
        for u in free:
            available.add(live.pop(u))
    for j,(x,y) in enumerate(edges,1):
        assert live[x]==x and live[y]==y
        retire(j)
        if check and not few and allowed is None:
            assert need(previous,j)==len(live)+1
        if proposal is not None and j-1 in proposal:
            rows = pending & ~suffix[j-1]
            emit(j-1,rows if allowed is None else (rows & allowed))
            retire(j)
        if not available:
            assert proposal is None
            eligible = pending & ~suffix[j-1]
            if allowed is not None:
                eligible &= allowed
            candidates = []
            for u in live:
                users = used[u] & pending
                if deadline[u]<=j and not users & ~eligible:
                    assert users
                    candidates.append((users.bit_count(),u))
            if not candidates:
                assert allowed is not None or need(j-1,j)>cap
                return None
            u = min(candidates)[1]
            emit(j-1,used[u]&pending if few else eligible)
            retire(j)
            assert available
        z = min(available)
        available.remove(z)
        live[cap+j] = z
        assignment_slots.append(z)
        changed += z in written
        written.add(z)
        assert len(live)+len(available)==cap
    if pending:
        emit(n,pending)
    assert not pending
    if trace is not None:
        trace.update(stops=tuple(stops),slots=tuple(assignment_slots),batches=tuple(batches))
    if brute:
        assert n <= 10 and not few
        choices = []
        for subset in range(1<<n):
            prev = -1
            for j in range(1,n+1):
                if subset & (1<<(j-1)):
                    prev = j-1
                if need(prev,j)>cap:
                    break
            else:
                choices.append(subset.bit_count()+1)
        assert choices and len(stops) == min(choices)
    return Counter(stages=len(stops),early=rows_early,reused=changed,
                   charge=work,terms=sum(x.bit_count() for x in used))


def charge(t):
    """Per-row instruction positions, group positions and bytes."""
    return ((5,15,20,24)[t] if t < 4 else 10+4*t+(t+3)//4,
            15 if t==0 else 12 if t<=3 else 13,
            2+(2 if t in (1,2) else 4*((t+3)//4)))


def price(old, edges, m, *, order=None, brute=False):
    """Optimize checkpoint positions, always emitting all completed rows.

    A no-op checkpoint can be removed since adjacent aligned table calls
    can then be combined and there is no change in the pending row set.
    """
    final,edges,hits,last,suffix,need = inventory(old,edges,m,order)
    n,cap = len(edges),len(old)-1
    full = (1<<m)-1
    widths = row_masks(final+hits,full)
    profile = []
    for j in range(n+1):
        active = (suffix[j-1] if j else full) ^ suffix[j]
        profile.append([(w,(mask&active).bit_count()) for w,mask in widths.items()
                        if mask & active])
    states = {-1:(0,2,0,())}
    for h in range(-1,n):
        if h not in states:
            continue
        # Live after the previous output. All future children must retain
        # their original addresses even if they have no direct users.
        pending = full if h<0 else suffix[h]
        drops = Counter()
        live = 0
        for v,mask in enumerate(final):
            if mask & pending:
                live += 1
            elif last[v]>max(h,0):
                live += 1
                drops[last[v]] += 1
        live += sum(bool(mask & pending) for mask in hits[:max(h,0)])
        initial,space,stages,path = states[h]
        hist = Counter()
        running,stored = 13,2
        for j in range(h+1,n+1):
            if j:
                live += 1-drops[j]
                if brute:
                    assert live == need(h,j)
                if live > cap:
                    break
            if not profile[j]:
                continue
            for t,c in profile[j]:
                prev = hist[t]
                hist[t] += c
                extra = (hist[t]+255)//256 - (prev+255)//256
                unit,group,width = charge(t)
                running += unit*c + group*extra
                stored += width*c + 2*extra
            if brute:
                assert running == phase_charge(hist)
            gap = j-max(h,0)
            assert gap <= cap-1
            proposal = (initial+running+table_cost(gap),
                        space+stored+((3*gap+3)&~3),
                        stages+1,path+(j,))
            if j not in states or proposal < states[j]:
                states[j] = proposal
    if brute:
        assert n <= 10
        best = None
        for subset in range(1<<n):
            prior = -1
            val = size = 0
            size += 2
            steps = []
            for j in range(n+1):
                if j and need(prior,j)>cap:
                    break
                if j<n and not (subset>>j&1):
                    continue
                ready = (full if prior<0 else suffix[prior]) ^ suffix[j]
                if not ready:
                    break
                hist = {t:(a&ready).bit_count() for t,a in widths.items() if a&ready}
                gap = j-max(prior,0)
                val += phase_charge(hist)+table_cost(gap)
                size += 2+((3*gap+3)&~3)
                size += sum(c*charge(t)[2]+2*((c+255)//256) for t,c in hist.items())
                steps.append(j)
                prior = j
            else:
                key = val,size,len(steps),tuple(steps)
                best = key if best is None else min(best,key)
        assert states.get(n) == best
    return states.get(n)


def prefix(old, edges, m):
    """An inserted command consumes two old inputs still live at every prior
    write. Any feasible extension can therefore be truncated before it."""
    lo,hi = 0,len(edges)+1
    while lo+1<hi:
        mid = (lo+hi)//2
        if staged(old,edges[:mid],m) is None:
            hi = mid
        else:
            lo = mid
    return lo


def prefix_prices(old, edges, m, H, n):
    """One group per width (split at 256), one table call, one output stage.

    This is an admissible floor on the price of each prefix. Only options
    that might tie or beat the best complete plan need the exact interval DP.
    """
    _,hits = assignment(old,edges[:n])
    classes = row_masks(old,(1<<m)-1)
    floor = []
    for j in range(n+1):
        if j:
            delta = hits[j-1]
            next_classes = defaultdict(int)
            for t,used in classes.items():
                if used & delta:
                    assert t>0
                    next_classes[t-1] |= used & delta
                if used & ~delta:
                    next_classes[t] |= used & ~delta
            classes = next_classes
        hist = {t:mask.bit_count() for t,mask in classes.items()}
        floor.append(phase_charge(hist)+table_cost(j))
    longest = price(old,edges[:n],m)
    assert longest and floor[n] <= longest[0]
    # Exactly one output suffices for the prefix H.
    assert floor[H] == staged(old,edges[:H],m,check=True)["charge"]
    best = (*longest,n)
    exact = 1
    for j in sorted(range(n),key=lambda i:floor[i]):
        if floor[j]>best[0]:
            break
        found = price(old,edges[:j],m)
        exact += 1
        assert found and floor[j]<=found[0]
        best = min(best,(*found,j))
    return longest,best,exact,floor


def as_columns(rows, k=128):
    masks = [0]*k
    for i,row in enumerate(rows):
        for v in row:
            masks[v-1] |= 1<<i
    return masks


def validate_training(rows, family):
    """Build the exact old dictionary from raw rows; no synthetic old IDs.

    Every intended raw pair has higher support than every outsider.
    Chosen pairs are never present together within a row. Each pair left
    adjacent to a derived term still has support below the initial cutoff.
    """
    direct = as_columns(rows)
    assert 2*max(x.bit_count() for x in direct) < len(rows)
    counts = Counter(p for row in rows for p in combinations(sorted(row),2))
    assert all(len(set(row))==len(row) for row in rows)
    cutoff = min(counts[p] for p in family)
    assert cutoff>=11 and all(q<cutoff or p in family for p,q in counts.items())
    assert all(sum(p in family for p in combinations(sorted(row),2))<=1 for row in rows)
    base = sorted(family,key=lambda p:(-counts[p],p))
    assert len(base) == 127
    old = original(direct,base)
    available = [x for x in range(1,len(old)) if old[x]]
    extra = {(x,y):(old[x]&old[y]).bit_count() for x,y in combinations(available,2)}
    assert max(extra.values()) < cutoff
    todo = sorted([e for e,v in extra.items() if v>=11],key=lambda e:(-extra[e],e))
    # Check explicitly that the chosen pairs in each row do not conflict,
    # so every accepted edge sees its full original count.
    final,hits = assignment(old,todo)
    assert all(v.bit_count()==extra[e] for e,v in zip(todo,hits,strict=True))
    return old,base,todo,final,hits


def train_path():
    """A physical example with a 4-vertex path and a busy initial table."""
    s = lambda i:1+(i+45)%128
    family = {(i,i+1) for i in range(1,128)}
    rows = [p for p in sorted(family) for _ in range(64)]
    rows.extend((i,i+1,s(i)) for i in range(1,128) for _ in range(11))
    rows.extend([(2,3,s(1))]*12+[(3,4,s(0))]*11)
    old,base,todo,_,hits = validate_training(rows,family)
    m = len(rows)
    p = lambda i:129+base.index((i,i+1))
    assert todo[0] == (s(1),p(2)) and len(todo)==129
    assert all(old[1:]) and not schedule(old,todo)
    assert staged(old,todo,m) is None
    moved = todo.index((s(1),p(1)))
    order = [moved]+[i for i in range(len(todo)) if i!=moved]
    assert assignment(old,[todo[i] for i in order])[1] == [hits[i] for i in order]
    plan = staged(old,todo,m,order=order,check=True)
    assert plan and sum(x.bit_count() for x in hits)==1420
    _,_,_,_,_,need = inventory(old,todo,m)
    assert need(0,1)==256
    print("ordered counterexample",m,"rows",len(todo),"writes",dict(plan))


def train_negative():
    """Eleven hits but more length groups. Even a one-step program can lose."""
    rng = Random(1109)
    family = set(islice(combinations(range(111,129),2),127))
    rows = [p for p in sorted(family) for _ in range(13)]
    for w in range(2,23,2):
        rows.append([1,2]+rng.sample(range(3,111),w-2))
        rows.append(rng.sample(range(3,111),w))
    old,_,todo,_,hits = validate_training(rows,family)
    assert todo==[(1,2)] and hits[0].bit_count()==11
    assert len(schedule(old,todo)) == 1
    longest,best,_,floor = prefix_prices(old,todo,len(rows),1,1)
    assert best[-1]==0 and floor[0]<floor[1] and floor[1]==longest[0]
    print("negative",len(rows),"rows",floor)






def branch_budget(users,ready,seed,initial,limit,passes=10):
    """Rigorous interval with a bounded binary search on support inclusion.

    Each branch asks whether an entire support is present in the early set.
    Empty supports are free. The r-th positive release must be available by
    the first deadline that needs r such releases. The projection onto
    positive releases is both necessary and sufficient.
    """
    from heapq import heappush, heappop
    deadlines=[]
    empty=0
    for j in range(1,len(ready)):
        empty+=sum(not users[v] for v in ready[j])
        if j-empty>len(deadlines):
            deadlines.append(j)
    if not deadlines:
        return 0,0,0
    slots=[]
    stage=[]
    a=1
    for j in deadlines:
        new=[v for x in range(a,j+1) for v in ready[x] if users[v]]
        slots.extend(new)
        stage.append(new)
        a=j+1
    best=seed
    nodes=0

    def lower_bound(needed,ban,lower,remaining):
        nonlocal best,nodes
        forced=needed.bit_count()
        lower=max(lower,forced)
        if remaining<1 or lower>=best.bit_count():
            return lower
        nodes+=1
        # A support already contained in needed cannot be excluded in this
        # branch. Treating such a branch as infeasible needs no price bound.
        if any(not users[v]&~needed for v in ban):
            return best.bit_count()
        choice=[v for v in slots if v not in ban]
        weights=[0]*len(users)
        order=[0]*len(users)
        trials=[]
        for b in range(1,passes+1):
            covered=needed
            for v in sorted(choice,key=lambda u:-order[u]):
                weights[v]+=(users[v]&~covered).bit_count()
                covered|=users[v]
            heap=[]
            charge=0
            selected=[]
            proposal=needed
            for vs in stage:
                for v in vs:
                    if v not in ban:
                        heappush(heap,(weights[v],v))
                if not heap:
                    return best.bit_count()
                w,v=heappop(heap)
                charge+=w
                order[v]+=1
                proposal|=users[v]
                if users[v]&~needed:
                    selected.append(v)
            if proposal.bit_count()<best.bit_count():
                best=proposal
            lower=max(lower,forced+(charge+b-1)//b)
            if lower>=best.bit_count():
                return lower
            trials.extend(selected)
        if not trials or remaining==1:
            return lower
        # Split on an often selected large support. Either branch may
        # truncate, but in that case its inherited lower bound is retained.
        counts=Counter(trials)
        v=max(counts,key=lambda u:(counts[u]*(users[u]&~needed).bit_count(),-u))
        left=lower_bound(needed,ban|{v},lower,remaining//2)
        right=lower_bound(needed|users[v],ban,lower,remaining-1-remaining//2)
        return min(left,right)

    answer=lower_bound(0,set(),initial,limit)
    return min(answer,best.bit_count()),best,nodes


def row_budget(old,edges,m, *, rounds=128, brute=False, stops=None):
    """Bound the fewest distinct rows emitted before the last write.

    For a set E of early rows, value v may leave just when its last source
    read has happened, all of its users have finished and all belong to E.
    A forward schedule therefore requires j eligible distinct releases by
    each write j. This is a minimum-union objective with nested constraints.
    """
    final,edges,hits,children,suffix,_ = inventory(old,edges,m)
    n=len(edges)
    users=final+hits
    release=children+[0]*n
    ready=[[] for _ in range(n+1)]
    for v in range(1,len(users)):
        # Find the first command before which all users can be output.
        lo,hi=0,n+1
        while lo+1<hi:
            mid=(lo+hi)//2
            if users[v] & suffix[mid-1]:
                lo=mid
            else:
                hi=mid
        if stops is not None and users[v]:
            hi=next(s+1 for s in stops if s>=hi-1)
        release[v]=max(hi,release[v])
        if release[v]<=n:
            ready[release[v]].append(v)

    def marginal():
        active=set()
        union=0
        for j in range(1,n+1):
            active.update(ready[j])
            if not active:
                return None
            v=min(active,key=lambda u:((users[u]&~union).bit_count(),u))
            active.remove(v)
            union |= users[v]
        return union

    grow=marginal()
    if grow is None:
        return None
    if not n:
        return (0,0,0,0,0)
    free=0
    for j in range(1,n+1):
        free+=sum(not users[v] for v in ready[j])
        if free<j:
            break
    else:
        assert grow==0
        return (0,0,0,0,0)
    assert grow
    avail=[v for v in range(1,len(users)) if release[v]<=n]
    weights,selected=Counter(),Counter()
    best=grow
    lower=0
    # Integer dual certificates. Across b passes each row pays at most b.
    # Prefer previously selected values, but any split gives a valid bound.
    for b in range(1,rounds+1):
        paid=0
        for v in sorted(avail,key=lambda u:(-selected[u],u)):
            weights[v]+=(users[v]&~paid).bit_count()
            paid|=users[v]
        active=set()
        charge_sum=meeting=0
        for j in range(1,n+1):
            active.update(ready[j])
            v=min(active,key=lambda u:(weights[u],u))
            active.remove(v)
            selected[v]+=1
            charge_sum+=weights[v]
            meeting|=users[v]
        lower=max(lower,(charge_sum+b-1)//b)
        if meeting.bit_count()<best.bit_count():
            best=meeting
        if lower==best.bit_count():
            break
    assert 0<=lower<=best.bit_count()<=grow.bit_count()
    # A saturated prefix forces every release it contains. Factor those
    # users out before a bounded branch calculation on the remainder.
    forced=cut=0
    seen=[]
    for j in range(1,n+1):
        seen.extend(ready[j])
        if len(seen)==j:
            cut=j
    for j in range(1,cut+1):
        for v in ready[j]:
            forced |= users[v]
    assert not forced & ~best
    if lower<best.bit_count() and n-cut<=2:
        candidates=[v for v in avail if release[v]>cut]
        for group in combinations(candidates,n-cut):
            if any(t>j for j,t in enumerate(sorted(release[v] for v in group),cut+1)):
                continue
            trial=forced
            for v in group:
                trial |= users[v]
            if trial.bit_count()<best.bit_count():
                best=trial
        lower=best.bit_count()
    if lower<best.bit_count():
        off=forced.bit_count()
        limit=127 if stops is not None else 31 if len(avail)<180 else 9
        lower,best,_=branch_budget([mask&~forced for mask in users],ready,
                                  best&~forced,max(0,lower-off),limit,
                                  32 if stops is not None else 10)
        lower+=off
        best|=forced
    witness=staged(old,edges,m,check=True,allowed=best,proposal=stops)
    assert witness and witness["early"]<=best.bit_count()
    if brute:
        optimum=m
        for candidate in range(1<<m):
            if candidate.bit_count()>=optimum:
                continue
            seen=0
            for j in range(1,n+1):
                seen+=sum(not users[v]&~candidate for v in ready[j])
                if seen<j:
                    break
            else:
                result=staged(old,edges,m,check=True,allowed=candidate)
                assert result["early"]<=candidate.bit_count()
                optimum=result["early"]
        assert lower<=optimum<=witness["early"]
    return lower,grow.bit_count(),witness["early"],witness["stages"],witness["charge"]


def minimum_example():
    rows = [(1,)]*2+[(2,3)]*3+[(4,5,6,7),(4,6,7),(5,6,7)]+[(6,)]*4+[(7,)]*4
    old = [0]+as_columns(rows,7)
    edges=[(4,5),(6,7)]
    early = row_budget(old,edges,len(rows),brute=True)
    assert early[:3]==(3,5,3)
    assert staged(old,edges,len(rows),few=True,check=True)["early"]==5
    print("early rows lower/local/witness",early[:3])


def check_small():
    rng = Random(25510)
    nchecks = feasible = sampled = 0
    assert all(table_cost(i+j)<=table_cost(i)+table_cost(j)
               for i in range(257) for j in range(257-i))
    for q in range(3,10):
        pairs = list(combinations(range(1,q+1),2))
        for _ in range(30):
            rng.shuffle(pairs)
            source = pairs[:min(8,len(pairs))]
            rows = source+[tuple(v for v in range(1,q+1) if rng.randrange(2))
                           for _ in range(9)]
            old = [0]+as_columns(rows,q)
            m = len(rows)
            full = prefix(old,source,m)
            if full and m<=15 and sampled<40:
                row_budget(old,source[:full],m,rounds=3,brute=True)
                sampled += 1
            for j in range(len(source)+1):
                result = staged(old,source[:j],m,brute=True,check=True)
                low = staged(old,source[:j],m,few=True,check=True)
                dp = price(old,source[:j],m,brute=True)
                assert bool(result) == bool(low) == bool(dp) == (j<=full)
                if dp:
                    assert dp[0] <= result["charge"] and dp[2]>=result["stages"]
                    assert dp[0] == staged(old,source[:j],m,proposal=dp[-1],check=True)["charge"]
                    feasible += 1
                nchecks += 1
    print("small",nchecks,"feasible",feasible,"early subsets",sampled)
    train_path()
    train_negative()
    minimum_example()
    late_examples()


def verify_orders(c,old,edges,n):
    """Recheck the two feasible reorderings found by emit_order."""
    import emit_order
    name=c.name
    policy={"pairs512-corpus-uci-mushroom":"replay_forward",
            "pairs512-corpus-mnist-5":"replay_backward"}
    if name not in policy:
        return
    g=emit_order.Job(c.masks,c.edges,c.m)
    order=emit_order.order_choices(g)[policy[name]]
    final,permuted,hits=fixed_rows(old,edges,order)
    assert assignment(old,permuted)==(final,hits) and n<len(edges)
    run=staged(old,edges,c.m,order=order,check=True)
    dp=price(old,edges,c.m,order=order)
    assert dp and staged(old,edges,c.m,order=order,proposal=dp[3],check=True)["charge"]==dp[0]
    print("reorder",name,policy[name],len(edges),dict(run),dp)


def encoded_trace(digest,key,m,old,edges,trace):
    """Rebuild all sorted physical selector bytes without reading emit_fixed."""
    final,hits=assignment(old,edges)
    masks=final.copy()
    digest.update(key.encode()+b"\0"+pack("<HH",len(edges),len(trace["stops"])))
    for (x,y),z,users in zip(edges,trace["slots"],hits,strict=True):
        digest.update(bytes((x,y,z)))
        assert not masks[z]&users
        masks[z]|=users
    rows=lists_from_columns(masks,m)
    assert sum(map(len,rows)) == sum(v.bit_count() for v in final+hits)
    for stop,mask in zip(trace["stops"],trace["batches"],strict=True):
        digest.update(pack("<HH",stop,mask.bit_count()))
        while mask:
            bit=mask&-mask
            i=bit.bit_length()-1
            digest.update(pack("<HB",i,len(rows[i]))+rows[i])
            mask^=bit



def late_price(old,edges,m, *, passes=24, small=False):
    """How many original edge-row incidences must *any* subsequence lose?

    Look just after a prefix, allowing all completed outputs. Each unfinished
    row has q original future incidences. Freeing even one of its old IDs
    costs all q, freeing only b past sums costs at least min(q,b).
    """
    final,edges,hits,last,suffix,_=inventory(old,edges,m)
    cap,n=len(old)-1,len(edges)
    # Locate cuts with many forced labels before choosing any prices.
    change=[0]*(n+1)
    for v,users in enumerate(final+hits):
        lo,hi=0,n+1
        while lo+1<hi:
            mid=(lo+hi)//2
            if users&suffix[mid-1]:
                lo=mid
            else:
                hi=mid
        first=max(0,v-cap)
        end=max(lo,last[v] if v<=cap else 0)
        if end>first:
            change[first]+=1
            change[end]-=1
    excess=0
    peaks=[]
    for cut,inc in enumerate(change):
        excess+=inc
        if excess>cap:
            peaks.append((excess-cap,cut))
    if not peaks:
        return 0,0
    check=set()
    # One peak in each quarter and the first overloaded cut, not a claim
    # that overlooked cuts or different prices would give weaker bounds.
    for i in range(4):
        choices=[x for x in peaks if i*n<=4*x[1]<(i+1)*n]
        if choices:
            check.add(max(choices))
    check.add(peaks[0])
    if small:
        check=set(peaks)
    best=0
    position=0
    for shortage,cut in sorted(check):
        pending=suffix[cut]
        remaining,parts=assignment(old,edges[:cut])
        items={v:mask&pending for v,mask in enumerate(remaining+parts) if mask&pending}
        assert len(items)-cap==shortage
        planes=[]
        for left in hits[cut:]:
            i=0
            while left:
                if i==len(planes):
                    planes.append(0)
                left,planes[i]=left&planes[i],left^planes[i]
                i+=1
        pts=Counter()
        times=Counter()
        labels=list(items)
        for rep in range(1,passes+1):
            current=planes[:]
            paid=0
            for v in sorted(labels,key=lambda v:(-times[v],v<=cap,v)):
                users=items[v] & ~paid
                if not users:
                    continue
                if v<=cap:
                    pts[v]+=sum((users&b).bit_count()<<i for i,b in enumerate(current))
                    paid|=users
                else:
                    # At most one per past incidence. Saturated rows can
                    # have all their remaining budget already spent.
                    positive=0
                    for b in current:
                        positive |= b
                    pay=users&positive
                    pts[v]+=pay.bit_count()
                    debt=pay
                    for i,b in enumerate(current):
                        if not debt:
                            break
                        current[i]^=debt
                        debt &= ~b
                    assert not debt
            assert sum(pts.values())<=rep*sum(x.bit_count() for x in hits[cut:])
            erased=sorted(labels,key=lambda v:pts[v])[:shortage]
            times.update(erased)
            proof=(sum(pts[v] for v in erased)+rep-1)//rep
            if proof>best:
                best,position=proof,cut
    return best,position


def late_examples():
    """Enumerate every possible retained incidence in small inputs.

    Only this lower bound drops the minimum-frequency condition.
    """
    rng=Random(445)
    cases_small=nonzero=0
    for _ in range(48):
        k=rng.choice((4,5,6))
        ordered=list(combinations(range(1,k+1),2))
        rng.shuffle(ordered)
        ordered=ordered[:rng.randrange(3,7)]
        rows=ordered+[tuple(v for v in range(1,k+1) if rng.randrange(2)) for _ in range(2)]
        m=len(rows)
        old=[0]+as_columns(rows,k)
        _,hits=assignment(old,ordered)
        events=[(j,1<<i) for j,take in enumerate(hits) for i in range(m) if take>>i&1]
        if len(events)>10:
            continue
        floor,_=late_price(old,ordered,m,small=True,passes=5)
        minloss=len(events)
        for mask in range(1<<len(events)):
            if len(events)-mask.bit_count()>=minloss:
                continue
            chosen=[0]*len(ordered)
            for h,(i,bit) in enumerate(events):
                if mask>>h&1:
                    chosen[i]|=bit
            remaining=old.copy()
            for (x,y),users in zip(ordered,chosen,strict=True):
                remaining[x]^=users
                remaining[y]^=users
            active=set()
            for j,users in enumerate(chosen):
                if not users:
                    continue
                pending=0
                for v in chosen[j:]:
                    pending|=v
                active={v for v,x in enumerate(remaining+chosen[:j+1]) if x&pending}
                for edge,u in zip(ordered[j+1:],chosen[j+1:],strict=True):
                    if u:
                        active.update(edge)
                if len(active)>k:
                    break
            else:
                minloss=len(events)-mask.bit_count()
        assert floor<=minloss
        cases_small+=1
        nonzero+=int(floor>0)
    print("lost-use bounds",cases_small,"positive",nonzero)


def audit_drop(c,old,edges,alternate=False):
    """Verify a competing row-sacrifice plan against frozen old masks.

    In particular every selected edge-row incidence must be a subset of
    the original occurrence set. Equal numerical outputs alone would not
    establish this constraint.
    """
    from emit_drop import advanced,plan,reordered
    p=advanced(c) if alternate else plan(c)
    if alternate and p.H>255:
        reordered_case,_=reordered(c)
        _,hits=assignment(old,edges)
        reordered_hits=assignment(old,reordered_case.edges)[1]
        assert dict(zip(edges,hits,strict=True)) == dict(zip(reordered_case.edges,reordered_hits,strict=True))
        edges=reordered_case.edges
    where={edge:j for j,edge in enumerate(edges)}
    assert len(where)==len(edges)
    _,original_hits=assignment(old,edges)
    remaining=old.copy()
    selected=[0]*len(edges)
    slots=list(range(len(old)))
    done=prev=work=terms=0
    size=((18+2*c.d+3)&~3)+2
    last=-1
    for stage in p.stages:
        count=stage.stop-prev
        assert 0<=count<=254 and stage.rows
        for x,y,z in p.program[prev:stage.stop]:
            j=where[x,y]
            assert j>last and slots[x]==x and slots[y]==y and 1<=z<=255
            slots[z]=-1-j
            last=j
        hist=Counter()
        for i,ids in stage.rows:
            mask=1<<i
            assert 0<=i<c.m and not done&mask
            done |= mask
            hist[len(ids)]+=1
            terms+=len(ids)
            for pos in ids:
                v=slots[pos]
                if v<0:
                    j=-v-1
                    assert original_hits[j]&mask and not selected[j]&mask
                    selected[j]|=mask
                    logical=edges[j]
                else:
                    logical=(v,)
                for q in logical:
                    assert remaining[q]&mask
                    remaining[q]^=mask
        work+=phase_charge(hist)+table_cost(count)
        size+=2+((3*count+3)&~3)+sum(2*((k+255)//256)+k*charge(t)[2] for t,k in hist.items())
        prev=stage.stop
    assert done==(1<<c.m)-1 and not any(remaining)
    assert prev==len(p.program)==sum(bool(x) for x in selected)
    assert all(v.bit_count()>=11 for v in selected if v)
    assert terms==p.terms==sum(u.bit_count() for u in old)-sum(v.bit_count() for v in selected)
    return dict(drop=work,drop_left=size,drop_terms=terms,drop_stages=len(p.stages),
                drop_loss=sum(u.bit_count() for u in original_hits)-sum(v.bit_count() for v in selected))


def panels(verbose, cross, bounds, orders, drop, alternate):
    totals = defaultdict(Counter)
    digest = sha256()
    if cross:
        import emit_fixed
        reference = iter(emit_fixed.cases())
    for row,saved in cases():
        m = int(row["m"])
        _,base,_,_,old,edges = load_frame(row,saved)
        H = len(schedule(old,edges))
        n = prefix(old,edges,m)
        assert H<=n<=len(edges)
        trace = {}
        run = staged(old,edges[:n],m,check=True,trace=trace)
        encoded_trace(digest,row["case"],m,old,edges[:n],trace)
        few = staged(old,edges[:n],m,check=True,few=True)
        dp,best,exact,floor = prefix_prices(old,edges,m,H,n)
        assert run["stages"]<=few["stages"] and run["stages"]<=dp[2]
        assert dp[0] <= run["charge"] and floor[n] <= few["charge"]
        assert few["terms"] == run["terms"]
        check = staged(old,edges[:n],m,proposal=dp[3],check=True)
        assert check["charge"]==dp[0] and check["stages"]==dp[2]
        got = staged(old,edges[:best[4]],m,proposal=best[3],check=True)
        assert got["charge"]==best[0]
        if cross:
            c=next(reference)
            p=emit_fixed.solve(c)
            assert c.name==row["case"] and p.n==n and p.terms==run["terms"]
            assert tuple(s.stop for s in p.stages)==trace["stops"]
            assert tuple(z for x,y,z in p.program)==trace["slots"]
            if orders:
                verify_orders(c,old,edges,n)
        before = sum(v.bit_count() for v in old)
        _,allhits = assignment(old,edges)
        fixed = before-sum(v.bit_count() for v in allhits[:H])
        counts = dict(cases=1, m=m, old=before, static=fixed, finish=run["terms"],
                      H=H,n=n,full=int(n==len(edges)),extra=int(n>H),
                      fill=len(edges),inc=fixed-run["terms"],freed=run["reused"],
                      stages=run["stages"], early=run["early"], few_early=few["early"],
                      few_stages=few["stages"], few_lower=int(few["charge"]<run["charge"]),
                      old_cost=floor[0], static_cost=floor[H], floor=floor[n],
                      run_cost=run["charge"], few_cost=few["charge"],
                      dp=dp[0], dp_stages=dp[2], dp_early=check["early"],
                      dp_left=dp[1]+((18+2*len(base)+3)&~3),
                      best=best[0], best_n=best[4], exact=exact,
                      noinc=int(n>H and run["charge"]>=floor[H]),
                      smaller=int(n>best[4]), inc_dp=int(dp[0]<run["charge"]))
        if alternate:
            counts.update({key.replace("drop","alternate"):value
                           for key,value in audit_drop(c,old,edges,True).items()})
        if drop:
            counts.update(audit_drop(c,old,edges))
            loss_bound,cut = late_price(old,edges,m)
            assert loss_bound<=counts["drop_loss"]
            counts.update(loss_bound=loss_bound)
        if bounds:
            bound = row_budget(old,edges[:n],m)
            assert bound[1]==few["early"]
            if n>H:
                pinned=row_budget(old,edges[:n],m,stops=trace["stops"])
                assert pinned and pinned[3]==run["stages"]
                assert pinned[2]>=bound[0] and pinned[2]<=run["early"]
                counts.update(pin_low=pinned[0],pin_grow=pinned[1],pin_early=pinned[2],pin_cost=pinned[4])
            else:
                counts.update(pin_low=0,pin_grow=0,pin_early=0,pin_cost=run["charge"])
            counts.update(low=bound[0], feasible=bound[2],
                          equal=int(bound[0]==bound[2]), cheap=int(bound[0]==bound[1]))
        band = row["band"]
        if band.startswith("piece"):
            band = "pieces"
        elif band not in ("public","columns"):
            band = "other"
        for key in (band,"all"):
            totals[key].update(counts)
        if verbose:
            print(row["case"],dict(counts),trace["stops"],dp[3])
    if cross:
        assert next(reference,None) is None
    print("stage-sha256",digest.hexdigest())
    assert digest.hexdigest()=="c11b99a393d1f3018098acdaa98218f618a0f1691c41c6923c87d1a558dca6ca"
    if bounds:
        assert totals["all"]["pin_low"]==totals["all"]["pin_early"]==21005
    for key,summary in totals.items():
        print(key,dict(summary))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    parser.add_argument("--fixtures",action="store_true")
    parser.add_argument("--verbose",action="store_true")
    parser.add_argument("--cross",action="store_true",help="compare emit_fixed stop and slot sequences")
    parser.add_argument("--bounds",action="store_true",help="minimum early-row certificates")
    parser.add_argument("--orders",action="store_true",help="check the two additional feasible orderings")
    parser.add_argument("--drop",action="store_true",help="verify the alternate four-slot plan")
    parser.add_argument("--alternate",action="store_true",help="audit replay-ordered partial use")
    options = parser.parse_args()
    if options.check or not options.fixtures:
        check_small()
    if options.fixtures:
        panels(options.verbose,options.cross or options.orders or options.drop or options.alternate,
               options.bounds,options.orders,options.drop,options.alternate)
