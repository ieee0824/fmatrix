"""Integer-only, additive-cost planner with no DP frontier or stored hulls.

A Python verification model. Metadata sizes in the note are for the proposed
32-bit representation, not for Python objects. Only the 26 development rows
read by trit_global_budget.source() are used.
"""
from itertools import combinations_with_replacement, product
from math import gcd
from random import Random
from typing import NamedTuple

from trit_global_budget import (Panel, cohorts, examples, mixed, solve as oracle,
                                source, tighter)


def indices(mask):
    while mask:
        flag = mask & -mask
        yield flag.bit_length()-1
        mask ^= flag


def pareto(a):
    # Only one small mask is retained. Remove exact duplicates by input ID.
    return sum(1 << j for j,(b,c,_) in enumerate(a)
               if not any(d<=b and t<=c and (d,t,i)<(b,c,j)
                          for i,(d,t,_) in enumerate(a)))


def support(a,mask,g,w):
    """Indices of minimum and maximum bytes on a supporting line."""
    left = right = -1
    z = None
    for j in indices(mask):
        b,c,_ = a[j]
        v = w*c+g*b
        if z is None or v<z:
            z = v
            left = right = j
        elif v==z:
            if b<a[left][0]:
                left = j
            if b>a[right][0]:
                right = j
    return left,right


def below(v,base,step):
    # Largest aligned value <= v. A zero step means a singleton.
    if not step:
        return base if base<=v else None
    return v-(v-base)%step


class Result(NamedTuple):
    cost: int
    size: int
    ids: tuple
    initial: int
    core: int
    nodes: int
    scans: int
    depth: int
    hits: int


def exact(p,budget,slots=0,lattice=True,adaptive=True,exchange=True):
    """Return the lexicographic optimum (cost,bytes) and a witness.

    The input candidates must be nonnegative. A mask is held per menu.
    A fixed-size direct-mapped dominance cache is entirely optional.
    """
    assert budget>=0 and slots>=0 and not (slots and exchange)
    assert all(b>=0 and c>=0 for x in p for b,c,_ in x.items)
    n = len(p)
    p = list(p)
    order = list(range(n))
    mask = [pareto(x.items) for x in p]
    if not all(mask):
        return None
    initial = sum(v.bit_count()>1 for v in mask)
    core = initial
    nodes = scans = peak = hits = 0
    pick = [0]*n
    cache = [None]*slots
    best = None

    def improve(b,c):
        nonlocal best
        if best is None or (c,b)<best[:2]:
            original = [0]*n
            for t,k in enumerate(order):
                original[k] = pick[t]
            best = (c,b,tuple(original))

    def relax(i,paid,cost):
        # Work on the suffix i..n-1. Find one unresolved fractional tile.
        nonlocal scans
        scans += 1
        x1,x2,y1,y2 = paid,paid,cost,cost
        db = dc = 0
        for t in range(i,n):
            a = p[t].items
            j,k = support(a,mask[t],1,0)[0],support(a,mask[t],0,1)[0]
            b,c,_ = a[j]
            x1 += b
            y1 += c
            x2 += a[k][0]
            y2 += a[k][1]
            pick[t] = k
            if lattice:
                for v in indices(mask[t]):
                    db = gcd(db,a[v][0]-b)
                    dc = gcd(dc,c-a[v][1])
        if x1>budget:
            return None
        cap = below(budget,x1,db) if lattice else budget
        if x2<=cap:
            improve(x2,y2)
            return None
        # The end points (x1,y1),(x2,y2) bracket cap. The optimum
        # supporting price is obtained by intersecting their two lines.
        while True:
            scans += 1
            g,w = y1-y2,x2-x1
            assert g>0 and w>0
            d = gcd(g,w)
            g,w = g//d,w//d
            lo,hi,cl,ch = paid,paid,cost,cost
            for t in range(i,n):
                a = p[t].items
                j,k = support(a,mask[t],g,w)
                lo += a[j][0]
                cl += a[j][1]
                hi += a[k][0]
                ch += a[k][1]
                pick[t] = j
            if lo<=cap<=hi:
                break
            if lo>cap:
                assert lo<x2
                x2,y2 = lo,cl
            else:
                assert x1<hi
                x1,y1 = hi,ch
        z = w*cl+g*lo
        assert z==w*ch+g*hi
        # First spend the free space on points on the supporting line.
        # If space remains, try alternatives above the line as well.
        used,price = lo,cl
        pivot = None
        for same in (True,False):
            if used==cap:
                break
            for t in range(i,n):
                a = p[t].items
                b,c,_ = a[pick[t]]
                j = pick[t]
                for v in indices(mask[t]):
                    d,q,_ = a[v]
                    if same and pivot is None and d-b>cap-used and g*d+w*q==g*b+w*c:
                        pivot=t
                    if d-b<=cap-used and q<a[j][1] and (not same or g*d+w*q==g*b+w*c):
                        j = v
                used += a[j][0]-b
                price += a[j][1]-c
                pick[t] = j
        improve(used,price)
        win,size,_ = best
        # Any strict lexicographic improvement is either cheaper, or as
        # cheap and strictly smaller. Both terms include the fixed prefix.
        cheaper = below(win-1,y1,dc) if lattice else win-1
        tiecap = min(size-1,cap)
        if lattice:
            tiecap = below(tiecap,x1,db)
        delta = -1
        if cheaper is not None:
            delta = max(delta,w*cheaper+g*cap-z)
        if tiecap is not None and (not lattice or not dc or (win-y1)%dc==0):
            delta = max(delta,w*win+g*tiecap-z)
        if delta<0:
            return None
        assert pivot is not None
        return g,w,delta,pivot

    def possible(i,line):
        g,w,delta,_ = line
        a = p[i].items
        j,_ = support(a,mask[i],g,w)
        target = w*a[j][1]+g*a[j][0]+delta
        return sum(1<<v for v in indices(mask[i]) if w*a[v][1]+g*a[v][0]<=target)

    def pair(i):
        a = p[i].items
        j,k = indices(mask[i])
        if a[j][0]>a[k][0]:
            j,k = k,j
        return j,k,a[k][0]-a[j][0],a[j][1]-a[k][1]

    def canonical(i,options):
        # If two binary upgrades are interchangeable, choose the smaller
        # original index first. Strict dominance follows by an exchange.
        if not exchange or mask[i].bit_count()!=2:
            return options
        lo,hi,w,g = pair(i)
        for t in range(i):
            if mask[t].bit_count()!=2:
                continue
            a,b,d,c = pair(t)
            if pick[t]==a and d<=w and c>=g and (d<w or c>g or order[t]<order[i]):
                options &= ~(1<<hi)
            if pick[t]==b and w<=d and g>=c and (w<d or g>c or order[i]<order[t]):
                options &= ~(1<<lo)
        return options

    # At the root, delete expensive options until the bound stabilizes.
    while True:
        line = relax(0,0,0)
        if line is None:
            core = 0
            break
        changed = False
        for i in range(n):
            valid = possible(i,line)
            if mask[i]!=valid:
                changed = True
                mask[i] = valid
        if not changed:
            core = sum(v.bit_count()>1 for v in mask)
            break

    if core:
        # Depth first. A frame stores just the tile and remaining choices.
        # Rolling the cost and byte totals back avoids two int64s per frame.
        stack = []
        i = spent = cost = 0
        while True:
            while i<n and mask[i].bit_count()==1:
                pick[i] = mask[i].bit_length()-1
                b,c,_ = p[i].items[pick[i]]
                spent += b
                cost += c
                i += 1
            if spent<=budget:
                if i==n:
                    improve(spent,cost)
                else:
                    hit = False
                    if slots and n<=32:
                        left = sum(1<<order[j] for j in range(i,n))
                        slot = (left*2654435761+spent)%slots
                        old = cache[slot]
                        if old and old[0]==left and old[1]<=spent and old[2]<=cost:
                            hits += 1
                            hit = True
                        else:
                            cache[slot] = left,spent,cost
                    if not hit:
                        nodes += 1
                        q = relax(i,spent,cost)
                        if q:
                            if adaptive:
                                j = q[3]
                                for a in (p,mask,order,pick):
                                    a[i],a[j] = a[j],a[i]
                            candidates = canonical(i,possible(i,q))
                            if candidates:
                                stack.append((i,candidates))
                                peak = max(peak,len(stack))
            if not stack:
                break
            t,options = stack.pop()
            while i>t:
                i -= 1
                b,c,_ = p[i].items[pick[i]]
                spent -= b
                cost -= c
            j = next(indices(options))
            options ^= 1 << j
            if options:
                stack.append((t,options))
            pick[t] = j
            b,c,_ = p[t].items[j]
            spent += b
            cost += c
            i = t+1
    if best is None:
        return None
    return Result(*best,initial,core,nodes,scans,peak,hits)

# Keep arguments small enough for the environment used by the Go test.
LIMITS = (0,1,4,16,64,256,1_000_000)


def driver(p,tests):
    from json import dumps,loads
    from os import environ
    from subprocess import run
    from trit_global_budget import ROOT
    data = dict(Tiles=[[dict(Bytes=b,Cost=t) for b,t,_ in tile.items] for tile in p],
                Cases=[dict(Rows=ids,Budget=budget) for ids,budget in tests],Limits=LIMITS)
    env = dict(environ,TRIT_SECANT_CASES=dumps(data,separators=(",",":")))
    proc = run(["go","test","-count=1","-run","^TestSecantDriver$","-v","./internal/tritbudget"],
               cwd=ROOT,env=env,text=True,capture_output=True)
    if proc.returncode:
        raise RuntimeError(proc.stderr+proc.stdout[-2000:])
    out = {}
    for line in proc.stdout.splitlines():
        if line.startswith("TRIT_SECANT "):
            _,i,node,raw = line.split(" ",3)
            out[int(i),int(node)] = loads(raw)
    assert len(out)==len(tests)*len(LIMITS)
    return out


def check(label,p,tests,go,compare=False):
    stats = []
    for ids,cap in tests:
        rows = [p[k] for k in ids]
        q = exact(rows,cap)
        s = oracle(rows,cap)
        assert q[:2]==s[:2]
        pick = [x.items[j] for x,j in zip(rows,q.ids)]
        assert len(q.ids)==len(rows)
        assert sum(v[0] for v in pick)==q.size<=cap and sum(v[1] for v in pick)==q.cost
        stats.append(q)
    print(label,len(tests),"root",sum(x.core==0 for x in stats),
          "initial/core",sum(x.initial for x in stats),sum(x.core for x in stats),
          "nodes sum/max",sum(x.nodes for x in stats),max(x.nodes for x in stats),
          "max scans/depth",max(x.scans for x in stats),max(x.depth for x in stats))
    if compare:
        alt = [exact([p[k] for k in ids],cap,slots=64,exchange=False) for ids,cap in tests]
        assert all(x[:2]==y[:2] for x,y in zip(alt,stats))
        print("  64 cached prefixes instead of exchange",sum(x.nodes for x in alt),max(x.nodes for x in alt))
    if not go:
        return
    out = driver(p,tests)
    print("  budget / exact / optimal / max cost lost / max certificate width")
    for limit in LIMITS:
        proved = correct = gap = width = 0
        for i,((ids,cap),want) in enumerate(zip(tests,stats)):
            q = out[i,limit]
            assert len(q["Choice"])==len(ids)
            items = [p[k].items[j] for k,j in zip(ids,q["Choice"])]
            c,b,lb = q["Cost"],q["Bytes"],q["LowerBound"]
            assert b==sum(x[0] for x in items)<=cap and c==sum(x[1] for x in items)
            assert lb<=want.cost<=c
            assert not q["Exact"] or (c==lb==want.cost and b==want.size)
            assert limit!=LIMITS[-1] or q["Exact"]
            proved += q["Exact"]
            correct += c==want.cost
            gap = max(gap,c-want.cost)
            width = max(width,c-lb)
        print(" ",limit,proved,correct,gap,width)


def boundary():
    # Restrict to the public-reader candidates involved in this switch.
    # The narrow archive uses tile4/tdual4 for plain4/pdual4.
    p = source(4096)
    rows = []
    for i,methods in ((3,{"bytedual2","escaperef","tdual2","tdual4"}),
                      (15,{"five4","tile4"})):
        a = p[i]
        rows.append(Panel(a.name,a.m,tuple(x for x in a.items if x[2] in methods)))
    for k,tail,expected in ((256,0,82481),(257,0,81422),(257,509,82481)):
        cap = 509*((k+3)//4)-tail
        q = exact(rows,cap)
        chosen = [a.items[v][2] for a,v in zip(rows,q.ids)]
        assert q.cost==expected and q.size<=cap
        print("k",k,"tail bytes",tail,"full budget",cap,"selected",chosen,q.cost,q.size)
        for ns in ((1,),(4,),(1,3,4,5,17)):
            weight = sum((n+3)//4 for n in ns)
            scaled = [Panel(a.name,a.m,tuple((b,c*weight,t) for b,c,t in a.items)) for a in rows]
            assert exact(scaled,cap)[:2]==(weight*q.cost,q.size)
    # A common slope can hide an exact subset-sum question. The byte
    # lattice closes the odd gap for even increments.
    raw = [Panel("even",1,((0,w,"base"),(w,0,"large"))) for w in range(2,26,2)]
    q = exact(raw,77)
    u = exact(raw,77,lattice=False)
    assert q[:2]==u[:2]==oracle(raw,77)[:2]
    print("even savings, cap=77: nodes with/without lattice",q.nodes,u.nodes)


def routes():
    """Application-wide intersection of one- and two-column capabilities."""
    # A method is (bytes, available flags, four, one, two). The two
    # short prices are ignored if the corresponding flag is disabled.
    def price(item,enabled):
        _,_,f,x,y = item
        return 2*f+3*(x if enabled&1 else f)+5*(y if enabled&2 else f)

    def constrained(rows,cap,witnesses):
        n = len(rows)
        best = None
        for enabled in range(4):
            choices = [(None,) if (enabled&bit or not witnesses) else range(n)
                       for bit in (1,2)]
            for one,two in product(*choices):
                tiles = []
                for i,row in enumerate(rows):
                    forbidden = (i==one)+2*(i==two)
                    items = tuple((a[0],price(a,enabled),str(j)) for j,a in enumerate(row)
                                  if (a[1]&enabled)==enabled and not a[1]&forbidden)
                    tiles.append(Panel(str(i),1,items))
                q = exact(tiles,cap)
                if q is not None and (best is None or q[:2]<best):
                    best = q[:2]
        return best

    def direct(rows,cap):
        best = None
        for pick in product(*rows):
            enabled = 3
            size = 0
            for a in pick:
                enabled &= a[1]
                size += a[0]
            if size<=cap:
                x = sum(price(a,enabled) for a in pick),size
                if best is None or x<best:
                    best = x
        return best

    rng = Random(1919)
    for monotone in (False,True):
        for _ in range(60):
            n = rng.randrange(1,6)
            rows = []
            for i in range(n):
                a = []
                for j in range(3):
                    f = rng.randrange(1,12)
                    top = f if monotone else 12
                    a.append((rng.randrange(6),rng.randrange(4),f,rng.randrange(top+1),rng.randrange(top+1)))
                rows.append(a)
            cap = 3*n
            assert direct(rows,cap)==constrained(rows,cap,not monotone)
    bad = [[(1,1,2,12,0),(1,0,4,0,0)]]
    assert direct(bad,1)==constrained(bad,1,True)==(40,1)
    assert constrained(bad,1,False)==(20,1)
    print("route flags: 120 small problems; optimistic 20 / actual 40")


def main():
    from argparse import ArgumentParser
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--go",action="store_true",help="verify incumbent, bound and traceback at seven node limits")
    parser.add_argument("--compare",action="store_true",help="check cache-only variant on repeated menus")
    args = parser.parse_args()
    boundary()
    routes()
    for cap in (2048,4096):
        p = source(cap)
        print("work_B",cap)
        pairs = [(ids,sum(p[i].local for i in ids)) for ids in combinations_with_replacement(range(26),2)]
        groups = [(ids,sum(p[i].local for i in ids)) for ids in cohorts(p).values()]
        check("pairs+groups",p,pairs+groups,args.go)
        check("mixed",p,list(mixed(p)),args.go,args.compare)
        check("tighter",p,list(tighter(p)),args.go)
    check("synthetic",*examples(2001),args.go)


if __name__=="__main__":
    main()
