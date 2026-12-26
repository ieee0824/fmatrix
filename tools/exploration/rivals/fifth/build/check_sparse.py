"""Finite checks for the six-block theorem. Python standard library only."""
from collections import Counter
from itertools import combinations
from math import comb

V = tuple(range(6))
EDGES = tuple(combinations(V,2))

def components(vs, edges):
    remain = set(vs)
    parts = []
    while remain:
        part = {remain.pop()}
        while True:
            nxt = {y for ab in edges if part.intersection(ab) for y in ab if y in remain}
            if not nxt:
                break
            remain.difference_update(nxt)
            part.update(nxt)
        parts.append(part)
    return parts

def graphs():
    counts = Counter()
    for m in (5,6):
        for edge_tuple in combinations(EDGES,m):
            edges = set(edge_tuple)
            if len(components(V, edges)) != 1:
                continue
            forced = {ab for ab in edges if len(components(V,edges-{ab})) > 1}
            cycle = edges-forced
            deg = {v:sum(v in ab for ab in edges) for v in V}
            for v in V:
                vs=set(V)-{v}
                left={ab for ab in edges if v not in ab}
                k=len(components(vs,left))
                if k>=3:
                    break
                if k==2:
                    for ab in left:
                        if len(components(vs,left-{ab}))>2:
                            forced.add(ab)
            else:
                hubs={v for v in V if deg[v]>=3}
                assert max(deg.values())<=3
                assert all(any(v in ab for ab in cycle) for v in hubs)
                assert all(hubs.issubset(ab) for ab in edges-forced)
                if m==5:
                    assert not hubs and len(forced)==5
                elif not hubs:
                    assert len(cycle)==6
                elif len(hubs)==1:
                    assert len(cycle) in (3,4,5)
                    assert len(forced)==4
                elif len(hubs)==2:
                    assert len(forced)>=5
                else:
                    assert len(hubs)==3 and len(cycle)==3
                    for v in hubs:
                        far={t for t in V if t!=v and tuple(sorted((t,v))) not in edges}
                        assert len(far)==2 and tuple(sorted(far)) not in edges
                counts[len(cycle),len(hubs)] += 1
    assert counts[0,0]==360 and counts[6,0]==60
    print("labelled graphs (cycle length, hubs)",sorted(counts.items()))

def cost():
    rows=0
    for c in (3,4,5):
        # Hub 0, cycle 0,1,...,c-1, tail 0,c,...,5.
        fixed=[(i,i+1) for i in range(1,c-1)]+[(0,c)]+[(i,i+1) for i in range(c,5)]
        assert len(fixed)==4
        best=None
        ties=[]
        for big in combinations(V,2):
            n=tuple(21+int(v in big) for v in V)
            a=n[0]
            start=sum(n[i]*n[j] for i,j in fixed)
            for q in range(a+1):
                for h in range(a-q+1):
                    rows+=1
                    other=a-q-h
                    W=start+h*n[1]+other*n[c-1]+32*q
                    M=q*(a-1)-comb(q,2)+(h*other if c==5 else 0)
                    b=W-M
                    if best is None or b<best:
                        best=b
                        ties=[]
                    if b==best:
                        ties.append((big,q,h,other))
                    assert b>=2147
                    if b==2147:
                        assert c==5 and q==0 and a==21 and n[c]==22
                        assert sorted(((n[1],h),(n[c-1],other)))==[(21,11),(22,10)]
        print("single hub",c,"minimum W-M",best,"minimisers",len(ties))
        if c==5:print("equality",ties)
    print("cost cases",rows)

def cactus():
    # Two edge-disjoint cycles in a connected graph with n=6, e=7.
    # Test acyclicity of overlap directly on simple cycles.
    from itertools import permutations
    cycles=set()
    for k in range(3,7):
        for path in permutations(V,k):
            cycles.add(frozenset(tuple(sorted((u,v))) for u,v in zip(path,path[1:]+path[:1])))
    counts=Counter()
    for edge_tuple in combinations(EDGES,7):
        edges=set(edge_tuple)
        if len(components(V,edges))!=1:
            continue
        contained=[c for c in cycles if c<=edges]
        if len(contained)!=2 or contained[0]&contained[1]:
            continue
        deg={v:sum(v in e for e in edges) for v in V}
        forced={ab for ab in edges if len(components(V,edges-{ab}))>1}
        for v in V:
            vs=set(V)-{v}
            left={ab for ab in edges if v not in ab}
            k=len(components(vs,left))
            if k>=3:
                break
            if k==2:
                for ab in left:
                    if len(components(vs,left-{ab}))>2:
                        forced.add(ab)
        else:
            sizes=tuple(sorted(map(len,contained)))
            degs=tuple(sorted(deg.values()))
            key=(sizes,degs,len(forced))
            counts[key]+=1
            assert key in (((3,3),(2,2,2,2,3,3),3),
                           ((3,3),(1,2,2,2,3,4),4),
                           ((3,4),(2,2,2,2,2,4),3)),key
    print("two-cycle cactus",sorted(counts.items()))

def ancillary():
    # One endpoint, one group where all but one neighbour is missing,
    # or a full side. High vertices must pay >=32.
    for b in (21,22):
        for c in (21,22):
            for x in range(b+1):
                for y in range(c+1):
                    if x!=b and y!=c and (x<b-1 or y<c-1):
                        continue
                    if (x==b and y<=10) or (y==c and x<=10):
                        continue
                    assert x+y>=32
    # Up to two deleted rows and columns in a missing rectangle.
    bend=[]
    for p in range(23):
        F=min(22*p, 2*p+66+comb(p,2),71*(p+22)//16)
        bend.append(F-9*p)
        assert F-9*p<=44
    assert 2730-568>2147
    assert 2730-22**2-2*44>2147
    print("maximum flank correction",max(bend),"pure cycle lower bound",2730-22**2-2*44)
    # Exact cardinality checks in the row obstructions.
    def separated(*groups):
        cost=0
        for g in groups:
            t=sum(x//3 for x in g)
            cost+=t+(sum(g)-3*t+1)//2
        assert sum(map(sum,groups))==16 and cost>=8
    separated((1,),(1,),(4,5,5))
    separated((1,),(1,),(1,),(13,))
    separated((1,),(4,5),(1,5))
    separated((1,),(4,),(1,5,5))
    separated((1,),(1,2),(1,11))
    for a in range(3):
        for b in range(3-a):
            separated((1,)+(2,)*a,(1,)+(2,)*b,(10,)+(2,)*(2-a-b))
    print("all checks passed")

if __name__=="__main__":
    graphs()
    cactus()
    cost()
    ancillary()
