"""Count all minimum signed prefix programs and construct a requested subtraction count."""
from argparse import ArgumentParser
from collections import Counter
from itertools import product
from random import Random
from functools import lru_cache

from turns_fast_range import ROOT, extremes, mark, require, stats, shortest_words
from row_compact import read
from row_paths_arm import contents

# There are at most 2**127 canonical paths. Independent DP histograms
# can therefore be packed into integer coefficients in base 2**128.
ONE = 1<<128


def fib(n):
    a,b = 0,1
    for _ in range(n):
        a,b = b,a+b
    return a


def benchmark_bound(k):
    return fib((k-1)//2+2)


def objective(x,u):
    s,e = x^u,u^(u>>1)
    return s.bit_count()+e.bit_count(),(s&u).bit_count()+(e&~u).bit_count()


def dynamic(x,k):
    """Minimum cost and all multiplicities by negative count; no min-cut assumptions."""
    a,b = 0,999
    za,zb = 1,0
    for i in range(k-1,-1,-1):
        digit = (x>>i)&1
        low,high = min(a,b+1),min(a+1,b)
        p,q = 0,0
        if a==low:
            p += za
        if b+1==low:
            p += zb<<128
        if a+1==high:
            q += za
        if b==high:
            q += zb
        za,zb = p,q if digit else q<<128
        a,b = low+digit,high+1-digit
    return (b,zb) if x&1 else (a,za)


def components(x,lo,hi):
    """Return (first variable column, pair count, edge signs) in each interval.

    Endpoints outside each interval coincide. The input to this function
    may also be two comparable optima that are not the global extremes.
    """
    require(lo&~hi==0 and (lo^hi)&1==0,"not comparable")
    left = hi^lo
    while left:
        i = (left&-left).bit_length()-1
        w = left>>i
        length = (w^(w+1)).bit_length()-1
        require(length%2==0,"odd component")
        slope = 1-2*((lo>>(i-1))&1)
        signs = []
        for j in range(length):
            slope += 1-2*((x>>(i+j))&1)
            require(abs(slope)==j%2,"prefix slope")
            if j%2 and j+1<length:
                signs.append(slope)
        require(slope+1-2*((lo>>(i+length))&1)==0,"terminal slope")
        yield i,length//2,tuple(signs)
        left &= ~(((1<<length)-1)<<i)


def polynomial(blocks,n0):
    """Count solutions of the inequalities by the number of selected pairs."""
    z = 1<<(128*n0)
    for _,_,signs in blocks:
        p,q = 1,ONE
        for sign in signs:
            p,q = (p,(p+q)<<128) if sign>0 else (p+q,q<<128)
        z *= p+q
    return z


def take_signed(x,lo,hi,r):
    """Move up r ranks. Across the pairs, fill consecutive <= runs from the right."""
    free = lo^hi
    if r==0:
        return lo
    require(0<r<=free.bit_count()//2,"bad rank")
    # mark() pairs changes of a row. Undo the edge transform here
    # by using its carry identity directly on the varying sites.
    even = 0x55555555555555555555555555555555
    starts = free&~(free<<1)
    ends = ((free+(starts&even))^(even<<1))&free
    require((ends|(ends>>1))==free and 2*ends.bit_count()==free.bit_count(),"pair masks")
    breaks = ends&(x|~(free>>1))
    selected = ends
    for _ in range(r-1):
        selected &= selected-1
    mark_bit = selected&-selected
    before = breaks&(mark_bit-1)
    after = breaks&-mark_bit
    at = before.bit_length()
    stop = (after&-after).bit_length()
    used = (ends&((1<<at)-1)).bit_count()
    tail = 2*(r-used)
    mask = (1<<stop)-(1<<(stop-tail))
    return lo|(free&((1<<at)-1))|mask


def requested(x,lo,hi,current,n):
    """Move from a supplied optimum to a nearest program with n subtractions."""
    now = objective(x,current)[1]
    if n>=now:
        return take_signed(x,current,hi,n-now)
    return take_signed(x,lo,current,n-objective(x,lo)[1])


def check_one(x,k,all_ranks=False):
    s,e = mark(x)
    f,n = stats(x,s,e)
    u = x^s
    lo,hi,n0,n1 = extremes(x,k,f,s)
    blocks = list(components(x,lo,hi))
    require(all(j>=i+2*d+2 for (i,d,_),(j,_,_) in zip(blocks,blocks[1:])),"short gap")
    require(n1-n0==sum(t for _,t,_ in blocks),"rank span")
    poly = polynomial(blocks,n0)
    require((f,poly)==dynamic(x,k),"DP histogram")
    coefficients = [(poly>>(128*t))&(ONE-1) for t in range(n0,n1+1)]
    require(min(coefficients)>0 and sum(coefficients)<=benchmark_bound(k),"support or count")
    if all_ranks:
        ranks = range(n0,n1+1)
    else:
        target = min(range(n0,n1+1), key=lambda v: (v%4>f%4,abs(v-n),v))
        ranks = {n0,n1,n,target}
    for t in ranks:
        v = requested(x,lo,hi,u,t)
        require(objective(x,v)==(f,t) and v>>k==0 and (v^x)&1==0,"reconstruction")
        require((u^v).bit_count()==2*abs(t-n),"nonminimum movement")
    return sum(coefficients),len(blocks),n1-n0


def witness(k,signs=None):
    d = (k-1)//2
    if not d:
        return 0
    if signs is None:
        signs = [1 if i%2==0 else -1 for i in range(d-1)]
    require(len(signs)==d-1,"orientation length")
    start = k-2*d
    x = (1<<start)|(1<<(k-1))
    for j,sign in enumerate(signs):
        x |= 1<<(start+2*j+1+(sign==1))
    return x


def tests():
    total = 0
    for k in range(1,15):
        count = max(check_one(x,k,True)[0] for x in range(1<<k))
        require(count==benchmark_bound(k),"small maximum")
        total += 1<<k
    paths = 0
    for k in range(1,10):
        for x in range(1<<k):
            _,states = shortest_words(x,k)
            bottom,top = (1<<k)-1,0
            for v in states:
                bottom &= v
                top |= v
            for u in states:
                n = objective(x,u)[1]
                for t in {objective(x,y)[1] for y in states}:
                    v = requested(x,bottom,top,u,t)
                    require(v in states and objective(x,v)[1]==t and (u^v).bit_count()==2*abs(t-n),
                            "arbitrary reference path")
                    paths += 1
    print("arbitrary reference and rank",paths)
    for d in range(1,11):
        for signs in product((-1,1),repeat=d-1):
            x = witness(2*d+1,signs)
            require(list(components(x,0,(1<<(2*d+1))-2))==[(1,d,signs)],"construct orientation")
            require(check_one(x,2*d+1,True)[1:]==(1,d),"all variable pairs")
    rng = Random(377)
    for k in range(1,129):
        w = witness(k)
        require(check_one(w,k,True)[0]==benchmark_bound(k),"maximum witness")
        for _ in range(16):
            check_one(rng.getrandbits(k),k,True)
    print("all short rows",total,"orientation witnesses",1023,"maximum at k=128",benchmark_bound(128))


def fixtures():
    cached = lru_cache(maxsize=32768)(check_one)
    totals = Counter()
    peak = (0,"",0)
    for row in read(ROOT/"cases.csv"):
        for i,x in enumerate(contents(row)[0]):
            count,blocks,span = cached(x,128)
            totals["rows"]+=1
            totals["multiple"] += count>1
            totals["same_count_choices"] += count>span+1
            totals["several_blocks"] += blocks>1
            totals["max_span"] = max(totals["max_span"],span)
            peak = max(peak,(count,row["case"],i))
    require(totals["rows"]==306815,"coverage")
    print("existing rows",dict(totals),"largest family",peak)


if __name__=="__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("--fixtures",action="store_true")
    args = p.parse_args()
    tests()
    if args.fixtures:
        fixtures()
