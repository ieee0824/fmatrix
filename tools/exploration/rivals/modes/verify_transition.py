"""Compute combinatorial certificates only. Run python3 -B verify_transition.py."""
from itertools import combinations, product
from math import comb

# (number of lookups, sizes, mask of blocks with rainbow in color 0,
#  sequence of (color 1 only mask, both colors mask))
solutions = [
    (7, (22,21,21,21,21,22), 7, ((0,0),(6,1),(39,16),(63,0))),
    (8, (12,13,13,13,13)*2, 799, ((0,0),(792,7),(799,224),(1023,0))),
]

def odd(y,circle):
    y=list(y)
    if circle and 0 in y:
        k=y.index(0)
        y=y[k:]+y[:k]
    ans=cur=0
    for v in y+[0]:
        if v: cur^=v&1
        else: ans+=cur;cur=0
    return ans

def check_modes(target,sizes,rain,modes):
    g=len(sizes)
    full=(1<<g)-1
    total=survivors=0
    for r in product(range(3),repeat=g):
        t,b=divmod(16-sum(r),3)
        if t<0 or b:continue
        total+=1
        z=[i for i,x in enumerate(r) if not x]
        failed=set()
        for k in range(min(t,len(z))+1):
            for subset in combinations(z,k):
                loss=sum(1<<j for j in subset)
                y=list(r)
                for j in subset:y[j]=3
                if odd(y,target==8)>t-k-(16-2*target):failed.add(loss)
        assert 0 not in failed
        for a in failed:
            for b in failed:
                if a&b or a.bit_count()+b.bit_count()>t:continue
                survivors+=1
                # a and b designate ALL blocks that lose a triple under mode 0
                # and mode 1 respectively. Any further losses have their own pair.
                losses=[((a&~ones)|(b&ones))&~both for ones,both in modes]
                assert any(lost not in failed for lost in losses),(r,t,a,b,losses)
    assert (total,survivors)=={7:(243,50),8:(19673,180)}[target]
    print(target,'residuals, ordered exceptions:',total,survivors)

def local(n,rainbow):
    sizes=tuple((n+j)//3 for j in range(3))
    common=0;private=[0,0];dps=[]
    for c in [0,1]:
        edges=[]
        for y in product(range(4),repeat=3):
            if sum(y)!=3:continue
            multiplicity=1
            for a,b in zip(sizes,y):multiplicity*=comb(a,b)
            if 3 in y:
                if c==0:common+=multiplicity
            else:
                owner=rainbow if y==(1,1,1) else int((y.index(1)-y.index(2))%3==2)
                if owner!=c:continue
                private[c]+=multiplicity
            edges.append(y)
        dp={}
        for x in product(*(range(a+1) for a in sizes)):
            dp[x]=max([0]+[1+dp[tuple(a-b for a,b in zip(x,y))] for y in edges
                          if all(a>=b for a,b in zip(x,y))])
        dps.append(dp)
    for x,u in dps[0].items():
        v=dps[1][x]
        t,r=divmod(sum(x),3)
        assert max(u,v)==t and min(u,v)>=t-int(r==0 and t>0)
    assert common+sum(private)==comb(n,3)
    return common,private

def capacity(target,sizes,rain,modes):
    pairs=sum(comb(n,2) for n in sizes)+sum(x*y for x,y in zip(sizes,sizes[1:]))
    if target==8:pairs+=sizes[0]*sizes[-1]
    resident=pairs+128
    intervals=[]
    for j,n in enumerate(sizes):
        common,private=local(n,1-(rain>>j&1))
        resident+=common
        for c in [0,1]:
            use=[i for i,(ones,both) in enumerate(modes)
                 if ((ones>>j&1)==c or both>>j&1)]
            assert use==list(range(min(use),max(use)+1))
            intervals.append((min(use),max(use),private[c],j,c))
    generated=resident-128+sum(x[2] for x in intervals)
    assert generated==pairs+sum(comb(n,3) for n in sizes)
    # split individual entries if an interval cannot fit a contiguous gap
    active={}
    counts=[]
    for i in range(len(modes)):
        active={slot:end for slot,end in active.items() if end>=i}
        slot=0
        for start,end,count,j,c in intervals:
            if start==i:
                for _ in range(count):
                    while slot in active:slot+=1
                    active[slot]=end;slot+=1
        counts.append(len(active)+resident)
        assert max(active)+1+resident<=max(counts)
    peak=max(counts)
    assert (counts,generated)=={7:([8213,8038,8311,8213],11949),
                                8:([4130,4070,4070,3810],5122)}[target]
    print(target,'pairs, resident, capacities, additions:',pairs,resident,counts,generated)
    if target==7:
        # Four wide fields take all triples and any spare non-tail items.
        assert pairs+128<=2**12 and peak-21*21<=2**13
    else:
        # Five wide fields (start at 0) and three narrow fields at the end.
        # Put three adjacent-block pair rectangles at the start of the
        # singles+pairs region. Exclude these from the narrow fields.
        tail=12*13+13*13+13*13
        assert pairs+128-tail<=2**11 and peak<=2**12+2**11
        # To allow the named rectangles to be used by wide fields only,
        # number all triples first, followed by the three rectangles.
        # All items beyond the wide window must fit three narrow fields.
        assert peak-12*13<=2**12
    for t in range(6):
        s=t+2*target-16
        p=target-s-t
        if min(p,s)<0:continue
        assert 3*t+2*p+s==16
        if target==7:assert p+s>=3 and min(1,p)<=3 and t<=4
        else:assert p+s-min(3,p)>=3 and t+min(3,p)<=5

if __name__=='__main__':
    for args in solutions:
        check_modes(*args)
        capacity(*args)
