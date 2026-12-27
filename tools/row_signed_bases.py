"""Paired dictionary pivots: parity, freedom of choice and sum-preserving rewrites."""
from argparse import ArgumentParser
from itertools import combinations, product
from math import prod
from random import Random

from row_address_splits import MOD, observation_matrix, _diagonal, _image_test


def positions(sizes, values):
    a = 0
    for q, v in zip(sizes, values, strict=True):
        yield a+v
        a += q


def labels(sizes, pivot):
    slots = list(range(sum(sizes)))
    p = list(positions(sizes, pivot))
    for l, r in zip(p[::2], p[1::2], strict=True):
        slots[r] = slots[l]
    return slots


def graph_component(sizes, rows, i, j, start=0):
    seen = {start}
    edges = [(row[i],sizes[i]+row[j]) for row in rows]
    while True:
        n = len(seen)
        for u,v in edges:
            if u in seen or v in seen:
                seen.update((u,v))
        if n==len(seen):
            return seen


def connected(sizes, rows):
    return all(len(graph_component(sizes,rows,i,j))==sizes[i]+sizes[j]
               for i,j in combinations(range(len(sizes)),2))


def pivot_test(sizes, rows, direct=True):
    matrix = observation_matrix(sizes,rows)
    g,n = len(sizes),sum(sizes)
    diag,change = _diagonal(matrix,track=True)
    buckets = {}
    for modular in (False,True):
        free = [j for j,d in enumerate(diag) if (d%MOD if modular else d)==0]
        dim = len(free)-(g-1)
        # Columns retained here need no multiplier, even over Z/65536.
        def possible(p):
            return any(sum(change[x][k] for x in positions(sizes,p))%2 for k in free)
        result = {}
        for p in product(*(range(q) for q in sizes)):
            ok = possible(p)
            if direct and ok!=_image_test(matrix,labels(sizes,p),modular):
                raise AssertionError(("integer image",sizes,rows,p,modular))
            if g==2 and ok!=(sizes[0]+p[1] not in graph_component(sizes,rows,0,1,p[0])):
                raise AssertionError(("graph",sizes,rows,p))
            result[p] = ok
        if any(result.values())!=(dim>0) or any(result[p] for p in rows):
            raise AssertionError(("free pivot",sizes,rows,modular,dim))
        if set(sizes)=={2} and result_count(result,False)!=2**(g-dim):
            raise AssertionError(("binary count",rows,dim))
        buckets[modular] = result
    return buckets


def result_count(d,flag):
    return sum(x==flag for x in d.values())


def two_groups():
    count = trials = 0
    for sizes in ((2,2),(2,3),(3,3)):
        opts = list(product(*(range(q) for q in sizes)))
        for mask in range(1,1<<len(opts)):
            rows = [row for j,row in enumerate(opts) if mask>>j&1]
            if any(len(set(c))!=q for c,q in zip(zip(*rows),sizes,strict=True)):
                continue
            pivot_test(sizes,rows)
            count += 1
            trials += 2*prod(sizes)
    print("two groups",count,"supports",trials,"direct pivot tests")


def four_groups():
    sizes = (2,)*4
    opt = list(product((0,1),repeat=4))
    supports = direct = 0
    least = None
    for rest in range(1,1<<15):
        # Every nonempty binary support can be translated to include 0000.
        rows = [opt[0]]+[row for j,row in enumerate(opt[1:]) if rest>>j&1]
        if not all(map(any,zip(*rows))):
            continue
        check = len(rows)<=5
        seen = pivot_test(sizes,rows,check)
        supports += 1
        direct += 32*int(check)
        if any(seen[False].values()) and connected(sizes,rows):
            least = min(least or len(rows),len(rows))
    if least!=4:
        raise AssertionError("minimum rows")
    print("binary quartets",supports,"supports through zero",direct,"direct pivot tests")
    weight2 = [x for x in opt if sum(x)==2]
    if any(len({(x[i],x[j]) for x in weight2})!=4 for i,j in combinations(range(4),2)):
        raise AssertionError("full pair supports")
    if not pivot_test(sizes,weight2)[False][1,0,0,0]:
        raise AssertionError("full-pair witness")
    example = [tuple(map(int,s)) for s in ("0000","1100","1010","0110","0001")]
    if not all(sum(row[:3])%2==0 for row in example):
        raise AssertionError("parity")
    if any(answer[1,0,0,0] for answer in pivot_test(sizes,example).values()):
        raise AssertionError("parity does not lift")


def minimum_rows():
    for g in range(4,130,2):
        d = g.bit_length()
        if not (2**(d-1)-1<g<=2**d-1):
            raise AssertionError("counting bound")
        # Distinct nonempty column supports on rows 1..d, row zero all zero.
        columns = [1<<i for i in range(d)]
        columns += [x for x in range(1,2**d) if x.bit_count()>1]
        rows = [(0,)*g]+[tuple(x>>i&1 for x in columns[:g]) for i in range(d)]
        if not connected((2,)*g,rows) or any(x[0]+x[1]!=x[d] for x in rows):
            raise AssertionError(("construction",g))
    print("attained minimum for even group counts 4 through 128")

def signed(x):
    return (x+32768)%MOD-32768


def stress_tables():
    rng = Random(202612280411)
    trials = 0
    # Eight groups of 16 columns. Empty and all-one masks can be pivots.
    for sample in range(128):
        src = [[65535,0]+rng.sample(range(1,65535),6) for _ in range(8)]
        rhs = [[-128,127,0,rng.randrange(-128,128)][sample%4] for _ in range(128)]
        f = [[sum(rhs[16*j+k] for k in range(16) if mask>>k&1) for mask in table]
             for j,table in enumerate(src)]
        p = [0 if sample%8<4 else rng.randrange(8) for _ in range(8)]
        pivots = [a[i] for a,i in zip(f,p,strict=True)]
        carry = sum(pivots[2:])
        shifted = [[x+(carry if j==0 else 0 if j==1 else -pivots[j])
                   for x in row] for j,row in enumerate(f)]
        twice = [[2*(x-pivots[j])+pivots[j&~1]+pivots[j|1] for x in row]
                 for j,row in enumerate(f)]
        for j in range(0,8,2):
            if twice[j][p[j]]!=twice[j+1][p[j+1]]:
                raise AssertionError("doubled pivot")
            if j>=2 and shifted[j][p[j]]!=shifted[j+1][p[j+1]]:
                raise AssertionError("offset pivot")
        for row in [[0]*8,[1]*8,p]+[[rng.randrange(8) for _ in range(8)] for _ in range(64)]:
            want = sum(f[j][x] for j,x in enumerate(row))
            a,b = 0,0
            for j,x in enumerate(row):
                a = signed(a+shifted[j][x])
                b = signed(b+twice[j][x])
            if a!=want or b!=2*want or b>>1!=want:
                raise AssertionError(("sum",want,a,b))
            trials += 1
    print("shifted and doubled sums",trials)


def proof_witness():
    rng = Random(202612280412)
    n = 0
    for g in (2,4,6,8):
        # The first two symbols agree in every observation. Their two
        # indicator functions yield a potential with odd sum at the pivot.
        p = (1,)+(0,)*(g-1)
        rows = [x for x in product((0,1),repeat=g) if x[0]==x[1]]
        for _ in range(32):
            f = [[rng.randrange(-65536,65536) for _ in range(2)] for _ in range(g)]
            h = [a.copy() for a in f]
            odd = sum(f[j][p[j]] for j in range(g))&1
            h[0][1] += odd
            h[1][1] -= odd
            center = [sum(a[i] for a,i in zip(h,p,strict=True))//2]+[0]*(g//2-1)
            for j,a in enumerate(h):
                bias = center[j//2]-a[p[j]]
                h[j] = [x+bias for x in a]
            if any(a[p[j]]!=center[j//2] for j,a in enumerate(h)):
                raise AssertionError("centers")
            for row in rows:
                if sum(h[j][x]-f[j][x] for j,x in enumerate(row)):
                    raise AssertionError("correction")
                n += 1
    print("odd potential corrections",n)


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true",required=True)
    ap.parse_args()
    two_groups()
    four_groups()
    minimum_rows()
    stress_tables()
    proof_witness()
