"""Two extreme binary grids, both generic factorizations and known controls."""
from array import array
from functools import reduce
from hashlib import sha256
from operator import or_
from random import Random
import sys

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_strips_arm import MASKS,binary_frame
from row_mixed_linear_split import _dot as dot, _labels as labels
import row_peel_arm as peel
import row_suffixes_arm as sf

ROOT = sf.ROOT.parent/"grid"
NAMES = ("direct-or-csr","fast4","rot8","live","long","prefix0","prefix16","peel0",
         "peel16","raw4","known2","walsh2")
FULL = {"general":65516,"parity":32896}
LIMIT = (1<<128)-1
LENGTHS = (1021,4093,12289)


def coordinates(shape):
    """Produce formula-based axes, without parsing any observed row."""
    if shape=="general":
        lab = labels(39,30)
        pairs = [(i,i%17+1) for i in range(1,18)]+[(i,i+2) for i in range(1,8)]
        stars = [(i+9,12+2*i+j) for i in range(3) for j in range(2)]
        links = [(i,i) for i in range(1,5)]+stars+[(i,i) for i in range(5,9)]+[(j,i) for i,j in stars]
        v = [sum(dot(x,a)<<i for i,a in enumerate(lab))+
             sum(int(x in p)<<(30+i) for i,p in enumerate(pairs)) for x in range(256)]
        axes = [[q<<(54*s) | sum(int(e[s]==x)<<(108+i) for i,e in enumerate(links))
                 for x,q in enumerate(v)] for s in (0,1)]
        masks = [((1<<w)-1)<<i for i,w in ((0,54),(54,54),(108,10),(118,10))]
    else:
        require(shape=="parity","unknown construction")
        l = [1<<j for j in range(7)]+[15,51,85]
        r = labels(2,59)
        axes = [[sum(dot(x,a)<<i for i,a in enumerate(l))|((x>>7)*((1<<59)-1)<<69) for x in range(256)],
                [sum(dot(y,a)<<i for i,a in enumerate(r+r,10)) for y in range(256)]]
        masks = [(1<<10)-1,((1<<59)-1)<<10]+[sum(1<<(69+i) for i,v in enumerate(r) if v&1==t) for t in (0,1)]
    require(all(len(a)==len(set(a))==256 and a[0]==0 for a in axes),"axis labels")
    require(reduce(or_,masks)==sum(masks)==LIMIT,"raw partition")
    return axes,masks


def coordinates_used(axes,shape):
    x,y = axes
    pairs = [(u,v) for u,a in enumerate(x) for v,b in enumerate(y) if not a&b]
    require(len(pairs)==FULL[shape] and len({x[u]|y[v] for u,v in pairs})==len(pairs),"distinct grid")
    return pairs


def cases(smoke):
    for shape,full in FULL.items():
        for m in LENGTHS+(full,):
            if smoke and m!=1021:
                continue
            for order in (("sorted","shuffled") if m==full else ("sample",)):
                yield f"grid-{shape}-{order}-{m}",shape,order,m


def materialize(name,shape,order,m,axes):
    pairs = coordinates_used(axes,shape)
    rng = Random(202612281800+100000*int(shape=="parity")+m)
    b = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    if order=="sample":
        common = [(x,y) for x,y in pairs if not x or not y]
        require(len(common)==511,"axes")
        pairs = common+rng.sample([(x,y) for x,y in pairs if x and y],m-511)
    if order!="sorted":
        rng.shuffle(pairs)
    return assemble(name,shape,order,m,axes,pairs,b)


def assemble(name,shape,order,m,axes,pairs,b):
    left,right = axes
    words = [left[x]|right[y] for x,y in pairs]
    require(len(words)==m and reduce(or_,words)==LIMIT and all(set(a)<=set(words) for a in axes),"grid size")
    data = bytearray()
    for w in words:
        data.extend(b"".join(MASKS[v] for v in w.to_bytes(16,"little")))
    frame = bytes(binary_frame(m,data,b))
    path = FIXTURES/(name+".pmm1")
    if not path.exists():
        path.write_bytes(frame)
    require(path.read_bytes()==frame,"changed "+name)
    deg = [x.bit_count() for x in words]
    r = dict(case=name,shape=shape,order=order,m=m,k=128,degree=0,nnz=sum(deg),minimum=min(deg),maximum=max(deg),
             inputs=sha256(frame[64:64+m*128+512]).hexdigest(),
             answer=sha256(frame[64+m*128+512:64+m*144+512]).hexdigest())
    require(sf.raw_words(r,frame)==words,"fixture encoding")
    # Check the direct product AGAIN as a sum of two precomputed axes.
    row = lambda w:tuple(sum(b[4*j+d] for j in sf.ref.bits(w)) for d in range(4))
    x,y = [[row(w) for w in axis] for axis in axes]
    out = array("i",(a+b for u,v in pairs for a,b in zip(x[u],y[v],strict=True)))
    if sys.byteorder!="little":
        out.byteswap()
    require(sha256(out.tobytes()).hexdigest()==r["answer"],"axis product")
    return r,words


def walsh(r):
    # Clear both tables. Each butterfly level reads/writes n vectors.
    # One extra read per DC term. High x uses one 128-vector copy.
    general = r["shape"]=="general"
    stages = 2*256*9 if general else 128*8+128+256*9
    bumps = 2*(2*24+20) if general else 0
    scatter = 60 if general else 69
    m = int(r["m"])
    return dict(case=r["case"],method="walsh2",groups=2,keys=512,words=512,pitch=256,
                left_B=2*m+1,work_B=4096,work_read_B=8*(stages+2+bumps+2*m),
                work_write_B=8*(512+stages+scatter+bumps))


def describe(r,label,widths,sizes):
    require(len(widths)==len(sizes) and 1<=len(sizes)<=16 and all(0<q<=256 for q in sizes)
            and all(0<w<=128 for w in widths),"partitions")
    fee = sum((12*((w+7)//8)+1)*q for w,q in zip(widths,sizes,strict=True))
    p,w = sf.schedule(r,label,widths,sizes,fee)
    return dict(p,cores="",supports=""),w


def plans_for(r,words,axes,masks,saved):
    c = r["case"]
    work,plans = {},[]
    if words is not None:
        live = list(sf.projections(words,list(range(128))))
    for label in NAMES[3:-1]:
        if label in peel.MODES:
            p,w = peel.prepare(r,label,words,saved)
        else:
            if words is None:
                rec = saved[c,label]
                widths,sizes = [list(map(int,rec[k].split())) for k in ("widths","sizes")]
            elif label in ("live","long"):
                widths,sizes,_ = sf.solve(live,1,label=="long")
            elif label=="raw4":
                widths = [mask.bit_count() for mask in masks]
                sizes = [len({mask&v for v in words}) for mask in masks]
            else:
                require(label=="known2","oracle")
                widths = [reduce(or_,a).bit_count() for a in axes]
                sizes = [256,256]
            p,w = describe(r,label,widths,sizes)
        plans.append(p)
        work[label] = w
    require(work["prefix0"]["groups"]==work["live"]["groups"]==work["long"]["groups"],
            "minimal interval count")
    work["walsh2"] = walsh(r)
    require(work["raw4"]["groups"]==4 and work["known2"]["keys"]==512,"known controls")
    if int(r["m"])==FULL[r["shape"]]:
        require(work["live"]["groups"]>=4 and work["peel16"]["groups"]==2,"extremal cases")
    return work,plans


def main(args):
    jobs,plans = {},[]
    saved,inputs = {},{}
    if args.offline or args.saved:
        inputs = {r["case"]:r for r in read(ROOT/"cases.csv")}
        saved = {(p["case"],p["method"]):p for p in read(ROOT/"plans.csv")}
        require(len(inputs)==10 and len(saved)==80,"roster")
    for name,shape,order,m in cases(args.smoke):
        axes,masks = coordinates(shape)
        if name in inputs:
            r = inputs[name]
            require(int(r["m"])==m and r["shape"]==shape and r["order"]==order and int(r["k"])==128,"shape")
            if args.saved:
                sf.raw_words(r,(FIXTURES/(name+".pmm1")).read_bytes())
            words = None
        else:
            r,words = materialize(name,shape,order,m,axes)
        work,ps = plans_for(r,words,axes,masks,saved)
        plans.extend(ps)
        jobs[name] = None,r,work
        print(name,"checked",flush=True)
    require(len(jobs)==(2 if args.smoke else 10),"inputs")
    if not args.smoke:
        for shape,m in FULL.items():
            a,b = [jobs[f"grid-{shape}-{order}-{m}"] for order in ("sorted","shuffled")]
            require(a[1]["inputs"]!=b[1]["inputs"] and a[1]["answer"]!=b[1]["answer"],"distinct row orders")
            require([list(v.values())[1:] for v in a[2].values()]==[list(v.values())[1:] for v in b[2].values()],
                    "layout changed with row order")
    peel.run(ROOT,"grid",NAMES,jobs,plans,args)


if __name__=="__main__":
    main(peel.options(__doc__,"grid",NAMES))
