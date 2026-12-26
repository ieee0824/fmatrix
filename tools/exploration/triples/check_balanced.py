#!/usr/bin/env python3
"""Integer and rational checks for BALANCED.md, no timings or repository dependencies."""
from fractions import Fraction as F
from functools import lru_cache
from math import comb

def check_balanced():
    for g in range(1,129):
        x=sorted(((128+j)//g for j in range(g)),reverse=True)
        triples=sum(comb(t,3) for t in x)
        if g<8:
            assert triples>5250
        elif g in (10,11,12):
            b,h=x[-1],g-7
            c=b-h+1
            D=h*(b+1)-1
            m=x.count(b)
            assert 1+F(h*(b+1),b-1)<=F(72,10)
            assert max(F(b+1,(b-1)*c),F(1,b-1))<=F(21,100)
            assert 114-b-D>=50 and 114-(b+1)-D>=49
            z=(128-m)*D//2
            assert z+16+127+triples>5250
            if g==11:z=2923
            assert (z+128+triples==5250 if g==10 else z+128+triples>5250)
        else:
            degree=127-sum(x[:7]) if g<=21 else 85
            if g<=21: assert 114-x[0]>=degree+2
            assert degree*64+triples+(128 if g<=21 else 0)>5250
    for i in (11,12):
        for j in (11,12):
            for a in range(i+1):
                for b in range(j+1):
                    u=a*max(0,j-1-b)+b*max(0,i-1-a)
                    if a>=3 and u<=26: assert b>=3 and a>=i-3
        for a in range(i+1):
            if a>=3 and a*(i-a)<=22: assert a>=i-3
    print('Balanced partitions 1..128 and local inequalities OK')

def check_unequal():
    # All costs are multiplied by 2. The table may omit 0..128 singletons.
    def term(m,s,x,y):
        gap=x-y
        return 2*comb(x+1,3)+gap*max(0,m-8)*(2*s-m*(x+y))
    @lru_cache(None)
    def remaining(m,s,x):
        if s==128: return term(m,s,x,0)
        return min((term(m,s,x,y)+remaining(m+1,s+y,y)
                  for y in range(2,min(x,128-s)+1) if 128-s-y!=1),default=10**9)
    def visit(m,s,x,ac,path):
        if ac+remaining(m,s,x)>2*5378: return
        if s==128:
            yield (ac+term(m,s,x,0),path+(x,))
            return
        for y in range(2,min(x,128-s)+1):
            if 128-s-y!=1:
                yield from visit(m+1,s+y,y,ac+term(m,s,x,y),path+(x,))
    profiles=short=0
    for a in range(2,129):
        if 2*comb(a+1,3)+256>2*5378:break
        for cost,x in visit(1,a,a,256,()):
            profiles+=1
            L=F(cost,2)
            assert len(x)>=8 and x[0]==a
            M=sum(x[:7])
            assert M>16
            T=sum(comb(y,3) for y in x)
            omitted=max(1,(cost-2*5250+1)//2)
            degree=128+T+64*(127-M)+F(omitted*(M-16),2)
            r=len(x)-8
            b=x[-1]
            D=F(b*b*(114-a*(r+1)),2*a*a)
            assert degree>5250 or (D>=1 and L+omitted*(D-1)>5250)
            if L>5250:continue
            short+=1
            print('candidate', x, 'lower bound', L)
            if x==(13,)*8+(12,)*2:continue
            W=2*(5250-L)/(b*b)
            assert b>=8 and W>=0
            diff=F(5,4)*W*(1+F(b,b-2))
            assert W+diff<1
            if len(x)==11:
                assert r==3 and (r*len(x))%2
            else:
                assert x==(13,)*9+(11,)
                assert 128+sum(comb(y+1,3) for y in x)+10*13*13-2*13*2==5262
                assert 5262-(a*a-b*b)*diff>5250
    assert profiles==8153 and short==11
    print(profiles,'profiles not pruned at 5378,',short,'not pruned at 5250. All bounds OK.')
if __name__=='__main__':
    check_balanced()
    check_unequal()
