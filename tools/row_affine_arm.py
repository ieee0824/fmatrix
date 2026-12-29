"""Compare linear and translated Walsh tables on exact integer products."""
from array import array
from functools import reduce
from hashlib import sha256
from operator import or_
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_strips_arm import MASKS,binary_frame
import row_mend_arm as mend
import row_peel_arm as peel

ROOT = peel.ROOT.parent/"affine"
NAMES = tuple("direct-or-csr fast4 rot8 peel16 small word4 word8 word-rot batched near offset translated rapid scalar copyrapid stationary".split())
SHAPES = tuple("linear one scattered opposite aligned constant missing limit burst overlap low high heavy".split())
LENGTHS = (1021,4093,12289)
STRESS = (("missing",32749),("limit",32749),("heavy",32749))
COVER = 173


def make_axis(shape,side):
    if shape=="overlap":
        start = 16+8*side
        return [u<<start|(1^((u&(1 if not side else 3)).bit_count()&1))<<32 for u in range(256)]
    rng = Random(6801+side)
    rows = [0]*(256-side*dict(missing=63,limit=15).get(shape,0))
    labels = [1<<i for i in range(8)]
    labels += rng.sample([v for v in range(1,256) if v not in labels],56)
    for j,(label,k) in enumerate(zip(labels,mend.indices(side),strict=True)):
        offset = 0
        if j>=8:
            if shape=="one":
                offset = int(j==8 and not side)
            elif shape=="linear":
                pass
            elif shape in ("low","high"):
                if side:
                    if not (label.bit_count()&1):
                        label ^= 1
                else:
                    label,offset = 0,1
            elif shape=="aligned":
                offset = (label&COVER).bit_count()&1
            elif shape=="constant" and not side:
                label,offset = 0,1
            else:
                offset = 1 if shape=="opposite" else rng.randrange(2)
            if side and not (label&COVER).bit_count()&1:
                offset = 0
        for u in range(len(rows)):
            rows[u] |= (offset^((label&u).bit_count()&1))<<k
        if j>=8:
            n = dict(missing=4,limit=7,heavy=24).get(shape,0)
            for u in rng.sample([v for v in range(1,len(rows)) if v!=COVER],n):
                rows[u] ^= 1<<k
    if shape=="burst":
        for u in (1,2):
            rows[u] = rows[0]^(u<<(16+64*side))
    require(len(rows)==len(set(rows)) and (side==0 or rows[0]&rows[COVER]==0),"generator")
    return rows


def columns(shape,side):
    if shape=="overlap":
        return list(range(16+8*side,24+8*side))+[32]
    return mend.indices(side)


def solve(shape,side,axis):
    # Unlike the implementation, enumerate the labels one column at a
    # time. Alignment here concerns addresses, not byte alignment.
    cols = columns(shape,side)
    n = len(axis)
    positions = [sum(((x>>j)&1)<<i for i,j in enumerate(cols[:8])) for x in axis]
    require(positions==list(range(n)),"systematic observations")
    need = (n-127)//2
    basis = []
    for bit in range(8):
        diffs = [axis[u]^axis[u^(1<<bit)] for u in range(n) if u&(1<<bit)]
        basis.append(sum(1<<j for j in cols if sum((v>>j)&1 for v in diffs)>=need))
    lin = [0]
    for w in basis:
        lin += [v^w for v in lin]
    require(len(set(lin))==256,"rank")
    # All columns are observed with fewer than a quarter of their
    # bits changed after fixing the label. Check sample independence.
    errors = [sum(((v^lin[u])>>j)&1 for u,v in enumerate(axis)) for j in cols]
    beta = sum(1<<j for j,e in zip(cols,errors,strict=True) if 2*e>n)
    s = (n-129)//2
    require(max(min(e,n-e) for e in errors)<=s+s//8,"vote margin")
    cap = s+(len(cols)-8)*(s//8)

    def fit(shift):
        candidate = [v^shift for v in lin]
        distinct = set()
        pos = neg = 0
        for u,x in enumerate(axis):
            costs = [(v^x).bit_count() for v in candidate]
            best = min(costs)
            k = u if costs[u]==best else costs.index(best)
            y = candidate[k]
            distinct.add(k)
            pos += (x&~y).bit_count()
            neg += (y&~x).bit_count()
        support = reduce(or_,candidate)
        part = (support.bit_count(),pos,neg,n-len(distinct)) if pos+neg<=cap else None
        opts = []
        for u,x in enumerate(candidate):
            z = x.bit_count()
            f = support.bit_count()-z
            opts.append((min(z,f),u,int(f<z)))
        return part,opts[0],min(opts),pos+neg
    old,_,_,base_cost = fit(0)
    new,a,b,cost = fit(beta)
    return old,new,a,b,base_cost,cost


def fixture(name,shape,m,axes):
    rng = Random(6800600+m)
    if shape=="overlap":
        core = [(u,v) for u in range(256) for v in (1,254)]
        core += [(1,v) for v in range(256) if v not in (1,254)]
        require(len(core)==766,"overlap witness")
        pairs = core+rng.choices(core,k=m-len(core))
    else:
        core = [(u,v) for u in range(256) for v in (0,COVER)]
        core += [(0,v) for v in range(len(axes[1])) if v not in (0,COVER)]
        if shape in ("low","high"):
            core.append((255,255))
        cursor = set(core)
        while len(core)<m:
            p = rng.randrange(256),rng.randrange(len(axes[1]))
            if p not in cursor:
                core.append(p)
                cursor.add(p)
        pairs = core
    rng.shuffle(pairs)
    require(all(axes[0][u]&axes[1][v]==0 for u,v in pairs),"overlap in used terms")
    words = [axes[0][u]|axes[1][v] for u,v in pairs]
    data = bytearray()
    for x in words:
        data.extend(b"".join(MASKS[v] for v in x.to_bytes(16,"little")))
    if shape in ("low","high"):
        b = array("b",[-128 if shape=="low" else 127]*512)
        require((1<<128)-1 in words,"full-width endpoint")
    else:
        b = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    frame = bytes(binary_frame(m,data,b))
    path = FIXTURES/(name+".pmm1")
    if not path.exists():
        path.write_bytes(frame)
    require(path.read_bytes()==frame,"changed input")
    deg = [v.bit_count() for v in words]
    r = dict(case=name,shape=shape,order="sample",m=m,k=128,degree=0,nnz=sum(deg),
             minimum=min(deg),maximum=max(deg),inputs=sha256(frame[64:64+m*128+512]).hexdigest(),
             answer=sha256(frame[64+m*128+512:64+m*144+512]).hexdigest())
    require(peel.sf.raw_words(r,frame)==words,"frame")
    return r,words

def describe(shape):
    axes = [make_axis(shape,j) for j in range(2)]
    masks = [reduce(or_,a) for a in axes]
    sizes = [len(a) for a in axes]
    cores = masks.copy()
    if shape=="overlap":
        cores[0] ^= 1<<32
    info = [solve(shape,j,a) for j,a in enumerate(axes)]
    old,new = [[x[j] for x in info] for j in range(2)]
    require((None not in new)==(shape!="heavy"),"affine admission")
    return axes,cores,masks,sizes,info,old,new


def verify_assignment(words,axes,cores,masks,sizes):
    require(peel.partition(words,"peel16")== (cores,masks,sizes),"partition")
    rows = set(words)
    for t,core in zip(axes,cores,strict=True):
        items = {}
        for x in rows:
            v = x&core
            items[v] = items.get(v,x)&x
        require(set(t)==set(items.values()),"prototype assignment")
        rows = {x^items[x&core] for x in rows}
    require(rows=={0},"covered")


def cases(smoke):
    for s in SHAPES:
        for m in LENGTHS:
            if not smoke or m==LENGTHS[0]:
                yield s,m
    if not smoke:
        yield from STRESS


def main(args):
    jobs,plans = {},[]
    prior = {}
    if args.offline or args.saved:
        prior = {r["case"]:r for r in read(ROOT/"cases.csv")}
        require(len(prior)==len(SHAPES)*len(LENGTHS)+len(STRESS),"case count")
    shapes = {s:describe(s) for s in SHAPES}
    for shape,m in cases(args.smoke):
        name = f"affine-{shape}-{m}"
        axes,cores,masks,sizes,info,old,new = shapes[shape]
        if name in prior:
            r = prior[name]
            require(int(r["m"])==m and int(r["k"])==128 and r["shape"]==shape,"shape")
            words = None
            if args.saved:
                words = peel.sf.raw_words(r,(FIXTURES/(name+".pmm1")).read_bytes())
        else:
            r,words = fixture(name,shape,m,axes)
        if words is not None:
            verify_assignment(words,axes,cores,masks,sizes)
        plan,ordinary = peel.schedule(r,"peel16",cores,masks,sizes)
        work = {"peel16":ordinary}
        for method in NAMES[4:]:
            if method in ("small","batched"):
                work[method] = dict(ordinary,method=method)
            elif method.startswith("word"):
                width = 4 if method=="word4" else 8
                groups = 128//width
                slots = groups*(1<<width)
                work[method] = dict(case=name,method=method,groups=groups,keys=slots,words=slots,
                                    pitch=1<<width,left_B=16*m,work_B=8*slots,
                                    work_read_B=8*(slots+groups*(m-1)),work_write_B=8*slots)
            else:
                parts = old if method=="near" else new
                w = mend.schedule(r,method,parts,ordinary)
                plan[method] = int(None not in parts)
                if None not in parts and method!="near":
                    w["left_B"] += 2
                    if method=="scalar":
                        # The ordinary shift-and-add transform is followed
                        # by a separate signed offset pass on nonzero flags.
                        extra = 8*256*sum(bool(q[3][0] or q[3][2]) for q in info)
                        w["work_read_B"] += extra
                        w["work_write_B"] += extra
                work[method] = w
        for j,key in enumerate(("basic","move"),2):
            for k,part in enumerate(("neg","shift","plus")):
                plan[key+"_"+part] = " ".join(str(q[j][k]) for q in info)
        for i,key in enumerate(("linear_cost","affine_cost"),4):
            plan[key] = " ".join(str(q[i]) for q in info)
        for i,key in enumerate(("full","positive","negative","copies")):
            plan[key] = " ".join(str(v[i]) for v in new if v is not None)
        plans.append(plan)
        jobs[name] = None,r,work
        print(name,"verified",flush=True)
    peel.run(ROOT,"affine",NAMES,jobs,plans,args)
    if not args.plan and not args.smoke:
        rows = {(r["case"],r["method"]):r for r in read(ROOT/"arm/counts.csv") if r["phase"]=="full"}
        for name in jobs:
            for a,b in (("offset","stationary"),("translated","rapid"),("rapid","copyrapid"),
                        ("small","batched"),("word4","fast4"),("word-rot","rot8")):
                for key in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B"):
                    require(rows[name,a][key]==rows[name,b][key],f"changed reader {name} {key}")


if __name__=="__main__":
    main(peel.options(__doc__,"affine",NAMES))
