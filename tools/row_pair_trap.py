"""A 5,324-row byte-dictionary obstruction to irreversible pair merges."""
from argparse import ArgumentParser
from collections import Counter
from fractions import Fraction
from itertools import combinations,product
from math import comb

from armprobe.report import require
from row_widekeys import bits, solve


N = 16
ROWS = 11**3*4
FULL = (1<<N)-1
LEFT = sum(1<<i for i in range(0,16,2))
RIGHT = FULL^LEFT
PAIRS = tuple(3<<(2*j) for j in range(7))


def rows():
    for x,y,z,a,b in product(range(11),range(11),range(11),range(2),range(2)):
        yield bytes((v+i*z)%11 for i in range(7) for v in (x,y))+bytes(
            ((x+7*z)%11+11*a,(y+7*z)%11+11*b))


def support(mask):
    if not mask:
        return 1
    l,r = (mask&LEFT).bit_count(),(mask&RIGHT).bit_count()
    return 11**min(3,min(2,l)+min(2,r))*2**(mask>>14).bit_count()


def fee(mask):
    return 6*ROWS+(12*mask.bit_count()+1)*support(mask)


def table(codes,part):
    indices = list(bits(part))
    result = Counter(tuple(row[j] for j in indices) for row in codes)
    require(len(result)==support(part) and set(result.values())=={ROWS//support(part)},"wrong support")


def greedy():
    # Maximize the exact decrease, ties by the first two member lists.
    groups = [1<<i for i in range(N)]
    while True:
        pairs = [(fee(u|v)-fee(u)-fee(v),list(bits(u)),list(bits(v)),u,v)
                 for u,v in combinations(groups,2) if support(u|v)<=256]
        if not pairs:
            break
        delta,_,_,u,v = min(pairs)
        require(delta<0,"unprofitable merge")
        groups.remove(u)
        groups.remove(v)
        groups.append(u|v)
        groups.sort(key=lambda x:x&-x)
    return groups


def minimax():
    # The two anchors are known. All C(14,7) balanced assignments have
    # the same pair histograms. The first t pairs can be any matching.
    assignments = [sum(1<<i for i in group) for group in combinations(range(14),7)]
    for t in range(8):
        crossing = Counter(sum((s&p).bit_count()==1 for p in PAIRS[:t]) for s in assignments)
        require(max(crossing)==t and sum(crossing.values())==comb(14,7),"adversarial matching")
        total = sum(n*k for n,k in crossing.items())
        expected = Fraction(total,len(assignments))
        require(expected==Fraction(7*t,13),"matching expectation")
        if t==7:
            require(crossing[7]==2**7,"transversal count")
            print("crossing histogram",dict(sorted(crossing.items())),"minimax ratio",(2+expected)/2)


def verify():
    data = list(rows())
    require(len(set(data))==len(data)==ROWS,"distinct rows")
    # For one, two and three members verify the whole joint distribution
    # by literal projection. Larger masks use the linear-rank formula.
    for k in range(1,4):
        for g in combinations(range(16),k):
            table(data,sum(1<<i for i in g))
    for g in (LEFT,RIGHT,FULL):
        table(data,g)
    q = {mask:support(mask) for mask in range(1,FULL+1) if support(mask)<=256}
    expected = [*PAIRS,1<<14,1<<15]
    require(greedy()==expected,"merge order")
    require(all(support(x|y)>256 for x,y in combinations(expected,2)),"not locally maximal")
    # Only the true bipartition gives two admissible parts.
    require({v for v in q if (FULL^v) in q}=={LEFT,RIGHT},"pair optimum")
    ans = solve(list(range(16)),ROWS,q,16,"ops")
    require(ans["parts"]==2 and ans["fee"]==fee(LEFT)+fee(RIGHT)==110836,"weighted optimum")
    require(3*6*ROWS+13*12*121>ans["fee"] and 4*6*ROWS>ans["fee"],"lower bound")
    print("all 696 small projections uniform,",len(q),"admissible nonempty sets")
    print("greedy",len(expected),sum(map(fee,expected)),"optimal",ans["parts"],ans["fee"])
    minimax()


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",required=True,action="store_true")
    cli.parse_args()
    verify()
