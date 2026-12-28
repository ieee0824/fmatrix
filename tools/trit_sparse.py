"""Ternary sparse lists and bounded backward output references. Static costs only."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from dataclasses import dataclass
from itertools import product
from random import Random
from struct import pack, unpack_from
from trit_pilot import cases, make, require


def signed_ids(row):
    """ID 2*j for +B[j], 2*j+1 for -B[j]. A difference of two gets two IDs."""
    return bytes(2*j+int(x<0) for j,x in enumerate(row) for _ in range(abs(x)))


def bits(row):
    return (sum(1<<j for j,x in enumerate(row) if x>0),
            sum(1<<j for j,x in enumerate(row) if x<0))


def body(t,full=True):
    q,r=divmod(t,4)
    return (17 if full else 19)*q+5*r


def references(rows,lookback=256,full=True):
    """Yield (parent,difference) per row. -1 denotes the direct row.

    Earlier outputs are always available. The nearest L1 parent can
    be found using only two XORs and two bit counts per neighbor.
    Prefer the nearest earlier row on ties; retain a literal on cost ties.
    """
    require(1<=lookback<=256,"reference window")
    history=[None]*lookback
    cap=123 if full else 126
    for i,row in enumerate(rows):
        a,b=bits(row)
        t=(a|b).bit_count()
        best=min(t,cap+1)
        parent=-1
        if body(t,full)>6:
            for p in range(i-1,max(-1,i-lookback-1),-1):
                x,y=history[p%lookback]
                d=(a^x).bit_count()+(b^y).bit_count()
                if d<best:
                    best,parent=d,p
                    if not d:
                        break
        history[i%lookback]=a,b
        if parent<0 or body(best,full)+6>=body(t,full):
            yield -1,row
        else:
            yield parent,tuple(x-y for x,y in zip(row,rows[parent],strict=True))


@dataclass(frozen=True)
class Method:
    name: str
    form: str
    source: str = "direct"
    wide: bool = False
    levels: bool = False


METHODS = (
    Method("raw","raw"),
    Method("split","split"),
    Method("loop","loop"),
    Method("byte","byte"),
    Method("half","half"),
    Method("prev","half","prev"),
    Method("raw-ref","raw","ref"),
    Method("byte-ref","byte","ref"),
    Method("half-ref","half","ref"),
    Method("wide-ref","half","ref",True),
    Method("levels","half","ref",levels=True),
    Method("raw-levels","raw","ref",levels=True),
    Method("mag-ref","mag","ref"),
)

BY_NAME={v.name:v for v in METHODS}


def nearest(rows,window=256,statistics=None):
    """Best previous index and distance for each row under L1 and Hamming.

    This helper shares a left-only search across all layouts. A production
    encoder for one layout only needs its chosen metric and a ring of masks.
    """
    require(1<=window<=256,"distance")
    history=[None]*window
    chosen=[]
    queries=0
    for i,row in enumerate(rows):
        a,b=bits(row)
        x=y=(a|b).bit_count()
        p=q=-1
        for j in range(i-1,max(-1,i-window-1),-1):
            queries+=1
            u,v=history[j%window]
            plus,minus=a^u,b^v
            l=plus.bit_count()+minus.bit_count()
            h=(plus|minus).bit_count()
            if l<x:
                p,x=j,l
            if h<y:
                q,y=j,h
            if l==0:
                break
        history[i%window]=a,b
        chosen.append((p,x,q,y))
    if statistics is not None:
        statistics["queries"]+=queries
    return chosen


def charge(form,t):
    return body(t,form=="byte") if form in ("byte","loop") else 4*t


def fees(method):
    """Control flow due to parent mode: per-row test and extra per reference."""
    if method.source=="direct":
        return 0,0
    if method.source=="prev":
        return 2,0
    if method.levels:
        return 2,(18 if method.form=="raw" else 14)
    return 2,(8 if method.form=="raw" else 6)


def choose(rows,i,method,near):
    row=rows[i]
    if method.source=="direct" or not i:
        return -1,row
    t=sum(x!=0 for x in row)
    if method.source=="prev":
        p=i-1
        d=sum(abs(x-y) for x,y in zip(row,rows[p],strict=True))
    else:
        j=2 if method.wide or method.levels or method.form=="mag" else 0
        p,d=near[i][j:j+2]
    cap=123 if method.form=="byte" else 126
    if p<0 or d>cap or charge(method.form,d)+fees(method)[1]>=charge(method.form,t):
        return -1,row
    return p,tuple(x-y for x,y in zip(row,rows[p],strict=True))


def encode(rows,method,near):
    """Return only the bytes retained for multiplication, with no padding."""
    lo,hi=bytearray(),bytearray()
    for i in range(len(rows)):
        p,d=choose(rows,i,method,near)
        ref=p>=0
        distance=bytes([i-p-1]) if ref and method.source=="ref" else b""
        if ref and method.levels:
            if method.form=="raw":
                # +2 first, then -2, so after negating the first sum
                # we have the *negative* of the twofold contribution.
                pp,nn,n,q=(bytes(j for j,y in enumerate(d) if y==x) for x in (2,-2,-1,1))
                lo.append(255-len(pp))
                lo.append(128-len(nn))
                lo.extend(pp+nn)
                lo.extend(distance)
                lo.append(128-len(n))
                lo.append(128-len(q))
                lo.extend(n+q)
            else:
                two,unit=([2*j+int(y<0) for j,y in enumerate(d) if abs(y)==x] for x in (2,1))
                hi.append(255-len(two))
                hi.extend(distance)
                hi.append(128-len(unit))
                for a in two+unit:
                    lo.extend(pack("<H",8*a))
        elif method.form=="mag":
            neg,pos=([2*j+abs(x)-1 for j,x in enumerate(d) if sign*x>0] for sign in (-1,1))
            hi.append((255 if ref else 128)-len(neg))
            hi.extend(distance)
            hi.append(128-len(pos))
            for a in neg+pos:
                lo.extend(pack("<H",8*a))
        elif method.form in ("raw","split"):
            signs=(tuple(j for j,x in enumerate(d) if x<0 for _ in range(-x)),
                   tuple(j for j,x in enumerate(d) if x>0 for _ in range(x)))
            minus,plus=signs
            lo.append((255 if ref else 128)-len(minus))
            lo.extend(distance)
            lo.append(128-len(plus))
            if method.form=="raw":
                lo.extend(minus)
                lo.extend(plus)
            else:
                for j in minus+plus:
                    lo.extend(pack("<H",j*8))
        elif method.form=="half":
            ids=[4*j+2*(abs(x)-1)+int(x<0) for j,x in enumerate(d) if x] if method.wide else signed_ids(d)
            hi.append((255 if ref else 128)-len(ids))
            hi.extend(distance)
            for a in ids:
                lo.extend(pack("<H",8*a))
        else:
            ids=signed_ids(d)
            hi.append((255 if ref else 131)-len(ids) if method.form=="byte" else len(ids))
            hi.extend(distance)
            n=len(ids)&~3
            lo.extend(ids[:n])
            hi.extend(ids[n:])
    return bytes(lo+hi[::-1])


def lanes(row):
    """Natural int32 order <-> the two even and the two odd lanes."""
    return row[0],row[2],row[1],row[3]


def table_of(b,method):
    if method.form=="raw":
        return ()
    coeff=(1,-1,2,-2) if method.wide else {"mag":(1,2),"split":(1,)}.get(method.form,(1,-1))
    data=bytearray()
    for row in b:
        for c in coeff:
            data.extend(pack("<4h",*(c*x for x in lanes(row))))
    return bytes(data)


@dataclass(frozen=True)
class Price:
    left: int
    table: int
    build: int
    entry: int
    control: int
    selectors: int
    positions: int
    store: int
    terms: int
    refs: int
    reread: int

    @property
    def insns(self):
        return self.build+self.entry+self.control+self.selectors+self.positions+self.store


def prices(method,m,k,size,table_size,terms,nrefs,selectors):
    form=method.form
    # Fixed full-width table loop unrolled eight times. Other widths
    # use a scalar loop if not divisible by eight.
    per={"raw":0,"split":4,"byte":6,"loop":6,"mag":6,"half":10 if method.wide else 6}[form]
    builds=(k//8 if k%8==0 else k)
    build=(3+int(form in ("byte","loop","half"))+per*k+2*builds) if per else 0
    entry={"raw":4,"split":3,"byte":6,"loop":6,"mag":4,"half":4}[form]
    ctrl={"raw":10,"split":8,"byte":11,"loop":9,"mag":8,"half":6}[form]
    extra,ref=fees(method)
    saved={"raw":2*m+terms,"split":2*m+2*terms,"byte":m+terms,"loop":m+terms,
           "mag":2*m+2*terms,"half":m+2*terms}[form]
    if method.source=="ref":
        saved+=nrefs
        if method.levels:
            saved+=(2 if form=="raw" else 1)*nrefs
    require(size==saved,"payload size")
    require(table_size==k*{"raw":0,"split":8,"byte":16,"loop":16,"mag":16,
                          "half":32 if method.wide else 16}[form],"table size")
    reread=nrefs*16 if method.source=="ref" else 0
    return Price(size,table_size,build,entry,ctrl*m,selectors,extra*m+ref*nrefs,5*m,terms,nrefs,reread)


def word16(v):
    return ((v+32768)&65535)-32768


def replay(data,b,m,method):
    """Consume the actual byte stream. Read prior outputs as four int32s."""
    form=method.form
    table=table_of(b,method)
    k=len(b)
    lo,hi=0,len(data)
    terms=nrefs=selectors=0
    dst=bytearray()
    previous=None
    for i in range(m):
        if form in ("raw","split"):
            tag=data[lo]
            lo+=1
        else:
            hi-=1
            tag=data[hi]
        ref=tag>(131 if form=="byte" else 128)
        doubled=0
        if ref and method.levels and form=="raw":
            pp=255-tag
            nn=128-data[lo]
            lo+=1
            doubled=pp+nn
            pair=[0]*4
            for phase,n in enumerate((pp,nn)):
                for _ in range(n):
                    item=lanes(b[data[lo]])
                    lo+=1
                    for lane in range(4):
                        pair[lane]+=item[lane]
                if phase==0:
                    pair=[-x for x in pair]
            pair=[word16(2*x) for x in pair]
        if ref:
            require(method.source!="direct","bad reference tag")
            nrefs+=1
            if method.source=="prev":
                require(i>0,"missing previous row")
                acc=list(previous)
            else:
                if form=="raw":
                    distance=data[lo]+1
                    lo+=1
                else:
                    hi-=1
                    distance=data[hi]+1
                require(distance<=i,"forward edge")
                acc=list(lanes(unpack_from("<4i",dst,16*(i-distance))))
        else:
            acc=[0]*4
        if form in ("raw","split","mag"):
            n=(255 if ref else 128)-tag
            if ref and method.levels:
                n=128-data[lo]
                lo+=1
            if form=="mag":
                hi-=1
                p=128-data[hi]
            else:
                p=128-data[lo]
                lo+=1
            if form=="raw" and ref:
                acc=[word16(pair[j]-x) for j,x in enumerate(acc)] if method.levels else [-x for x in acc]
            require(0<=n<=128 and 0<=p<=128,"sign counts")
            t=n+p
            for sign,count in ((-1,n),(1,p)):
                for _ in range(count):
                    if form=="raw":
                        item=lanes(b[data[lo]])
                        lo+=1
                    else:
                        off=unpack_from("<H",data,lo)[0]
                        lo+=2
                        require(not off%8,"table offset")
                        item=unpack_from("<4h",table,off)
                    scale=1 if form=="raw" else sign
                    for lane in range(4):
                        acc[lane]=word16(acc[lane]+scale*item[lane])
                if form=="raw" and sign<0:
                    acc=[word16(-x) for x in acc]
        else:
            if form=="half":
                t=(255 if ref else 128)-tag
                if ref and method.levels:
                    doubled=t
                    pair=[0]*4
                    for _ in range(doubled):
                        off=unpack_from("<H",data,lo)[0]
                        lo+=2
                        require(not off%8,"twofold offset")
                        item=unpack_from("<4h",table,off)
                        for lane in range(4):
                            pair[lane]+=item[lane]
                    acc=[word16(x+2*pair[j]) for j,x in enumerate(acc)]
                    hi-=1
                    t=128-data[hi]
            elif form=="byte":
                t=(255 if ref else 131)-tag
            else:
                t=tag
            for j in range(t):
                if form=="half":
                    off=unpack_from("<H",data,lo)[0]
                    lo+=2
                    require(not off%8,"table offset")
                elif j<(t&~3):
                    off=8*data[lo]
                    lo+=1
                else:
                    hi-=1
                    off=8*data[hi]
                item=unpack_from("<4h",table,off)
                for lane in range(4):
                    acc[lane]=word16(acc[lane]+item[lane])
        t+=doubled
        require(0<=t<=128 and lo<=hi,"row length")
        terms+=t
        selectors+=charge(form,t)
        previous=tuple(acc)
        dst.extend(pack("<4i",*lanes(acc)))
    require(lo==hi,"end of stream")
    cost=prices(method,m,k,len(data),len(table),terms,nrefs,selectors)
    return bytes(dst),cost


def measure(c,method,near=None):
    if method.source=="ref" and near is None:
        near=nearest(c.rows)
    payload=encode(c.rows,method,near)
    dst,cost=replay(payload,c.b,c.m,method)
    expected=b"".join(pack("<4i",*v) for v in c.expected)
    require(dst==expected,f"{c.name} {method.name}: output")
    return cost


def select(rows,near,budget):
    """Left-only scoring for the three halfword candidates. No B or timings."""
    require(budget in (2048,4096),"table budget")
    m,k=len(rows),len(rows[0])
    direct=l1=hamming=refs1=refs2=0
    for row,(p,x,q,y) in zip(rows,near,strict=True):
        t=sum(bool(v) for v in row)
        direct+=t
        l1+=x if p>=0 and t-x>=2 else t
        hamming+=y if q>=0 and t-y>=2 else t
        refs1+=p>=0 and t-x>=2
        refs2+=q>=0 and t-y>=2
    last="mag-ref" if budget==2048 else "wide-ref"
    options={}
    for name,terms,refs in (("half",direct,0),("half-ref",l1,refs1),(last,hamming,refs2)):
        size=(2 if name=="mag-ref" else 1)*m+refs+2*terms
        table=k*(32 if name=="wide-ref" else 16)
        options[name]=prices(BY_NAME[name],m,k,size,table,terms,refs,4*terms)
    picked=min(options,key=lambda name:(options[name].insns,options[name].left))
    return picked,options[picked]


def checks():
    panels=[]
    for k in (1,2,3,4,7,8,16,31,32,64,126,127,128):
        rows=[(0,)*k,(1,)*k,(1,)*k,(-1,)*k,(-1,)*k,
              tuple(1 if i%2 else -1 for i in range(k))]
        rows.extend(tuple(1 if j<t else 0 for j in range(k)) for t in range(k+1))
        panels.append(make(f"edge{k}","check",rows,33+k))
    # A useful row exactly 256 places back, with two sign reversals.
    a=(1,)*128
    b=(-1,-1)+a[2:]
    panels.append(make("window","check",[a]+[(0,)*128]*255+[b],19))
    for c in panels:
        near=nearest(c.rows)
        scores={}
        for method in METHODS:
            price=measure(c,method,near)
            scores[method.name]=price
            if method.source=="ref":
                require(price.reread==16*price.refs,"output traffic")
            else:
                require(not price.reread,"no reread")
        for budget in (2048,4096):
            key,v=select(c.rows,near,budget)
            require(scores[key]==v,"left-only forecast")
        for i,(p,d) in enumerate(references(c.rows)):
            j,v=choose(c.rows,i,BY_NAME["byte-ref"],near)
            require((j,v)==(p,d),"public selector")
    list_price=measure(panels[-1],BY_NAME["half-ref"])
    wide_price=measure(panels[-1],BY_NAME["wide-ref"])
    require(list_price.terms==132 and wide_price.terms==130 and
            list_price.refs==wide_price.refs==1,"two sign reversals")
    for n in (1,2,3,4,127,128,129,257):
        c=make(str(n),"check",[(1,)*128]*n,17)
        for method in METHODS:
            measure(c,method,nearest(c.rows,1))
    # Exhaustive comparison with literal element-by-element distances,
    # both when signs reverse and when coefficients disappear.
    rows=tuple(product((-1,0,1),repeat=3))
    for a,b in product(rows,repeat=2):
        u,v=bits(a)
        r,s=bits(b)
        x,y=u^r,v^s
        require(x.bit_count()+y.bit_count()==sum(abs(i-j) for i,j in zip(a,b)), "L1")
        require((x|y).bit_count()==sum(i!=j for i,j in zip(a,b)), "Hamming")
    print("checked all methods: k=1..128 boundaries, signed extrema, repeats, 256-row window")


def report(verbose=False):
    summary=defaultdict(Counter)
    wins=defaultdict(Counter)
    picks=defaultdict(Counter)
    total=0
    for c in cases():
        total+=1
        near=nearest(c.rows)
        prices_by_name={v.name:measure(c,v,near) for v in METHODS}
        for budget in (2048,4096):
            key,v=select(c.rows,near,budget)
            require(v==prices_by_name[key],"static selector")
            name=f"pick{budget//1024}"
            prices_by_name[name]=v
            picks[name][key]+=1
        if verbose:
            print(c.name,*(f"{k}={v.insns}/{v.left}/{v.refs}" for k,v in prices_by_name.items()))
        for group in (c.band,"all"):
            for name,v in prices_by_name.items():
                summary[group,name].update(vars(v))
                summary[group,name].update(cases=1,m=c.m,insns=v.insns)
                direct=prices_by_name["half"]
                small=prices_by_name["byte"]
                wins[group,name].update(faster=v.insns<direct.insns,
                                        smaller=v.left<small.left,
                                        both=v.insns<direct.insns and v.left<small.left)
    require(total==26 and summary["all","half"]["m"]==34738,"pilot roster")
    print("band method m left build entry control selectors positions store insns terms refs reread faster smaller both")
    for band in ("difference","light","middle","uniform","sign","group","echo","all"):
        for name in (*BY_NAME,"pick2","pick4"):
            key=band,name
            s=summary[key]
            print(*key,*(s[x] for x in ("m","left","build","entry","control","selectors",
                                      "positions","store","insns","terms","refs","reread")),
                  *(wins[key][x] for x in ("faster","smaller","both")))
    for name,chosen in picks.items():
        print(name,dict(chosen))
    return summary,wins


def windows():
    """Sensitivity of the same fixed selector to history size and row order."""
    counts=defaultdict(Counter)
    for c in cases():
        for order in ("original","shuffled"):
            rows=list(c.rows)
            if order=="shuffled":
                Random(403+c.m).shuffle(rows)
            for w in (1,16,256):
                q=Counter()
                near=nearest(rows,w,q)
                for budget in (2048,4096):
                    _,v=select(rows,near,budget)
                    for category in (c.band,"all"):
                        counts[order,category,w,budget].update(queries=q["queries"],positions=v.refs,
                                                              left=v.left,insns=v.insns)
    for key,c in sorted(counts.items()):
        print(*key,dict(c))


if __name__=="__main__":
    parser=ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    parser.add_argument("--fixtures",action="store_true")
    parser.add_argument("--verbose",action="store_true")
    parser.add_argument("--windows",action="store_true")
    args=parser.parse_args()
    if args.check:
        checks()
    if args.fixtures:
        report(args.verbose)
    if args.windows:
        windows()
    if not (args.fixtures or args.check or args.windows):
        parser.error("provide --check, --fixtures or --windows")
