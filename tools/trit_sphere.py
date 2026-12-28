"""A four-position obstruction for simultaneous signed-byte projections.

Exact certificate for the order-eight subgroup used in the smoothing
argument. See docs/TRIT_SPHERE.md for coverage of all five multipliers
and how the mod-three condition is used to halve arbitrary edges.
"""

from fractions import Fraction as Q
from itertools import product


def require(test, why):
    if not test:
        raise ValueError(why)


def canonical(v):
    return min(tuple(sorted(min((g*t)%8,(-g*t)%8) for t in v))
               for g in (1,3,5,7))


def variance_reduction(v, n=16):
    """Lower bound via exact pointwise minimization at n^3 cell centers."""
    scale = 2*n
    require(scale%8 == 0 and len(v)==3,(v,n))
    side = range(1-n,n,2)
    total = 0
    shifts = [tuple(t*h*scale//8 for t in v) for h in range(8)]
    for x in product(side,repeat=3):
        before = sum(i*i for i in x)
        after = min(sum(((u+w+n)%scale-n)**2 for u,w in zip(x,z))
                    for z in shifts)
        require(0 <= after <= before,(x,v))
        total += before-after
    return Q(total,n**3*scale**2)


def ball_beats(upper, count, density=256):
    # Radius^5 >= count / (density * (8 pi^2 / 15)).
    # The minimum second moment is (5/7) * radius^2.
    require(upper>0 and count>0 and density>0,(upper,count,density))
    v5 = Q(8,15)*Q(22,7)**2
    return (Q(7,5)*upper)**5 < (Q(count,density)/v5)**2

def verify():
    cases = sorted({canonical(v) for v in product((1,3,5,7),repeat=3)})
    require(cases == [(1,1,1),(1,1,3)],cases)
    savings = {v:variance_reduction(v) for v in cases}
    require(min(savings.values()) == Q(1251,8192),savings)
    count = 3*243**2
    digits = 5*Q(10,12)*Q(256,243)
    offsets = 5*Q(2,27)
    old = digits+offsets+Q(5,12)
    upper = old-min(savings.values())
    barrier = Q(5026,1000)
    require(not ball_beats(old,count),"unexpected plain cube separation")
    require(upper < Q(5024,1000) < barrier and ball_beats(barrier,count),
            (savings,upper))
    return savings, old, upper, barrier


if __name__ == "__main__":
    savings, old, upper, barrier = verify()
    for k,v in savings.items():
        print(k,v,float(v))
    print("cube",old,float(old),"subgroup",upper,float(upper),"ball >",barrier)
