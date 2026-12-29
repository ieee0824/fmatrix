"""Exact obstruction to affine five-trit projections via arbitrary bit gates.

Only the two most significant bit tests and the congruence modulo 128
are needed. Each plane can read every possible earlier modular signal,
even if those inputs would exceed the instruction or register budget.
"""
from collections import Counter
from itertools import product
from trit_review_28 import CUBE, dot, s8, weights


def require(ok, why):
    if not ok:
        raise ValueError(why)


def magnitudes(v):
    return sum(map(abs,v))


def rank2(rows):
    basis = {}
    for v in rows:
        mask = sum((w & 1) << j for j,w in enumerate(v))
        while mask:
            j = mask.bit_length()-1
            if j not in basis:
                basis[j] = mask
                break
            mask ^= basis[j]
    return len(basis)


def directions(p):
    return [v for v in product(range(-2,3),repeat=5) if dot(p,v)==128]


def legal_rows(p):
    return {tuple(s8(a*t) for a in p) for t in range(256)
            if magnitudes(s8(a*t) for a in p)<=127}


def mod128(p):
    # All possible affine slopes which agree on low seven bits between
    # two left codes at distance 128. -128 is never a valid slope.
    require(rank2(directions(p))==4, ("mod 128 kernel",p))
    rows=set()
    for t in range(128):
        residues=[a*t%128 for a in p]
        for v in product(*[(a, a-128) if a else (0,) for a in residues]):
            if magnitudes(v)<=127:
                rows.add(v)
    return rows


def signals(rows):
    for w in sorted(rows):
        norm=magnitudes(w)
        if norm:
            for b in range(norm-128,128-norm):
                yield w,b


def equal_pairs(rows,bit):
    # Build a spanning star for each equivalence class. All 243 inputs
    # are retained. Biases and both orientations are independent.
    tags=[0]*len(CUBE)
    for w,b in signals(rows):
        for i,x in enumerate(CUBE):
            tags[i] = 2*tags[i] + (((b+dot(x,w))>>bit)&1)
    first={}
    pairs=[]
    for i,t in enumerate(tags):
        if t in first:
            pairs.append((i,first[t]))
        else:
            first[t]=i
    return pairs


def test(p):
    old=legal_rows(p)
    possible=mod128(p)
    require(old<=possible,p)
    # A candidate could be produced by a separate Boolean gate at
    # this bit only if it is constant on every input class.
    pairs=[equal_pairs(old,j) for j in (7,6)]
    count=Counter(types=1,modular=len(old),extra=len(possible-old))
    for w in sorted(possible-old):
        y=[dot(w,x) for x in CUBE]
        for b in range(magnitudes(w)-128,128-magnitudes(w)):
            count["biases"]+=1
            for bit,eq in zip((7,6),pairs):
                if any(((y[i]+b)^(y[j]+b)) & (1<<bit) for i,j in eq):
                    count["bit"+str(bit)]+=1
                    break
            else:
                raise ValueError(("unexpected bitwise projection",p,w,b))
    require(count["biases"]==count["bit7"]+count["bit6"],"missing bias")
    return count


def main():
    groups={n:Counter() for n in (27,28,29)}
    for p in weights():
        groups[p[3]].update(test(p))
    total=sum(groups.values(),Counter())
    require(total["types"]==25,"coefficient classes")
    for key,val in (*groups.items(),("all",total)):
        print(key,dict(val))


if __name__=="__main__":
    main()
