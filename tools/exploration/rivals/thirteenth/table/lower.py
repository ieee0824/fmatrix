"""Check the cardinality obstruction and the n=32 mobile-column lemma.

No matrix of all C(n,16) rows is materialized.  A local extra entry is one
nonempty subset of the mobile columns, represented by its bit mask.
"""
from itertools import combinations, product
from math import comb, prod


def compare():
    expected = [(32,(764,800,800),2532),
                (36,(970,1960,1960),5822),
                (40,(3700,3700,4000),11928)]
    for n,table,minimum in expected:
        rows = comb(n,16)
        def top(t):
            return prod((t+j)//3 for j in range(3))
        assert prod(table) <= top(sum(table)) < rows
        assert top(minimum-1) < rows <= top(minimum)
        print("count bound",n,prod(table),rows,minimum)


def covers(families,required):
    reachable={0}
    for family in families:
        reachable |= {x|s for x in reachable for s in family if not (s&x)}
    return required.issubset(reachable)


def cheaper(weights,points,bound):
    # Enumerate only potential counterexamples. Omitting the empty set from
    # a family does not help, so it is implicit in covers().
    entries=range(1,1<<points)
    def walk(j,left,row):
        if j==len(weights):
            yield row
            return
        for size in range(min(len(entries),left//weights[j])+1):
            for family in combinations(entries,size):
                yield from walk(j+1,left-size*weights[j],row+(family,))
    yield from walk(0,bound-1,())


def local():
    tested=0
    # Two mobile bits. Pair two assignments with one outside core bit
    # switched. If the second arm is twice as expensive, their coefficient
    # is at least 1 per endpoint after averaging.
    for a,b0,b1,c0,c1 in cheaper((1,1,1,1,1),2,3):
        tested+=1
        assert not (covers((a,b0,c0),{1,2,3}) and
                    covers((a,b1,c1),{1,2}))
    for row in cheaper((1,1,1),2,2):
        tested+=1
        assert not covers(row,{1,2})
    # Three mobile bits. The two middle layers, followed by an extra row
    # of core weight 13 when both other arms cost at least four units.
    middle={1,2,3,4,5,6}
    for price,bound in [((1,1,1),3),((1,1,2),4),((1,2,2),5)]:
        for row in cheaper(price,3,bound):
            tested+=1
            assert not covers(row,middle)
    for a,b0,b1,c0,c1 in cheaper((1,2,2,2,2),3,7):
        tested+=1
        assert not (covers((a,b1,c0),middle) and
                    covers((a,b0,c1),middle) and
                    covers((a,b0,c0),{7}))
    print("local cheaper choices excluded",tested)


def widths():
    checks=0
    for a in (1,2,3):
        for ws in product(range(1,13),repeat=3):
            if sum(ws)!=31-a:
                continue
            for signs in product((0,1),repeat=3):
                prices=tuple(1<<(w-s) for w,s in zip(ws,signs))
                first,second,last=sorted(range(3),key=prices.__getitem__)
                x,y,z=sorted(prices)
                even=list(ws)
                if a==2:
                    even[last]-=1
                pairs=sum(even)//2
                avoided=[pairs-w for w in even]
                assert min(avoided)>=0 and sum(avoided)==pairs
                assert a!=3 or avoided[first]>0
                if a==1:
                    extra=x
                elif a==2:
                    extra=x*(2 if x==y else 3)
                elif x==y==z:
                    extra=3*x
                elif x==y:
                    extra=4*x
                elif y==2*x:
                    extra=5*x
                else:
                    assert y>=4*x
                    extra=7*x
                best=min(sum(p*((1<<r)-1) for p,r in zip(prices,split))
                         for split in product(range(a+1),repeat=3) if sum(split)==a)
                assert extra==best
                assert sum(prices)+extra >= (4096,3072,2560,2048)[sum(signs)]
                checks+=1
    print("width and sign choices",checks)


if __name__=="__main__":
    compare()
    local()
    widths()
    print("OK")
