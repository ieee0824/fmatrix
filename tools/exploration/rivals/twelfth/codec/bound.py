"""Necessary conditions for the mirrored W4 construction with full overlay.

Only a small table with the 15 membership classes of 165 triples is used.
Pass a directory containing witness.py as the first argument if needed.
"""
from itertools import product
from collections import Counter
import sys
from pathlib import Path

sys.path.insert(0, sys.argv[1] if len(sys.argv)>1 else str(Path(__file__).resolve().parents[1]/"modes"))
from witness import W4


def data(w, over=8):
    rows = [set(row) for row in w["sides"]]
    universe = set().union(*rows)
    assert len(universe) == 165 and all(len(row)==64 for row in rows)
    counts = [0]*16
    for t in universe:
        counts[sum(1<<i for i, row in enumerate(rows) if t in row)] += 1
    cap = [256-4*over-55*len(x)-11*len(y) for x,y in zip(w["one"],w["two"])]
    missed = [sum(n for j,n in enumerate(counts) if j & m == 0) for m in range(16)]
    opts = [[] for _ in range(16)]
    for i, n in enumerate(counts):
        if not n:
            continue
        limit = sum(c for k,c in enumerate(cap) if i>>k & 1)
        for m in range(16):
            if missed[m]+over*i.bit_count()*m.bit_count() <= limit:
                opts[i].append(m)
    return counts, cap, missed, opts


def enumerate_profiles(w, over=8):
    counts, cap, missed, opts = data(w,over)
    nodes = [1,2,4,8]
    assert all(counts[i] for i in nodes)
    limit = sum(cap)
    lb = sum(counts[i]*min(m.bit_count() for m in allowed)
             for i,allowed in enumerate(opts) if allowed)
    intersections = [((i,j), missed[(1<<i)|(1<<j)]-37)
                     for i in range(4) for j in range(i+1,4)]
    print("over",over,"capacity",cap,limit,"membership counts",counts)
    print("intersections",intersections,
          "by degree",[sum(c for i,c in enumerate(counts) if i.bit_count()==k)
                       for k in range(1,5)])
    print("first lower",lb,"single options", [opts[i] for i in nodes])
    baseline = [0]*16
    for i,allowed in enumerate(opts):
        if allowed:
            baseline[i] = counts[i]*min(m.bit_count() for m in allowed)
    mindeg = [[10**6]*16 for _ in range(16)]
    for j, allowed in enumerate(opts):
        for f in range(16):
            choices = [m.bit_count() for m in allowed if m & f == f]
            if choices:
                mindeg[j][f] = min(choices)
    families = []
    best = (10**8,)
    histogram = Counter()
    for m in product(*(opts[i] for i in nodes)):
        lower_a = lb + sum(counts[i]*x.bit_count() - baseline[i]
                           for i,x in zip(nodes,m))
        lower_b = 0
        for j, n in enumerate(counts):
            if n:
                required = sum(1<<i for i,x in enumerate(m) if not x & j)
                lower_b += n*mindeg[j][required]
        physical_b = sum(missed[x]+over*x.bit_count() for x in m)
        lower_b = max(lower_b, physical_b)
        best = min(best,(max(lower_a,lower_b),lower_a,lower_b,m))
        if max(lower_a,lower_b) <= limit:
            families.append((m,lower_b,lower_a))
            histogram[(lower_a,lower_b)] += 1
    print("best directional", best, "profiles", len(families),
          "distinct bounds",len(histogram))
    sol = []
    for m, _, _ in families:
        for n, _, _ in families:
            if any(not (m[i]>>j & 1 or n[j]>>i & 1)
                   for i in range(4) for j in range(4)):
                continue
            # If the representative chosen for class 2^i has higher degree
            # than the generic lower for that class, every member pays it.
            # Re-evaluate the two terms before applying the physical max.
            def side(a,b):
                charge = 0
                for i,num in enumerate(counts):
                    if not num:
                        continue
                    if i.bit_count() == 1:
                        charge += num*a[i.bit_length()-1].bit_count()
                    else:
                        must = sum(1<<j for j,x in enumerate(b) if not x&i)
                        charge += num*mindeg[i][must]
                return max(charge,sum(missed[x]+over*x.bit_count() for x in b))
            la, lb2 = side(m,n), side(n,m)
            sol.append((max(la,lb2),la+lb2,la,lb2,m,n))
    sol.sort()
    good = [x for x in sol if x[0] <= limit]
    print("paired",len(sol),"within caps",len(good),"best",sol[:3])
    return counts, cap, opts, good


if __name__ == "__main__":
    enumerate_profiles(W4)
