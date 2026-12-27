"""Check 8-reference endpoints and the two intermediate modes with one boundary absent."""
from verify_transition import *
target,sizes,_,modes=solutions[1]
def noedge(y,j):
    return odd(y[j+1:]+y[:j+1],False)
def test():
    usable=set(range(10))
    remaining=0
    for r in product(range(3),repeat=10):
        t,k=divmod(16-sum(r),3)
        if k or t!=4:continue
        z=[j for j,x in enumerate(r) if not x]
        bad=[]
        for i,j in combinations(z,2):
            y=list(r);y[i]=y[j]=3
            if odd(y,True)>2:bad.append((1<<i)|(1<<j))
        for a in bad:
            for b in bad:
                if a&b:continue
                remaining+=1
                eligible=set()
                for ones,both in modes[1:3]:
                    lost=((a&~ones)|(b&ones))&~both
                    y=[3 if lost>>j&1 else x for j,x in enumerate(r)]
                    eligible.update(j for j in usable if noedge(y,j)<=4-lost.bit_count())
                usable.intersection_update(eligible)
    assert remaining==180
    print('safe boundary positions',sorted(usable))
    assert usable
    for j in sorted(usable):
        size=sizes[j]*sizes[(j+1)%10]
        remove_common=260-size
        assert 0<=remove_common<=168
        print('cut',j,'remove common',remove_common,'peak',3970,'build',5382)
    # Independently check counts with rainbow mask 31.
    totals=[128+2394]*4
    for j,n in enumerate(sizes):
        h,p=local(n,1-(31>>j&1))
        for i,(ones,both) in enumerate(modes):
            totals[i]+=h+(sum(p) if both>>j&1 else p[ones>>j&1])
    print('unadjusted peak per stage',totals)
    assert totals==[3970,4230,4230,3970]
if __name__=='__main__':test()
