"""Exact occupancy verification. Standard library only."""
from itertools import product,combinations
from math import comb
def odd(r,circle):
    s=q=0
    for x in r:
        if x:q^=x&1
        else:s+=q;q=0
    s+=q
    if circle and r[0] and r[-1] and 0 in r:
        left=r.index(0);right=r[::-1].index(0)
        if sum(r[:left])%2 and sum(r[-right:])%2:s-=2
    return s
def extra(g,target):
    bad=[];n=0
    for r in product(range(3),repeat=g):
        t,b=divmod(16-sum(r),3)
        if t<0 or b:continue
        n+=1
        z=[i for i,x in enumerate(r) if not x]
        fails=[]
        for h in range(min(t,len(z))+1):
            for missing in combinations(z,h):
                y=list(r)
                for j in missing:y[j]=3
                if odd(y,g>6)>t-h-(16-2*target):
                    fails.append((sum(1<<j for j in missing),h))
        for a,i in fails:
            for b,j in fails:
                if i+j<=t and a&b==0:
                    unused=[j for j in z if not ((a|b)>>j&1)]
                    for h in range(min(t-i-j,len(unused))+1):
                        for add in combinations(unused,h):
                            for side in product([0,1],repeat=h):
                                aa,bb=a,b
                                for col,choose in zip(add,side):
                                    if choose:aa|=1<<col
                                    else:bb|=1<<col
                                bad.append((r,t,aa,bb))
    print('residuals, failed after 2:',g,n,len(bad),flush=True)
    bad=sorted(set(bad))
    def ok(case,mode):
        r,t,a,b=case
        lost=(a&~mode)|(b&mode)
        y=[3 if lost>>j&1 else v for j,v in enumerate(r)]
        return odd(y,g>6)<=t-lost.bit_count()-(16-2*target)
    masks=[sum(1<<i for i,case in enumerate(bad) if not ok(case,m)) for m in range(1<<g)]
    chosen=7 if g==6 else 99
    assert masks[chosen] & masks[chosen^((1<<g)-1)] == 0
    best=min((v.bit_count(),m) for m,v in enumerate(masks))
    print('one extra',best,'alternating',masks[sum(1<<j for j in range(0,g,2))].bit_count(),flush=True)
    print('two extra', next(((m,j) for m,x in enumerate(masks) for j,y in enumerate(masks) if x&y==0),None),flush=True)
    valid=[m for m,x in enumerate(masks) if not x&masks[((1<<g)-1)^m]]
    weights=([392,343,343,343,343,392] if g==6 else [64]+[80]*4+[64]+[80]*4)
    full=(1<<g)-1
    def mass(m):return sum(x for j,x in enumerate(weights) if m>>j&1)
    best=min((max(abs(mass(p)-sum(weights)//2),abs(mass(p^m)-sum(weights)//2)),m,p) for m in valid for p in range(1<<g))
    print('balanced',best, 'valid',len(valid),flush=True)
    return masks,bad
if __name__=='__main__':
    for g,d in ((6,7),(10,8)):extra(g,d)

def verify_local():
    for sizes in [(4,4,4),(4,4,5),(7,7,7),(7,7,8)]:
        for rainbow in (0,1):
            dp=[{},{}]
            for c in range(2):
                allowed=[]
                for b in product(range(4),repeat=3):
                    if sum(b)!=3:continue
                    if 3 in b:use=True
                    elif b==(1,1,1):use=c==rainbow
                    else:use=((b.index(1)-b.index(2))%3==1)==(c==0)
                    if use:allowed.append(b)
                for x in product(*(range(n+1) for n in sizes)):
                    dp[c][x]=max([0]+[1+dp[c][tuple(a-b for a,b in zip(x,t))] for t in allowed if all(a>=b for a,b in zip(x,t))])
            for x in dp[0]:
                a,b=sorted([d[x] for d in dp])
                t,h=divmod(sum(x),3)
                assert b==t and a>=t-int(h==0)
    print('local triples verified')

def count(sizes,modes,rainbow,circle):
    def counts(n):
        a,b,c=[(n+i)//3 for i in range(3)]
        return sum(comb(x,3) for x in (a,b,c)),comb(a,2)*b+comb(b,2)*c+comb(c,2)*a,a*b*c
    pair=sum(comb(x,2) for x in sizes)+sum(x*y for x,y in zip(sizes,sizes[1:]))
    if circle:pair+=sizes[0]*sizes[-1]
    common=sum(counts(n)[0] for n in sizes)
    previous=None;build=pair+common;peak=0
    for mask in modes:
        active=0
        for i,n in enumerate(sizes):
            _,mixed,r=counts(n)
            extra=mixed+(r if ((mask^rainbow)>>i)&1==0 else 0)
            active+=extra
            if previous is None or ((previous^mask)>>i)&1:build+=extra
        previous=mask
        peak=max(peak,128+pair+common+active)
    print('pairs, common triples, peak, bytes, generation:',pair,common,peak,peak*8,build)
    return peak,build

if __name__=='__main__':
    verify_local()
    assert count([12,13,13,13,13]*2,[0,99,1023,924],31,True)==(3970,5598)
    assert count([22,21,21,21,21,22],[63,56,0,7],25,False)==(8507,13734)
