"""Unconditionally cover the radius-five ball around a fixed 16-set in 40.

The two mixed-radix designs enumerate local masks, never their Cartesian
product. Run with Python 3.10+.
"""
from itertools import combinations
from math import comb, prod
from random import Random


def points(m):
    while m:
        x=m&-m
        yield x.bit_length()-1
        m ^= x


def masks(lo,n,k):
    for sub in combinations(range(lo,lo+n),k):
        yield sum(1<<j for j in sub)


def ball(n):
    for j in range(6):
        yield from masks(0,n,j)


def priority15():
    # The carry is empty or a single inside point. For an outside fixed
    # mask of weight j, only h[5-j] is needed in the second table.
    h=[{0} for _ in range(6)]
    h[2].update(masks(0,14,1))
    h[3].update(masks(0,7,1))
    h[3].update(masks(0,7,2))
    h[3].update(masks(7,8,2))
    h[4]=set(h[3])
    h[5]=set(h[3])
    for i in range(3):
        here,nxt,prev=5*i,5*((i+1)%3),5*((i+2)%3)
        h[4].update(masks(here,5,3))
        h[5].update(masks(here,5,4))
        for u in masks(here,5,2):
            for v in masks(nxt,5,1):
                h[4].add(u|v)
                h[5].add(u|v)
            for v in masks(nxt,5,2):
                h[5].add(u|v)
        for u in masks(here,5,3):
            for v in masks(prev,5,1):
                h[5].add(u|v)
    assert list(map(len,h))==[1,1,15,57,237,672]
    carry={0,*masks(0,15,1)}
    rest={u|v for j in range(6) for u in masks(15,9,j) for v in h[5-j]}
    assert len(rest)==6369
    return carry,rest


def priority2():
    # 15 chosen-side positions are visible after dropping p. The ordinary
    # part contains 13 positions, so 5+4 points need only the empty core.
    carry={0,1,2}
    rest={u|v for j in range(6) for u in masks(2,13,j)
          for v in ([0,1] if j<=3 else [0])}
    assert len(rest)==2758
    return carry,rest


def four_sixes():
    # Bins 0,1,2 are ordinary, bin 3 is special.
    carry={0,*masks(18,6,1)}
    rest={0,*masks(0,18,1)}
    for i,j in combinations(range(24),2):
        m=(1<<i)|(1<<j)
        a,b=i//6,j//6
        if a==b:
            carry.add(m)
            if a<2 or (a==2 and i//2==j//2):
                rest.add(m)
        elif b<3 or j<20:
            rest.add(m)
    for i,j,k in combinations(range(24),3):
        a,b,c=i//6,j//6,k//6
        if a==c or a<b<c:
            keep=True
        else:
            u,v,s=(i,j,c) if a==b else (j,k,a)
            sparse=0 if s==3 else 3
            keep=(u//6 != sparse or u//2==v//2)
        if keep:
            rest.add((1<<i)|(1<<j)|(1<<k))
    assert (len(carry),len(rest))==(67,1932)
    assert [sum(m.bit_count()==k for m in rest) for k in range(4)]==[1,18,177,1736]
    return carry,rest


def lookups(n,dictionaries):
    carry,rest=map(sorted,dictionaries)
    ci={m:i for i,m in enumerate(carry)}
    ri={m:i for i,m in enumerate(rest)}
    index={}
    for m in ball(n):
        # At most 32 candidate submasks, no hashing of product values.
        y=m
        while True:
            if y in ci and (m^y) in ri:
                index[m]=(ci[y],ri[m^y])
                break
            assert y, (n,tuple(points(m)))
            y=(y-1)&m
        i,j=index[m]
        assert not carry[i]&rest[j] and carry[i]|rest[j]==m
    assert len(index)==sum(comb(n,j) for j in range(6))
    return (carry,rest,index)


def check(width,d,a):
    dc,dr,di=lookups(15,d)
    ac,ar,ai=lookups(24,a)
    tables=(len(dc)*len(ac),len(dr),len(ar))
    total=prod(tables)
    assert (total-1).bit_length()==width
    print("mixed",width,"local",len(di),len(ai),"stores",tables,"sum",sum(tables),
          "product",total,"margin",(1<<width)-total)
    rng=Random(13891+width)
    tests=0
    for _ in range(3):
        B=[(-128,127,rng.choice([-128,127]),rng.randrange(-128,128)) for _ in range(40)]
        for r in range(6):
            for _ in range(32):
                D=sum(1<<j for j in rng.sample(range(16),r))
                A=sum(1<<j for j in rng.sample(range(24),r))
                s,t=di[D&32767]
                u,v=ai[A]
                code=s+len(dc)*u+tables[0]*(t+tables[1]*v)
                assert 0<=code<total
                q,j=divmod(code,tables[0])
                j2,j1=divmod(q,tables[1])
                a0,d0=divmod(j,len(dc))  # Only models the prebuilt slot.
                for col in range(4):
                    p=B[15][col]
                    def value(m,offset):
                        return sum(B[offset+i][col]-p for i in points(m))
                    K=sum(v[col] for v in B[:16])
                    x0=K-value(dc[d0],0)+value(ac[a0],16)
                    x1=-value(dr[j1],0)
                    x2=value(ar[j2],16)
                    got=(x0+x1+x2+32768)%65536-32768
                    want=sum(B[i][col] for i in points((65535^D)|(A<<16)))
                    assert got==want
                tests+=1
    print("arithmetic samples",tests)


if __name__=="__main__":
    cnt=lambda n:sum(comb(n,j) for j in range(6))
    rows=sum(comb(16,j)*comb(24,j) for j in range(6))
    print("supports",rows,"local products",cnt(15)*cnt(24),cnt(16)*cnt(23))
    assert (rows-1).bit_length()==28
    assert min(cnt(15)*cnt(24),cnt(16)*cnt(23))>2**28
    check(29,({0},set(ball(15))),priority15())
    check(30,priority2(),four_sixes())
    print("OK")
