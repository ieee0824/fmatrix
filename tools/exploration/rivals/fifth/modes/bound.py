"""Width-only check of the analytic lower bound. Handles empty and oversized groups."""
from itertools import combinations_with_replacement
from math import comb

def branch(n,k,h,shift):
    f=n-k-1;t=16-h;q=min(t,f-t+1)
    ideal=(f-(3 if shift else 2))
    x,r=divmod(ideal,3)
    target=(3+r)*(1<<x)
    exact=[]
    for w in combinations_with_replacement(range(f+1),3):
        if sum(w)!=f:continue
        hist=[sum(comb(i,a) for a in range(max(0,t-1-f+i),min(t,i)+1)) for i in w]
        assert all(m>=1<<min(i,q) for m,i in zip(hist,w))
        if max(w)>q:
            assert 2**(q-1)-1>target;continue
        if min(w)<=4:
            a,b=sorted(w)[1:]
            assert (1<<(a-1))+(1<<(b-1))-3>target;continue
        candidates=[(sum(1<<(u-1) for u in w),None)] if shift else [
            (sum(1<<(u-1) for u in w)+(1<<(w[i]-1)),i) for i in range(3)]
        assert min(x for x,i in candidates)>=target
        exact.extend((w,i) for x,i in candidates if x==target and (i is None or i==0 or w[i-1]!=w[i]))
    print('n k h f q',n,k,h,f,q,'shift',shift,'target',target,'widths/full',exact)

if __name__=='__main__':
    for n,k,h in [(28,0,0),(32,0,0),(28,4,4),(32,4,2),(28,6,5),(32,7,4)]:
        for shift in [False,True]:branch(n,k,h,shift)
