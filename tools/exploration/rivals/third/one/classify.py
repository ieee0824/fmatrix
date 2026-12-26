"""Classify every graph passing the adaptive necessary conditions.
A slot can have any width >=10. Python 3.9+, standard library only.
"""
from collections import Counter
from itertools import combinations, product
from math import comb
from pathlib import Path

def partitions(n, top):
    if n==0:
        yield ()
    for i in range(min(n,top),1,-1):
        for rest in partitions(n-i,i):
            yield (i,)+rest

def read():
    path=Path(__file__).with_name('survivors.log')
    records={}
    current=[]
    for row in path.read_text().splitlines():
        tokens=row.split()
        if row.startswith('survivor '):
            current.append(tuple(map(int,tokens[1:])))
        if not row.startswith('cycles '):continue
        j=tokens.index('visits')
        tag=tuple(map(int,tokens[1:j]))
        assert tag not in records and tokens[-1]=='complete'
        kv=dict(zip(tokens[j:-1:2],map(int,tokens[j+1:-1:2])))
        assert kv['forcedOK']==len(current)
        assert kv['optional']==0
        records[tag]=kv,current
        current=[]
    assert not current and set(records)==set(partitions(12,12))
    assert all(tag==(2,)*6 or not graphs for tag,(stats,graphs) in records.items())
    totals={k:sum(s[k] for s,_ in records.values()) for k in
            ('visits','leaves','forcedOK','within_budget','extensions','optional','valid')}
    print('cycle types',len(records),'totals',totals)
    return records[(2,)*6][1]

def classify(adj):
    assert len(adj)==12
    def edge(i,j):
        return bool(adj[i]>>j&1)
    assert all(0<=a<4096 and not edge(i,i) for i,a in enumerate(adj))
    assert all(edge(i,j)==edge(j,i) for i,j in combinations(range(12),2))
    assert sum(bin(a).count('1') for a in adj)==50
    parts=[(i,i+1) for i in range(0,12,2) if edge(i,i+1)]
    assert len(parts)==5
    for i,j in parts:
        assert adj[i]|(1<<i)==adj[j]|(1<<j)
    u,v=[k for k in range(12) if not edge(k,k^1)]
    assert u^1==v
    blocks=[(u,)]+parts+[(v,)]
    graph=[]
    for i,a in enumerate(blocks):
        neis=[]
        for j,b in enumerate(blocks):
            if i==j:continue
            flags={edge(x,y) for x in a for y in b}
            assert len(flags)==1
            if flags.pop():neis.append(j)
        assert len(neis)==2
        graph.append(neis)
    order=[0,graph[0][0]]
    while True:
        v,prev=order[-1],order[-2]
        w,=[w for w in graph[v] if w!=prev]
        if not w:break
        assert w not in order
        order.append(w)
    assert len(order)==7
    h=order.index(6)
    return min(h,7-h)

def compositions(n,k):
    if k==1:
        yield (n,)
        return
    for v in range(n+1):
        for y in compositions(n-v,k-1):
            yield (v,)+y

def widths(h):
    # A path around the 7-cycle has one-slot blocks at offsets 0 and h.
    pattern=tuple(1 if i==0 or i==h else 2 for i in range(7))
    offsets=[sum(pattern[:i]) for i in range(8)]
    best,graphs,count=99999,Counter(),0
    for x in compositions(8,12):
        count+=1
        sizes=tuple(10*v+sum(x[a:b]) for v,a,b in zip(pattern,offsets,offsets[1:]))
        costs=sum(comb(n,2)+n*sizes[i-1] for i,n in enumerate(sizes))
        costs+=comb(sizes[0]+sizes[h],3)+sum(comb(n,3) for i,n in enumerate(sizes) if i not in (0,h))
        costs+=128
        if costs<best:best=costs;graphs.clear()
        if costs==best:graphs[sizes]+=1
    assert count==comb(19,8)
    print('distance',h,'width placements',count,'minimum',best,'minimising cycle widths',dict(graphs))
    return best,set(graphs)

def check_pairing():
    # Every possible remainder in the original six blocks gives <=7 terms.
    for h in (2,3):
        total=0
        for r in product(range(3),repeat=7):
            if r[0]+r[h]>2 or (16-sum(r))%3:continue
            total+=1
            j=r.index(0) if 0 in r else 0
            singles=parity=0
            for v in r[j:]+r[:j]:
                if not v: singles+=parity;parity=0
                else:parity^=v%2
            singles+=parity
            c=(16-sum(r))//3+(sum(r)+singles)//2
            assert 6<=c<=7
        assert total==486

if __name__=='__main__':
    graphs=read()
    types=Counter(classify(a) for a in graphs)
    assert types=={2:24,3:24}
    print('seven-cycle distances',dict(types))
    check_pairing()
    b2,w2=widths(2)
    b3,w3=widths(3)
    a=(10,22,11,21,21,21,22)
    assert b2==11977<b3 and w2=={a,(a[2],a[1],a[0],*a[:2:-1])}
