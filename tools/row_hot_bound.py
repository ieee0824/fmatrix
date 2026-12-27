"""Sharp worst-case ratio for top-K Hamming representatives and the K+1 optimum."""
from argparse import ArgumentParser
from itertools import product, combinations
from math import comb

from armprobe.report import require


def radius(w,k):
    count = 0
    for r in range(w+1):
        count += comb(w,r)
        if count>=k:
            return r
    raise ValueError("too many representatives")


def closest_cost(freq,centers):
    return sum(n*min((a^x).bit_count() for x in centers) for a,n in freq.items())


def hot(freq,k):
    return sorted(freq,key=lambda x:(-freq[x],x))[:k]


def single(freq):
    return min(min(freq[a],freq[b])*(a^b).bit_count() for a,b in combinations(freq,2))


def tight(w,k,strict):
    r = radius(w,k)
    ranked = (sum(1<<j for j in ids) for h in range(r+1) for ids in combinations(range(w),h))
    centers = tuple(next(ranked) for _ in range(k))
    far = (1<<w)-1
    f = dict.fromkeys(centers,1+strict)
    f[far] = 1
    require(len(f)==k+1 and centers[:2]==(0,1) and far not in hot(f,k),"cutoff")
    charge = closest_cost(f,centers)
    require(charge==w-r,"volume")
    alternative = tuple(x for x in centers if x!=1)+(far,)
    require(closest_cost(f,alternative)==strict+1,"exchange")
    require(single(f)==min(charge,strict+1),"best")
    return r,charge


def enumerate_small(w):
    words = range(1<<w)
    possible = {}
    for k in range(1,len(words)):
        possible[k] = [tuple(min((x^y).bit_count() for y in centers) for x in words)
                       for centers in combinations(words,k)]
    checks = 0
    worst = {}
    for counts in product(range(3),repeat=len(words)):
        freq = {x:n for x,n in enumerate(counts) if n}
        if len(freq)<2:
            continue
        near = sorted(n*((1+min((x^y).bit_count() for y in freq if y!=x))//2)
                      for x,n in freq.items())
        for k in range(1,len(freq)):
            best = min(sum(c*d for c,d in zip(counts,dist,strict=True)) for dist in possible[k])
            centers = hot(freq,k)
            remainder = sum(freq[x] for x in freq if x not in centers)
            cost = closest_cost(freq,centers)
            require(remainder<=sum(near[:len(freq)-k])<=best<=cost<=(w-radius(w,k))*remainder,"bound")
            # Equality is possible exactly when a frequency-maximal
            # subset of observed words covers all omissions at radius 1.
            one = any(sum(freq[y] for y in choice)==sum(counts)-remainder and
                      all(min((y^x).bit_count() for y in choice)<=1 for x in freq)
                      for choice in combinations(freq,k))
            require(one==(best==remainder),"one-bit certificate")
            if len(freq)==k+1:
                require(single(freq)==best,"one extra")
            if cost==(w-radius(w,k))*best:
                worst[k] = True
            checks += 1
    require(all(k in worst for k in range(2,len(words))),"attained")
    return checks


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",required=True)
    cli.parse_args()
    # Chen et al., PGM 2020, Table 1a as 100 equally probable rows.
    table = dict.fromkeys(range(8),14)
    table.update({0:15,7:1})
    require(closest_cost(table,hot(table,2))==86 and
            min(closest_cost(table,pair) for pair in combinations(table,2))==72,"Chen Table 1")
    for w in range(1,4):
        print("width",w,"multisets and budgets",enumerate_small(w))
    for w in (9,10,12,16,32,64,128):
        for strict in (False,True):
            r,cost = tight(w,256,strict)
        print("width",w,"radius",r,"sharp ratio",cost)
