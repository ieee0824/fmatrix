"""Run the frozen-dictionary transfer checks in EXTEND_REVIEW.md (no timings)."""
from argparse import ArgumentParser
from collections import Counter
from gzip import decompress
from hashlib import sha256
from heapq import heappush, heappop
from itertools import product
from pathlib import Path
from random import Random
from statistics import median

import extend_rival as rival

ROOT = Path(__file__).resolve().parents[1]
M = 2048
SEEDS = (0x2718281828459045,0x3141592653589793)
KINDS = ("quarter","sparse","onehot","shared","interval")
STEPS = ("old","base","weight","loose","group")
FULL = (1<<128)-1


def require(x,msg):
    if not x:
        raise ValueError(msg)


def draw(rng,kind):
    if kind in ("quarter","sparse"):
        v = rng.getrandbits(128)&rng.getrandbits(128)
        if kind=="sparse":
            v &= rng.getrandbits(128)&rng.getrandbits(128)
        return v
    if kind in ("onehot","shared"):
        n = 32 if kind=="onehot" else 16
        v = sum(1<<(4*i+rng.getrandbits(2)) for i in range(n))
        return v if n==32 else v|(v<<64)
    if kind=="interval":
        v = ((1<<rng.randrange(4,25))-1)<<rng.randrange(128)
        return (v&FULL)|(v>>128)
    raise ValueError(kind)


def shifted(x):
    hi = x>>64
    return (x&((1<<64)-1)) | (((hi<<4)&((1<<64)-1) | (hi>>60))<<64)


def columns(rows):
    out = [0]*128
    for i,x in enumerate(rows):
        while x:
            j = (x&-x).bit_length()-1
            out[j] |= 1<<i
            x &= x-1
    return out


def sources(include_college):
    for index,seed in enumerate(SEEDS):
        for kind in KINDS:
            rng = Random(seed)
            train = [draw(rng,kind) for _ in range(M)]
            test = [draw(rng,kind) for _ in range(M)]
            yield kind+str(index),"synthetic",train,test
            if kind=="shared":
                changed = list(map(shifted,test))
                require(all(x.bit_count()==32 for x in changed),"row degree")
                yield "shift"+str(index),"shift",train,changed
    if include_college:
        raw = (ROOT/"build/CollegeMsg.txt.gz").read_bytes()
        require(sha256(raw).hexdigest()=="50ae2d98ed3bad9ddb18dbd495a89e5e10cfb8f7e86932827db29fc41b41f9fa",
                "CollegeMsg digest")
        events = [tuple(map(int,line.split())) for line in decompress(raw).splitlines()]
        require(len(events)==59835 and all(x[2]<=y[2] for x,y in zip(events,events[1:])),
                "event order")
        degree = Counter(v for x,y,_ in events[:14*M] for v in (x,y))
        top = sorted(degree,key=lambda i:(-degree[i],i))[:128]
        cols = {v:1<<i for i,v in enumerate(top)}
        rows = []
        for j in range(0,28*M,14):
            value = 0
            for x,y,_ in events[j:j+14]:
                value |= cols.get(x,0)|cols.get(y,0)
            rows.append(value)
        yield "college","college",rows[:M],rows[M:]


def design(rows):
    """Positive pairs using the training rows only, ties ordered by child ID."""
    all_rows = (1<<len(rows))-1
    cols = columns(rows)
    flip = [v.bit_count()*2>len(rows) for v in cols]
    uses = [v^all_rows if f else v for v,f in zip(cols,flip)]
    queue = []

    def offer(j):
        for i in range(j):
            n = (uses[i]&uses[j]).bit_count()
            if n>=11:
                heappush(queue,(-n,i,j))

    for j in range(128):
        offer(j)
    pairs = []
    while queue and len(pairs)<127:
        prev,i,j = heappop(queue)
        both = uses[i]&uses[j]
        n = both.bit_count()
        if n<11:
            continue
        if n!=-prev:
            require(n<-prev,"heap order")
            heappush(queue,(-n,i,j))
            continue
        uses[i] ^= both
        uses[j] ^= both
        uses.append(both)
        pairs.append((i,j))
        offer(len(uses)-1)
    return flip,pairs,uses


def replay(cols,pairs):
    out = list(cols)
    for i,j in pairs:
        require(0<=i<j<len(out),"pair index")
        both = out[i]&out[j]
        out[i] ^= both
        out[j] ^= both
        out.append(both)
    return out


def use_recipe(rows,flip,pairs):
    all_rows = (1<<len(rows))-1
    active = [v^all_rows if f else v for v,f in zip(columns(rows),flip)]
    final = replay(active,pairs)
    undo = final.copy()
    for i,j in reversed(pairs):
        both = undo.pop()
        require(not (undo[i]|undo[j])&both,"duplicate old term")
        undo[i] |= both
        undo[j] |= both
    require(active==undo,"old coefficient")
    return final


def learn(old,m):
    pool = rival.survey(old)
    lens = rival.lengths(old,m)
    bonus = sum(1<<i for i,t in enumerate(lens) if t%3==1)
    plans = {"old":()}
    for key,minimum,flags in (("base",11,None),("weight",11,bonus),("loose",4,None)):
        out,pairs,_ = rival.select(old,pool,minimum,flags)
        require(out==replay(old,pairs),"chosen pairs")
        plans[key] = tuple(pairs)
    return plans


def totals(v,old_count,added):
    """Recalculate the two ARM models and left sizes independently."""
    m = len(v)
    d = old_count-128+added
    t = sum(v)
    w = sum((x+2)//3 for x in v)
    first = (1607+14*d if d else 1586)+10*m-5*v.count(0)
    p = first+4*t+w
    h = first+4*t
    header = 18+2*d
    stored = ((header+3)&~3)+4*w+m-v.count(1)-v.count(2)
    hbytes = header+m+2*t
    for off in range(0,m,256):
        keys = set(v[off:off+256])
        p += 5+sum(17 if x==0 else 13 if x<=2 else 19 for x in keys)
        h += 5+sum(15 if x==0 else 11 for x in keys)
        stored += 1+2*len(keys)
        hbytes += 1+2*len(keys)
    stats = rival.stats(v,old_count,added,{})
    require((p,h,stored,hbytes)==tuple(stats[k] for k in ("P3","half_zero","left","half_left")),
            "model mismatch")
    return stats


def transfer(old,m,plans,short=False):
    lengths = {}
    data = {}
    for name,pairs in plans.items():
        require(all(i<j<len(old) for i,j in pairs),"recursive addition")
        out = replay(old,pairs)
        v = rival.lengths(out,m)
        rival.verify(old,out,pairs,m,v)
        lengths[name] = v
        data[name] = totals(v,len(old),len(pairs))
    pairs = plans["base"]
    out = replay(old,pairs)
    if short:
        data["short"] = rival.repeated_cost(out,m,data["base"],True)
    lo = lengths["base"]
    target,_,_ = rival.targets(lo,lengths["old"],False)
    rival.verify(old,out,pairs,m,target,bytes(y-x for x,y in zip(lo,target)))
    data["group"] = totals(target,len(old),len(pairs))
    require(data["group"]["P3"]<=data["base"]["P3"],"group cost")
    return data,lengths


def upper(before,after):
    """Weight of new length classes under any common permutation."""
    m = len(before)
    old = Counter(before)
    incoming = Counter(y for x,y in zip(before,after) if x!=y)
    return sum((17 if y==0 else 13 if y<=2 else 19)*
               min(k,(m+255)//256-(old[y]+255)//256)
               for y,k in incoming.items())


def compare(tag,band,phase,old,m,plans,short=False):
    data,lens = transfer(old,m,plans,short)
    data["old"]["four"] = old_four(lens["old"],len(old))
    sorted_by_old = sorted(range(m),key=lens["old"].__getitem__)
    for key in ("base","old","weight","loose"):
        v = lens[key]
        d = data[key]
        b = data["base"]
        base = lens["base"]
        require(v.count(0)==base.count(0),"zero count changed")
        delta = 4*(d["T"]-b["T"])+d["W"]-b["W"]+14*(d["d"]-b["d"])
        low,high = delta-upper(v,base),delta+upper(base,v)
        d["lower"],d["upper"] = low,high
        order = bytes(v[i] for i in sorted_by_old)
        d["sorted"] = totals(order,len(old),len(plans[key]))["P3"]
        for metric in ("P3","sorted"):
            require(low<=d[metric]-b[metric]<=high,"permutation certificate")
    return tag,band,phase,data



def development(short=False):
    """Match the ordered byte stream frozen by Go TestExtendAudit."""
    seen = sha256()
    total = 0
    for name,_,m,occ,_,_ in rival.raw_terms():
        plans = learn(occ,m)
        _,_,_,value = compare(name,"development","same",occ,m,plans,short)
        extra = plans["base"]
        seen.update(name.encode()+b"\0"+len(extra).to_bytes(2,"little"))
        seen.update(bytes(x for pair in extra for x in pair))
        seen.update(value["base"]["T"].to_bytes(8,"little"))
        total += 1
        yield name,"development","same",value
    digest = seen.hexdigest()
    require(total==42 and digest=="5f7b4b357cc85f4cf55816a117a4d04410cc2b2fd42faf030dc5c235f37deca9",
            "Go reference order")
    print("development checks",total,digest)


def old_four(v,old_count):
    """The 2 KiB comparison, using the same pre-extension recipe."""
    m = len(v)
    d = old_count-128
    setup = 1607+14*d if d else 1586
    ops = setup+10*m-5*v.count(0)+4*sum(v)+v.count(2)
    ops += sum((t+3)//4 for t in v)
    for start in range(0,m,256):
        lengths = set(v[start:start+256])
        ops += 5+14*len(lengths)+3*(0 in lengths)
    return ops


def intersections():
    """All small seven-cell Venn regions near 10/11 for the QuickSized shortcut."""
    examined = 0
    for x,y,z,xy,xz,yz,xyz in product((0,1,10,11),repeat=7):
        gain = xy+xyz
        if gain<11:
            continue
        fx,fy,fz = gain+x+xz,gain+y+yz,z+xz+yz+xyz
        cx,cy = xz+xyz,yz+xyz
        if fz<11:
            require(max(cx,cy,xyz)<11,"inactive")
        else:
            if not cx or not cy:
                v = 0
            elif fx==gain or cy==fz:
                v = cx
            elif fy==gain or cx==fz:
                v = cy
            else:
                v = xyz
            require((cx-v,cy-v,v)==(xz,yz,xyz),"three-way intersection")
        examined += 1
    print("intersection checks",examined)


def rearrangement():
    """An exact reversal after a single swap, including the original learning."""
    def row(*cols):
        return sum(1<<c for c in cols)
    a = [0]*2048
    for j in range(11):
        a[j] = row(0,1,2+3*j,3+3*j,4+3*j)
    a[11] = a[267] = row(*range(35,40))
    pairs = [tuple(sorted((40+i,40+(i+gap)%88))) for gap,n in ((1,88),(2,39))
             for i in range(n)]
    for j,pair in enumerate(pairs):
        a[512+12*j:524+12*j] = [row(*pair)]*12
    for i,delta in enumerate((-11,8)):
        flips,dictionary,old = design(a)
        plans = learn(old,len(a))
        require(not any(flips) and dictionary==sorted(pairs)
                and plans["base"]==((0,1),),"counterexample dictionary")
        _,_,_,data = compare("swap","check","same",old,len(a),plans)
        original,expanded = data["old"],data["base"]
        require(expanded["P3"]-original["P3"]==delta and
                original["T"]-expanded["T"]==11,"cost reversal")
        print("swap",i,"before/after/group",original["P3"],expanded["P3"],data["group"]["P3"],
              "half delta",expanded["half_zero"]-original["half_zero"])
        a[10],a[256] = a[256],a[10]


def heldout(include_college,refit,short=False):
    for tag,band,train,test in sources(include_college):
        flip,recipe,uses = design(train)
        require(use_recipe(train,flip,recipe)==uses,"training recipe")
        plans = learn(uses,len(train))
        yield compare(tag,band,"train",uses,len(train),plans,short)
        trial = use_recipe(test,flip,recipe)
        yield compare(tag,band,"test",trial,len(test),plans,short)
        if refit:
            for phase,uses in (("renew",trial),("fresh",design(test)[2])):
                yield compare(tag,band,phase,uses,len(test),learn(uses,len(test)),short)


def summarize(rows,detail):
    if detail:
        for key,_,phase,r in rows:
            b = r["base"]
            w = r["weight"]
            print(phase,key,"d",b["d"],"base",b["P3"],
                  "old,weight,loose,group deltas",
                  *(r[j]["P3"]-b["P3"] for j in ("old","weight","loose","group")),
                  "weight range",w["lower"],w["upper"],"sorted",w["sorted"]-b["sorted"])
    for band,phase in sorted({(r[1],r[2]) for r in rows}):
        part = [r for _,kind,p,r in rows if (kind,p)==(band,phase)]
        print(band,phase,len(part),"P4",sum(r["old"]["four"] for r in part),
              "P3(base) beats P4",sum(r["base"]["P3"]<r["old"]["four"] for r in part))
        if "short" in part[0]:
            savings = [r["base"]["P3"]-r["short"]["P3"] for r in part]
            print("short delta",-sum(savings),"less/equal",sum(x>0 for x in savings),
                  sum(x==0 for x in savings),"left",sum(r["short"]["left"] for r in part))
        for k in STEPS:
            ratios = [r["base"]["P3"]/r[k]["P3"] for r in part]
            totals = [sum(r[k][f] for r in part)
                      for f in ("d","T","P3","left","half_zero","half_left")]
            print(k,*totals,"better/tie/1%",sum(z>1 for z in ratios),
                  sum(z==1 for z in ratios),sum(z>=1.01 for z in ratios),
                  "median",round(median(ratios),6))
            if k!="group":
                print(" guaranteed better/worse",sum(r[k]["upper"]<0 for r in part),
                      sum(r[k]["lower"]>0 for r in part),"sorted better",
                      sum(r[k]["sorted"]<r["base"]["sorted"] for r in part))


if __name__=="__main__":
    opts = ArgumentParser(description=__doc__)
    opts.add_argument("--college",action="store_true")
    opts.add_argument("--detail",action="store_true")
    opts.add_argument("--refit",action="store_true",help="diagnostic fit on the evaluation rows")
    opts.add_argument("--development",action="store_true",help="replay 42 existing PMM1 inputs")
    opts.add_argument("--short",action="store_true",help="post-hoc repeated short row diagnostic")
    args = opts.parse_args()
    intersections()
    rearrangement()
    rows = list(heldout(args.college,args.refit,args.short))
    if args.development:
        rows.extend(development(args.short))
    summarize(rows,args.detail)
