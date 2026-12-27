"""Same 28 joint histograms on 257 rows; the minimum number of byte lookups changes."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from itertools import combinations, islice, permutations
from math import comb

from armprobe.report import require
from row_joint_support import evaluations
from row_order import REPORT, output

LABEL = bytes([225,0,210,45,180,75,120,135,30])
LAYERS = (15,240,51,204)
POINTS = range(8)


def base():
    # Coefficients of X² are 0..3, followed by the 64 lower pairs.
    rows = [(i//64,row) for i,row in enumerate(islice(evaluations(8,8,3),256))]
    hole = next(i for i,(_,row) in enumerate(rows) if 0 not in row)
    _,shorter = rows.pop(hole)
    for c,row in rows:
        renamed = tuple(1 if v==a else a if v==1 else v for v,a in zip(row,shorter,strict=True))
        yield c,renamed


def codes(rows, masks):
    for c,row in rows:
        yield bytes(LABEL[v if v else 8*(masks[c]>>i&1)] for i,v in enumerate(row))
    yield bytes([LABEL[0]])*8
    yield bytes([LABEL[8]])*8


def histogram(cols):
    tables = []
    for a,b in combinations(cols,2):
        count = Counter(zip(a,b,strict=True))
        tables.append(tuple(count[i,j] for i in LABEL for j in LABEL))
    return tuple(tables)


def partitions(part):
    if not part:
        yield ()
        return
    for mask in range(1<<(len(part)-1)):
        group = (part[0],)+tuple(a for i,a in enumerate(part[1:]) if mask>>i&1)
        for rest in partitions(tuple(a for a in part[1:] if a not in group)):
            yield (group,)+rest


def name(pack):
    return " ".join("".join(map(str,e)) for e in pack)


def systems():
    rows = list(base())
    options = list(partitions(tuple(POINTS)))
    require(len(options)==len(set(options))==4140,"Bell(8)")
    earlier = None
    for masks in permutations(LAYERS):
        data = list(codes(rows,masks))
        cols = list(zip(*data,strict=True))
        require(len(set(data))==len(data)==257,"distinct rows")
        freq = dict(zip(LABEL,[17,31]+[32]*6+[17],strict=True))
        require(all(Counter(col)==freq for col in cols),"common histograms")
        bits = [bytes((v>>k)&1 for v in col) for col in cols for k in range(8)]
        require(len(set(bits))==64 and set(map(sum,bits))=={113},"distinct balanced binary columns")
        tab = histogram(cols)
        if earlier is None:
            earlier = tab
        require(tab==earlier and len(tab)==comb(8,2),"pair marginals")
        supports = {}
        good = []
        for r in range(1,9):
            for idx in combinations(POINTS,r):
                size = len(set(zip(*(cols[i] for i in idx),strict=True)))
                supports[idx] = size
                if r==3:
                    i,j,k = idx
                    slot = i^j^k
                    feasible = slot<4 and len({masks[slot]>>a&1 for a in idx})==1
                    if feasible:
                        good.append(idx)
                    require(size==257-int(feasible),"triple")
                else:
                    require(size<257 if r<3 else size==257,"other arity")
        valid = [p for p in options if all(supports[g]<=256 for g in p)]
        best = min(valid,key=lambda p:(len(p),sum(supports[g] for g in p),p))
        need = len(best)
        require(need in (3,4) and len(good)==4,"cost")
        yield dict(masks=" ".join(map(str,masks)),allowed=name(good),minimum=need,
                   minimizers=sum(len(p)==need for p in valid),example=name(best),
                   entries=sum(supports[g] for g in best),
                   pair_sha256=sha256(bytes(x for t in tab for x in t)).hexdigest(),
                   input_sha256=sha256(b"".join(data)).hexdigest())


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    args = cli.parse_args()
    cases = list(systems())
    require(len({r["input_sha256"] for r in cases})==24,"different inputs")
    require({r["minimum"] for r in cases}=={3,4},"separation")
    output(REPORT/"twins/marginals.csv",cases,args.check)
    print(len(cases),"arrays, identical pair tables, minimum counts",Counter(r["minimum"] for r in cases))
