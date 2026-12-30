"""An exact, stand-alone lower bound for a fiber of ten trit differences."""
from collections import Counter
from fractions import Fraction
from itertools import product

N = 256
TRITS = 10
POINTS = 3**TRITS
DIFFS = 5**TRITS
JOINT = ((1,3,6),(3,4,3),(6,3,1))


def require(test, why):
    if not test:
        raise ValueError(why)


def transition():
    # The joint mass is JOINT/30. Its conditional transition is JOINT/10.
    hist = Counter()
    for i,row in enumerate(JOINT):
        require(sum(row)==10,"marginals")
        for j,w in enumerate(row):
            require(w>=0 and JOINT[j][i]==w,"symmetric probabilities")
            hist[i-j]+=w
    require(hist==dict.fromkeys(range(-2,3),6),"uniform difference")
    eigen = ((10,(1,1,1)),(-5,(-1,0,1)),(1,(1,-2,1)))
    for value,v in eigen:
        require(all(sum(a*b for a,b in zip(row,v))==value*z
                    for row,z in zip(JOINT,v)),"eigenvector")
    # Products with at least one negative factor are bounded below by -1/2.
    require(min((-5)**i*10**(TRITS-i-j) for i in range(TRITS+1)
                for j in range(TRITS-i+1))==-5*10**(TRITS-1),"transition bound")


def weighted_sum(counts,number,cap,reverse):
    """Take number atoms. Each grid point supplies at most cap atoms."""
    cost = total = 0
    for distance,points in sorted(counts.items(),reverse=reverse):
        take=min(number-total,points*cap)
        total+=take
        cost+=distance*take
        if total==number:
            return cost
    raise ValueError("insufficient locations")


def disk():
    """Spread each atom over its unit square, then use pi < 22/7."""
    sites = N**2
    holes = sites - POINTS
    sixth = Fraction(1, 6)
    inverse = Fraction(7, 44)  # strictly smaller than 1 / (2*pi)
    upper = 3 * ((sites * (sites - 1) + holes) * sixth
                 - holes**2 * inverse) / POINTS
    lower = DIFFS * inverse / 43 - sixth
    require(upper < 36028 and lower > 36130, "disk bound")
    print("disk upper", upper, "lower", lower)


def check():
    transition()
    disk()
    # Twice the distance from the center, to keep every value integral.
    grid = Counter(i*i+j*j for i,j in product(range(1-N,N,2),repeat=2))
    delta = Counter(i*i+j*j for i,j in product(range(1-N,N),repeat=2))
    far = weighted_sum(grid,POINTS,1,True)
    require(far==2836477722,"grid radius")
    costs = {m:weighted_sum(delta,DIFFS,m,False) for m in (43,44)}
    require(costs=={43:354141958290,44:345524809216},"cost of planar shifts")
    for m,c in costs.items():
        gap = 4*POINTS*c-3*far*DIFFS
        require((gap>0)==(m==43),"threshold")
        print(m,"nearest",c,"over",DIFFS,"upper",3*far,"over",4*POINTS,"gap",gap)
    # On a 6-cube, enumerate every allowed value for the two extra
    # coordinates. Constants and complemented coordinates are retained.
    universe = tuple(product(range(2),repeat=6))
    cells = Counter()
    for v in product((-1,0,1),repeat=6):
        values = [sum(x*y for x,y in zip(p,v)) for p in universe]
        for level in range(min(values)-1,max(values)+1):
            allowed = frozenset(i for i,x in enumerate(values) if 0<=x-level<=1)
            if len(allowed)>=44:
                cells[allowed]+=1
    small = [x for x in cells if len(x)<64]
    require(Counter(map(len,cells))=={64:1,48:140},"6-cube supports")
    limit=max(len(u&v) for u in small for v in small if u!=v)
    require(limit==40,"independent restrictions")
    print(len(cells),"domains, max intersection for two distinct restrictions",limit)


if __name__=="__main__":
    check()
