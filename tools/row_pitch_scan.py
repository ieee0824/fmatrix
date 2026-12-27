"""Minimum equal-pitch footprint by a linear scan after sorting."""
from argparse import ArgumentParser
from itertools import combinations_with_replacement,product
from random import Random

import row_signed_pitch as tree


def linear(q):
    """Return words, pitch and the lexicographically first two original endpoint IDs."""
    n = len(q)
    if n<2 or n%2 or min(q)<0:
        raise ValueError("an even number of nonnegative lengths is required")
    if n==2:
        return 1+q[0]+q[1],1,0,1
    return sorted_scan(q,sorted(range(n),key=q.__getitem__))


def sorted_scan(q,ids):
    """ids is a stable argsort of q. The arrays are zero-based."""
    n = len(q)
    h = n//2
    g = h-1
    s = [q[j] for j in ids]
    # The first occurrence suffices unless both reserved lengths coincide.
    first = [0]*n
    for k in range(1,n):
        first[k] = first[k-1] if s[k]==s[k-1] else k

    best = None
    def offer(i,j,limit):
        nonlocal best
        x,y = first[i],first[j]
        if x==y:
            y += 1
        pitch = limit+1
        answer = 1+g*pitch+s[i]+s[j],pitch,*sorted((ids[x],ids[y]))
        if best is None or answer<best:
            best = answer

    # Both endpoints on the same side. Take the nearest extra position
    # across the median. Using it as an endpoint is allowed but optional.
    for ascending,descending in ((0,n-1),(g,g-1)):
        def a(r,k):
            return s[ascending+k+r]+s[descending-k]
        p = max(a(0,k) for k in range(g))
        x = y = g-1
        while True:
            while x>=0 and a(1,x)<=p:
                x -= 1
            while y>=0 and a(2,y)<=p:
                y -= 1
            offer(ascending+x+1,ascending+y+2,p)
            if y<0:
                break
            p = min(a(1,x),a(2,y)) if x>=0 else a(2,y)

    # One endpoint on each side. Pair s[k] with s[n-1-k] initially.
    base = [s[k]+s[n-1-k] for k in range(h)]
    # If high[j] is removed no later than low[i], the vertices j..i
    # are replaced by the cheaper edges low[k]+high[k+1] for j<=k<i.
    p = max(s[k]+s[n-2-k] for k in range(g))
    left,right = 0,h-1
    while True:
        while left<=right and base[left]<=p:
            left += 1
        while left<=right and base[right]<=p:
            right -= 1
        if left>right:
            break
        offer(right,n-1-left,p)
        p = min(base[left],base[right])

    # The reverse orientation replaces i..j with edges that dominate
    # both incident base sums. Use maximal sublevel intervals of a path.
    floor = max(base)
    for i in range(h):
        offer(i,n-1-i,floor)
    # (first vertex, maximum edge). On popping, the covered vertices
    # include the current vertex, but not the current edge.
    stack = []
    for k in range(h):
        value = s[k+1]+s[n-1-k] if k<g else None
        start = k
        while stack and (value is None or stack[-1][1]<=value):
            start,height = stack.pop()
            offer(start,n-1-k,max(floor,height))
        if k<g:
            stack.append((start,value))
    return best


def permutation_test(x):
    """Reduction for the unbounded affine-comparison model, including odd test values."""
    m = len(x)
    if m<3 or min(x)<2 or max(x)>2*m:
        raise ValueError("permutation test domain")
    q = list(x)+[8*m-2*j for j in range(1,m+1)]+[20*m,20*m]
    return linear(q)[0]==sum(q)+m+1


def check():
    rng = Random(2026122818)
    count = 0
    for n in range(2,11,2):
        for q in product(range(3),repeat=n):
            if linear(q)!=tree.quadratic_candidates(q):
                raise AssertionError((q,linear(q),tree.quadratic_candidates(q)))
            count += 1
    ordered = count
    for n in range(2,17,2):
        for values in combinations_with_replacement((0,1,3,19,255),n):
            q = list(values)
            rng.shuffle(q)
            if linear(q)!=tree.quadratic_candidates(q):
                raise AssertionError((q,linear(q),tree.quadratic_candidates(q)))
            count += 1
    other = count-ordered
    for n in (4,6,10,14,18,24,36,48,100,258):
        for bound in (1,2,7,256,1<<67):
            for _ in range(5):
                q = [rng.randrange(bound) for _ in range(n)]
                if linear(q)!=tree.optimal(q):
                    raise AssertionError((q,linear(q),tree.optimal(q)))
                count += 1
    for q in ([],[1],[0,1,0],[-1,2]):
        try:
            linear(q)
        except ValueError:
            continue
        raise AssertionError(q)
    domain = hits = 0
    for m in range(3,6):
        for x in product(range(2,2*m+1),repeat=m):
            ok = permutation_test(x)
            if ok!=(sorted(x)==list(range(2,2*m+1,2))):
                raise AssertionError(("permutation",x,ok))
            domain += 1
            hits += ok
    print("lower-bound inputs",domain,"accepted",hits)
    print("passed",ordered,"ordered words,",other,"shuffled multisets and",count-other-ordered,"tree checks")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",required=True,action="store_true")
    cli.parse_args()
    check()
