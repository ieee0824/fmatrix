"""Reproduce the C7 split construction. Standard library only."""
from itertools import product
from math import comb

N, D, L = 128, 16, 7
SIZES = (10,22,11,21,21,21,22)
BLOCKS = (0,1,0,2,3,4,5)
ORIGINAL = (21,22,21,21,21,22)
CYCLE = tuple((i,(i+1)%7) for i in range(7))

def cover(r):
    """List the pairs and singles after maximal triples, at the 7-group level."""
    start = (r.index(0)+1)%7 if 0 in r else 0
    wait, pairs, singles = None, [], []
    for k in range(7):
        j=(start+k)%7
        if not r[j] and wait is not None:
            singles.append(wait)
            wait=None
        for _ in range(r[j]):
            if wait is None:
                wait=j
            else:
                pairs.append((wait,j))
                wait=None
    if wait is not None:
        singles.append(wait)
    return pairs,singles

def test_cover():
    # For every A-count we may put any 0,1 or 2 residual positions on its two sides.
    # Each actual row has at least one of these covers.
    counted=0
    histogram={}
    for r in product(range(3),repeat=7):
        if r[0]+r[2]>2 or (16-sum(r))%3: continue
        t=(16-sum(r))//3
        pairs,singles=cover(r)
        assert all(i==j or (i,j) in CYCLE for i,j in pairs)
        used=[i for item in pairs for i in item]+singles
        assert tuple(used.count(i) for i in range(7))==r
        c=t+len(pairs)+len(singles)
        assert c in (6,7)
        if c==6:
            # If a pair exists it can always be split into two singles.
            # Otherwise a triple has at least two positions in one of its <=2 pieces.
            assert pairs or t>0
        histogram[c]=histogram.get(c,0)+1
        counted+=1
    assert counted==486
    print("admissible residue profiles",counted,"before padding",histogram)

def check_table():
    assert sum(SIZES)==sum(ORIGINAL)==N
    assert tuple(sum(x for x,b in zip(SIZES,BLOCKS) if b==j) for j in range(6))==ORIGINAL
    inside=sum(comb(x,2) for x in SIZES)
    between=sum(SIZES[i]*SIZES[j] for i,j in CYCLE)
    triples=sum(comb(x,3) for x in ORIGINAL)
    total=N+inside+between+triples
    assert (inside+between,triples,total)==(3449,8400,11977)
    print("pairs",inside,"+",between,"triples",triples,"singles",N,"items",total,"bytes",total*8)
    pair_count=inside+between
    assert pair_count<=2**12 and pair_count+N+triples//2<=2**13 and total<=2**14
    assert 2*14+12+4*13==92
    print("half window",pair_count+N+triples//2,"bits",92,"additions per right component",total-N)

def q(a):
    # C(22+a,3)=1540+231a+q(a).
    return a*(a-1)*(a+64)//6

def lower_certificate():
    # A split A=x+y into two nonempty parts. Five other sizes equal 21+a_i.
    # Each a_i lies in [-20,107] (a deliberately loose range).
    # All inequalities multiplied by two, to keep integer arithmetic.
    table=[[min(2*q(a)-degree*a*(a-1)+2*(b-31)*a for a in range(-20,108))
            for b in range(151)] for degree in range(3)]
    results=[]
    for distance in (1,2,3):
        best=None
        for A in range(2,124):
            m=A-21
            for x in range(1,A//2+1):
                y=A-x
                if distance==1:
                    terms=((1,21+x),(1,21+y),(2,42),(2,42),(2,42))
                    extra=21*m
                elif distance==2:
                    terms=((0,A),(1,21+x),(1,21+y),(2,42),(2,42))
                    extra=42*m-x*y
                else:
                    terms=((1,21+x),(1,21+x),(1,21+y),(1,21+y),(2,42))
                    extra=42*m-x*y
                value=2*(58+q(m)+extra+31*(2-m))+sum(table[d][b] for d,b in terms)
                if best is None or value<best[0]:
                    best=(value,x,y)
        results.append(best)
        print("cycle distance",distance,"min twice lower gap, x, y",best)
    assert min(row[0] for row in results)==0

if __name__=="__main__":
    check_table()
    test_cover()
    lower_certificate()
