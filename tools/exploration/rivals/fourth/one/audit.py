"""Separate local checks for INTERNAL.md. No dependency on verify.cpp."""
from functools import lru_cache
from itertools import combinations, product
from pathlib import Path
from sys import argv


def injections(k):
    # Source 0 has no available successor. Targets beyond these k+1
    # slots are identified as -1. They can always be distinct.
    for tails in product(range(-1, k+1), repeat=k):
        inside = [v for v in tails if v >= 0]
        if len(set(inside)) != len(inside):
            continue
        if all(i != v for i, v in enumerate(tails, 1)):
            yield (-1, *tails)


def impossible(f, counts, forbidden_pair=None):
    # The prescribed missing two points in 0 are isolated. Grant all
    # other pairs except forbidden_pair, and grant all singles.
    assert counts[0] == 2 and sum(counts) == 16
    assert all(v != 0 or counts[i] <= 1 for i, v in enumerate(f))
    @lru_cache(None)
    def success(r):
        if sum(r) == 2:
            rem = tuple(i for i, n in enumerate(r) for _ in range(n))
            return rem != forbidden_pair
        for i, n in enumerate(r):
            if n < 2:
                continue
            for j in (i, f[i+1]-1):
                if j < 0 or r[j] <= 2*(j == i):
                    continue
                t = list(r)
                t[i] -= 2
                t[j] -= 1
                if success(tuple(t)):
                    return True
        return False
    # Four triples are mandatory in the 14 points outside 0, followed
    # by a single pair. This recursion tests all internal/cross triples.
    return not success(tuple(counts[1:]))


def witnesses():
    checks = [0]*5
    for k in (3,4,5):
        for f in injections(k):
            A = set(range(1,k+1))
            S = {a for a in A if f[a]<0}
            if k==5:
                w = min(a for a in A if f[a]!=0)
                row = [2]+[1]*5
                row[w] = 10
                assert impossible(f,row)
                checks[0]+=1
                continue
            if len(S)>=2:
                a,b = sorted(S)[:2]
                row = [2]+[0]*k
                row[a],row[b],row[min(A-{a,b})] = 8,5,1
                assert impossible(f,row)
                checks[1]+=1
            if k!=4:
                continue
            for v in S:
                w = min(a for a in A-{v} if f[a] not in (0,v))
                row = [2]+[1]*4
                row[v],row[w] = 2,10
                assert impossible(f,row)
                checks[2]+=1
            for a,b in combinations(range(1,5),2):
                avoid = {0,a,b}
                if not ({f[a],f[b]} & avoid):
                    row = [2]+[0]*4
                    row[a]=row[b]=7
                    assert impossible(f,row,(a-1,b-1))
                    checks[3]+=1
                if not ({f[c] for c in A-{a,b}} & avoid):
                    row = [2]+[6]*4
                    row[a]=row[b]=1
                    assert impossible(f,row,(a-1,b-1))
                    checks[4]+=1
    print("local witnesses",checks)


def costs():
    # Minimum edge counts under the independent-set exception. For
    # r <= 7, exhibiting a 4-subset of independent vertices suffices.
    for r,m in ((5,2),(6,3),(7,5)):
        V = range(r)
        sets = [set(combinations(q,2)) for q in combinations(V,4)]
        for edges in combinations(combinations(V,2),m-1):
            assert any(s.isdisjoint(edges) for s in sets)
    best = {}
    for h in range(13):
        values=[]
        for r,ell,k in product(range(1,9),range(5),range(12)):
            if k<12-2*r or k>12-r or (h and ell==4):
                continue
            edge = ell==4 or (h and ell==3)
            inside = 2*r-12+k
            extra = int(bool(edge) and r==6 and k==0)
            in_U = min(r,ell-extra)
            edges = {5:2,6:3,7:5}.get(r,0) if inside<=2 else 0
            values.append(8-r+10*k+10*(r-in_U)+edges)
        best[h]=min(values)
        assert best[h] >= 35+10*(h>0)
    print("W lower bounds",best[0],best[1])
    for e in range(26,67):
        limit = 2*e-50 if e<=28 else 13
        vals = []
        for m,h in product(range(1,limit),range(13)):
            if 2*m+3*h>2*e-44 or 5*h>2*e-44:
                continue
            vals.append(9388+100*e-45*m-10*h+best[h])
        assert min(vals)>11977
        if e<=29:
            print("e",e,"excluded m <",limit,"N >=",min(vals))
    print("cost bounds OK, e=26..66")


def partitions(n,hi):
    if not n:
        yield ()
    for v in range(min(hi,n),1,-1):
        for rest in partitions(n-v,v):
            yield (v,*rest)


def logs():
    all_shapes=set(partitions(12,12))
    assert len(all_shapes)==21
    rows={}
    for line in Path("pairs.log").read_text().splitlines():
        t=line.split()
        assert t[0]=="e" and t[2]=="cycles" and t[-1]=="complete",line
        key=(int(t[1]),tuple(map(int,t[3:t.index("low")])))
        assert key not in rows
        rows[key]=tuple(int(t[t.index(c)+1]) for c in
                        ("low","marks","regular","graphs"))
        assert rows[key][-1]==0
    assert set(rows)==set(product((26,27,28),all_shapes))
    for e in (26,27,28):
        totals=tuple(map(sum,zip(*(rows[(e,s)] for s in all_shapes))))
        print("pairs",e,len(all_shapes),"types, low/marks/regular/graphs",totals)
    for e in (26,27,28):
        filename=Path(f"run{e}.log")
        shapes=set()
        totals=[0,0,0]
        for line in filename.read_text().splitlines():
            t=line.split()
            assert t[0]=="cycles" and t[-1]=="complete",line
            shape=tuple(map(int,t[1:t.index("visits")]))
            assert shape not in shapes
            shapes.add(shape)
            stats={k:int(t[t.index(k)+1]) for k in
                   ("visits","marks","low","regular","leaves","survivors")}
            assert stats["marks"]+stats["low"]+stats["regular"]==stats["visits"]
            for j,k in enumerate(("visits","leaves","survivors")):
                totals[j]+=stats[k]
        assert shapes==all_shapes
        assert totals[-2:]==[0,0]
        print("verify",e,len(shapes),"types, visits/leaves/survivors",totals)


if __name__=="__main__":
    witnesses()
    costs()
    if "--logs" in argv:
        logs()
