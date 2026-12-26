"""Rank, packed arithmetic and representative checks for three movable arms."""
from itertools import combinations
from math import comb
from random import Random
from check import F, slots


W = 1 << 48
M = W - 1
J = M // 4095
inv3 = pow(3, -1, W)


def pack(x):
    return sum(v << (12*k) for k,v in enumerate(x))


def unpack(x, bias):
    return tuple(((x >> (12*k)) & 4095) - bias for k in range(4))


def rank(s):
    return sum(comb(j,i) for i,j in enumerate(s,1))


def subsets(w, d):
    for k in range(min(w,d)+1):
        yield from combinations(range(w), k)


def slot(w, a, b, d, signed, core, moved):
    # All core combinations are ordered first by weight and then colex.
    k, j = len(core), len(moved)
    neg = False
    if not j and signed and (2*k > w or (2*k == w and w-1 in core)):
        core = tuple(i for i in range(w) if i not in core)
        k = len(core)
        neg = True
    v = F(w,k-1)+rank(core)
    if j:
        count = F(w,d)
        if signed:
            count = min(count, 1 << (w-1))
        v += count + sum(comb(a,t)*F(w,b-t) for t in range(1,j))
        v += rank(moved)*F(w,b-j)
    return v, neg, core


def verify_slot(w,a,b,d,signed):
    count = slots(w,a,b,d)
    if signed:
        count -= max(0,F(w,d)-(1 << (w-1)))
    seen = bytearray(count)
    for moved in subsets(a, b):
        cap = b - len(moved) if moved else d
        for core in subsets(w,cap):
            i,neg,canonical = slot(w,a,b,d,signed,core,moved)
            if neg:
                assert not moved and set(core).isdisjoint(canonical)
                assert len(core)+len(canonical)==w
            else:
                assert not seen[i]
                seen[i]=1
    assert all(seen)
    return count


def signed16(z):
    return (z+32768) % 65536 - 32768


def check_row(ws,bs,a,n,minor,rhs):
    d = min(16,n-16)
    p = n-1
    holes = n < 32
    ref = rhs[p]
    K = tuple(sum(v)-d*z if holes else d*z for v,z in zip(zip(*rhs), ref))
    X = [tuple(z-y if holes else y-z for y,z in zip(v,ref)) for v in rhs]
    live = set(range(n)) - minor if holes else minor
    want = tuple(sum(rhs[j][i] for j in live) for i in range(4))
    assert len(live)==16
    mobile = sorted(v-sum(ws) for v in minor if sum(ws)<=v<p)
    first = 0
    row = []
    for w,b in zip(ws,bs):
        core = tuple(i for i in range(w) if first+i in minor)
        t = min(len(mobile),max(0,b-len(core)))
        moved = tuple(mobile[:t])
        del mobile[:t]
        row.append((first, w,b,core,moved))
        first += w
    assert not mobile
    # U and the global shared U have the same numerical value for an empty
    # core. Verify 3^(-1) in both rings modulo powers of two.
    z = 0
    s16 = [0]*4
    for start,w,b,core,moved in row:
        members = [start+j for j in core] + [sum(ws)+j for j in moved]
        z += (inv3*(pack(K)+2048*J)+sum(pack(X[j]) for j in members)) % W
        for lane in range(4):
            s16[lane] += (inv3*K[lane]+sum(X[j][lane] for j in members)) % 65536
    assert unpack(z%W,2048)==want
    assert tuple(map(signed16,s16))==want

    for P in (-1,0,1,2):
        # P=-1 means a separate register and three signed tables.
        T = [tuple(sum(X[start+j][l] for j in range(w)) for l in range(4))
             for start,w,b,core,moved in row]
        coeff = tuple(2*K[l]+sum(v[l] for i,v in enumerate(T) if i!=P)
                      for l in range(4))
        reg = (pack(K)+2052*J+sum((pack(v)*pow(2,-1,M))%M
                                  for i,v in enumerate(T) if i!=P))%M
        z = reg if P == -1 else 0
        y = list(coeff) if P == -1 else [0]*4
        for i,(start,w,b,core,moved) in enumerate(row):
            _,neg,canonical = slot(w,a,b,d,i!=P,core,moved)
            members = [start+j for j in canonical] + [sum(ws)+j for j in moved]
            V = tuple(sum(X[j][l] for j in members) for l in range(4))
            sign = -1 if neg else 1
            for l in range(4):
                term = 2*V[l] + (coeff[l] if P == i else -T[i][l])
                assert -32768 <= term <= 32767
                y[l] = signed16(y[l]+sign*term)
            atom = (pack(V)+(reg if P == i else -pack(T[i])*pow(2,-1,M))) % M
            z += sign*atom
        assert tuple(y)==tuple(2*v for v in want)
        assert unpack((z+(z>>48))%W,2052)==want


def main():
    rng=Random(918733)
    trials=0
    checked=set()
    for ws,bs,a in (((4,4,4),(1,1,2),7),
                    ((6,6,6),(2,2,2),3),
                    ((7,7,7),(2,3,3),2),
                    ((9,9,9),(0,0,0),0),
                    ((10,10,11),(0,0,0),0),
                    ((12,12,12),(6,5,5),1),
                    ((12,13,13),(6,5,5),1)):
        n=sum(ws)+a+1
        d=min(16,n-16)
        for w,b in zip(ws,bs):
            for signed in (False, True):
                arm=(w,a,b,d,signed)
                if arm not in checked:
                    verify_slot(*arm)
                    checked.add(arm)
        for _ in range(36):
            rhs=[(-128,127,rng.randrange(-128,128),rng.choice((-128,127)))
                 for _ in range(n)]
            check_row(ws,bs,a,n,set(rng.sample(range(n),d)),rhs)
            trials+=1
    print("OK arm dictionaries",len(checked),"row and right samples",trials)


if __name__=='__main__':
    main()
