"""R26 static audit. No measurement, hardware probes or new data files."""
import argparse
from collections import Counter, defaultdict
from dataclasses import dataclass
from itertools import product

WIDTHS = (128, 256, 1024, 4096, 8192, 12288, 15360, 20480, 65408)
METHODS = (("base", 16), ("base", 48), ("six", 10), ("six", 30),
           ("five", 10), ("five", 40))


def identities():
    from trit_review_24 import five, restore5, restore6
    from trit_review_25 import six
    from trit_span import prefixes, recover
    for name, d, enc, dec in (
        ("base", 4, lambda x: prefixes(sum(a*w for a,w in zip(x,(64,16,4,1)))), recover),
        ("six", 5, six, lambda u: restore6(u,False)),
        ("five", 5, five, lambda u: restore5(u,False)),
    ):
        system = [enc(tuple(int(i==j) for i in range(d))) for j in range(d)]
        norms = [sum(map(abs,row)) for row in zip(*system)]
        observed = [0]*len(norms)
        seen = set()
        for x in product((-1,0,1),repeat=d):
            v = enc(x)
            p = v[-1] if name == "base" else v[0]
            assert p not in seen
            seen.add(p)
            observed = [max(o,abs(u)) for o,u in zip(observed,v)]
            if name != "six":
                assert tuple(v) == tuple(sum(w*y for w,y in zip(row,x)) for row in zip(*system))
            for b in (*range(-128,128),-128*65408,127*65408):
                assert tuple(dec(tuple(b*y for y in v))) == tuple(b*y for y in x)
        if d == 5:
            assert dec(tuple(-128*65536*y for y in enc((-1,)*d))) == (-8388608,)*d
        assert max(observed) <= 127
        if name=="six":
            assert enc((0,0,1,0,1))[0] == -11 and system[2][0]+system[4][0] == -10
        else:
            assert observed == norms
        print(name,"bytes",len(seen),"projection bounds",observed)


@dataclass(frozen=True)
class Cost:
    instructions: int
    left: int
    reads: int  # B only
    c_bytes: int
    passes: int
    mac: int

    def __add__(self, other):
        return Cost(*(getattr(self,f)+getattr(other,f) for f in vars(self)))


def bulk(code, rows, m, k, n):
    """One A64 call on complete groups. Span includes its own tails."""
    if not m:
        return Cost(0, 0, 0, 0, 0, 0)
    t = k//32
    if code == "base":
        heights = (48,32,16,8,2,1) if rows == 48 else (16,8,2,1)
        fixed = {48:69, 32:46, 16:26, 8:14, 2:9, 1:4}
        saving = {48:12, 32:8, 16:4, 8:2, 2:1, 1:0}
        left, remain, passes, mac = m*k//4, m, 0, 0
        total = 15+3*(rows==48)
        for h in heights:
            cnt, remain = divmod(remain,h)
            passes += cnt
            # Each 16-row strip uses 4x(1 LDP, 6 SRSHR, 8 SMMLA).
            # Pairs and singletons use 7 field extractions per 32 depths.
            body = 60*(h//16) if h >= 16 else 32 if h == 8 else 12
            total += cnt*(fixed[h] - saving[h]*(n-1) + t*(body+3+5*(n-1)))
            mac += cnt*((h+1)//2)*k//8
    else:
        assert m%10 == 0
        left = m*k//5
        large = m//rows if rows!=10 else 0
        small = (m-rows*large)//10
        passes = large + small
        mac = (m//10)*(k//8)*(5 if code=="five" else 6)
        # 4 octets per inner loop. A ten-row group costs one LD1,
        # plus (5 products + 7 transforms) or (6 products + 5 transforms).
        per_ten = 1+4*(12 if code=="five" else 11)
        total = t*((m//10)*per_ten + passes*(3+5*(n-1)))
        if code == "five":
            total += 11+2*(rows==40)+(large>0)
            total += large*(78+20*(n-1))+small*(32-5*(n-1))
        else:
            total += 14+large*(60+2*(n-1))+small*(25-2*(n-1))
    return Cost(total,left,passes*k*n,4*m*n,passes,mac)


def tail(r, k, n):
    """First 128 depths overwrite. Others use Mul1 + Go, or Add2."""
    assert 1 <= r <= 9
    panels = k//128
    a,b,c,d = r//8, (r>>2)&1, (r>>1)&1, r&1
    if n == 1:
        first = more = 37 if r==1 else 15+196*a+98*b+57*c+53*d
        transfers = 4*r*(1+4*(panels-1))
        mac = 8*(r+d*(r>1))
    else:
        mm = 33+194*a+97*b+56*c+52*d
        first = 52 if r==1 else mm
        more = mm-3*a-b
        transfers = 8*r*(1+2*(panels-1))
        mac = 8*(r+d)
    return Cost(first+(panels-1)*more, r*k//4, n*k, transfers, 1, panels*mac)


def price(m,k,n,code,rows,overlap=False):
    if (m<1 or k%128 or not 128<=k<=65408 or n not in (1,2)
            or (code,rows) not in METHODS):
        raise ValueError("shape or reader")
    r = m%10 if code!="base" else 0
    p = bulk(code,rows,m-r,k,n)
    if not r:
        return p
    if overlap and m>=10 and r>=8:
        return p+bulk(code,rows,10,k,n)
    return p+tail(r,k,n)


def joined(m,k,n,code,rows):
    """Proposal, not an implemented reader. Repeat across the last full tile."""
    assert code!="base" and m>=rows and m%10 in (8,9)
    prefix = ((m-rows+9)//10)*10
    assert 0 < prefix - (m-rows) <= 2
    return bulk(code,rows,prefix,k,n)+bulk(code,rows,rows,k,n)


def slopes():
    """A common price per logical byte cannot place six30 first at n=2."""
    for k in range(128,65409,128):
        t = k//32
        for n in (1,2):
            p = [price(240,k,n,c,r) for c,r in METHODS[1::2]]
            i,s,f = [v.instructions for v in p]
            x,y,z = [v.left+v.reads for v in p]
            assert i < s < f and x > y > z
            if n==2:
                assert 5*y == 2*x+3*z
                assert 5*s-2*i-3*f == 138+168*t > 0
            else:
                assert (x-y,y-z)==(9*k,2*k)
                assert (s-i,f-s)==(131+189*t,90*t-12)
                assert (s-i)*(y-z) < (f-s)*(x-y)
            for c,r in (("six",30),("five",40)):
                delta = (price(239,k,n,c,r,True).instructions
                         - joined(239,k,n,c,r).instructions)
                expected = (49+9*t,9+24*t) if c=="five" else (15+6*t,7+16*t)
                assert delta==expected[n-1]
    print("linear score and final-call checks for all 511 widths")


def predictions(grid):
    slopes()
    for n in (1,2):
        print("n =",n,"code rows, ARM@128, coeff/32, A/K, B/K, ideal cold(A+B)/K")
        for code,rows in METHODS:
            x,y = (price(240,k,n,code,rows) for k in (128,256))
            a,b,d = x.left//128,x.reads//128,(y.instructions-x.instructions)//4
            # Ideal LRU at 240 exactly divided rows. One pass through a
            # block of unique A and cyclic B. Ignore stores and metadata.
            assert x.passes*rows == 240 and b==n*x.passes
            cold = [a+(n if (a//x.passes+n)*k <= 131072 else b) for k in WIDTHS[4:8]]
            print(code,rows,x.instructions,d,a,b,cold)
            for m,k in product((239,240,241),WIDTHS):
                w = price(m,k,n,code,rows)
                assert w.reads==w.passes*k*n and w.left<=m*k//4
                if grid:
                    print(m,k,n,code,rows,w)
        for code,rows in (("five",40),("six",30)):
            for m in (238,239):
                x,y = (price(m,1024,n,code,rows,ov) for ov in (False,True))
                z = joined(m,1024,n,code,rows)
                assert y.left==z.left<=x.left and y.c_bytes==z.c_bytes
                assert y.passes-z.passes == rows//10-1
                print("tail",m,code,"separate/overlap/proposed",x,y,z)
            for r in (8,9):
                worse = [k for k in range(128,65409,128)
                         if bulk(code,rows,10,k,n).instructions >= tail(r,k,n).instructions]
                assert worse == list(range(128,128*(1+len(worse)),128))
                print("overlap not fewer",code,rows,r,"through",max(worse,default=0))


def peers():
    """Independent counts against instruction tracers. No compiler is invoked."""
    import trit_span_stream, trit_stream_five, trit_stream_six, trit_vector_one
    import trit_carry_one, trit_carry_mm, trit_duo
    prices = {"base":trit_span_stream.price, "five":trit_stream_five.price,
              "six":trit_stream_six.price}
    count = 0
    for m,k,n,(code,rows) in product((*range(1,242),509,4096),WIDTHS,(1,2),METHODS):
        rem = m%10 if code!="base" else 0
        a = bulk(code,rows,m-rem,k,n)
        b = prices[code](m,k,n,rows)
        assert (b["total"],b["a_read"],b["b_read"],b["write"],b["passes"],b["mac"]) == (
            a.instructions,a.left,a.reads,a.c_bytes,a.passes,a.mac), (m,k,n,code,rows)
        assert b["left"] == a.left+rem*k//4 <= m*k//4 and b["table"] == 0
        count += 1
    for r,n in product(range(1,10),(1,2)):
        a = tail(r,128,n)
        b = trit_vector_one.price(r,n)
        assert (a.instructions,a.left,a.reads,a.c_bytes,a.mac) == (
            b["total"],b["left"],b["b_read"],b["write"],b["mac"])
    print("independent reader checks",count,"+ 18 tail entries")

    for n in (1,2):
        z = trit_duo.price(240,n,True)
        assert z["total"]==(3839,3814)[n-1] and z["b_read"]==128*n
    for k in WIDTHS:
        t = k//32
        a,b = trit_carry_one.price(240,k), trit_carry_mm.price(240,k,2)
        assert a["total"]-price(240,k,1,"six",30).instructions == (-23 if k==128 else 109+12*t)
        assert price(240,k,2,"six",30).instructions-b["core_total"] == 16*t-36
        assert b["transpose_B"] + b["core_right_B"] == 28*k
    print("R23/R24 controls checked")


def replay(suite):
    """Replay R25 same-input comparisons, including independent timing flags."""
    from trit_review_23 import ROOT, runs, load, verify, rate
    folder = ROOT/suite
    count = 87 if suite=="wing" else 48
    groups = defaultdict(list)
    hashes, sizes, total = {}, {}, Counter()
    for phase,series,reps in (("mul",3,8), ("pack",2,6)):
        for i in range(1,series+1):
            batch,num,flags = runs(folder,phase,i,count,reps,hashes,sizes)
            total["samples"] += num
            total["flagged"] += flags["flagged"]
            for case,obs in batch.items():
                m,k,n = map(int,case.split("-")[-1].split("x"))
                assert n in (4,6,8) and k in (128,384,1024,4096,65408)
                if suite=="wing":
                    assert m%10==0 and sizes[(m,k,n),"twin"]==sizes[(m,k,n),"short"]
                groups[phase,case].append(obs)
    assert len(hashes)==count
    for ((m,k,n),name),(left,work) in sizes.items():
        if name in ("halves","six","short","over5","over6","over84","twin"):
            g,r = divmod(m,10)
            extra = 2*k if name.startswith("over") and r>=8 else r*k//4
            assert left==2*g*k+extra and work==n*k
    pairs = set()
    for row in load(folder,"paired"):
        ph,case,a,b = key = tuple(row[f] for f in ("phase","case","method","reference"))
        assert key not in pairs
        pairs.add(key)
        verify(row,**rate(groups[ph,case],a,b))
    print(suite,dict(total),"paired",len(pairs))
    return hashes, {tuple(map(int,case.split("-")[-1].split("x"))):g
                    for (phase,case),g in groups.items() if phase=="mul"}


def archives():
    from trit_review_23 import rate, summary, ROOT, load, verify
    from trit_review_24 import against_both
    h1, main = replay("wing")
    h2, end = replay("wingtail")
    shared = set(h1)&set(h2)
    assert len(shared)==6 and all(h1[k]==h2[k] for k in shared)
    print("matched m,k,n,input hash",sorted(shared))

    def contrast(data,a,b,select=lambda m,k,n:True):
        for n in (4,6,8):
            picked = {(m,k):g for (m,k,j),g in data.items() if j==n and select(m,k,j)}
            vals = {z:rate(g,a,b) for z,g in picked.items()}
            print(a,b,n,len(vals),summary(list(vals.values())))
    for a,b in (("halves","six"),("short","halves"),("halves","base4"),
                ("twin","short"),("alias","auto")):
        contrast(main,a,b)
    contrast(main,"halves","base4",lambda m,k,n:m%80==0)
    for n in (4,6,8):
        wins = {(m,k) for (m,k,j),g in main.items()
                if j==n and rate(g,"halves","base4")["result"]=="faster"}
        assert wins == {(20,k) for k in (384,1024,4096,65408)}
    for a,b in (("over5","halves"),("over6","six"),("over84","short")):
        contrast(end,a,b,lambda m,k,n:m%10>=8)
        for n in (4,6,8):
            assert all(rate(g,a,b)["result"]=="held"
                       for (m,k,j),g in end.items() if j==n and m%10<8)
    for suite,data in (("wing",main),("wingtail",end)):
        for a in ("halves","base4") if suite=="wing" else ("over5","over6","over84"):
            wins = []
            saved = {x["case"]:x for x in load(ROOT/suite,"stability")
                     if x["phase"]=="mul" and x["method"]==a and x["reference"]=="best8"}
            for shape,g in data.items():
                z = against_both(g,a,("dense","tile8"))
                row = saved[suite+"-%dx%dx%d"%shape]
                verify(row,series_result=z["result"],raw=z["raw"],series=z["clean"])
                if z["result"]=="faster":
                    wins.append(shape)
            print(suite,a,"joint INT8 wins",sorted(wins))


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--grid",action="store_true")
    cli.add_argument("--peers",action="store_true")
    cli.add_argument("--archives",action="store_true")
    args = cli.parse_args()
    identities()
    predictions(args.grid)
    if args.peers:
        peers()
    if args.archives:
        archives()


if __name__=="__main__":
    main()

