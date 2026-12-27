"""Two independent three-column collisions in every nine-row block, eight groups."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from itertools import combinations, product
from random import Random

from armprobe.report import require
from row_order import REPORT, output
from row_six_switches import proj

G = tuple(range(8))
PAIRS = tuple(combinations(G,2))
TRIPLES = tuple(combinations(G,3))
N = len(TRIPLES)
DIRECTIONS = (1,2,5,4,6,3,7)


def planes():
    # A plane and its complement are matched by translation. Each
    # nonzero displacement serves exactly one of the seven normals.
    for n,v in enumerate(DIRECTIONS,1):
        require((v&n).bit_count()%2==1,"translation lies inside plane")
        for bit in range(2):
            a,b,c,d = (j for j in G if (n&j).bit_count()%2==bit)
            yield v,(a,b,c,d),0
            yield v,(c,d,a,b),2


def rows_for(index,v,plane,h,choice):
    """The four forms have different directions; each occurs twice."""
    a,b,c,d = plane
    private = 5+index*3
    rows = []
    for x,y in product(range(3),repeat=2):
        r = [None]*8
        u = (x+y+int(not (choice&1)))%3
        w = (x-y+int(not (choice&2)))%3
        for j,z in zip(plane,(x,y,u,w),strict=True):
            r[j^v] = private+z
            if j==a or j==b:
                r[j] = h+z if z<2 else private+z
            elif z==0:
                r[j] = h+int(j==d)
            else:
                r[j] = private+z
        rows.append(tuple(r))
    return rows


def family():
    anchors = [(j,)*8 for j in range(5)]
    parts = []
    indices = []
    for index,(v,p,h) in enumerate(planes()):
        a,b,c,d = p
        targets = [tuple(sorted((a,b,k))) for k in (c,d)]
        indices.append([TRIPLES.index(t) for t in targets])
        states = [rows_for(index,v,p,h,m) for m in range(4)]
        for t in PAIRS:
            counts = [Counter(proj(r,t)) for r in states]
            require(all(hh==counts[0] for hh in counts),"pair marginals")
        parts.append((h,targets,states))
    require(sorted(i for pair in indices for i in pair)==list(range(N)),"bad partition")
    for width in (3,4):
        for t in combinations(G,width):
            used = set(proj(anchors,t))
            for h,targets,states in parts:
                union = set()
                for mask,rows in enumerate(states):
                    found = set(proj(rows,t))
                    expected = {(h+j,)*3 for j,s in enumerate(targets) if t==s and mask>>j&1}
                    require(len(found)==9 and found&used==expected,"unexpected collision")
                    union.update(found)
                used.update(union)
    return anchors,indices,[s for h,targets,s in parts]


def matrix(fixed,positions,states,mask):
    rows = list(fixed)
    for (i,j),block in zip(positions,states,strict=True):
        rows.extend(block[(mask>>i&1)+2*(mask>>j&1)])
    return rows


def count_masks():
    """Count intersecting families and their signed sum using vertex deletion."""
    from functools import cache
    adjacent = [sum(1<<j for j,u in enumerate(TRIPLES) if not set(s).intersection(u)) for s in TRIPLES]
    require(all(neighbors.bit_count()==10 for neighbors in adjacent),"Kneser graph degree")

    @cache
    def avoid(remaining):
        if not remaining:
            return 1,1
        bit = remaining&-remaining
        i = bit.bit_length()-1
        without = remaining^bit
        a,s = avoid(without)
        b,t = avoid(without&~adjacent[i])
        return a+b,s-t

    result = avoid((1<<N)-1)
    avoid.cache_clear()
    return result


def samples():
    parts = family()
    all_bits = (1<<N)-1
    rng = Random(202612280125)
    # Every pair of enabled triples tests the overlap vs disjoint rule.
    masks = [0,all_bits]+[1<<j for j in range(N)]+[all_bits^(1<<j) for j in range(N)]
    masks.extend((1<<j)|(1<<k) for j,k in combinations(range(N),2))
    masks.extend(rng.getrandbits(N) for _ in range(128))
    hist = None
    for mask in dict.fromkeys(masks):
        rows = matrix(*parts,mask)
        require(len(rows)==len(set(rows))==257,"row count")
        actual = [Counter(proj(rows,t)) for t in PAIRS]
        if hist is None:
            hist = actual
        require(actual==hist and max(map(len,hist))<=256,"pair histogram")
        support = [len(set(proj(rows,t))) for t in TRIPLES]
        require(support==[257-(mask>>j&1) for j in range(N)],"wrong toggle pattern")
        # The simultaneous check above covers all four-column sets.
        enabled = [set(t) for t,q in zip(TRIPLES,support,strict=True) if q<=256]
        three = any(s.isdisjoint(t) for s,t in combinations(enabled,2))
        counts = [len(set(col)) for col in zip(*rows,strict=True)]
        require(counts==[68]*8,"alphabet")
        body = bytes(v for row in rows for v in row)
        yield dict(mask=f"{mask:014x}",enabled=len(enabled),tables=3 if three else 4,
                   symbols=max(counts),pair_min=min(map(len,hist)),pair_max=max(map(len,hist)),
                   sha256=sha256(body).hexdigest())


def run():
    four,signed = count_masks()
    require((four,signed)==(32095507,-205),"independence polynomial")
    data = list(samples())
    print(len(data),"materialized inputs,",2**N-four,"three-table masks,",four,
          "four-table masks, signed sum",signed)
    return data


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    output(REPORT/"twins/eight.csv",run(),args.check)
