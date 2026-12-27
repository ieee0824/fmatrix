"""Independent threshold bits on all 35 triples with 257 distinct rows."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from itertools import combinations, product
from math import prod
from random import Random

from armprobe.report import require
from row_order import REPORT, output
from row_six_switches import proj

POINTS = tuple(range(7))
TRIPLES = tuple(combinations(POINTS,3))
PAIRS = tuple(combinations(POINTS,2))
N = len(TRIPLES)


def colors(t):
    return {j:prod(j-k for k in t)%7 for j in POINTS if j not in t}


def gadget(t,enabled):
    color = colors(t)
    rows = []
    for side,j in product(range(2),range(3)):
        row = [0]*7
        start = sum(t)%3
        x,y,z = t[start:]+t[:start]
        row[x],row[y],row[z] = side^int(not enabled),j,(j+side)%3
        for k,shift in zip(color,(0,1,2,2),strict=True):
            row[k] = 3*color[k]+(j+shift*side)%3
        rows.append(tuple(row))
    return rows


# Orbit representative, exterior slopes and relabelings. The witness
# was found by finite constraint search. No solver is needed to check it.
PATTERNS = (
    ((0,1,2),(0,2,1,2),(0,1,2,3,0,4,1,6,7,4,5,3)),
    ((1,3,0),(2,2,0,1),(10,2,0,8,7,10,10,2,8,2,0,8)),
    ((1,4,0),(2,0,1,2),(1,6,4,8,7,6,0,4,3,0,10,9)),
    ((0,1,5),(2,0,1,2),(7,8,5,4,5,7,9,2,5,7,8,6)),
    ((0,2,4),(0,2,2,1),(2,9,1,4,5,3,9,10,3,1,6,0)),
)


def cyclic(t,enabled):
    (x,y,z),slopes,symbols,h = next((u,s,c,j) for u,s,c in PATTERNS for j in POINTS
                                    if tuple(sorted((i+j)%7 for i in u))==t)
    out = [k for k in POINTS if k not in (x,y,z)]
    rows = []
    for side,j in product(range(2),range(3)):
        row = [0]*7
        row[x],row[y],row[z] = side^int(not enabled),j,(j+side)%3
        for l,(k,shift) in enumerate(zip(out,slopes,strict=True)):
            row[k] = 3+symbols[l*3+(j+shift*side)%3]
        rows.append(tuple(row[(k-h)%7] for k in POINTS))
    return rows


def extras(blocks):
    q = 11
    # All symbols are in [3,q+2], so a forbidden projection must
    # occur on three outside columns. Both states have the same values.
    banned = {s:set() for s in TRIPLES}
    for t,(off,on) in zip(TRIPLES,blocks,strict=True):
        for s in combinations(tuple(colors(t)),3):
            require(proj(off,s)==proj(on,s),"exterior changed")
            banned[s].update(proj(off,s))
    safe = []
    for a,b,c in product(range(q),repeat=3):
        row = tuple(3+((a*j+b)*j+c)%q for j in POINTS)
        if all(tuple(row[j] for j in s) not in forb for s,forb in banned.items()):
            safe.append(row)
    require(len(safe)>=q**3-4*6*N,"polynomial filler bound")
    return safe


def family(build=gadget):
    blocks = [(build(t,False),build(t,True)) for t in TRIPLES]
    extra = extras(blocks)
    fixed = [(0,)*7]+extra[:256-6*N]
    require(len(fixed)==47,"fixed rows")
    for off,on in blocks:
        require(len(set(off+on))==12,"uncancelled rows")
        for pair in PAIRS:
            require(Counter(proj(off,pair))==Counter(proj(on,pair)),"pair changed")
    for size in (3,4):
        for s in combinations(POINTS,size):
            seen = set(proj(fixed,s))
            require(len(seen)==len(fixed),"fixed rows collide")
            for t,(off,on) in zip(TRIPLES,blocks,strict=True):
                a,b = set(proj(off,s)),set(proj(on,s))
                expected = {(0,0,0)} if t==s else set()
                require(len(a)==len(b)==6 and not seen&a and seen&b==expected,"projection")
                seen.update(a|b)
    return fixed,blocks,len(extra)


def samples(fixed,blocks):
    """Check actual matrices in addition to the simultaneous projection proof."""
    all_bits = (1<<N)-1
    rng = Random(202612280120)
    masks = [0,all_bits]+[1<<j for j in range(N)]+[all_bits^(1<<j) for j in range(N)]
    masks.extend((1<<j)|(1<<k) for j,k in combinations(range(N),2))
    masks.extend(rng.getrandbits(N) for _ in range(128))
    hist = None
    for mask in dict.fromkeys(masks):
        rows = fixed+[r for j,g in enumerate(blocks) for r in g[mask>>j&1]]
        require(len(rows)==len(set(rows))==257,"rows")
        actual = [Counter(proj(rows,t)) for t in PAIRS]
        if hist is None:
            hist = actual
        require(hist==actual and max(map(len,hist))<=256,"pair histograms")
        triples = [len(set(proj(rows,s))) for s in TRIPLES]
        require(triples==[257-(mask>>j&1) for j in range(N)],"toggle bit")
        require(all(len(set(proj(rows,s)))==257 for s in combinations(POINTS,4)),"four columns")
        counts = [len(set(col)) for col in zip(*rows,strict=True)]
        body = bytes(x for r in rows for x in r)
        yield dict(mask=f"{mask:09x}",enabled=mask.bit_count(),tables=3 if min(triples)==256 else 4,
                   symbols=" ".join(map(str,counts)),pair_min=min(map(len,hist)),
                   pair_max=max(map(len,hist)),sha256=sha256(body).hexdigest())


def run(build=gadget):
    fixed,blocks,available = family(build)
    data = list(samples(fixed,blocks))
    symbols = " ".join(["21" if build==gadget else "14"]*7)
    require(all(row["symbols"]==symbols for row in data),"alphabet sizes")
    print(available,"safe fillers,",len(data),"materialized inputs,",2**N-1,"three-table masks, 1 four-table mask")
    return data


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    output(REPORT/"twins/seven.csv",run(),args.check)
    output(REPORT/"twins/seven14.csv",run(cyclic),args.check)
