"""Fixed sign tables, sparse zero repair and a striped two-family output.

Only the original 26 development panels and deterministic toy data.
All prices are A32 instruction estimates. No timer or guest is used.
"""
from argparse import ArgumentParser
from bisect import bisect_right
from collections import Counter
from dataclasses import dataclass
from functools import lru_cache
from random import Random
from struct import pack_into, unpack_from, iter_unpack

from trit_pilot import cases, make, require

SIGNS = (16,20)
TRITS = (26,31,32)
MODES = tuple((s,t) for s in SIGNS for t in TRITS)
LANES = (0,2,1,3)


@dataclass(frozen=True)
class Plan:
    cap: int             # KiB
    s: int               # bytes per binary row, before header and zero repair
    t: int               # bytes per ternary row, before header
    k: int               # number of binary rows
    m: int
    zeros: int           # repaired positions in binary rows
    largest: int         # most positions repaired in a single binary row


@lru_cache(None)
def signed_shape(s,cap):
    # Widths are physical groups; a 7-digit pass uses one cursor per pair.
    if s == 16:
        return ((4,8*cap),)*(4//cap)
    return (((6,4),)*3+((7,2),)*4 if cap==2 else
            ((6,8),(6,4),(7,4),(7,4)))


@lru_cache(None)
def trit_shape(t,cap):
    fours = {26:0,31:27,32:32}[t]
    second = {26:(5,)*25+(3,),31:(5,)*4,32:()}[t]
    a,b = 3*cap//2, cap//2
    return (tuple((4,)*min(a,fours-i) for i in range(0,fours,a))
            + tuple(second[i:i+b] for i in range(0,len(second),b)))


@lru_cache(None)
def costs(s,t,cap):
    # Full-table build costs, including both halves of every table vector.
    mode = 2*(s==20)+(cap==4)
    sr = (2496,2496,5920,5920)[mode]
    sf = (47,25,228,132)[mode]
    sv = (173,169,116,102)[mode]
    tri = trit_shape(t,cap)
    tr = sum({3:71,4:215,5:741}[w] for block in tri for w in block)
    return sr,sf,sv,tr,len(signed_shape(s,cap)),len(tri)


def price(p):
    n = p.m-p.k
    both = int(0<p.k<p.m)
    sr,sf,sv,tr,sp,tp = costs(p.s,p.t,p.cap)
    right,scan,terms,peak,visits,steps = 0,48,0,0,0,0
    if p.k:
        right += sr
        # A class left as a packed partial replaces a five-instruction
        # final output with one write. Fused repair in a single class
        # reserves two instructions for spilling/reloading the pointers.
        scan += sf+(sv+(-4 if both else 5))*p.k
        terms += (20 if p.s==20 else 32)*p.k
        peak = p.cap*1024
        visits += p.k*sp
        steps += sp
    if n:
        right += tr
        # Main stream: aligned words for four rows. The scalar tail uses
        # byte loads. One LDRD and one STRD per intermediate row.
        q,r = divmod(n,4)
        scan += (6+16*tp+(4*p.t+2*tp-3+4*(1-both))*n+(q+r)*(p.t+2*tp))
        terms += p.t*n
        peak = max(peak,972*p.cap)
        visits += n*tp
        steps += tp
    if both:
        scan += 16+13*p.m
        visits += p.m
        steps += 1
    scan += 4*p.zeros
    terms += p.zeros
    return dict(left=p.m+p.k*p.s+n*p.t+p.zeros,
                peak=1+max(p.s+p.largest if p.k else 0, p.t if n else 0),
                table=peak,terms=terms,scan=scan,right=right,total=right+scan,
                passes=steps,read=8*(visits-p.m),write=8*(visits+p.m),visits=visits,
                signed=p.k,zero=p.zeros,split=both,signB=p.s,tritB=p.t)


def key(p):
    z = price(p)
    return z["total"],z["left"],z["peak"],p.k,p.s,p.t


def counts(c):
    require(c.k==128 and 8<=c.m<=4096,"development dimensions")
    freq = [0]*129
    for r in c.rows:
        freq[r.count(0)] += 1
    zs = tuple(i for i,n in enumerate(freq) for _ in range(n))
    sums = [0]
    for z in zs:
        sums.append(sums[-1]+z)
    return zs,sums


def choose(stats,cap,strict,brute=False):
    """Find the best plan in this family. At most 4 convex searches per mode."""
    zs,sums = stats
    m = len(zs)
    best = None
    for s,t in MODES:
        def makeplan(k):
            return Plan(cap,s,t,k,m,sums[k],zs[k-1] if k else 0)

        def keep(k):
            nonlocal best
            p = makeplan(k)
            a = price(p)
            if (p.largest<=62 and a["left"]<=32*m and (not strict or a["peak"]<=32)
                    and (best is None or key(p)<key(best))):
                best = p

        if brute:
            for k in range(m+1):
                keep(k)
            continue
        keep(0)
        keep(m)
        if strict and t==32:
            continue
        hi = min(m-1,bisect_right(zs,31-s if strict else 62))
        if hi<1:
            continue

        def size(k):
            return (1+t)*m+(s-t)*k+sums[k]

        valley = max(1,min(hi,bisect_right(zs,t-s)))
        if size(valley)>32*m:
            continue
        lo,end = 1,valley
        while lo<end:
            mid = (lo+end)//2
            if size(mid)<=32*m:
                end = mid
            else:
                lo = mid+1
        start = valley
        while start<hi:
            mid = (start+hi+1)//2
            if size(mid)<=32*m:
                start = mid
            else:
                hi = mid-1
        for first in range(lo,min(hi+1,lo+4)):
            a,b = 0,(hi-first)//4
            while a<b:
                mid = (a+b)//2
                k = first+4*mid
                if key(makeplan(k))<=key(makeplan(k+4)):
                    b = mid
                else:
                    a = mid+1
            keep(first+4*a)
    require(best is not None, "a pure ternary plan must fit")
    return best


@lru_cache(None)
def patterns(w):
    """Same physical order as the full 4- and 5-digit reader."""
    base = ((0,0),(1,0),(1,-1),(0,-1),(-1,-1),(-1,0),(-1,1),(0,1),(1,1))
    rows = ((1,),(0,),(-1,)) if w%2 else ((),)
    for _ in range(w//2):
        rows = tuple(a+b for i,b in enumerate(base)
                     for a in (rows if i%2==0 else reversed(rows)))
    return rows,{r:i for i,r in enumerate(rows)}


def signed_bytes(rows,p):
    mask = [sum((x>0)<<j for j,x in enumerate(r)) for r in rows]
    if p.s==16:
        return b"".join(x.to_bytes(16,"little") for x in mask)
    out = bytearray(20*p.k)
    col = at = 0
    for w,g in signed_shape(p.s,p.cap):
        cursor = [1<<w,3<<w]
        for i,bits in enumerate(mask):
            for h in range(g):
                j = min(2*h,2*g-1-2*h) if w==6 else h
                which = 0 if w==6 else j//2
                rank = (bits>>(col+j*w)) & ((1<<w)-1)
                rank ^= rank>>1
                rank ^= rank>>2
                rank ^= rank>>4
                pos = (j<<w)+rank
                out[20*i+at+h] = abs(pos-cursor[which])
                cursor[which] = pos
        col += w*g
        at += g
    return bytes(out)


def ternary_bytes(rows,p):
    main,tail = bytearray(),bytearray()
    col = 0
    for widths in trit_shape(p.t,p.cap):
        g = len(widths)
        cyc = widths[0]==4 and g>1
        order = tuple(range(g)) if not cyc else tuple(range(0,g,2))+tuple(range(1,g,2))[::-1]
        cursor = 81
        for i,r in enumerate(rows):
            out = main if i<4*(len(rows)//4) else tail
            for j in order:
                w = widths[j]
                start = col+sum(widths[:j])
                idx = patterns(w)[1][r[start:start+w]]
                if cyc:
                    pos = 81*j+idx
                    out.append(abs(pos-cursor))
                    cursor = pos
                else:
                    out.append(idx)
        col += sum(widths)
    return bytes(main+tail)


def encode(c,p):
    # Stable counting selection: choose the first tied rows in source order.
    remaining = p.k-sum(r.count(0)<p.largest for r in c.rows)
    yes,no,flags = [],[],bytearray()
    for r in c.rows:
        z = r.count(0)
        if z<p.largest or (z==p.largest and remaining>0):
            remaining -= z==p.largest
            yes.append(r)
            flags.append(63-z)
        else:
            no.append(r)
            flags.append(0)
    require(len(yes)==p.k and remaining==0,"row split")
    head = p.k | (MODES.index((p.s,p.t))<<13)
    for j in range(8):
        flags[j] |= ((head>>(2*j))&3)<<6
    ids = bytes(j for r in (reversed(yes) if no else yes) for j,x in enumerate(r) if x==0)
    return signed_bytes(yes,p)+ternary_bytes(no,p)+ids+flags


@lru_cache(None)
def label_rows(w,binary):
    if binary:
        return tuple(tuple(1 if (bits>>t)&1 else -1 for t in range(w))
                     for idx in range(1<<w)
                     for bits in (idx if w==4 else idx^(idx>>1),))
    # Decode from the rank rather than the encoder's tuple-to-label map.
    base = ((0,0),(1,0),(1,-1),(0,-1),(-1,-1),(-1,0),(-1,1),(0,1),(1,1))
    def decode(rank,w):
        if w==0:
            return ()
        if w==1:
            return (1-rank,)
        n = 3**(w-2)
        hi,lo = divmod(rank,n)
        return decode(n-1-lo if hi%2 else lo,w-2)+base[hi]
    return tuple(decode(i,w) for i in range(3**w))


def table(c,col,widths,binary):
    out = []
    for w in widths:
        group = []
        for coeffs in label_rows(w,binary):
            vector = tuple(sum(a*c.b[col+j][lane] for j,a in enumerate(coeffs)) for lane in LANES)
            group.append((col,coeffs,vector))
        out.append(group)
        col += w
    return out


def verify(c,cap,data,strict,hidden=False):
    """Read only the encoded bytes for decisions. c.rows and c.expected are oracles."""
    m = c.m
    if hidden:
        k,s,t = m,20,26
        locs = (0,2,4,6) if cap==2 else (0,4,8,10)
        tags = tuple(48+sum((data[20*i+j]>>7)<<b for b,j in enumerate(locs))
                     for i in range(m))
        require(min(tags)>=51,"hidden counter")
        footer = 0
    else:
        flags = data[-m:]
        word = sum((flags[i]>>6)<<(2*i) for i in range(8))
        k = word & 8191
        s,t = MODES[word>>13]
        tags = tuple(x&63 for x in flags)
        footer = m
    ids = k*s+(m-k)*t
    yes = [i for i,a in enumerate(tags) if a]
    no = [i for i,a in enumerate(tags) if not a]
    q = [63-a for a in tags if a]
    require(len(yes)==k and ids+sum(q)+footer==len(data) and len(data)<=32*m,"record count")
    p = Plan(cap,s,t,k,m,sum(q),max(q,default=0))
    st = price(p)
    if hidden:
        st["scan"] += 12-48+(18-5)*m
        st["total"] = st["scan"]+st["right"]
        st["left"] -= m
        st["peak"] -= 1
    require(st["left"]==len(data) and (not strict or st["peak"]<=32),"wire size")
    mixed = bool(k and no)
    dst = bytearray(16*m)
    read = write = peak = terms = 0

    def emit(i,acc):
        nonlocal ids,write,terms
        cols = tuple(j for j,x in enumerate(c.rows[i]) if x==0)
        if tags[i]:
            n = 63-tags[i]
            found = data[ids:ids+n]
            require(tuple(found)==cols,"repair sites")
            terms += n
            for j in found:
                acc = tuple(x+c.b[j][lane] for x,lane in zip(acc,LANES))
            ids += n
        pack_into("<4i",dst,16*i,*(acc[lane] for lane in LANES))
        write += 16

    for binary,subset in ((True,yes),(False,no)):
        if not subset:
            continue
        shape = (tuple((w,)*g for w,g in signed_shape(s,cap)) if binary else trit_shape(t,cap))
        col = at = 0
        prefix = 4*(len(subset)//4)
        main = k*s
        tail = main+t*prefix
        for step,widths in enumerate(shape):
            tab = table(c,col,widths,binary)
            peak = max(peak,8*sum(map(len,tab)))
            require(peak<=1024*cap,"right table")
            first = widths[0]
            cursor = [1<<first,3<<first] if binary else [81]
            g = len(widths)
            cyclic = (binary and first==6) or (not binary and first==4 and g>1)
            order = tuple(range(g))
            if cyclic:
                order = order[::2]+order[1::2][::-1]
            for r,i in enumerate(subset):
                ref = 16*r+8*int(not binary)
                if step:
                    acc = unpack_from("<4h",dst,ref)
                    read += 8
                else:
                    acc = (0,)*4
                for h,j in enumerate(order):
                    if binary and s==16:
                        idx = (data[16*r+(at+h)//2]>>(4*(h%2)))&15
                    else:
                        if binary:
                            delta = data[s*r+at+h]
                            if hidden and at+h in locs:
                                delta &= 127
                        elif r<prefix:
                            delta = data[main]
                            main += 1
                        else:
                            delta = data[tail]
                            tail += 1
                        if cyclic or binary:
                            b = j//2 if binary and first==7 else 0
                            up = 1<=h<=g//2 if cyclic else bool(h%2)
                            cursor[b] += delta if up else -delta
                            idx = cursor[b]-len(tab[j])*j
                        else:
                            idx = delta
                    require(0<=idx<len(tab[j]),"physical rank")
                    start,coeffs,v = tab[j][idx]
                    target = c.rows[i][start:start+len(coeffs)]
                    if binary:
                        target = tuple(x or -1 for x in target)
                    require(coeffs==target,"coefficient coverage")
                    acc = tuple(x+y for x,y in zip(acc,v))
                    terms += 1
                if mixed or step+1<len(shape):
                    pack_into("<4h",dst,ref,*acc)
                    write += 8
                else:
                    emit(i,acc)
            col += sum(widths)
            at += g
        require(col==128,"columns")
        if not binary:
            require(main==k*s+t*prefix and tail==k*s+t*len(no),"bulk and tail")
    if mixed:
        end = [len(yes),len(no)]
        for i in range(m-1,-1,-1):
            which = int(not tags[i])
            end[which] -= 1
            acc = unpack_from("<4h",dst,16*end[which]+8*which)
            read += 8
            require(sum(end)==i and min(end)>=0 and max(end)<=i,"overwrite frontier")
            emit(i,acc)
    require(ids==len(data)-footer and tuple(iter_unpack("<4i",dst))==c.expected,"output")
    require((read,write,peak,terms)==tuple(st[j] for j in ("read","write","table","terms")),
            "traffic model")
    return st


def compare(c):
    stats = counts(c)
    result = {}
    checked = {}
    for cap in (2,4):
        for strict in (True,False):
            p = choose(stats,cap,strict)
            if p not in checked:
                checked[p] = verify(c,cap,encode(c,p),strict)
            st = checked[p]
            require(st==price(p) and (not strict or st["peak"]<=32),"plan recovery")
            result[("abStrict" if strict else "abSum")+str(cap)] = dict(st)
    return result


def embedded(c,cap):
    """A separate all-sign format. Four count bits in adjacent-group distances."""
    zs,_ = counts(c)
    if zs[-1] > 12:
        return None
    p = Plan(cap,20,26,c.m,c.m,sum(zs),zs[-1])
    out = bytearray(signed_bytes(c.rows,p))
    offsets = (0,2,4,6) if cap==2 else (0,4,8,10)
    for i,row in enumerate(c.rows):
        tag = 15-row.count(0)
        for b,at in enumerate(offsets):
            j = 20*i+at
            require(1<=out[j]<=127,"adjacent transition")
            out[j] |= ((tag>>b)&1)<<7
        out.extend(j for j,x in enumerate(row) if x==0)
    require(len(out)<=32*c.m,"embedded limit")
    # Four BIC, four byte loads and seven shifts/ORs, computed branch,
    # two pointer transfers = 18 per row. Reserve 12 for setup.
    return verify(c,cap,out,True,hidden=True)


def control(m,cap):
    """R18 pure ternary whole-table layouts, no family tags."""
    from trit_block_basis import Plan as Direct, full_cost, scan_cost
    totals = []
    for w,t in ((4,32),(5,26)):
        stages = trit_shape(t,cap)
        d = Direct(w,128*cap,False,m,b"")
        score,idx = 6,0
        for i,widths in enumerate(stages):
            g = len(widths)
            score += sum(map(full_cost,widths))
            score += scan_cost(d,idx,g,g if w==4 else 1,i==0,i+1==len(stages))
            idx += g
        totals.append(score)
    return tuple(totals)


def generated(zs):
    rng = Random(715)
    rows = []
    for z in zs:
        zeros = set(rng.sample(range(128),z))
        rows.append(tuple(0 if j in zeros else rng.choice((-1,1)) for j in range(128)))
    return make("near-sign","toy",rows,716)


def tests():
    from trit_signs import encode as sign_only, price as sign_price
    rng = Random(717)
    checked = 0
    for m in (8,9,11,18,61,127,511,4096):
        trials = ([0]*m, [128]*m, [rng.randrange(129) for _ in range(m)],
                  [rng.randrange(18) for _ in range(m)])
        for ns in trials:
            zs = sorted(ns)
            sums = [0]
            for z in zs:
                sums.append(sums[-1]+z)
            for cap,strict in product_modes():
                exact = choose((zs,sums),cap,strict)
                require(choose((zs,sums),cap,strict,True)==exact,"exhaustive k")
                checked += 1
    print("all k checks",checked)
    # Enumerate arbitrary row subsets as well, without assuming a sorted cut.
    for ns in ((0,7,12,3,0,62,63,128), (5,0,1,9,8,2,3,4), (15,14,15,13,11,0,0,0)):
        c = generated(ns)
        for cap,strict in product_modes():
            selected = choose(counts(c),cap,strict)
            oracle = None
            for mask in range(1<<len(ns)):
                z = [v for j,v in enumerate(ns) if mask>>j&1]
                if max(z,default=0)>62:
                    continue
                for s,t in MODES:
                    cand = Plan(cap,s,t,len(z),len(ns),sum(z),max(z,default=0))
                    quote = price(cand)
                    if quote["left"]<=32*len(ns) and (not strict or quote["peak"]<=32):
                        if oracle is None or key(cand)<oracle:
                            oracle = key(cand)
            require(key(selected)==oracle,"all subsets")
    print("arbitrary row cuts",12)
    n = 0
    for m in (8,13,21):
        c = generated([0]*m)
        for cap in (2,4):
            for s,t in MODES:
                mode = 2*int(s==20)+int(cap==4)
                pure = Plan(cap,s,t,m,m,0,0)
                require(signed_bytes(c.rows,pure)==sign_only(c.rows,mode),"R19 layout")
                base = sign_price(m,mode)
                require(base["total"]+48+5*m==price(pure)["total"],"R19 cost")
                for k in range(m+1):
                    p = Plan(cap,s,t,k,m,0,0)
                    if price(p)["left"]<=32*m:
                        require(verify(c,cap,encode(c,p),False)==price(p),"all classes")
                        n += 1
    print("wire checks",n)
    # In a forward scatter, S,T,S puts S[1] in the very row overwritten by T.
    # In reverse order each unread family has at most i members.
    for bits in range(256):
        order = [(bits>>j)&1 for j in range(8)]
        active = [order.count(0),order.count(1)]
        for j in reversed(range(8)):
            active[order[j]] -= 1
            require(sum(active)==j and max(active)<=j,"two packed strips")
    print("reverse strips",256)


def product_modes():
    return ((cap,strict) for cap in (2,4) for strict in (True,False))


def toys():
    for m in (509,4093):
        for cap in (2,4):
            baseline = min(control(m,cap))
            base = price(Plan(cap,20,26,m,m,0,0))["total"]
            print("crossover",m,cap,"control",baseline,"repair limit",(baseline-base-1)//4)
    for cap in (2,4):
        tail = [price(Plan(cap,20,31,k,509,6*(k==255),6*(k==255)))["total"]
                for k in range(252,256)]
        require(tail[1]<tail[2] and tail[3]<tail[2],"four-row discontinuity")
        print("spread k=252..255",cap,tail)
    for name,zs in (("flat6",[6]*509),
                    ("spread",[0,12]*254+[6]),
                    ("cluster",[0]*381+[48]*128),
                    ("outlier",[0]*508+[62]),
                    ("edge12",[12]*509),
                    ("max-rows",[0]*4096)):
        c = generated(zs)
        results = compare(c)
        for cap in (2,4):
            thin = embedded(c,cap)
            strict,average = (results[t+str(cap)] for t in ("abStrict","abSum"))
            require(average["total"]<=strict["total"],"relaxation")
            if name=="edge12":
                require(thin is not None and thin["peak"]==32 and thin["left"]==32*c.m,
                        "all four free bits")
            if name=="outlier":
                require(strict["peak"]<=32<average["peak"] and average["signed"]==c.m,
                        "single overrun")
            cols = ("total","left","peak","signed","signB","tritB")
            print(name,cap,"strict",tuple(strict[j] for j in cols),
                  "sum",tuple(average[j] for j in cols),
                  "embedded",thin["total"] if thin else "-","R18",control(c.m,cap))


def fixtures():
    from trit_signs import price as sign_price
    totals = {}
    for c in cases():
        plans = compare(c)
        for name,a in plans.items():
            cap = int(name[-1])
            stats = totals.setdefault(name,Counter())
            stats.update({k:a[k] for k in ("left","right","scan","total","read","write",
                                           "signed","zero","split","visits","terms")})
            stats["peak"] = max(stats["peak"],a["peak"])
            stats["table"] = max(stats["table"],a["table"])
            direct = control(c.m,cap)
            stats["direct"] += min(direct)
            stats["wins"] += a["total"]<min(direct)
            other = min(direct)
            if all(0 not in r for r in c.rows):
                other = min(other,*(sign_price(c.m,j+(cap==4))["total"] for j in (0,2)))
            stats["with_sign"] += other
            stats["extra_wins"] += a["total"]<other
            stats["positive"] += a["signed"]>0
            stats["panels"] += 1
            stats["rows"] += c.m
        if any(a["signed"] for a in plans.values()):
            print(c.name,*(f"{n}={a['signed']}/{a['zero']}/{a['total']}" for n,a in plans.items()))
    for name,a in totals.items():
        require(a["panels"]==26 and a["rows"]==34738,"development only")
        print(name,dict(a))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures",action="store_true")
    args = cli.parse_args()
    tests()
    toys()
    if args.fixtures:
        fixtures()
