"""Rank the full radius-five ball in 28 bits and fetch three contiguous tables.

The decoder never reconstructs a subset. Only the verifier keeps the masks.
"""
from bisect import bisect_right
from math import comb
from random import Random
from radius import masks, points


def start(n,r):
    return sum(comb(n,j) for j in range(r+1,6))


def rank(m):
    return sum(comb(p,j) for j,p in enumerate(points(m),1))


def physical(n):
    out=[]
    for r in range(5,-1,-1):
        assert len(out)==start(n,r)
        for i,m in enumerate(sorted(masks(0,n,r))):
            assert i==rank(m)
            out.append(m)
    return out


def main():
    # The center is bits 0..15. 14 is the dropped reference and 15 moves
    # to the table of the first 11 added-side columns.
    D=physical(14)
    A=physical(11)
    C=physical(13)
    assert (len(D),2*len(A),len(C))==(3473,2048,2380)
    boundary={}
    offsets=[]
    blocks=[]
    total=0
    checked=[0,0,0]
    for r in range(6):
        for k in range(r+1):
            j=r-k
            size=comb(16,r)*comb(11,k)*comb(13,j)
            boundary[r,k]=total
            blocks.append((r,k,j))
            offsets.append(total)
            total+=size
            # Every possible local index is verified. These products of
            # independent sets cover the full block without iterating it.
            for i,m in enumerate(sorted(masks(0,16,r))):
                moved=int(i>=comb(15,r))
                m0=i-moved*comb(15,r)
                assert D[start(14,r-moved)+m0]==m&16383
                assert moved==m>>15
                checked[0]+=1
            for i,m in enumerate(sorted(masks(0,11,k))):
                assert A[start(11,k)+i]==m
                checked[1]+=1
            for i,m in enumerate(sorted(masks(0,13,j))):
                assert C[start(13,j)+i]==m
                checked[2]+=1
    assert total==206163737 and len(blocks)==21
    def encode(d,a,c):
        r,k=d.bit_count(),a.bit_count()
        assert r==k+c.bit_count() and 0<=r<=5
        return boundary[r,k]+rank(d)+comb(16,r)*(rank(a)+comb(11,k)*rank(c))
    def decode(code):
        i=bisect_right(offsets,code)-1
        r,k,j=blocks[i]
        q,d=divmod(code-offsets[i],comb(16,r))
        c,a=divmod(q,comb(11,k))
        moved=int(d>=comb(15,r))
        d-=moved*comb(15,r)
        return start(14,r-moved)+d, moved*1024+start(11,k)+a, start(13,j)+c
    def test(code):
        x,y,z=decode(code)
        d=D[x]|((y>>10)<<15)
        a=A[y&1023]
        c=C[z]
        tide=a.bit_count()+c.bit_count()-d.bit_count()
        assert tide in (0,1)
        d |= tide<<14
        assert encode(d,a,c)==code
        return d,a,c,x,y,z
    rng=Random(285013)
    B=[(-128,127,rng.choice([-128,127]),rng.randrange(-128,128)) for _ in range(40)]
    tests=0
    for i,lo in enumerate(offsets):
        hi=offsets[i+1] if i+1<len(offsets) else total
        for code in [lo,hi-1]+[rng.randrange(lo,hi) for _ in range(32)]:
            d,a,c,x,y,z=test(code)
            for j in range(4):
                p=B[14][j]
                def vs(m,t):
                    return sum(B[t+i][j]-p for i in points(m))
                left=sum(v[j] for v in B[:16])-vs(D[x],0)
                mid=vs(A[y&1023],16)-(y>>10)*(B[15][j]-p)
                right=vs(C[z],27)
                got=(left+mid+right+32768)%65536-32768
                truth=sum(B[i][j] for i in points((65535^d)|(a<<16)|(c<<27)))
                assert got==truth
            tests+=1
    print("rank",total,"blocks",len(blocks),"tables",len(D)+2*len(A)+len(C),
          "local entries",checked,"round trips",tests)


def lower():
    # For arbitrary downward covers of the D masks by deleting at most one,
    # a top-down greedy lower bound is valid because any excess chosen slot
    # can reduce the following lower bound by at most one.
    for n in (15,16):
        last=0
        seq=[]
        for k in range(5,0,-1):
            step=n-k+1
            last=max(0,(comb(n,k)-last+step-1)//step)
            seq.append(last)
        assert seq[-1]==1
        a=39-n
        ac=1+sum(comb((a+1+j)//4,2) for j in range(4))
        am=sum(comb(a,j) for j in range(6))
        assert ac==(67 if a==24 else 61)
        assert sum(seq)==(399 if n==15 else 515)
        print("bounds D",n,seq,sum(seq),"A",a,"carry",ac,"product bits",
              ((n-3)*am-1).bit_length())


if __name__=="__main__":
    main()
    lower()
    print("OK")
