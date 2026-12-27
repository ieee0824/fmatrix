"""Check the reduction for free binary columns and a fixed one-byte support limit."""
from argparse import ArgumentParser
from hashlib import sha256
from itertools import combinations, permutations, product
from math import comb

from armprobe.report import require
from row_order import REPORT, output


def mask(seq):
    return sum(1<<i for i in seq)


CUBES = [[v for v in range(32) if v.bit_count()%2==i] for i in (0,1)]


def edge_id(S,d):
    # A fixed rejection and a fixed acceptance are distinguished from
    # the 3-dimensional matching decisions.
    parts = [i//d for i in S]
    if len(set(parts))<5:
        return -1
    if parts!=list(range(5)):
        return -2
    i,j,k = (a%d for a in S[:3])
    return (i*d+j)*d+k


def denied(tag,graph):
    return tag==-1 or tag>=0 and not (graph>>tag&1)


def rows(d, h, graph):
    n = 9*d
    for w in range(6):
        for cols in combinations(range(n+h),w):
            if w<5 or cols[-1]>=n:
                yield mask(cols)
    tags = combinations(range(n,n+h),6)
    for S in combinations(range(n),5):
        tag = mask(next(tags))
        for value in CUBES[int(denied(edge_id(S,d),graph))]:
            yield tag|mask(s for j,s in enumerate(S) if value>>j&1)


def cover(d, graph):
    # Each selected nine-column table uses one different vertex from
    # each part. Calculate the matching number independently by brute force.
    triples = [e for j,e in enumerate(product(range(d),repeat=3)) if graph>>j&1]
    matches = max(t for t in range(d+1) if any(
        all(len(set(axis))==t for axis in zip(*M)) for M in combinations(triples,t)))
    exact = any(all(graph>>((i*d+p[i])*d+q[i])&1 for i in range(d))
                for p in permutations(range(d)) for q in permutations(range(d)))
    require(exact==(matches==d),"matching definition")
    return matches


def check(d):
    n = d*9
    h = 8
    while comb(h,6)<comb(n,5):
        h += 8
    m = sum(comb(n+h,i) for i in range(6))+15*comb(n,5)
    # Fixed (always rejected) nines and all transversals, independently
    # projecting the actual five-set rules on each of them.
    subsets = {S:edge_id(S,d) for S in combinations(range(n),5)}
    cross = {}
    for S in combinations(range(n),9):
        ids = [subsets[U] for U in combinations(S,5)]
        if len({i//d for i in S})!=9:
            require(-1 in ids,"forbidden repetition")
            continue
        choices = [i for i in ids if i>=0]
        require(len(choices)==1 and -1 not in ids,"transversal decision")
        cross[mask(S)] = choices[0]
    require(len(cross)==d**9,"transversal count")
    full = (1<<n)-1
    perfect = 0
    for graph in range(1<<(d**3)):
        feasible = {s for s,i in cross.items() if not denied(i,graph)}
        # For d<=2 exhaustive disjoint packing reduces to complement membership.
        number = (0 if not feasible else 2 if any(full^s in feasible for s in feasible) else 1)
        require(cover(d,graph)==number,"wrong matching number")
        tables = number+(n+h-9*number+7)//8
        require((tables==d+h//8)==(number==d),"threshold")
        perfect += number==d
    selected = (0,(1<<(d**3))-1)
    projections = [mask(range(0,n,d)),mask(range(n,n+9)),mask(range(1,10)),mask(range(10))]
    digests = []
    for graph in selected:
        # The families of weights 0..5 are generated once in increasing
        # order within each row. Tags are pairwise distinct and have six
        # ones, so they cannot touch the lower-weight rows.
        digest = sha256()
        count = 0
        hist = [set() for _ in projections]
        for x in rows(d,h,graph):
            digest.update(x.to_bytes(8,"little"))
            for j,p in enumerate(projections):
                hist[j].add(p&x)
            count += 1
        require(count==m and len(hist[0])==256+int(graph==0),"primary test")
        require(all(len(t)>256 for t in hist[1:]),"mixed / oversized table")
        digests.append(digest.hexdigest())
    return dict(d=d,main=n,tags=h,rows=m,graphs=1<<(d**3),perfect=perfect,
                nine_sets=comb(n,9),transversals=len(cross),target=d+h//8,
                empty_hash=digests[0],full_hash=digests[1])


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    args = cli.parse_args()
    # Any four selected positions see each possible tuple equally often
    # on either side of the parity trade. Constant tag bits do not change it.
    for omitted in range(5):
        expected = {v&~(1<<omitted) for v in range(32)}
        for cube in CUBES:
            require({v&~(1<<omitted) for v in cube}==expected and len(cube)==16,"projection")
    cases = [check(d) for d in (1,2)]
    output(REPORT/"twins/binary.csv",cases,args.check)
    print(sum(x["graphs"] for x in cases),"three-dimensional matching instances checked")
