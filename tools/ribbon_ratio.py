"""Sharp scan bounds for greedy encoders of equal-width short rows.

Check a 16-state potential certificate, its reduction to short runs and a
separate row-level dynamic program. Units are ARM instructions, not cycles.
"""
from argparse import ArgumentParser
from fractions import Fraction
from itertools import groupby, product

import ribbon_oracle as ref
from armprobe.report import require

POLICIES = ("greedy","protect","pair")
WIDTHS = range(1,9)
# The other runs follow by adding the same positive cost to both paths.
LENGTHS = (1,2,3,4,5,255,256,257,258,259,260)
PROTECTED = ((61,49),(38,33),(91,83),(429,425),(929,918),(477,470),(979,962),(909,901))
PAIRED = ((55,49),(71,66))+PROTECTED[2:]


def e(w):
    return 5*w-3*(w//4)


def repeat(w,n):
    # For n=1 this is only a bookkeeping increment from 255q to
    # 255q+1 using another repeat and redistributing at least two rows.
    return 14+e(w)+3*n


def part(w,n):
    if not n:
        return 0
    line = 8+6*n+(e(w*n) if n*w%4==0 else n*e(w))
    return min(n*(13+5*w-w//4),line)


def plain(w,n):
    q,r = divmod(n,4)
    return q*part(w,4)+part(w,r)


def rowlaws(w):
    a = [part(w,n) for n in range(5)]
    for n in range(1,5):
        require(a[n]==min(n*ref.PLAIN[w].scan,ref.LINES[n,w,True].scan),"line cost")
    for n in range(2,256):
        require(repeat(w,n)==ref.REPEAT[n,w].scan,"repeat cost")
    for i,j in product(range(1,4),repeat=2):
        require(a[i]+a[j]>=plain(w,i+j),"merge two partial groups")
    delta = min(a[i]-a[i-1] for i in range(1,5))
    opening = repeat(w,4)-12
    require(delta>3 and 4*(delta-3)>opening,"absorb or open")
    gap = min(plain(w,l+4+r)-a[l]-a[r]-repeat(w,4) for l,r in product(range(4),repeat=2))
    require(gap>0,"a four-run cannot remain entirely plain")
    return delta,gap


def optimal(w,j,n):
    """All nondominated choices for the next maximal run.

    j ordinary rows are still pending. If a repeat is absent, run length
    is at most three. With repeats, either all n rows are used in the
    fewest possible repeats, or q full repeats leave r<=3 ordinary rows,
    which can be divided between the two ends.
    """
    q,r = divmod(n,255)
    full = q*repeat(w,255)
    if q==0 and r<=3:
        yield (j+r)%4,(j+r)//4*part(w,4)
    if q and r<=3:
        for left in range(r+1):
            yield r-left,full+plain(w,j+left)
    if n>=2 and r:
        yield 0,part(w,j)+full+repeat(w,r)


def encoder(w,k,n,policy):
    if policy=="greedy":
        used = 0
        if k:
            if k+n<4:
                return k+n,0
            used = part(w,4)
            n -= 4-k
    else:
        if n==1 or (policy=="pair" and n==2 and k==1 and w<=2):
            return (k+n)%4,(k+n)//4*part(w,4)
        used = part(w,k)
    q,r = divmod(n,255)
    cost = used+q*repeat(w,255)
    if r>=2:
        return 0,cost+repeat(w,r)
    return r,cost


def edges(w,policy,lengths=LENGTHS):
    for k,j in product(range(4),repeat=2):
        for n in lengths:
            x,a = encoder(w,k,n,policy)
            for y,b in optimal(w,j,n):
                yield k*4+j,x*4+y,a,b
        yield k*4+j,0,part(w,k),part(w,j)


def factor(w,policy):
    if policy=="greedy":
        return Fraction(part(w,4),repeat(w,4))
    return Fraction(*(PAIRED if policy=="pair" else PROTECTED)[w-1])


def certificate(w,policy):
    ratio = factor(w,policy)
    p,q = ratio.numerator,ratio.denominator
    graph = [(i,j,a*q-b*p) for i,j,a,b in edges(w,policy)]
    # Longest simple paths from the empty states. The actual proof is
    # the integer inequality on every edge, independent of how we find h.
    h = [0]+[None]*15
    for _ in range(15):
        changed = h[:]
        for i,j,x in graph:
            if h[i] is not None and (changed[j] is None or changed[j]<h[i]+x):
                changed[j] = h[i]+x
        h = changed
    require(h[0]==0 and all(x is not None for x in h),"empty or unreachable state")
    for i,j,x in graph:
        require(h[i]+x<=h[j],"certificate violation")
    # Above five rows the encoders have identical successors for a
    # unit increment up to the next count boundary. Check the complete
    # first two periods too, including 255+1 and 255+4.
    for i,j,a,b in edges(w,policy,range(1,511)):
        require(h[i]+a*q-b*p<=h[j],"unreduced violation")
    for k,n in product(range(4),range(255,510)):
        u,x = encoder(w,k,n,policy)
        require(encoder(w,k,n+255,policy)==(u,x+repeat(w,255)),"encoder period")
        require(list(optimal(w,k,n+255))==[(v,y+repeat(w,255)) for v,y in optimal(w,k,n)],
                "competitor period")
    return h


def scores(w,lengths,policy):
    cost = {0:0}
    k = x = 0
    for n in lengths:
        k,y = encoder(w,k,n,policy)
        x += y
        nxt = {}
        for j,base in cost.items():
            for to,v in optimal(w,j,n):
                nxt[to] = min(nxt.get(to,base+v),base+v)
        cost = nxt
    return x+part(w,k),min(v+part(w,j) for j,v in cost.items())


def steps(rows,policy):
    """An independent look-ahead implementation on actual ID strings."""
    if policy=="greedy":
        return ref.decide(rows,list(map(len,rows)),"greedy")
    if any(len(r)==128 for r in rows):
        return [ref.PLAIN[len(r)] for r in rows]
    out = []
    for w,group in groupby(rows,len):
        waiting = 0
        def line(n):
            if n:
                s = ref.LINES[n,w,True] if w else ref.PLAIN[w]
                out.append(ref.PLAIN[w] if n==1 and ref.PLAIN[w].scan<=s.scan else s)
        for _,identical in groupby(group):
            n = sum(1 for _ in identical)
            if w>8:
                out.extend([ref.PLAIN[w]]*n)
                continue
            if not w:
                while n>=2:
                    out.append(ref.REPEAT[min(n,255),0])
                    n -= min(n,255)
                line(n)
                continue
            if n==1 or (n==2 and policy=="pair" and w<=2 and waiting==1):
                waiting += n
                if waiting==4:
                    line(4)
                    waiting = 0
                continue
            line(waiting)
            while n>=2:
                out.append(ref.REPEAT[min(n,255),w])
                n -= min(n,255)
            waiting = n
        line(waiting)
    return out


def confirm(w,ns):
    rows = [bytes(range(i%2,w+i%2)) for i,n in enumerate(ns) for _ in range(n)]
    optimum = sum(v.scan for v in ref.decide(rows,[w]*len(rows),"cross"))
    for policy in POLICIES:
        value = sum(v.scan for v in steps(rows,policy))
        require((value,optimum)==scores(w,ns,policy),"different row-level score")
        require(value<=optimum*factor(w,policy),"invalid bound")


def sharp(w,policy):
    if policy=="greedy":
        # One singleton then c maximal runs of four. After each group
        # of four the encoder is in exactly the same state.
        for c in (1,2,7,63):
            runs = [1]+[4]*c
            x,y = scores(w,runs,policy)
            require((x,y)==(part(w,1)+c*part(w,4),part(w,1)+c*repeat(w,4)),"limiting family")
        return
    witness = (1,2,1) if w<=3 else (1,256) if w in (4,8) else (1,1,1,256)
    if policy=="pair" and w in (1,2):
        witness = (1,1,2) if w==1 else (1,2,2,1,2)
    confirm(w,witness)
    require(Fraction(*scores(w,witness,policy))==factor(w,policy),"missing equality")


def check(verbose):
    tested = 0
    for w in WIDTHS:
        d,gap = rowlaws(w)
        for policy in POLICIES:
            h = certificate(w,policy)
            sharp(w,policy)
            if verbose:
                print(w,policy,h)
        print("width",w,"delta",d,"gap",gap,*(str(factor(w,p)) for p in POLICIES))
        for n in range(1,11):
            for mask in range(1<<(n-1)):
                lengths = [1]
                for i in range(n-1):
                    if (mask>>i)&1:
                        lengths.append(1)
                    else:
                        lengths[-1] += 1
                confirm(w,lengths)
                tested += 1
        for a,n,b in product(range(4),(254,255,256,257,258,259,260,509,510,511,512,513,514,515,1021),range(4)):
            confirm(w,[1]*a+[n]+[1]*b)
            tested += 1
    print("verified",tested,"run patterns versus row DP and 24 potentials")
    require(max(factor(w,"pair") for w in WIDTHS)==Fraction(55,49),"overall bound")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--potentials",action="store_true")
    check(cli.parse_args().potentials)
