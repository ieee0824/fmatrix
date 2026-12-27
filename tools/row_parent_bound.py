"""Sharp distribution-dependent two-parent coverage, not a wall-clock ratio."""
from argparse import ArgumentParser
from fractions import Fraction
from itertools import combinations_with_replacement
from math import comb
from random import Random

from armprobe.report import require


def cumulative(w):
    return [sum(comb(v,s)*x for s,x in enumerate(w)) for v in range(len(w))]


def sharp(g):
    n = len(g)-1
    out = (Fraction(1),0)
    for v in range(1,n):
        top = 2*g[v]-g[v-1]
        bottom = g[v]+g[v-1]-g[max(0,2*v-1-n)]
        if bottom:
            out = min(out,(Fraction(top,bottom),v))
    return out


def maximum(g,a,b):
    return g[a]+g[b]-g[max(0,a+b-len(g)+1)]


def rule(sets):
    # Directly compare all pairs of undominated agreement sets. Production
    # code uses the complementary masks and needs no inclusion graph.
    maximal = [x for x in sets if not any(x!=y and x&y==x for y in sets)]
    if len(maximal)==1:
        return maximal[0],maximal[0]
    a,b = max(((x,y) for x in maximal for y in maximal if x!=y),
              key=lambda p:(p[0].bit_count(),p[1].bit_count(),-(p[0]&p[1]).bit_count()))
    return a,b


def value(g,x,y):
    return g[x.bit_count()]+g[y.bit_count()]-g[(x&y).bit_count()]


def witness(n,v):
    u = (1<<v)-1
    t = (u^1)|(1<<v)
    w = ((1<<(v-1))-1)<<(n-v+1)
    return u,t,w


def latest(n,sets):
    # The row under test is all zeros. Each earlier row is zero on its
    # agreement set and one elsewhere. Check the actual last-match pool.
    out = {sets[-1]}
    for i in range(n):
        for x in reversed(sets):
            if x&(1<<i):
                out.add(x)
                break
    return out


def test_formula(w):
    n = len(w)-1
    g = cumulative(w)
    r,vstar = sharp(g)
    require(all(g[i]-g[i-1]>=g[i-1]-g[i-2]>=0 for i in range(2,n+1)),"convexity")
    for v in range(1,n):
        for u in range(v,n):
            a = g[u]+g[v]-g[v-1]
            b = maximum(g,u,v-1)
            require(a>=r*b,"ratio")
            if u>v:
                require(b>=maximum(g,v,v),"balanced alternative")
        a,b,c = witness(n,v)
        require(a.bit_count()==b.bit_count()==v and c.bit_count()==(a&b).bit_count()==v-1 and
                (a&c).bit_count()==max(0,2*v-1-n),"witness sizes")
        if v==vstar:
            family = (c,b,a)
            require(latest(n,family)==set(family),"unreachable parent")
            selected = rule(family)
            require(set(selected)=={a,b},"tie not forced")
            best = max(value(g,x,y) for x,y in combinations_with_replacement(family,2))
            require(best>0 and value(g,*selected)==r*best,"sharpness")
    return r,vstar


def all_small():
    families = 0
    for n in range(1,5):
        tests = [cumulative([int(i==s) for i in range(n+1)]) for s in range(n+1)]
        for mask in range(1,1<<(1<<n)):
            family = [i for i in range(1<<n) if (mask>>i)&1]
            a,b = rule(family)
            # On n <= 4 the rule must attain the maximum for every width.
            for x,y in combinations_with_replacement(family,2):
                if (x&~a==0 or x&~b==0) and (y&~a==0 or y&~b==0):
                    continue
                for g in tests:
                    require(value(g,a,b)>=value(g,x,y),"small family")
            families += 1
    return families


def literal(w):
    n = len(w)-1
    g = cumulative(w)
    r,v = sharp(g)
    if not v:
        return
    a,b,c = witness(n,v)
    def covered(x,y):
        return sum(w[s.bit_count()] for s in range(1<<n) if not (s&~x and s&~y))
    require(Fraction(covered(a,b),covered(a,c))==r,"literal witness")


def verify():
    print("nonempty families through n=4",all_small())
    rng = Random(2026122826)
    for n in range(1,65):
        h = (n+1)//2
        floor = min(Fraction(1),Fraction(h+1,2*h-1))
        require(test_formula([1]*(n+1))[0]==1,"uniform subsets")
        for s in range(n+1):
            w = [int(i==s) for i in range(n+1)]
            score,v = test_formula(w)
            require(score>=floor and (s!=1 or score==floor),"worst width")
            if n==16:
                literal(w)
                print("width",s,"sharp",score,"witness size",v)
        for _ in range(6):
            w = [rng.randrange(30) for _ in range(n+1)]
            require(test_formula(w)[0]>=floor,"mixed weights")
    # A single non-exchangeable query can be missed by both largest sets.
    x,y,z = 0b0011,0b0101,0b1000
    require(set(rule((x,y,z)))=={x,y} and not (x|y)&z,"asymmetric query")
    print("sharp ratios for fixed widths and random nonnegative mixtures, n=1..64")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",required=True)
    cli.parse_args()
    verify()
