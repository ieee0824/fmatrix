"""Minimum width when fixed signed dictionaries may skip other zero anchors."""
from argparse import ArgumentParser
from bisect import bisect_left
import csv
from itertools import product
from pathlib import Path
from random import Random

from row_signed_pitch import layout
from row_order import output

ROOT = Path(__file__).resolve().parents[1]/"results/row-order/hinge"


def windows(q,d,p):
    """Half-open word coordinates after deleting all reserved zeros."""
    g = len(q)//2-1
    if g<0 or len(q)%2 or min(q)<0 or max(q)>d or p<1:
        raise ValueError("lengths or pitch")
    for i,w in enumerate(q):
        if not w:
            continue
        j = i//2
        z = j*(p-1)
        if i%2:
            yield z,z+d-min(g-j,d//p),w,i
        else:
            yield z-d+min(j,d//p),z,w,i


def upper_hall(jobs):
    """Check all internal cuts. The jobs are sorted by right endpoint."""
    if not jobs:
        return True
    index = {x:j for j,x in enumerate(sorted({a for a,_,_,_ in jobs}))}
    n = 1<<(len(index)-1).bit_length()
    weight = [0]*(2*n)
    peak = [None]*(2*n)
    for a,b,w,_ in jobs:
        j = n+index[a]
        weight[j] += w
        peak[j] = a+weight[j]
        while j>1:
            j //= 2
            left,right = 2*j,2*j+1
            weight[j] = weight[left]+weight[right]
            if peak[left] is None:
                peak[j] = peak[right]
            elif peak[right] is None:
                peak[j] = peak[left]
            else:
                peak[j] = max(peak[left]+weight[right],peak[right])
        if peak[1]>b:
            return False
    return True


def span(q,d,p):
    """Return (words,pitch,left tail,right tail), or None. No iteration over slots."""
    h = len(q)//2
    k = (h-1)*(p-1)
    jobs = list(windows(q,d,p))
    if any(b-a<w for a,b,w,_ in jobs):
        return None
    # The original intervals must satisfy all interval Hall inequalities.
    jobs.sort(key=lambda edge:edge[1])
    if not upper_hall(jobs):
        return None
    # Dropping the left and/or right boundary of a cut gives the other
    # three families after intersecting the original windows with the span.
    low = high = count = 0
    for _,b,w,_ in jobs:
        count += w
        low = max(low,count-b)
    count = 0
    for a,_,w,_ in sorted(jobs,reverse=True):
        count += w
        high = max(high,count+a-k)
    high = max(high,count-k-low)
    return h+k+low+high,p,low,high


def optimum(q,d):
    best = None
    for p in range(1,2*d+2):
        if best and 1+(len(q)//2-1)*p+q[0]+q[-1]>=best[0]:
            break
        v = span(q,d,p)
        if v is not None and (not best or v<best):
            best = v
            if best[0]==sum(q)+len(q)//2:
                break
    if best is None:
        raise AssertionError("separated windows should always fit")
    return best


def witness(q,d,choice):
    """Earliest free slot in deadline order; return positive byte distances by table."""
    h = len(q)//2
    size,p,lo,hi = choice
    k = (h-1)*(p-1)
    if size!=lo+hi+h+k:
        raise AssertionError("span mismatch")
    def absolute(x):
        if x<0:
            return x
        if x>=k:
            return x+h
        return x+1+x//(p-1)
    free = list(range(-lo,k+hi))
    out = [[] for _ in q]
    for a,b,w,i in sorted(windows(q,d,p),key=lambda e:e[1]):
        first = bisect_left(free,a)
        used = free[first:first+w]
        if len(used)!=w or used[-1]>=b:
            raise AssertionError("invalid deadline")
        del free[first:first+w]
        out[i] = [abs(absolute(x)-p*(i//2)) for x in used]
    occupied = {lo+p*j for j in range(h)}
    for i,v in enumerate(out):
        if len(v)!=q[i]:
            raise AssertionError("missing dictionary entries")
        for off in v:
            address = lo+(i//2)*p+(1 if i%2 else -1)*off
            if not 1<=off<=d or not 0<=address<size or address in occupied:
                raise AssertionError("invalid signed displacement")
            occupied.add(address)
    return out


def brute(q,d,p):
    """Independent augmenting paths on literal physical addresses and all tails."""
    h = len(q)//2
    centers = set(range(0,h*p,p))
    end = (h-1)*p
    def feasible(lo,hi):
        free = set(range(-lo,end+hi+1))-centers
        rows = []
        for j,w in enumerate(q):
            options = [x for x in free if 1<=(x-(j//2)*p)*(1 if j%2 else -1)<=d]
            if len(options)<w:
                return False
            rows.extend([options]*w)
        match = {}
        def visit(i,seen):
            for x in rows[i]:
                if x not in seen:
                    seen.add(x)
                    if x not in match or visit(match[x],seen):
                        match[x] = i
                        return True
            return False
        return all(visit(i,set()) for i in range(len(rows)))
    for extra in range(max(q[0]+q[-1],sum(q)+h-1-end),2*d+1):
        for lo in range(max(q[0],extra-d),min(d,extra-q[-1])+1):
            if feasible(lo,extra-lo):
                return end+1+extra,p,lo,extra-lo
    return None


def large_case(q,d):
    """Any crossing layout has too little space, independent of table order."""
    h = len(q)//2
    return h>=3 and sum(q)>(h-1)*(d-1)+sum(sorted(q)[-2:])


def archive():
    """Use the fixed dictionary types of the existing rank-based experiment."""
    with (ROOT/"cases.csv").open() as f:
        cases = list(csv.DictReader(f))
    with (ROOT/"plans.csv").open() as f:
        plans = {(row["case"],row["method"]):row for row in csv.DictReader(f)}
    for r in cases:
        for mode in ("fit","join"):
            old = plans[r["case"],mode]
            tag = "adjacent" if old["groups"]=="8" else "active"
            q = list(map(int,r[tag].split()))
            previous,pitch,order = layout(q)
            if (previous,pitch)!=(int(old["words"]),int(old["pitch"])):
                raise AssertionError("frozen baseline")
            x = [q[i] for i in order]
            bound = sum(x)+len(x)//2
            best = optimum(x,255)
            witness(x,255,best)
            if not bound<=best[0]<=previous:
                raise AssertionError("capacity")
            if best[0]==bound:
                proof = "volume"
            elif large_case(q,255) and best[0]==previous:
                proof = "span"
            else:
                raise AssertionError(("not certified",r["case"],mode))
            yield r["case"],mode,previous,bound,best,proof


def check(verify):
    checks = 0
    for d in range(4):
        for n in (2,4,6):
            for q in product(range(d+1),repeat=n):
                direct = []
                for p in range(1,2*d+2):
                    a,b = span(q,d,p),brute(q,d,p)
                    if a!=b:
                        raise AssertionError((d,q,p,a,b))
                    if a:
                        if p<=d and large_case(q,d):
                            raise AssertionError(("exterior bound",q,d,p))
                        witness(q,d,a)
                        direct.append(a)
                    checks += 1
                if min(direct)!=optimum(q,d):
                    raise AssertionError(("minimum",d,q))
    rng = Random(2026122819)
    for _ in range(256):
        d = rng.randrange(4,10)
        q = [rng.randrange(d+1) for _ in range(2*rng.randrange(1,7))]
        p = rng.randrange(1,2*d+2)
        a,b = span(q,d,p),brute(q,d,p)
        if a!=b:
            raise AssertionError((q,d,p,a,b))
        if a:
            witness(q,d,a)
    q = (1,13,1,3,5,1,13,8)
    if span(q,255,13)!=(49,13,1,8):
        raise AssertionError("fixed-pitch example")
    if optimum(q,255)[0]!=49:
        raise AssertionError("free pitch")
    print("verified",checks,"ordered length/pitch cases and 256 larger samples")
    rows = list(archive())
    if len(rows)!=78:
        raise AssertionError("record count")
    report = [dict(case=name,method=mode,contiguous_W=w,volume_W=l,free_W=b[0],saved_W=w-b[0],
                   pitch=b[1],left=b[2],right=b[3],certificate=proof)
              for name,mode,w,l,b,proof in rows]
    output(ROOT/"windows.csv",report,verify)
    for mode in ("fit","join"):
        rr = [row for row in rows if row[1]==mode]
        print(mode,"previously full, now full, improved, exterior certificates",
              sum(w==l for _,_,w,l,b,o in rr),sum(b[0]==l for _,_,w,l,b,o in rr),
              sum(b[0]<w for _,_,w,l,b,o in rr),sum(o=="span" for _,_,w,l,b,o in rr))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    action = cli.add_mutually_exclusive_group(required=True)
    action.add_argument("--check",action="store_true")
    action.add_argument("--write",action="store_true")
    check(cli.parse_args().check)
