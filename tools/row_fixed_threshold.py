"""Arbitrary allowed triples at a fixed 256 slots and seven labels per column."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from itertools import combinations, permutations, product
from math import comb
from random import Random
from struct import pack

from armprobe.report import require
from row_order import REPORT, output
from row_pair_marginals import partitions

NONZERO = range(1,7)
COMMON = (tuple(permutations(NONZERO,3))+tuple(sorted(set(permutations((3,3,4)))))
          +((3,3,3),(4,4,4)))
CUBES = [tuple((x,y,1+((x+y+i)%2)) for x,y in product((1,2),repeat=2)) for i in range(2)]


def fill(n, idx, values):
    row = bytearray(n)
    for i,v in zip(idx,values,strict=True):
        row[i] = v
    return bytes(row)


def inputs(n):
    require(n>=4,"the all-one row must have more than three nonzero entries")
    cols = range(n)
    base = [bytes([1])*n]+[fill(n,idx,values) for r in range(3) for idx in combinations(cols,r)
            for values in product(NONZERO,repeat=r)]
    for triple in combinations(cols,3):
        base.extend(fill(n,triple,p) for p in COMMON)
    # Bit 1 means allowed, corresponding to even parity in this cube.
    cubes = [tuple([fill(n,t,p) for p in group] for group in reversed(CUBES))
             for t in combinations(cols,3)]
    return base,cubes


def frequencies(cols):
    first = [Counter(col) for col in cols]
    pair = [Counter(zip(a,b,strict=True)) for a,b in combinations(cols,2)]
    require(all(c==first[0] for c in first),"different columns")
    require(all(c==pair[0] for c in pair),"different pairs")
    require(len(first[0])==7 and len(pair[0])==49,"alphabet")
    require(all(pair[0][a,b]==pair[0][b,a] for a in range(7) for b in range(7)),"asymmetry")
    return tuple(pair[0][a,b] for a in range(7) for b in range(7))


def packing(edges):
    def search(rest):
        if not rest:
            return 0
        first = min(rest)
        return max([search(rest-{first})]+[1+search(rest-e) for e in edges if first in e and e<=rest])
    return search


def check(n):
    base,cubes = inputs(n)
    universe = range(n)
    triples = list(combinations(universe,3))
    m = 2+6*n+36*comb(n,2)+129*len(triples)
    limit = (1<<len(triples))-1
    if n<=5:
        masks = range(limit+1)
    else:
        rng = Random(257+n)
        planted = sum(1<<j for j,e in enumerate(triples) if e[0]%3==0 and e[2]==e[0]+2)
        masks = sorted({0,limit,planted,limit^planted}|{rng.getrandbits(len(triples)) for _ in range(12)})
    previous = None
    digest = sha256()
    all_parts = list(partitions(tuple(universe)))
    minimum = set()
    distinct = set()
    for mask in masks:
        rows = base+[v for i,g in enumerate(cubes) for v in g[mask>>i&1]]
        require(len(rows)==m,"shape")
        distinct.add(len(set(rows)))
        require(distinct=={m},"duplicate full row")
        cols = list(zip(*rows,strict=True))
        hist = frequencies(cols)
        if previous is None:
            previous = hist
        require(hist==previous,"a lower-order count changed")
        sizes = {}
        edges = [frozenset(e) for i,e in enumerate(triples) if mask>>i&1]
        for s in range(1,n+1):
            for idx in combinations(universe,s):
                size = len(set(zip(*(cols[i] for i in idx),strict=True)))
                want = (1+6*s+36*comb(s,2)+129*comb(s,3)
                        +int(s>=3)-int(s==3 and frozenset(idx) in edges))
                require(size==want,"unexpected support")
                sizes[idx] = size
        best = min(len(p) for p in all_parts if all(sizes[g]<=256 for g in p))
        t = packing(edges)(frozenset(universe))
        require(best==(n-t+1)//2,"optimum")
        minimum.add(best)
        digest.update(b"".join(rows))
    require(min(minimum)==(n+2)//3 and max(minimum)==(n+1)//2,"range")
    return dict(n=n,rows=m,unique_min=min(distinct),unique_max=max(distinct),alphabet=7,
                decisions=len(triples),instances=len(masks),all_projections=len(masks)*((1<<n)-1),
                partitions=len(all_parts),min_tables=min(minimum),max_tables=max(minimum),
                pair_digest=sha256(pack("<49I",*previous)).hexdigest(),input_digest=digest.hexdigest())


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    args = cli.parse_args()
    require(len(set(COMMON))==125 and set(COMMON).isdisjoint(CUBES[0]+CUBES[1]),"padding")
    require((1,1,1) in CUBES[0] and (1,1,1) not in CUBES[1],"parity")
    require(all(x[:2]==y[:2] and x[2]!=y[2] for x,y in zip(*CUBES,strict=True)),"column swaps")
    results = [check(n) for n in (4,5,6,8)]
    output(REPORT/"twins/fixed.csv",results,args.check)
    print(sum(r["instances"] for r in results),"panels,",
          sum(r["all_projections"] for r in results),"subsets all verified")
