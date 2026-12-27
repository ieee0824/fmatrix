"""Exact 6-bit load bounds and a check against the synthetic panel traces."""
from argparse import ArgumentParser
from itertools import combinations, product
from math import comb

from armprobe.report import require
from row_compact import read
from row_order import output
from row_radii_arm import BOX, CODE, ROOT

SPACE = range(64)
NINE = tuple(sorted(x^y for x in (0,7,56,63) for y in (0,9)))
BALLS = tuple(tuple(x for x in SPACE if x.bit_count()<=r) for r in range(7))


def loads(centers,r):
    return [sum((x^c).bit_count()<=r for c in centers) for x in SPACE]


def shifted_packing():
    # A cyclic shift of all positions can move any one occupied center
    # to zero. Try sorted, non-overlapping translates on the circle.
    cover = [sum(1<<((x+c)%64) for x in BALLS[1]) for c in SPACE]
    best = (0,)
    def dfs(chosen,used):
        nonlocal best
        if len(chosen)>len(best):
            best = chosen
        for x in range(chosen[-1]+1,64):
            if not cover[x]&used:
                dfs(chosen+(x,),used|cover[x])
    dfs((0,),cover[0])
    require(len(best)==6,"pure addition limit")
    require(sum(cover[x] for x in (0,17,26,35,46,55)).bit_count()==42,"additive witness")
    require(max(sum((x-c)%64 in BALLS[1] for c in (0,17,26,35,46,55,1,6)) for x in SPACE)==2,
            "eight translates fit with peak two")
    return best


def intersections():
    extended = [2*((d+1)//2) for d in range(7)]
    sizes = [18-3*d+4*(i==0) for i,d in enumerate(extended)]
    rows = [{x^c for x in BALLS[2]} for c in SPACE]
    for x,y in product(SPACE,repeat=2):
        require(len(rows[x]&rows[y])==sizes[(x^y).bit_count()],"intersection identity")
    # Sum over the 28 pairs of the extended words, each of whose
    # seven bits separates at most 16 of those pairs.
    floor = 18*comb(8,2)-3*7*16
    require(floor==168,"intersection lower bound")
    # Simultaneous peaks (3,6) at radii (2,3) force 2 <= all loads <= 3.
    threes = 8*len(BALLS[2])-2*64
    require((64-threes)*comb(2,2)+threes*comb(3,2)==160<floor,"strict conflict")
    return floor


def rows():
    require([len(b) for b in BALLS]==[1,7,22,42,57,63,64],"sphere volumes")
    require(min((a^b).bit_count() for a,b in combinations(CODE,2))==3,"distance")
    lower = intersections()
    for name,centers,expected in (("step",tuple(range(8)),[1,4,7,8,8,8,8]),
                                  ("fit",CODE,[1,1,3,7,8,8,8]),("box",BOX,[1,2,4,6,8,8,8]),
                                  ("box9",NINE,[1,2,4,6,8,8,8])):
        for r in range(7):
            h = loads(centers,r)
            total = 8*len(BALLS[r])
            pairs = sum(comb(x,2) for x in h)
            excess = sum(max(x-4,0) for x in h)
            require(max(h)==expected[r] and sum(h)==total,"load profile")
            if r<6:
                inv = loads(centers,5-r)
                require(all(h[x]+inv[x^63]==8 for x in SPACE),"complement")
            if name!="step":
                require(excess==max(0,total-256),"minimum overload")
                if name=="box9" and r==1:
                    require([h.count(j) for j in range(3)]==[16,40,8],"near-pair bound")
                if r==2:
                    require(pairs==lower and max(h.count(1),h.count(4))==8,"pair energy")
            yield dict(method=name,radius=r,lines=total,peak=max(h),minimum=min(h),collisions=pairs,
                       overflow=excess,unavoidable=max(0,total-256),
                       **{"sets"+str(i):h.count(i) for i in range(9)})


def check_dimensions():
    # For H's nonzero columns except one, count syndromes of every
    # vector through weight two. No need to materialize a 2^d cube.
    for m in range(2,11):
        d = (1<<m)-2
        counts = [0]*(d+2)
        counts[0] = 1
        for i in range(1,d+1):
            counts[i]+=1
            for j in range(1,i):
                counts[i^j]+=1
        require(counts==[1]+[d//2]*(d+1),"radius-two multiplicities")
        require((1+d+comb(d,2)+d+1)//(d+2)==d//2,"sharp mean")
    # Verify the form of the general two-level obstruction over a
    # finite range. N need only be handled modulo three when m is odd.
    for m in range(3,21):
        d = (1<<m)-2
        t = d//2
        if m%2==1:
            require(d%3==0 and pow(2,d-m,3)*(t-1)*(t*t+1)%3!=0,"odd obstruction")
        else:
            q = 1<<(m//2)
            require((q-2)**2*(2*t+1)>=(t-1)*(t+3),"even obstruction")
            require(((q-1)**2+1-d)//2==2-q and ((q+1)**2+1-d)//2==2+q,"nearest odd squares")


def main(check):
    check_dimensions()
    data = list(rows())
    matches = {(r["method"],r["radius"]):r for r in data}
    verified = 0
    for x in read(ROOT/"sets.csv"):
        name,profile = x["method"],x["case"].split("-")[1]
        if not (profile.startswith(("common","cancel","scatter")) and name in ("fit","box")):
            continue
        r = matches[name,int(profile[-1])]
        require(int(x["peak"])==r["peak"] and int(x["excess"])==2*r["overflow"],"physical sets")
        require(all(int(x["sets"+str(i)])==2*r["sets"+str(i)] for i in range(9)),"set histogram")
        verified += 1
    require(verified==36,"exact traces")
    print("additive packing",shifted_packing(),"verified",verified,"full-support comparisons")
    output(ROOT/"bounds.csv",data,check)


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    main(parser.parse_args().check)
