"""Minimize the footprint of equal-pitch signed table pairs with a six-state product."""
import argparse
from collections import defaultdict
import csv
from itertools import combinations,combinations_with_replacement,islice,repeat
from pathlib import Path
from random import Random

# Counts of reserved endpoints taken from the small and large ends.
STATES = ((0,0),(0,1),(1,0),(0,2),(1,1),(2,0))
START = (0,0)
END = (-1,-1)
IDENTITY = {(x,x):(0,()) for x in (*STATES,END)}


def lower(matrix,edge,value):
    if edge not in matrix or value<matrix[edge]:
        matrix[edge] = value


def product(left,right):
    """Sparse min-plus product. Keep the two original endpoint IDs as witnesses."""
    result = {}
    for (i,j),(u,aa) in left.items():
        for (k,l),(v,bb) in right.items():
            if j==k:
                lower(result,(i,l),(u+v,tuple(sorted(aa+bb))))
    return result


def optimal(q):
    """Return (words,pitch,lower_endpoint_id,higher_endpoint_id); positive even length."""
    n = len(q)
    if n<2 or n%2 or min(q)<0:
        raise ValueError("an even number of nonnegative lengths is required")
    ids = sorted(range(n),key=q.__getitem__)
    if n==2:
        return q[0]+q[1]+1,1,0,1
    k = n//2-1
    windows = [(ids[j:j+3],ids[n-j-3:n-j][::-1]) for j in range(k)]
    return sweep(q,windows,ids[k:k+2])


def compressed(q):
    """Byte alphabets. Collapse equal six-value windows; never sort a list of n entries."""
    n = len(q)
    if n<2 or n%2 or min(q)<0 or max(q)>255:
        raise ValueError("an even number of byte lengths is required")
    if n==2:
        return q[0]+q[1]+1,1,0,1
    count,first,second = [0]*256,[-1]*256,[-1]*256
    for i,v in enumerate(q):
        if count[v]==0:
            first[v] = i
        elif count[v]==1:
            second[v] = i
        count[v] += 1

    def indices(values):
        for v in values:
            yield from repeat(first[v],count[v])
    left = indices(range(256))
    right = indices(range(255,-1,-1))
    lo,hi = tuple(islice(left,2)),tuple(islice(right,2))
    windows = []
    for _ in range(n//2-1):
        a,b = lo+(next(left),),hi+(next(right),)
        if not windows or windows[-1]!=(a,b):
            windows.append((a,b))
        lo,hi = a[1:],b[1:]
    if len(windows)>1+6*(sum(v>0 for v in count)-1):
        raise AssertionError("run count")
    words,pitch,x,y = sweep(q,windows,lo)
    # Equal lengths have the same first ID throughout the sweep. Only
    # selecting two of that length can require the next occurrence.
    if x==y:
        y = second[q[x]]
        if y<0:
            raise AssertionError("no second occurrence")
    return words,pitch,x,y


def sweep(q,windows,terminal):
    gap_count = len(q)//2-1

    def charge(js):
        return sum(q[t] for t in js),tuple(sorted(js))

    # At stage k a pair has to fit between the k-th and the next zero.
    # An edge becomes legal exactly once as pitch increases.
    events = defaultdict(list)
    for k,(small,large) in enumerate(windows):
        for a,b in STATES:
            threshold = 1+q[small[a]]+q[large[b]]
            for l,r in STATES:
                if l<=a and r<=b:
                    cost = charge(small[l:a]+large[r:b])
                    events[threshold].append((k,((l,r),(a,b)),cost))
    size = 1<<len(windows).bit_length()  # retained gaps plus terminal
    tree = [{} for _ in range(2*size)]
    for l,r in STATES:
        tree[size+len(windows)][(l,r),END] = charge(terminal[l:2-r])
    for index in range(size+len(windows)+1,2*size):
        tree[index] = IDENTITY
    for index in range(size-1,0,-1):
        tree[index] = product(tree[2*index],tree[2*index+1])

    best = None
    for pitch in sorted(events):
        edited = set()
        for k,edge,cost in events[pitch]:
            tree[k+size][edge] = cost
            edited.add((k+size)//2)
        while edited:
            for index in edited:
                tree[index] = product(tree[2*index],tree[2*index+1])
            edited = {j//2 for j in edited if j>1}
        result = tree[1].get((START,END))
        if result is not None:
            fee,ends = result
            choice = 1+fee+pitch*gap_count,pitch,*ends
            if best is None or choice<best:
                best = choice
    return best


def layout(q):
    """The first and last IDs are the chosen ends; other pairs are opposite ranks."""
    words,pitch,x,y = optimal(q)
    rem = sorted((i for i in range(len(q)) if i!=x and i!=y),key=q.__getitem__)
    order = [x]
    for j in range(len(rem)//2):
        order.extend((rem[j],rem[-1-j]))
    return words,pitch,tuple(order+[y])


def quadratic_candidates(q):
    """Slow independent endpoint enumeration with the direct minimax formula."""
    n = len(q)
    def candidate(x,y):
        rem = sorted(v for i,v in enumerate(q) if i not in (x,y))
        pitch = 1+max((a+b for a,b in zip(rem,reversed(rem))),default=0)
        return 1+q[x]+q[y]+(n//2-1)*pitch,pitch,x,y
    return min(candidate(*pair) for pair in combinations(range(n),2))


def verify(q,measured=None):
    w,p,order = layout(q)
    direct = quadratic_candidates(q)
    if max(q)<=255 and compressed(q)!=direct:
        raise AssertionError((q,compressed(q),direct))
    if (w,p,order[0],order[-1])!=direct or sorted(order)!=list(range(len(q))):
        raise AssertionError((q,w,p,order,direct))
    if any(q[order[j]]+q[order[j+1]]>=p for j in range(1,len(q)-1,2)):
        raise AssertionError("overlapping arms")
    if measured is not None and (w,p)!=(int(measured["words"]),int(measured["pitch"])):
        raise AssertionError((measured,w,p))


def check():
    rng = Random(2026122816)
    small = large = 0
    for n in range(2,13,2):
        for seq in combinations_with_replacement((0,1,5,255),n):
            q = list(seq)
            rng.shuffle(q)
            verify(q)
            small += 1
    for n in (6,16,28,64):
        for scale in (1,256,1<<65):
            for _ in range(5):
                verify([rng.randrange(scale) for _ in range(n)])
                large += 1
    for _ in range(40):
        q = [rng.choice((0,1,3,3,3,3,100,255)) for _ in range(256)]
        if compressed(q)!=optimal(q):
            raise AssertionError("large run collapse")
    if compressed([37]*100000)!=(3750000,75,0,1):
        raise AssertionError("constant long run")
    for q in ([],[1],[1,2,3],[0,-1]):
        try:
            optimal(q)
        except ValueError:
            continue
        raise AssertionError("invalid input")
    root = Path(__file__).resolve().parents[1]/"results/row-order/hinge"
    with (root/"plans.csv").open() as f:
        plans = {(r["case"],r["method"]):r for r in csv.DictReader(f)}
    archive = 0
    with (root/"cases.csv").open() as f:
        for r in csv.DictReader(f):
            for mode in ("fit","join"):
                row = plans[r["case"],mode]
                name = "adjacent" if int(row["groups"])==8 else "active"
                verify(list(map(int,r[name].split())),row)
                archive += 1
    if (small,large,archive)!=(1035,60,78):
        raise AssertionError((small,large,archive))
    print("verified",small,"multisets,",large,"additional inputs and",archive,"ARM layouts; 41 long runs passed")


if __name__=="__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check",required=True,action="store_true")
    cli.parse_args()
    check()
