"""Optional finite checks for the paper constructions in sections 5, 6.
This file is separate from the tests run before kernel measurement.
"""
from itertools import combinations

def twenty():
    codes=[x for x in range(32) if x.bit_count() in (2,3)]
    assert len(codes)==20
    masks=[x if x.bit_count()==3 else 31^x for x in codes]
    for i,(x,m) in enumerate(zip(codes,masks)):
        assert m.bit_count()==3
        assert all((((y^x)&m)==0)==(j==i) for j,y in enumerate(codes))
    return sum(m.bit_count() for m in masks)

def thirty_two():
    a=7
    # (stage encoding with the optional high P bit cleared, test mask)
    desc=[(a,a)]+[(a^(1<<i),31) for i in range(3)]
    taken={x+y for x,_ in desc for y in (0,32)}
    desc.extend((x,63^x) for x in range(64) if x.bit_count()==2 and x not in taken)
    desc.extend((x,x) for x in range(64) if x.bit_count()==3 and x not in taken)
    assert len(desc)==32
    for i,(x,_) in enumerate(desc):
        for source_bit in range(2 if i<4 else 1):
            code=x|(source_bit<<5)
            hits=[j for j,(y,m) in enumerate(desc) if ((code^y)&m)==0]
            assert hits==[i]
            if i<4:
                assert code>>5==source_bit
    return sum(m.bit_count() for _,m in desc)

def eighteen():
    # Optional extension. Every improvement over 54 has a 2-bit witness.
    # There are C(24,17) normalized cases. An 18-element subset of the
    # twenty-word alphabet is the starting upper bound.
    allowed=[1<<x for x in range(32) if x&3]
    faces={k:[] for k in (2,3,4)}
    for mask in range(1,32):
        k=mask.bit_count()
        if k not in faces:
            continue
        for val in range(32):
            if val&~mask:
                continue
            faces[k].append(sum(1<<x for x in range(32) if x&mask==val))
    def isolated(s,k):
        found=0
        for face in faces[k]:
            t=face&s
            if t&(t-1)==0:
                found|=t
        return found.bit_count()
    # There is no 1-bit isolated vertex when n>17.
    best=54
    chosen=sum(1<<x for x in [y for y in range(32) if y.bit_count() in (2,3)][:18])
    for r in combinations(allowed,17):
        s=1+sum(r)
        cost=54-isolated(s,2)
        if cost>=best:
            continue
        cost+=18-isolated(s,3)
        if cost>=best:
            continue
        cost+=18-isolated(s,4)
        if cost<best:
            best,chosen=cost,s
    assert best == 54
    print("18-stage optimum",best,hex(chosen))

if __name__=="__main__":
    import sys
    print("20-stage read count",twenty())
    print("32-stage read count (classification only)",thirty_two())
    if "--18" in sys.argv:
        eighteen()
