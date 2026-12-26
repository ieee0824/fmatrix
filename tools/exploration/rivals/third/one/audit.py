"""Independent local checks for the adaptive necessary conditions. Python 3.9+."""
from functools import lru_cache
from itertools import combinations, product
from math import comb


def minimum(counts, edges, arrows, own):
    # Generic multiset partition, independently of adaptive.cpp's matching.
    n = len(counts)
    atoms = [(i,) for i in range(n)]
    atoms.extend((i, i) for i in range(n))
    atoms.extend(edges)
    atoms.extend((i, i, i) for i in own)
    atoms.extend((i, i, j) for i, j in arrows)
    buckets = [[] for _ in counts]
    for atom in atoms:
        vector = tuple(atom.count(i) for i in range(n))
        for i in set(atom):
            buckets[i].append(vector)

    @lru_cache(None)
    def rec(state):
        if not any(state):
            return 0
        i = next(i for i,v in enumerate(state) if v)
        return 1+min(rec(tuple(a-b for a,b in zip(state,t))) for t in buckets[i]
                     if all(a>=b for a,b in zip(state,t)))
    return rec(counts)


def verify_two_doubles():
    # Remaining count 2,2,1,1,1. All graphs on the five active slots.
    failed = 0
    all_edges = tuple(combinations(range(5),2))
    for m in range(1<<len(all_edges)):
        e = tuple(edge for j,edge in enumerate(all_edges) if m>>j&1)
        if minimum((2,2,1,1,1),e,(),())<=4:
            continue
        failed += 1
        assert minimum((8,5,1,1,1),e,(),(0,1))>=8
    assert failed>0
    print('two doubles: checked',1<<len(all_edges),'graphs, failed remainders',failed)


def verify_four():
    # Independent four slots. -1 denotes an arrow to an unoccupied slot.
    rows = [x for x in product(range(12),repeat=4) if sum(x)==16]
    worst = [x for x in rows if sum((a+2)//3 for a in x)>7]
    assert all(sum((a+2)//3 for a in x)==8 and all(a%3==1 for a in x) for x in worst)
    cases = 0
    for f in product(range(-1,4),repeat=4):
        if any(i==j for i,j in enumerate(f)):continue
        dest = [j for j in f if j!=-1]
        if len(dest)!=len(set(dest)):continue
        cases += 1
        if len(dest)<=2:
            i,j=[i for i,y in enumerate(f) if y==-1][:2]
            x=tuple(7 if k in (i,j) else 1 for k in range(4))
            assert minimum(x,(),[(k,y) for k,y in enumerate(f) if y!=-1],range(4))==8
        else:
            for x in worst:
                assert any(1+sum((a-2*(k==i)-(k==y)+2)//3 for k,a in enumerate(x))<=7
                           for i,y in enumerate(f) if y!=-1 and x[i]>=2 and x[y]>=1)
    print('four independent slots:',cases,'local injections,',len(rows),'rows,',len(worst),'tight rows')


def verify_exception():
    # Order v,w,a,b. Slots a,b are only allowed a single selected point.
    # The two forced singletons in K are external to this four-slot graph.
    tickets = [x for x in product(range(11),range(12),range(2),range(2)) if sum(x)==14]
    all_edges=tuple(combinations(range(4),2))
    valid=0
    for m in range(1<<len(all_edges)):
        e = tuple(edge for j,edge in enumerate(all_edges) if m>>j&1)
        predicted = ((2,3) in e and ((0,2) in e or (1,2) in e)
                     and ((0,3) in e or (1,3) in e))
        possible = all(minimum(x,e,((1,0),),(0,1))<=5 for x in tickets)
        assert predicted == possible,(e,predicted,tickets)
        valid+=int(possible)
    assert valid==18
    print('two isolated slots, exceptional case:',len(tickets),'allocations,',valid,'of 64 graphs fit')


def check_extension_counts():
    for q in (3,4):
        from itertools import combinations_with_replacement
        assert sum(1 for _ in combinations_with_replacement(range(24),q))==comb(23+q,q)
    print('multiset frequencies',comb(26,3),comb(27,4))


def verify_triples():
    def cycles(n,limit):
        if n==0:yield ()
        for k in range(min(n,limit),1,-1):
            for rest in cycles(n-k,k):
                yield (k,)+rest
    rows=0
    for shape in cycles(12,12):
        f=[]
        for k in shape:
            start=len(f)
            f.extend(start+(j+1)%k for j in range(k))
        for i in range(12):
            for cross in (0,1):
                x=[1]*12
                x[i],x[f[i]]=3-cross,cross
                v=next(j for j in range(12) if j not in (i,f[i],f.index(i)))
                x[v]+=3
                points=[j for j,n in enumerate(x) for _ in range(n)]
                designated={u for u,a in enumerate(points) if a in (i,f[i])}
                assert len(points)==16 and len(designated)==3
                table=[]
                for t in combinations(range(16),3):
                    s=[points[z] for z in t]
                    if any(s.count(j)==3 or (s.count(j)==2 and f[j] in s) for j in set(s)):
                        table.append(set(t))
                table.remove(designated)
                assert all(a&b for a,b in combinations(table,2))
                rows+=1
    assert rows==504
    print('all triples required:',rows,'witnesses')


if __name__=='__main__':
    verify_triples()
    verify_two_doubles()
    verify_four()
    verify_exception()
    check_extension_counts()
