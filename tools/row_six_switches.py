"""Six groups and 257 rows: toggle all twenty byte-sized triples with equal pair counts."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from itertools import combinations,product
from random import Random

from armprobe.report import require
from row_order import REPORT,output

COLUMNS = tuple(range(6))
TRIPLES = tuple(combinations(COLUMNS,3))
PAIRS = tuple(combinations(COLUMNS,2))
WIDTH = len(TRIPLES)
ALL = (1<<WIDTH)-1


def outside(z):
    return tuple(j for j in COLUMNS if j not in z)


def colors(z):
    # Coordinate i is outside. The two other missing coordinates form
    # an edge of K5. Incident edges have different endpoint sums mod 5.
    out = outside(z)
    color = {}
    for i in out:
        rest = [a for a in COLUMNS if a!=i]
        color[i] = sum(rest.index(a) for a in out if a!=i)%5
    return color


def gadget(z,enabled):
    out,c = outside(z),colors(z)
    rows = []
    for x,y in product(range(2),repeat=2):
        bits = x,y,x^y^int(not enabled)
        row = [0]*6
        for i,j,v in zip(z,out,bits,strict=True):
            row[i] = v
            row[j] = 2+2*c[j]+v
        rows.append(tuple(row))
    return rows


def points():
    powers = [[0]*8 for _ in range(8)]
    for a,b in product(range(8),repeat=2):
        v,w = 0,a
        for j in range(3):
            if b>>j&1:
                v ^= w
            w <<= 1
            if w&8:
                w ^= 11
        powers[a][b] = v
    for a,b,c in product(range(8),repeat=3):
        yield tuple(2+(powers[x][powers[x][a]^b]^c) for x in COLUMNS)


def proj(rows,s):
    return [tuple(row[i] for i in s) for row in rows]


def fill(gadgets):
    banned = {}
    for z,blocks in zip(TRIPLES,gadgets,strict=True):
        t = outside(z)
        banned[t] = set(proj(blocks[0]+blocks[1],t))
    safe = [row for row in points() if all(tuple(row[i] for i in t) not in avoid for t,avoid in banned.items())]
    require(len(safe)>=512-8*WIDTH,"not enough filler")
    require(all(len(set(proj(safe,z)))==len(safe) for z in TRIPLES),"polynomial projection")
    return safe[:256-4*WIDTH],len(safe)


def family():
    gadgets = [(gadget(z,False),gadget(z,True)) for z in TRIPLES]
    filler,available = fill(gadgets)
    fixed = [(0,)*6]+filler
    require(len(fixed)+4*WIDTH==257,"row count")
    # Each disjoint group of four rows preserves every pair histogram
    # locally. Other gadgets and the filler do not need to be read.
    for z,(off,on) in zip(TRIPLES,gadgets,strict=True):
        for pair in PAIRS:
            require(Counter(proj(off,pair))==Counter(proj(on,pair)),"pair table")
        require(len(set(off+on))==8,"distinct toggle states")
    ranges = []
    for t in TRIPLES:
        seen = set(proj(fixed,t))
        require(len(seen)==len(fixed),"fixed collision")
        for z,(off,on) in zip(TRIPLES,gadgets,strict=True):
            a,b = set(proj(off,t)),set(proj(on,t))
            require(len(a)==len(b)==4,"within-gadget collision")
            require(not a&seen and b&seen==({(0,0,0)} if z==t else set()),"inter-gadget collision")
            seen.update(a|b)
        ranges.append(len(seen))
    # No fourth coordinate can be zero in the only possible collision.
    require(all(row.count(0)<=3 for block in gadgets for rows in block for row in rows),"fourth zero")
    return fixed,gadgets,available,ranges


def materialize(fixed,gadgets,mask):
    return fixed+[r for j,g in enumerate(gadgets) for r in g[mask>>j&1]]


def complementary():
    return [(j,TRIPLES.index(outside(z))) for j,z in enumerate(TRIPLES) if z[0]==0]


def count_masks():
    # The first ten combinations contain 0, the last ten are their
    # complements in reverse order. Test all 2^20 masks independently.
    pairs = complementary()
    require(pairs==[(i,19-i) for i in range(10)],"complement order")
    both = 0
    for high in range(1024):
        opposite = sum((high>>i&1)<<(9-i) for i in range(10))
        both += sum(bool(low&opposite) for low in range(1024))
    require(both==2**WIDTH-3**10,"cover count")
    return both


def check_samples(fixed,gadgets,alphabet):
    count = count_masks()
    rng = Random(202612280110)
    masks = [0,ALL]+[1<<j for j in range(WIDTH)]+[ALL^(1<<j) for j in range(WIDTH)]
    masks += [(1<<j)|(1<<k) for j,k in combinations(range(WIDTH),2)]
    masks += [rng.getrandbits(WIDTH) for _ in range(128)]
    hist = None
    records = []
    for mask in dict.fromkeys(masks):
        rows = materialize(fixed,gadgets,mask)
        require(len(set(rows))==len(rows)==257,"distinct rows")
        actual = [Counter(proj(rows,s)) for s in PAIRS]
        if hist is None:
            hist = actual
        require(actual==hist and all(len(h)<=256 for h in hist),"marginals")
        triples = [len(set(proj(rows,s))) for s in TRIPLES]
        require(triples==[257-(mask>>j&1) for j in range(WIDTH)],"toggle")
        require(all(len(set(proj(rows,s)))==257 for s in combinations(COLUMNS,4)),"four-column support")
        two = any(triples[j]==triples[k]==256 for j,k in complementary())
        body = bytes(v for row in rows for v in row)
        require(max(body)<alphabet,"alphabet")
        records.append(dict(mask=f"{mask:05x}",enabled=mask.bit_count(),tables=2 if two else 3,
                            symbols=" ".join(str(len(set(col))) for col in zip(*rows)),
                            pair_sizes=" ".join(str(len(h)) for h in hist),sha256=sha256(body).hexdigest()))
    print(len(records),"materialized inputs,",count,"two-table masks,",2**WIDTH-count,"three-table masks")
    return records


def run():
    fixed,gadgets,available,ranges = family()
    print(available,"safe fillers,",min(ranges),max(ranges),"projected union sizes")
    return check_samples(fixed,gadgets,12)


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    output(REPORT/"twins/six.csv",run(),args.check)
