#!/usr/bin/env python3
"""No packages, I/O, timing or repository dependencies. Run python3 -B check_multiway.py."""
from collections import Counter
from itertools import combinations, product
from math import comb
from random import Random

def construct(sizes, circle):
    cells, pos = [], 0
    for length in sizes:
        cells.append(tuple(range(pos,pos+length)))
        pos += length
    pairs, triples = [], []
    for i,c in enumerate(cells):
        pairs.extend(combinations(c,2))
        triples.extend(combinations(c,3))
        if i>0:
            pairs.extend(product(cells[i-1],c))
    if circle:
        assert len(cells)>=3
        pairs.extend(product(cells[0],cells[-1]))
    return cells,pairs,triples

def partition(res, triples, circle, slots):
    # res is a list of cells containing at most two unassigned columns each.
    if circle and () in res:
        j=res.index(())
        res=res[j+1:]+res[:j+1]
    pieces=list(triples)
    run=[]
    for cell in res+[()]:
        if cell:
            run.extend(cell)
        else:
            pieces.extend(tuple(sorted(run[j:j+2])) for j in range(0,len(run),2))
            run=[]
    used=len(pieces)
    assert used<=slots
    while len(pieces)<slots:
        a=next(a for a in pieces if len(a)>1)
        pieces.remove(a)
        pieces.extend((a[:-1],a[-1:]))
    return used,pieces

def check(sizes, circle, slots, d=16):
    cells,pairs,triples=construct(sizes,circle)
    n=sum(sizes)
    assert 0<=d-2*slots<=2
    extra=d-2*slots
    cut=len(triples)//2
    table=triples[:cut]+pairs+[(x,) for x in range(n)]+triples[cut:]
    index={e:i for i,e in enumerate(table)}
    assert len(index)==len(table)
    # Two overlapping dictionaries with fixed base offsets. Extra triples use
    # the whole triple pool via a separate namespace for the 7-slot variant.
    width=(len(table)-cut-1).bit_length()
    bytriple={e:i for i,e in enumerate(triples)}
    bypair={e:i for i,e in enumerate(pairs)}
    fullbits=extra*(len(triples)-1).bit_length()
    fullbits+=(slots-extra)//2*2*width+((slots-extra)%2)*(len(pairs)-1).bit_length()
    rng=Random(181)
    b=[(-128,127,rng.randrange(-128,128),rng.randrange(-128,128)) for _ in range(n)]
    def total(w):
        return tuple(sum(b[x][i] for x in w) for i in range(4))
    values={}
    for a in sorted(table,key=len):
        values[a]=b[a[0]] if len(a)==1 else tuple(x+y for x,y in zip(values[a[:-1]], b[a[-1]]))
        assert values[a]==total(a)
    def roundtrip(pieces):
        t,p,s=([a for a in pieces if len(a)==i] for i in (3,2,1))
        assert len(t)-len(s)==extra
        decoded=[triples[bytriple[t.pop()]] for _ in range(extra)]
        if len(p)%2:
            decoded.append(pairs[bypair[p.pop()]])
        bundles=list(zip(p[::2],p[1::2]))+[(a,b) if index[a]<cut else (b,a) for a,b in zip(t,s)]
        for a,b in bundles:
            i,j=index[a],index[b]-cut
            assert 0<=i<1<<width and 0<=j<1<<width
            code=(j<<width)|i
            decoded.extend((table[code%2**width],table[cut+(code>>width)]))
        return decoded
    total_rows=0
    residuals=Counter()
    weighted=Counter()
    # A residue r_j contributes x^0*C(n_j,r_j)+x^1*C(n_j,r_j+3)+...
    # The coefficient of x^t counts rows from which t triples were removed.
    coeffs={(size,r): [comb(size,k) for k in range(r,size+1,3)] for size in set(sizes) for r in range(3)}
    for r in product(range(3),repeat=len(sizes)):
        remainder=d-sum(r)
        if remainder<0 or remainder%3: continue
        t=remainder//3
        h=[1]
        left=t
        res,full=[],[]
        for c,k in zip(cells,r):
            v=coeffs[len(c),k]
            h=[sum(h[i]*v[j-i] for i in range(max(0,j-len(v)+1),min(j+1,len(h)))) for j in range(t+1)]
            use=min(left,(len(c)-k)//3)
            left-=use
            full.extend(c[i:i+3] for i in range(0,3*use,3))
            res.append(c[3*use:3*use+k])
        if not h[t]: continue
        assert left==0
        row=sorted(x for a in full+res for x in a)
        used,pieces=partition(res,full,circle,slots)
        decoded=roundtrip(pieces)
        assert len(decoded)==slots
        assert len(row)==len(set(row))==d and sorted(x for a in decoded for x in a)==row
        assert tuple(sum(values[e][i] for e in decoded) for i in range(4))==total(row)
        residuals[used]+=1
        weighted[used]+=h[t]
        total_rows+=h[t]
    assert total_rows==comb(n,d)
    print(f'{sizes=} {circle=} {slots=}  P={len(pairs)} T={len(triples)} N={n} table={len(table)} * 8 = {8*len(table)}B bits={fullbits}')
    print('residue classes',sum(residuals.values()),dict(sorted(residuals.items())))
    print('rows',total_rows,dict(sorted(weighted.items())))

if __name__=='__main__':
    check([12,13,13,13,13]*2,True,8)
    check([15]+[14]*7+[15],False,8)
    check([22]+[21]*4+[22],False,7)
