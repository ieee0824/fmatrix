"""Rank test for five trit projections with one fixed shift followed by one table.

This checker is independent of how the low-byte arithmetic graph is scheduled.
Rank is over Q. No floating-point operations are used.
"""
from collections import Counter
from itertools import product
from math import gcd

from trit_bitplane import legal_rows, magnitudes, require
from trit_review_28 import CUBE, dot, weights


def basis(rows):
    """Fraction-free elimination. Normalize only by exact integer divisors."""
    pivots={}
    for row in rows:
        z=tuple(row)
        for j in sorted(pivots):
            if z[j]:
                v=pivots[j]
                z=tuple(v[j]*x-z[j]*y for x,y in zip(z,v))
        for j,a in enumerate(z):
            if a:
                g=gcd(*z)
                pivots[j]=tuple(x//g for x in z)
                break
        if len(pivots)==len(z):
            break
    return tuple(pivots.values())


def index(p, shift, rounding, signed):
    v=p if signed else p%256
    return ((v+(rounding<<(shift-1)))>>shift)%256


POINTS=[(1,*x) for x in CUBE]
UNITS=[tuple(int(j==k) for j in range(6)) for k in range(6)]


def constraints(ids, slots):
    first={}
    for i,z in zip(ids,POINTS):
        if i>=slots:
            yield z
        elif i in first:
            yield tuple(a-b for a,b in zip(z,first[i]))
        else:
            first[i]=z


def possible(ids, slots):
    b=basis(constraints(ids,slots))
    if len(b)>=6:
        return (),0
    support=tuple(i for i in range(5) if len(basis((*b,UNITS[i+1])))>len(b))
    return support,6-len(b)


def projected_rank(p, support):
    # A table output cannot affect these coordinates, so all remaining
    # affine slopes, even those using the table, are modular multiples.
    other=tuple(a for j,a in enumerate(p) if j not in support)
    return len(basis(legal_rows(other))),len(other)


def analyze(slots):
    counts=Counter()
    survivors=[]
    for p in weights():
        for bias in range(magnitudes(p)-128,128-magnitudes(p)):
            codes=[dot(p,x)+bias for x in CUBE]
            for shift,rounding,signed in product(range(1,9),range(2),range(2)):
                counts["settings"]+=1
                ids=[index(a,shift,rounding,signed) for a in codes]
                support,dim=possible(ids,slots)
                if not support:
                    counts["constant"]+=1
                    continue
                r,n=projected_rank(p,support)
                if r<n:
                    counts["rank"]+=1
                    continue
                survivors.append((p,bias,shift,rounding,signed,support,dim))
    return counts,survivors


def main():
    # Smaller tables are a subset of the 48-byte tables by zero fill.
    for slots in (48,64):
        counts,solutions=analyze(slots)
        require(counts["settings"]==146*32,counts)
        print(slots,dict(counts),len(solutions))
        for z in solutions:
            print(z)
        expected=[] if slots==48 else [
            ((1,3,9,28,84),b,2,int(b in (-1,0)),0,(3,4),2 if b in (-1,0) else 3)
            for b in range(-3,3)]
        require(solutions==expected,solutions)


if __name__=="__main__":
    main()
