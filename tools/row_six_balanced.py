"""Balanced 3-bit groups with arbitrary triple eligibility in exactly 257 rows."""
from argparse import ArgumentParser
from collections import Counter
from itertools import combinations, product

from armprobe.report import require
from row_order import REPORT, output
from row_six_switches import COLUMNS, TRIPLES, PAIRS, check_samples, proj

# Encode 0, 1, w, 1+w as 0, 1, 2, 3.  w^3 = 1.
P = (0,1,2)
A,B,C = 3,4,5
ANCHORS = (1,1,1,2,1)


def words():
    def scale(x,power):
        return 1+(x-1+power)%3 if x else 0
    for a,b,c in product(range(4),repeat=3):
        if a or b or c:
            yield (a,b,c) + tuple(a ^ scale(b,v) ^ scale(c,2*v) for v in P)


def anchor(i):
    return tuple(2*(ANCHORS[i] if j==i else 0) +
                 int((i-j)%5 in (1,4) if j!=C else i<2) for j in COLUMNS)


def choose(t):
    p = [j for j in t if j in P]
    if len(p)==3:
        return 0
    if len(p)==2:
        if A in t:
            return A
        return next(u for u in p if (u+1)%3 in p)
    if len(p)==1:
        return p[0] if A in t or p[0]==2 else B
    return A


def target(t,ws):
    i = choose(t)
    w, = [w for w in ws if all(w[j]==(ANCHORS[i] if i==j else 0) for j in t)]
    return w,i


def hits(w):
    return [j for j,x in enumerate(ANCHORS) if w[j]==x] if w.count(0)==2 else []


def matchings(points):
    """Order the 15 ways to duplicate each of three binary directions."""
    if not points:
        yield ()
        return
    u = points[0]
    for v in points[1:]:
        for rest in matchings(tuple(j for j in points if j not in (u,v))):
            yield (u,v)+rest


SPLITS = tuple(m[::2]+m[1::2] for m in matchings(COLUMNS))


def block(w,i=None,enabled=False):
    """Choose three pairs; reverse the two competing copies when necessary."""
    possible = hits(w)
    if possible:
        if i is None:
            i = possible[0]
        require(i in possible,"chosen anchor cannot agree")
        s,t = [j for j,v in enumerate(w) if not v]
        m = next(j for j,v in enumerate(w) if v and j not in possible)
        k,l = [j for j in COLUMNS if j not in (i,s,t,m)]
        flip = (anchor(i)[s]^anchor(i)[t]^anchor(i)[i]^int(not enabled))&1
    else:
        # Free choice when no anchor can agree. Varying the matching
        # with the word lets all 64 labels occur in every pair.
        u = w[0]+4*w[1]+16*w[2]
        s,t,i,k,l,m = SPLITS[u%len(SPLITS)]
        flip = 0

    def parity(j,u):
        return 1^((anchor(j)[j]^anchor(j)[u])&1) if j in possible else 0

    rows = []
    for x,y in product((0,1),repeat=2):
        r = [2*v for v in w]
        for j,b in ((s,x),(k,x^parity(k,s)),(t,y),(l,y^parity(l,t)),(i,x^y^flip),(m,x^y^flip)):
            r[j] |= b
        rows.append(tuple(r))
    return rows


def family():
    ws = tuple(words())
    require(len(ws)==63 and len(SPLITS)==15,"construction size")
    for t in TRIPLES:
        require(len(set(proj(ws+((0,)*6,),t)))==64,"outer code")
    require(max(len(hits(w)) for w in ws)==3,"no spare coordinate")
    selected = [target(t,ws) for t in TRIPLES]
    used = {w for w,i in selected}
    require(len(used)==len(TRIPLES),"reused word")
    anchors = [anchor(i) for i in range(len(ANCHORS))]
    fixed = anchors+[r for w in ws if w not in used for r in block(w)]
    toggles = [(block(w,i,False),block(w,i,True)) for w,i in selected]
    require(len(fixed)==177,"fixed rows")
    for off,on in toggles:
        for pair in PAIRS:
            require(Counter(proj(off,pair))==Counter(proj(on,pair)),"pair changed")
    # Check both states locally in every projection. Unions of different
    # blocks are disjoint except for the selected anchor, so the proof
    # covers combinations that are not explicitly materialized below.
    for size in (3,4):
        for s in combinations(COLUMNS,size):
            seen = set(proj(fixed,s))
            require(len(seen)==len(fixed),"fixed row collision")
            for t,(off,on) in zip(TRIPLES,toggles,strict=True):
                a,b = set(proj(off,s)),set(proj(on,s))
                expected = {proj([anchors[choose(t)]],s)[0]} if t==s else set()
                require(len(a)==len(b)==4 and not seen&a and seen&b==expected,"projection")
                seen.update(a|b)
    rows = fixed+[r for off,on in toggles for r in off]
    for col in zip(*rows,strict=True):
        require(sorted(Counter(col).values())==[32]*7+[33],"unbalanced column")
    hist = [Counter(proj(rows,t)) for t in PAIRS]
    require(all(len(h)==64 for h in hist),"missing label")
    return fixed,toggles,hist


def run():
    fixed,toggles,hist = family()
    print("pair frequencies",sorted(Counter(v for h in hist for v in h.values()).items()))
    return check_samples(fixed,toggles,8)


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    args = parser.parse_args()
    output(REPORT/"twins/six8.csv",run(),args.check)
