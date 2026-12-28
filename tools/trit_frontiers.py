"""Post-hoc envelopes from the R22 archive. No timing or new matrix runs."""
import csv
import gzip
from collections import defaultdict
from itertools import combinations_with_replacement, product
from statistics import median

from single import collect
from tern_product import CLOCKS, ROOT, SCHEDULES, audit, elapsed

# Every member of TRIT is an observed 2-bit reader. Different layouts are
# deliberately allowed for the lower bound; they cannot all share storage.
TRIT = {"auto","body","wide","four","dup","lane","rows"}
INT8 = {"dense","pinned","tile8"}
HEIGHTS = (1,2,3,4,6,7,8,9,12,15,16,17,20,24,31,32,33,64,127,128,256,509,1024,4096)
LARGE = tuple(m for m in HEIGHTS if m>=64)
LONG = (5,6,7,8,9,10,16)


class Archive:
    """Unpaired method medians. Include filtered medians as sensitivity only."""
    def __init__(self,suite):
        assert suite in ("lanes","repeat","tails","streaming")
        self.suite = suite
        self.raw = {}
        self.filtered = {}
        self.size = {}
        self.available = defaultdict(set)
        for phase,runs,pairs in SCHEDULES[suite][2]:
            for series in range(1,runs+1):
                with gzip.open(ROOT/suite/f"{phase}{series}.csv.gz","rt") as src:
                    rows = list(csv.DictReader(src))
                audit(rows,suite,phase,series,pairs)
                for group in collect(rows).values():
                    for method,base in group[0,0].items():
                        m,k,n = (int(base[x]) for x in ("m","k","n"))
                        self.available[m,k,n].add(method)
                        size = int(base["left_B"]),int(base["work_B"])
                        assert self.size.setdefault((m,k,n,method),size)==size
                        valid = [p for p in range(pairs)
                                 if not any(group[p,r][method]["flag"] for r in (0,1))]
                        for c in CLOCKS:
                            key = m,k,n,phase,method,series,c
                            self.raw[key] = median(elapsed(row[method],c) for row in group.values())
                            if len(valid)>=2:
                                self.filtered[key] = median(elapsed(group[p,r][method],c)
                                                            for p in valid for r in (0,1))
        # Integrity check on the independently reconstructed unfiltered times.
        with (ROOT/suite/"times.csv").open() as src:
            rows = list(csv.DictReader(src))
        assert len(self.raw)==3*len(rows)
        for r in rows:
            m,k,n = map(int,r["case"].rsplit("-",1)[1].split("x"))
            for c in CLOCKS:
                key = m,k,n,r["phase"],r["method"],int(r["series"]),c
                assert f"{self.raw[key]:.4f}"==r[c]

    def prices(self,m,k,n,phase,method,mode):
        readings = []
        runs = next(count for p,count,_ in SCHEDULES[self.suite][2] if p==phase)
        for series in range(1,runs+1):
            for clock in CLOCKS:
                key = m,k,n,phase,method,series,clock
                if mode=="point":
                    if clock=="wall_ns":
                        readings.append(self.raw[key])
                elif mode=="all":
                    readings.append(self.raw[key])
                elif mode=="plus":
                    readings.append(self.raw[key])
                    if key in self.filtered:
                        readings.append(self.filtered[key])
                elif mode==(series,clock):
                    return [self.raw[key]]
                else:
                    assert isinstance(mode,tuple)
        assert readings
        return readings

    def point(self,m,k,n,phase,method):
        return median(self.prices(m,k,n,phase,method,"point"))


def cover(costs,n,exact=False):
    """Cheapest width cover, allowing overrun unless exact=True."""
    best = [(0,())]
    for j in range(1,n+1):
        best.append(min((money+best[max(0,j-w)][0],((w,tag),)+best[max(0,j-w)][1])
                        for w,(money,tag) in costs.items() if w<=j or not exact))
    return best[n]


def charged(a,names,m,k,n,mode,cheap=True):
    choose = median if mode=="point" else min if cheap else max
    return min((choose(a.prices(m,k,n,"mul",x,mode)),x)
               for x in names & a.available[m,k,n])


def lower(a,m,k,n,mode,names=TRIT,heights=HEIGHTS):
    # Even when a child covers rows outside the target, at most min(m,h)
    # useful rows pay for that call.
    rates = {}
    for w in range(1,5):
        rates[w] = min((t/min(m,h),(h,x)) for h in heights
                       for t,x in [charged(a,names,h,k,w,mode)])
    t,path = cover(rates,n)
    return m*t,path


def test_bounds(a,r):
    for mode in ("all","plus","point"):
        for n in range(1,5):
            ratios = []
            for m in LARGE:
                lb,blocks = lower(a,m,128,n,mode)
                method = "pinned" if n==1 else "dense"
                d = charged(a,{method},m,128,n,mode,False)[0]
                ratios.append(d/lb)
            print("large",mode,n,",".join("%.4f"%v for v in ratios))
        z = []
        for n in LONG:
            lb,blocks = lower(a,512,128,n,mode)
            d = charged(r,{"dense"},512,128,n,mode,False)[0]
            z.append(d/lb)
        print("long",mode,",".join("%.4f"%v for v in z))
    # Match the clock and series when all panels come from the same suite.
    for n in range(1,5):
        ratios = []
        for m in LARGE:
            for key in product(range(1,4),CLOCKS):
                d = charged(a,INT8,m,128,n,key)[0]
                ratios.append(d/lower(a,m,128,n,key)[0])
        print("same",n,len(ratios),min(ratios),max(ratios))
def recurrence(a):
    # Check all integer row counts. Beyond the largest measured block the
    # divisor is h for every h, so the same inequalities keep holding.
    modes = ("point","plus","all",*product((1,2,3),CLOCKS))
    margins = [float("inf")]*4
    for mode in modes:
        table = {q:[(charged(a,TRIT,h,128,q,mode)[0],h) for h in HEIGHTS]
                 for q in range(1,5)}
        for m in range(64,max(HEIGHTS)+1):
            x,y,z,t = [min(v/min(m,h) for v,h in values) for values in table.values()]
            b = min(y,2*x)
            assert x<=b and z>=x+b and x+b<=t<=2*b
            margins = list(map(min,margins,(z/(x+b),2*b/t,t/(x+b),b/x)))
            if m in (*LARGE,512):
                rates = {j:(v,None) for j,v in enumerate((x,y,z,t),1)}
                for n in range(1,33):
                    oracle = cover(rates,n)[0]
                    formula = n//4*t+(n%4>=2)*b+(n%2)*x
                    assert abs(oracle-formula)<1e-9
    print("12 price sets, lower ratios 3/(1+2), 2*2/4, 4/(1+2), 2/1:",margins)


def permute(m,widths):
    """Sequential child outputs to row-major in-place, using a visited bitset."""
    n = sum(widths)
    base = []
    s = fixed = 0
    for w in widths:
        base.append((s,w))
        if (m-1)*s%(n-w)==0:
            fixed += w
        s += w
    def place(i):
        for s,w in base:
            if i < m*(s+w):
                row,col = divmod(i-m*s,w)
                return row*n+s+col
        raise AssertionError
    # The data contain their own final positions. This also makes it
    # possible to check the permutation independently after each cycle.
    data = [r*n+s+j for s,w in base for r in range(m) for j in range(w)]
    seen = bytearray((len(data)+7)//8)
    moved = 0
    for i in range(len(data)):
        if seen[i//8] & 1<<(i%8) or place(i)==i:
            continue
        j = i
        hold = data[j]
        while True:
            seen[j//8] |= 1<<(j%8)
            target = place(j)
            moved += 1
            if target==i:
                data[target] = hold
                break
            data[target],hold = hold,data[target]
            j = target
    assert all(y==i for i,y in enumerate(data))
    assert moved==m*n-fixed and fixed<=n
    return moved


def partitions(n):
    if not n:
        yield ()
    for w in range(1,n+1):
        for rest in partitions(n-w):
            yield (w,*rest)


def splits(a):
    checked = 0
    for n in range(2,5):
        for widths in partitions(n):
            if len(widths)==1:
                continue
            for m in (*HEIGHTS,4095):
                moved = permute(m,widths)
                assert moved>=n*(m-1)
                assert max(128*max(widths),(m*n+7)//8)<=2048
                checked += 1
    print("in-place permutations checked",checked)
    # Keep a single left format. Put the result into the customer's
    # row-major dst, counting the extra traffic beyond the child kernels.
    for m in LARGE:
        n = 3
        unit = a.point(m,128,1,"mul","rows")
        direct = charged(a,TRIT,m,128,n,"point")[0]
        copied = 2*128*n+8*permute(m,(1,1,1))
        saved = direct-3*unit
        print("three",m,"direct_ns",round(direct,2),"3xRows_ns",round(unit*3,2),
              "extra_B",copied,"B/ns_needed",round(copied/saved,2) if saved>0 else "none")


def cash(a):
    # Same pack implementation receives different labels in R22.
    # Use both as additional observations, not as two different costs.
    limits = []
    for m in LARGE:
        price = lambda name,phase:a.point(m,128,1,phase,name)
        p,t = price("rows","pack"),price("rows","mul")
        q,u = price("pinned","pack"),price("pinned","mul")
        trit = [max(a.prices(m,128,1,h,"rows","plus")) for h in ("pack","mul")]
        signed = [min(a.prices(m,128,1,h,"dense","plus")+
                      a.prices(m,128,1,h,"pinned","plus")) for h in ("pack","mul")]
        # Largest integer R with a strict win, or no upper limit.
        from math import ceil
        def last(extra,slow):
            assert extra>0
            return ceil(extra/slow)-1 if slow>0 else float("inf")
        raw = last(q-p,t-u)
        strict = last(signed[0]-1.05*trit[0],1.05*trit[1]-signed[1])
        limits.append(strict)
        print("pack,mul ns",m,*("%.2f"%v for v in (p,t,q,u)),"through",raw,strict)
    assert min(limits)==43
    for times in (1,4,16,32,43,64,128):
        paid,free = [],[]
        for m in LARGE:
            def bill(name):
                p,t = (a.point(m,128,1,h,name) for h in ("pack","mul"))
                return p+t*times
            paid.append(bill("pinned")/bill("rows"))
            free.append(times*a.point(m,128,1,"mul","pinned")/bill("rows"))
        print("reuse",times,"paid/rows",round(median(paid),4),"free/rows",round(median(free),4),
              "wins >1.05",sum(x>1.05 for x in paid),sum(x>1.05 for x in free))

def adjacent(tails,stream):
    for m in (8,64,509):
        ks = sorted({k for h,k,n in tails.available if h==m})
        assert len(ks)==25
        for n in range(1,5):
            vals = []
            for k in ks:
                lb,_ = lower(tails,m,k,n,"plus",{"auto","direct"},(8,64,509))
                d = charged(tails,{"dense"},m,k,n,"plus",False)[0]
                vals.append(d/lb)
            print("tails",m,n,"upper median",round(median(vals),4),
                  "upper <1/1.05",sum(x<1/1.05 for x in vals),"/",len(vals))
    for m in sorted({h for h,k,n in stream.available}):
        amounts = {}
        for n in (1,4):
            v = stream.prices(m,1024,n,"mul","auto","plus")
            amounts[n] = min(v)
        lower4 = min(amounts[4],4*amounts[1])
        dense4 = max(stream.prices(m,1024,4,"mul","dense","plus"))
        print("stream",m,"n4 ratio upper",round(dense4/lower4,4),
              "4*single/full",round(4*amounts[1]/amounts[4],4),
              "auto payload/work",stream.size[m,1024,4,"auto"])


def regret(a):
    # One fixed representation, multiple compatible readers. The reference
    # is allowed to know the whole future stream before picking a format.
    options = dict(vector=("body","body","body","wide"), public=("auto",)*4,
                   rows=("rows",None,None,None), lane=("lane",None,None,None),
                   dense=("pinned","dense","dense","dense"),
                   tile=(None,"tile8","tile8","tile8"))
    for m in LARGE:
        fees = {}
        for family,methods in options.items():
            setup = median(a.point(m,128,n,"pack",name)
                           for n,name in enumerate(methods,1) if name)
            times = [a.point(m,128,n,"mul",name) if name else float("inf")
                     for n,name in enumerate(methods,1)]
            fees[family] = setup,times
        for restricted in (True,False):
            names = [key for key in fees if not restricted or key not in ("dense","tile")]
            first = [min(fees[x][0]+fees[x][1][j] for x in names) for j in range(4)]
            steady = [min(fees[x][1][j] for x in names) for j in range(4)]
            def worst(q):
                price,t = q
                return max([((price+t[j])/first[j],j+1,"once") for j in range(4)]+
                           [(t[j]/steady[j],j+1,"many") for j in range(4)])
            scores = {name:worst(fees[name]) for name in names if all(options[name])}
            assert min(scores,key=scores.get)=="vector"
            assert scores["vector"][1:]==(1,"many")
            print("regret",m,"2-bit" if restricted else "any",*(name+"=%.4f"%v[0] for name,v in scores.items()))
            # Exhaust small histograms. Zero calls of an unavailable
            # method must not evaluate 0*infinity.
            for n in range(1,8):
                for query in combinations_with_replacement(range(4),n):
                    prices = {k:fees[k][0]+sum(fees[k][1][j] for j in query) for k in names}
                    for k,worst_ratio in scores.items():
                        assert prices[k]<=min(prices.values())*(worst_ratio[0]+1e-10)



def byte4(index):
    # tritvector's two-bit fields represent 0, +1, -1 as 0, 1, 3.
    return sum((0,1,3)[index//3**j%3]<<(2*j) for j in range(4))


ALPHABET = {byte4(k):k for k in range(81)}
RESTORE = tuple(byte4(k%81) | (0,1,3)[k//81]<<8 for k in range(243))


def compact(raw):
    assert len(raw)==5
    fifth = ALPHABET[raw[4]]
    return bytes(ALPHABET[raw[j]]+81*(fifth//3**j%3) for j in range(4))


def expand(code):
    assert len(code)==4 and max(code)<243
    data = [RESTORE[k] for k in code]
    return bytes([d&255 for d in data]+[sum((d>>8)<<(2*j) for j,d in enumerate(data))])


def header(raw,metadata):
    # A fixed suffix of 5H bytes. No length field is needed when H and
    # the position are fixed by the format. The prefix is left untouched.
    start = len(raw)-5*len(metadata)
    assert start>=0
    tail = b"".join(compact(raw[j:j+5]) for j in range(start,len(raw),5))
    return raw[:start]+tail+metadata


def unpack(blob,h):
    start = len(blob)-5*h
    assert start>=0 and h>0
    tail = b"".join(expand(blob[j:j+4]) for j in range(start,len(blob)-h,4))
    return blob[:start]+tail,blob[-h:]


def lower_bytes(h,align=1):
    # Integer comparisons, including exact equality at a power of two.
    lo,hi = (h+align-1)//align,(5*h+align-1)//align
    while lo<hi:
        mid = (lo+hi)//2
        if 81**(mid*align) <= 1<<(8*(mid*align-h)):
            hi = mid
        else:
            lo = mid+1
    return lo*align


def check_codec():
    assert len(ALPHABET)==81
    # Each output symbol depends on one unrestricted input byte and
    # one field of the fifth byte, so the four tests compose.
    for j in range(4):
        for a,b in product(ALPHABET,repeat=2):
            src = bytearray(5)
            src[j],src[4] = a,b
            assert expand(compact(src))==src
    for h in (1,8,16,24,32,64,256,2048,4096):
        minimal = lower_bytes(h)
        aligned = lower_bytes(h,16)
        print("header",h,"arbitrary/aligned/local",minimal,aligned,5*h,
              "min rows", (minimal+31)//32,(5*h+31)//32)
        if h in (16,32):
            assert aligned==5*h
        assert minimal<=aligned and minimal<=5*h
    for m in (*HEIGHTS,4095):
        raw = bytes(byte4((29*i+17)%81) for i in range(32*m))
        for h in (1,8,16,24,32,64,256):
            if 5*h>len(raw):
                continue
            meta = bytes((149*i+97)%256 for i in range(h))
            blob = header(raw,meta)
            assert len(blob)==32*m and unpack(blob,h)==(raw,meta)
            assert blob[:-5*h]==raw[:-5*h]
            q = (5*h+31)//32
            q += (m-q)%2
            assert 5*h<=32*q<5*h+64 and not (m-q)%2


def check_sizes(a,r):
    for m in HEIGHTS:
        for n in (1,2,3,4):
            for name in TRIT & a.available[m,128,n]:
                size,w = a.size[m,128,n,name]
                assert size==32*m
                if name!="four":
                    assert w==0
            for name in ("pinned","dense"):
                if name in a.available[m,128,n]:
                    size,w = a.size[m,128,n,name]
                    assert size==128*((m+7)//8*8) and w<=640
    assert all(r.size[512,128,n,"dense"][1]<=1024 for n in LONG)

def main():
    a,r = Archive("lanes"),Archive("repeat")
    check_codec()
    check_sizes(a,r)
    test_bounds(a,r)
    recurrence(a)
    splits(a)
    cash(a)
    regret(a)
    adjacent(Archive("tails"),Archive("streaming"))


if __name__=="__main__":
    main()
