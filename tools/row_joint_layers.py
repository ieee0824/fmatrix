"""Prescribe all size-r joint thresholds while keeping every smaller histogram fixed."""
from argparse import ArgumentParser
from collections import Counter
from functools import reduce
from hashlib import sha256
from itertools import combinations, product
from math import comb
from operator import xor

from armprobe.report import require
from row_joint_support import REDUCE
from row_order import REPORT,output


def hall(n,r,q,h):
    """Try every right-subset size with and without the constant type."""
    m = comb(n,r)
    require(2*h*n<=q and 2<=r<n,"capacities")
    a = all(2*h*t+comb(n-t,r)+comb(n-t,n-r)<=q for t in range(1,n+1))
    b = all(comb(t,r)<=2*h*t for t in range(n+1))
    require((a and b)==(2*h*n>=m and q>=m+2*h),"endpoint reduction")
    return a and b


def labels(n,q,h):
    full = (1<<n)-1
    half = [0]*(q//2-n*h)+[1<<a for a in range(n) for _ in range(h)]
    return half+[full^x for x in half]


def match(masks,sets,allowed):
    # Each edge needs one layer label that is either constant (allowed)
    # or nonconstant (not allowed) on precisely its own coordinates.
    owners = [-1]*len(masks)
    def visit(i,seen):
        edge = sets[i]
        for j,mask in enumerate(masks):
            if seen[j] or int(mask&edge in (0,edge))!=(allowed>>i&1):
                continue
            seen[j] = True
            if owners[j]<0 or visit(owners[j],seen):
                owners[j] = i
                return True
        return False
    if not all(visit(i,[False]*len(masks)) for i in range(len(sets))):
        return None
    return owners


def make_base(q,n,r,points):
    """Rows of monic polynomials. Return unsplit columns for direct counting."""
    def mul(x,y):
        v = 0
        while y:
            if y&1:
                v ^= x
            x <<= 1
            if x>=q:
                x ^= REDUCE[q]
            y >>= 1
        return v
    table = [[mul(i,j) for j in range(q)] for i in range(q)]
    require(all(len(set(row))==q for row in table[1:]),"not a field")
    vectors = []
    layer = bytearray()
    for coeff in product(range(q),repeat=r):
        row = [1]*n
        for c in coeff:
            row = [table[a][v]^c for a,v in zip(points,row)]
        vectors.append(row)
        layer.append(coeff[0])
    removed = next(i for i,row in enumerate(vectors) if 0 not in row)
    hole = vectors.pop(removed)
    del layer[removed]
    cols = []
    for a in range(n):
        convert = list(range(q))
        convert[1],convert[hole[a]] = convert[hole[a]],1
        col = bytes(convert[row[a]] for row in vectors)
        hits = [(i,layer[i]) for i,x in enumerate(col) if not x]
        cols.append((col,hits))
    return cols


def histogram(q,r,h,t):
    data = {}
    for word in product(range(q+1),repeat=t):
        ell,s = word.count(0)+word.count(q),word.count(q)
        k = (q//2-ell*h)*((s==0)+(s==ell))+h*((s==1)+(s==ell-1))
        v = (q**(r-1-t))*k-int(word==(1,)*t)+int(word==(0,)*t)+int(word==(q,)*t)
        if v:
            data[word] = v
    require(sum(data.values())==q**r+1 and min(data.values())>0,"histogram counts")
    return data


def run(q,n,r):
    m = comb(n,r)
    h = (m+2*n-1)//(2*n)
    pts = [0]+[1<<j for j in range(n-1)]
    require(max(pts)<q and hall(n,r,q,h),"invalid shape")
    edges = list(combinations(range(n),r))
    sets = [sum(1<<a for a in e) for e in edges]
    layers = [reduce(xor,(pts[a] for a in e)) for e in edges]
    require(len(set(layers))==m,"layer collision")
    masks = labels(n,q,h)
    cols = make_base(q,n,r,pts)
    groups = {t:list(combinations(range(n),t)) for t in range(1,n+1)}
    reference = {t:histogram(q,r,h,t) for t in range(1,r)}
    digest = sha256()
    for graph in range(1<<m):
        owners = match(masks,sets,graph)
        require(owners is not None,"matching failed")
        assigned = [None]*q
        rest = []
        for i,edge in enumerate(owners):
            if edge>=0:
                assigned[layers[edge]] = masks[i]
            else:
                rest.append(masks[i])
        for j,x in enumerate(assigned):
            if x is None:
                assigned[j] = rest.pop()
        require(Counter(assigned)==Counter(masks),"mask multiset changed")
        digest.update(bytes(assigned))
        out = []
        for a,(base,hits) in enumerate(cols):
            col = bytearray(base)
            for i,layer in hits:
                if assigned[layer]&(1<<a):
                    col[i] = q
            col.extend([0,q])
            digest.update(col)
            out.append(col)
        for t,parts in groups.items():
            for i,part in enumerate(parts):
                values = zip(*(out[j] for j in part),strict=True)
                if t<r:
                    require(Counter(values)==reference[t],"lower histogram changed")
                else:
                    count = len(set(values))
                    require(count==q**r+1-int(t==r and graph>>i&1),"wrong support")
    lower = sum(len(groups[t]) for t in range(1,r))
    return dict(order=q,groups=n,arity=r,threshold=q**r,rows=q**r+1,h=h,
                labels=" ".join(map(str,masks)),points=" ".join(map(str,pts)),
                controls=m,systems=1<<m,lower_tables=(1<<m)*lower,projections=(1<<m)*((1<<n)-1-lower),
                sha256=digest.hexdigest())


def boundaries():
    total = 0
    for n in range(3,65):
        for r in range(2,n):
            m = comb(n,r)
            for h in sorted({1,max(1,(m-1)//(2*n)),(m+2*n-1)//(2*n)}):
                for q in sorted({2*h*n,max(2*h*n,m+2*h-1),max(2*h*n,m+2*h)}):
                    hall(n,r,q,h)
                    total += 1
    # Failure when all masks are too scarce, or a single coordinate
    # class can be made completely unavailable.
    for n,r,q,h,avoid in ((7,3,64,2,None),(5,3,10,1,0),(4,2,6,0,None)):
        sets = [sum(1<<a for a in e) for e in combinations(range(n),r)]
        graph = 0 if avoid is None else sum(1<<j for j,e in enumerate(sets) if e>>avoid&1)
        require(not hall(n,r,q,h) and match(labels(n,q,h),sets,graph) is None,"negative case")
    return total


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    print(boundaries(),"capacity tests",flush=True)
    rows = []
    for shape in [(8,4,2),(8,4,3),(16,5,2),(16,5,3),(16,5,4)]:
        d = run(*shape)
        print(shape,d["systems"],"hypergraphs, all projections checked",flush=True)
        rows.append(d)
    output(REPORT/"twins/layers.csv",rows,args.check)
    print(sum(z["systems"] for z in rows),"systems,",
          sum(z["lower_tables"] for z in rows),"lower tables,",sum(z["projections"] for z in rows),"other projections")
