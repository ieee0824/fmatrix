"""Cross-check the signed face argument using exhaustive small mask sets."""
from itertools import product
from math import comb


def ball(s,b):
    return sum(comb(s,k) for k in range(max(0,s-b),min(s,b)+1))


def pairs(w,a,d,b,u,v):
    if not v:
        return ball(u,d)
    s=u+v
    return ball(s,b)+2*sum(comb(u,k) for k in range(max(b+1,s-b),min(u,d)+1))


def masks(w,a,d,b):
    plain=(1 << w) - 1
    return {m for m in range(1 << (w+a))
            if bin(m).count("1") <= (d if m<=plain else b)}


def check():
    examples=promotions=0
    for w,a,d in product(range(1,6),range(1,5),range(1,7)):
        for b in range(d+1):
            domain=masks(w,a,d,b)
            base=ball(min(w,2*d),d)
            best=base
            mask=None
            for u,v in product(range(w+1),range(a+1)):
                if u+v==0:
                    continue
                m=((1<<u)-1) | (((1<<v)-1)<<w)
                h=sum(x^m in domain for x in domain if x&m==x)
                assert h==pairs(w,a,d,b,u,v)
                if h>base:
                    assert w<u+v<=2*b and v
                    assert h<=pairs(w,a,d,b,w,u+v-w)
                if h>best:
                    best=h
                    mask=u+v
            if mask is not None:
                s=mask
                t=s-w
                new=masks(s,a-t,d,b)
                face=(1<<s)-1
                def rep(z):
                    return min(z,z^face) if z<=face else z
                assert {rep(x) for x in new}<={rep(x) for x in domain}
                assert len({rep(x) for x in domain})==len(domain)-best//2
                promotions+=1
            examples+=1
    print("OK small face domains",examples,"strict gains normalized",promotions)


if __name__ == "__main__":
    check()
