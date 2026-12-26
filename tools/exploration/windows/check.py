"""Independent finite checks. No timing, no project imports, Python 3.9+."""
from functools import lru_cache
from itertools import combinations, combinations_with_replacement
from math import comb
from random import Random

def drop(v, b):
    """Integer echelon reduction preserving the zero vs nonzero residual over Q."""
    for i, u in b:
        if v[i]:
            v = tuple(u[i]*x - v[i]*y for x,y in zip(v,u))
    return v

def check_span(n):
    """Every subdictionary of both signs, all singleton sources always present."""
    E = list(combinations(range(n), 2))
    pair = [(i,j,s) for i,j in E for s in (+1,-1)]
    coords = [tuple(int(k==i) for k in range(n)) for i in range(n)]
    vectors = coords+[tuple(int(k==i)+s*int(k==j) for k in range(n)) for i,j,s in pair]
    rows = [tuple((S>>i)&1 for i in range(n)) for S in range(1<<n)]
    Z = 1<<len(pair)
    best = [[sum(v) for v in rows] for _ in range(Z)]
    for count in range(1,n):
        for bundle in combinations(range(len(vectors)),count):
            b = []
            for a in bundle:
                v = drop(vectors[a], b)
                if any(v):
                    b.append((next(i for i,x in enumerate(v) if x),v))
            mask = sum(1<<(a-n) for a in bundle if a>=n)
            for S,v in enumerate(rows):
                if best[mask][S]>count and not any(drop(v,b)):
                    best[mask][S] = count
    for j in range(len(pair)):
        for mask in range(Z):
            if mask & (1<<j):
                other = best[mask ^ (1<<j)]
                best[mask] = [min(x,y) for x,y in zip(best[mask],other)]
    for mask, vals in enumerate(best):
        matching = [0] * (1<<n)
        for S,v in enumerate(rows):
            for j,(a,b,s) in enumerate(pair):
                if s==1 and (mask>>j)&1 and v[a] and v[b]:
                    matching[S] = max(matching[S],1+matching[S ^ (1<<a) ^ (1<<b)])
            assert vals[S] == sum(v)-matching[S], (n,mask,S,vals[S],matching[S])
    return (1<<n)*Z

def radius(d,h,p):
    t = h-2*p+1
    return (d-2)//t+1+int(t==d-1)

def greedy(H,r,p):
    idx = 0
    pairs = []
    singles = []
    while idx < len(H):
        if len(pairs)<p and idx+1<len(H) and H[idx+1]-H[idx]<=r:
            pairs.append((H[idx],H[idx+1]))
            idx += 2
        else:
            singles.append(H[idx])
            idx += 1
    return pairs, singles

@lru_cache(None)
def optimum(H,r):
    """All arbitrary pairings of points in a short arc, not just neighbors."""
    if len(H)<2:
        return 0
    x = H[0]
    return max([optimum(H[1:],r)]+[1+optimum(H[1:j]+H[j+1:],r)
             for j in range(1,len(H)) if H[j]-x<=r])

def flip(H,w):
    """Move the trailing holes to the front to anchor the opposite endpoint."""
    k = 0
    while k<len(H) and H[-1-k]==w-1-k:
        k += 1
    return k, tuple(range(k))+tuple(x+k for x in H[:len(H)-k])

def small():
    checked = conditions = 0
    for w in range(4,13):
        n = 2*w-1
        for d in range(2,w-1):
            h = w-d
            for p in range(1,h//2+1):
                t = h-2*p+1
                R = radius(d,h,p)
                fixed = d//t+1
                fixed_bad = free_bad = False
                for S in combinations(range(w),d):
                    masks = []
                    for start in range(n):
                        local = {(x-start)%n for x in S}
                        if max(local)<w:
                            masks.append(tuple(i for i in range(w) if i not in local))
                    F = tuple(i for i in range(w) if i not in S)
                    assert optimum(F,fixed)>=p
                    fixed_bad |= optimum(F,fixed-1)<p
                    assert max(optimum(H,R) for H in masks)>=p
                    free_bad |= max(optimum(H,R-1) for H in masks)<p
                    left = tuple(i for i in range(w) if i+S[0] not in S)
                    shift, right = flip(left,w)
                    assert right in masks and shift==w-1-(S[-1]-S[0])
                    assert max(len(greedy(H,R,p)[0]) for H in (left,right))>=p
                    checked += 1
                assert fixed_bad and free_bad, (d,h,p,R)
                conditions += 1
        optimum.cache_clear()
    return conditions, checked

def large():
    n,d,h,w = 128,16,8,24
    # Independent packed nonnegative lanes with bias 128, testing all int8 extrema.
    rng = Random(20261226)
    B = [(rng.randrange(-128,128), (-128,127)[i%2], -128, 127) for i in range(n)]
    raw = [sum((v+128)<<(16*j) for j,v in enumerate(row)) for row in B]
    base = sum(1<<(16*j) for j in range(4))
    Q = [[raw[x]+raw[(x+r)%n] for x in range(n)] for r in range(1,16)]
    W = [sum(Q[0][x] for x in range(0,w,2))]
    for x in range(n-1):
        W.append(W[-1]-raw[x]+raw[(x+w)%n])
    for x in range(n):
        assert W[x] == sum(raw[(x+j)%n] for j in range(w))
    ranks = list(combinations_with_replacement(range(d),4))
    assert len(ranks)==3876
    inv = {g:i for i,g in enumerate(ranks)}
    high = list(combinations_with_replacement(range(4),8))
    assert len(high) == 165
    high_table = [sum(x<<(2*i) for i,x in enumerate(g)) for g in high]
    high_inv = {g:i for i,g in enumerate(high)}
    assert all(0<=v<2**16 for v in high_table)
    alt = [0]*5
    total = 0
    for H in combinations(range(1,w),h):
        # All possible left-anchored local patterns. Vary rotation independently.
        a = total % n
        total += 1
        target = W[a] - sum(raw[(a+i)%n] for i in H)
        if total%137==1:
            direct = tuple(sum(B[(a+i)%n][j] for i in range(w) if i not in H) for j in range(4))
            assert tuple(((target>>(16*j))&65535)-128*d for j in range(4))==direct
        for p,r in ((2,3),(3,5),(4,15)):
            T = H
            origin,b = a,1
            P,U = greedy(T,r,p)
            if len(P)<p:
                k,T = flip(H,w)
                origin,b = (a-k)%n,0
                P,U = greedy(T,r,p)
                alt[p] += 1
            assert len(P)==p and len(U)==h-2*p
            if p==4:
                z = tuple(x-i-b for i,x in enumerate(T))
                code = origin | (b<<7) | (inv[z[:4]]<<8) | (inv[z[4:]]<<20)
                assert 0<=code<2**32
                origin = code&127
                b = (code>>7)&1
                z = ranks[(code>>8)&4095]+ranks[code>>20]
                T2 = tuple(x+i+b for i,x in enumerate(z))
                assert T==T2 and P==list(zip(T2[::2],T2[1::2]))
                # One 165-entry table of 16-bit packed high digits.
                hi = high_inv[tuple(x>>2 for x in z)]
                low = sum((x&3)<<(2*i) for i,x in enumerate(z))
                code = origin | (b<<7) | (hi<<8) | (low<<16)
                assert 0<=code<2**32
                packed = high_table[(code>>8)&255]
                low = code>>16
                origin = code&127
                b = (code>>7)&1
                T3 = tuple(i+b+((low>>(2*i))&3)+4*((packed>>(2*i))&3) for i in range(h))
                assert T==T3 and P==list(zip(T3[::2],T3[1::2]))
            result = W[origin]
            for x,y in P:
                assert 1<=y-x<=r
                result -= Q[y-x-1][(origin+x)%n]
            for x in U:
                result -= raw[(origin+x)%n]
            assert result==target, (H,p,P,U,origin)
    assert total==comb(23,8)
    return total,alt[2:]

def verify_min_tables():
    # Direct enumeration of every possible edge set for n=11,d=3,h=2
    # would have 2^55 choices. Enumerate only the mandatory comparisons instead.
    counts = []
    for d,h,n in ((3,2,11),(4,4,15),(16,8,128)):
        w = d+h
        r = d-1
        assert n>=2*w-1 and h%2==0
        e = {tuple(sorted((x,(x+a)%n))) for x in range(n) for a in range(1,r+1)}
        assert len(e)==n*r
        lost = 0
        for x in range(n):
            for a in range(1,r+1):
                # Removing x→x+a lets an adversary isolate x at the first hole.
                holes = [0,a]+list(range(r+1,w-2))
                assert len(holes)==h and max(holes)<=w-3
                assert all(tuple(sorted((x,(x+b)%n))) not in e for b in holes[2:])
                lost += 1
        counts.append(lost)
    return counts

if __name__=='__main__':
    print('signed dictionaries and target masks including zero:',sum(check_span(n) for n in range(1,5)),flush=True)
    print('small radius conditions and row checks:',small(),flush=True)
    print('individually essential edges:',verify_min_tables(),flush=True)
    print('local masks and right-anchor uses for p=2,3,4:',large(),flush=True)
