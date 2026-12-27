"""Exact support thresholds with identical marginals for groups of three or more."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from itertools import combinations, product
from math import comb
from random import Random

from armprobe.report import require
from row_order import REPORT, output

# Binary extensions used by these small examples. Other examples use prime fields.
REDUCE = {4:7, 8:11, 16:19}


def evaluations(q, n, r):
    require(q in (3, 5, 7) or q in REDUCE, "unsupported order")
    def mul(a, b):
        v = 0
        while b:
            if b&1:
                v ^= a
            a <<= 1
            if a>=q:
                a ^= REDUCE[q]
            b >>= 1
        return v
    def field(a, b):
        return a^b if q in REDUCE else (a+b)%q
    table = [[mul(a,b) if q in REDUCE else a*b%q for b in range(q)] for a in range(q)]
    for row in table[1:]:
        require(len(set(row))==q,"not a field")
    for coefficients in product(range(q), repeat=r):
        row = [1]*n
        for b in coefficients:
            row = [field(table[a][v], b) for a,v in enumerate(row)]
        yield row


class Witness:
    """All r-sets have distinct monic witnesses. Split each zero class in half."""
    def __init__(self, q, n, r):
        require(3<=r<=n<=q,"shape")
        self.q, self.n, self.r = q, n, r
        self.edges = list(combinations(range(n), r))
        self.m = q**r+1
        h = q**(r-1)
        self.freq = [h-h//2+1, h-1]+[h]*(q-2)+[h//2+1]
        data = list(evaluations(q,n,r))
        hole = data.pop(next(i for i,row in enumerate(data) if 0 not in row))
        witness = {}
        for i,row in enumerate(data):
            zeros = tuple(a for a,v in enumerate(row) if v==0)
            if len(zeros)==r:
                require(zeros not in witness,"repeated root set")
                witness[zeros] = i
        require(set(witness)==set(self.edges),"missing root set")
        self.cols = []
        self.swaps = {}
        for a in range(n):
            # Put the one shorter unsplit class in position 1 in all columns.
            d = list(range(q))
            d[1],d[hole[a]] = d[hole[a]],d[1]
            col = bytearray(d[row[a]] for row in data)
            special = [edge for edge in self.edges if a in edge]
            used = {witness[e] for e in special}
            free = [i for i,v in enumerate(col) if v==0 and i not in used]
            t = comb(n-1,r-1)
            require(len(used)==t and len(free)==h-t and 2*t<=h,"balance")
            for i in free[:h//2]:
                col[i] = q
            for edge,j in zip(special,free[:t], strict=True):
                if edge[-1]==a:
                    self.swaps[edge] = a, witness[edge], j
            self.cols.append(col+bytes([0,q]))
        cells = [(a,u) for a,i,j in self.swaps.values() for u in (i,j)]
        require(len(set(cells))==len(self.edges)*2,"independent controls")

    def columns(self, mask):
        # Start from all r-sets allowed. One transposition in one column
        # forbids exactly one r-set while preserving every symbol count.
        cols = [bytearray(x) for x in self.cols]
        for k,e in enumerate(self.edges):
            if not (mask>>k&1):
                a,i,j = self.swaps[e]
                require((cols[a][i],cols[a][j])==(0,self.q),"swap values")
                cols[a][i],cols[a][j] = self.q,0
        return cols

    def check(self,mask, digest, exhaustive):
        cols = self.columns(mask)
        expected = dict(enumerate(self.freq))
        for col in cols:
            require(len(col)==self.m and Counter(col)==expected,"equal marginals")
            digest.update(col)
        # Each projected size is counted directly on the final rows.
        for k,e in enumerate(self.edges):
            projection = [cols[a] for a in e]
            count = len(set(zip(*projection,strict=True)))
            require(count==self.m-(mask>>k&1),"threshold")
        if exhaustive:
            for size in range(1,self.n+1):
                if size==self.r:
                    continue
                for part in combinations(cols,size):
                    count = len(set(zip(*part,strict=True)))
                    require(count<self.m if size<self.r else count==self.m,"other arity")
        # For larger shapes, all larger projections follow from the
        # uniqueness of base projections and the number of marked cells.
        require(all(sum(x in (0,self.q) for x in row)<=self.r
                    for row in zip(*(v[:-2] for v in cols),strict=True)),"oversized marker")


def run(q,n,r):
    w = Witness(q,n,r)
    width = len(w.edges)
    all_on = (1<<width)-1
    if width<=10:
        masks = list(range(1<<width))
    else:
        rng = Random(q*10000+n*100+r)
        masks = [0,all_on,all_on//3]+[rng.getrandbits(width) for _ in range(5)]
    for e in w.edges:
        require(len(set(zip(*(w.cols[a][:-2] for a in e),strict=True)))==w.m-2,"base projection")
    digest = sha256()
    for graph in masks:
        w.check(graph,digest,n<=7)
    return dict(order=q,columns=n,arity=r,rows=w.m,alphabet=q+1,
                frequency=" ".join(map(str,w.freq)),switches=width,graphs=len(masks),
                projections=len(masks)*width,full_lattice=int(n<=7),sha256=digest.hexdigest())


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    shapes = [(3,3,3),(4,4,3),(5,5,3),(5,5,4),(5,5,5),(7,6,3),(8,8,3),(16,16,3)]
    results = [run(*shape) for shape in shapes]
    output(REPORT/"twins/higher.csv",results,args.check)
    print(len(results),"shapes,",sum(x["graphs"] for x in results),"systems,",
          sum(x["projections"] for x in results),"threshold projections")
