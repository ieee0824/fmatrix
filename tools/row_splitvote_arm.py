"""Select independent columns given a possibly incomplete, noisy dictionary."""
from array import array
from collections import Counter
from functools import reduce
from operator import or_
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
import row_mend_arm as mend
import row_pairvote_arm as pair
import row_peel_arm as peel

ROOT = mend.ROOT.parent/"splitvote"
NAMES = tuple("direct-or-csr fast4 rot8 peel16 packed small word4 word8 word-rot vote73 learn window near copynear".split())
SHAPES = tuple("clean all4 repeat scramble missing plus minus mixed uneven burst heavy".split())
LENGTHS = (1021,4093,12289)
STRESS = (("missing",32749),("mixed",32749),("heavy",32749))


def make_axis(side,shape):
    if shape in pair.SHAPES:
        return pair.make_axis(side,shape)
    # Among the first eight columns the rank is at most four.
    # Complete the basis later, and use the same underlying columns
    # for all changes. The other axis still reaches 256 prototypes.
    rng = Random(660600+side)
    labels = list(range(1,9))+[16,32,64,128]
    labels += rng.sample([v for v in range(1,256) if v not in labels],64-len(labels))
    lost = dict(missing=63,plus=15,minus=15,mixed=15).get(shape,0)*side
    keep = [0]+sorted(rng.sample(range(1,256),255-lost))
    rows = [0]*len(keep)
    for j,(b,k) in enumerate(zip(labels,mend.indices(side),strict=True)):
        col = [(b&u).bit_count()&1 for u in keep]
        e = dict(repeat=0,scramble=4,missing=4,plus=7,minus=7,mixed=7,
                 uneven=56 if j==0 else 1)[shape]
        allowed = [i for i,x in enumerate(col) if i and
                   not (shape=="plus" and x or shape=="minus" and not x)]
        for i in rng.sample(allowed,e):
            col[i]^=1
        for i,x in enumerate(col):
            rows[i]|=x<<k
    require(len(set(rows))==len(rows) and rows[0]==0,"address collision in generator")
    return rows


def fixture(name,m,shape,axes):
    if len(axes[1])==256:
        return mend.fixture(name,m,shape,axes)
    rng = Random(202612290066+m)
    b = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    high = len(axes[1])-1
    pairs = [(x,0) for x in range(256)] + [(0,y) for y in range(1,high+1)]
    pairs += [(1+i//high,1+i%high) for i in rng.sample(range(255*high),m-len(pairs))]
    rng.shuffle(pairs)
    return mend.grid.assemble(name,shape,"sample",m,axes,pairs,b)


def repeated_vote(terms,side):
    cols = mend.indices(side)
    addr = {tuple(x>>j&1 for j in cols[:8]) for x in terms}
    if len(addr)<146:
        return None
    require(len(addr)==len(terms)==256,"baseline needs explicit representative order")
    return pair.vote(terms,side,73)[0]


def learn(terms,side):
    # Scalar rank tests by minimum counts, including each of the
    # 8 x 64 membership tests. This does not compute bin masks.
    m = len(terms)
    need = (m-127)//2
    cols = mend.indices(side)
    def separate(test,base):
        hits = Counter((x&base,(x>>test)&1) for x in terms)
        return sum(min(v,hits[a,1]) for (a,b),v in hits.items() if b==0)>=need
    selected = []
    mask = 0
    for j in cols:
        if separate(j,mask):
            selected.append(j)
            mask |= 1<<j
            if len(selected)==8:
                break
    require(len(selected)==8,"failed rank condition")
    # The optimized Go code saturates votes at one per address
    # bin. Verify the result against full cancellation whenever
    # the theorem applies. Use saturation for the negative control.
    def coefficient(j,i):
        base = mask^(1<<i)
        a = {x&base for x in terms if (x>>j)&1}
        b = {x&base for x in terms if not (x>>j)&1}
        l = len(a&b)>=need
        return l,separate(j,base)
    labels = [0]*64
    disagreed = False
    for k,j in enumerate(cols):
        for l,i in enumerate(selected):
            v,w = coefficient(j,i)
            disagreed |= v!=w
            labels[k] |= v<<l
    code = [sum((((label&u).bit_count()&1)<<j) for j,label in zip(cols,labels,strict=True))
            for u in range(256)]
    require(len(set(code))==256,"fitted word rank")
    d = min(x.bit_count() for x in code[1:])
    chosen = set()
    tested = single = plus = minus = 0
    for x in terms:
        guess = sum(((x>>j)&1)<<i for i,j in enumerate(selected))
        dist = [(y^x).bit_count() for y in code]
        cost = min(dist)
        key = guess if cost==dist[guess] else dist.index(cost)
        tested += 2*dist[guess]>d
        single += 2*dist[guess]>d and 2*cost<d and (guess^key).bit_count()==1
        y = code[key]
        chosen.add(key)
        plus += (x&~y).bit_count()
        minus += (y&~x).bit_count()
    cap = (m-129)//2
    cap += (64-8)*(cap//8)
    p = (sum(b!=0 for b in labels),plus,minus,m-len(chosen)) if plus+minus<=cap else None
    return p,d,selected[-1],tested,single,plus+minus,cap,disagreed

def describe(shape):
    axes = [make_axis(j,shape) for j in range(2)]
    masks = [sum(1<<i for i in mend.indices(j)) for j in range(2)]
    sizes = [len(a) for a in axes]
    require([reduce(or_,a) for a in axes]==masks,"column coverage")
    old = [mend.exhaustive(axes[0],True),None]
    if old[0] is not None:
        require(sizes==[256,256],"old plan requires both dictionaries")
        old[1] = mend.exhaustive(axes[1],True)
    info = [learn(a,j) for j,a in enumerate(axes)]
    trained = [q[0] for q in info]
    every = [repeated_vote(a,j) for j,a in enumerate(axes)]
    parts = dict(packed=old,vote73=every)
    parts.update({n:trained for n in NAMES[10:]})
    require((None not in old)==(shape in ("clean","repeat","burst")),"column admission")
    require((None not in every)==(shape in ("clean","all4","burst")),"fixed admission")
    require(all((p is None)==(shape=="heavy") for p in trained),"recovery")
    expected = dict(clean=0,all4=256,repeat=0,scramble=256,missing=256,
                    plus=448,minus=448,mixed=448,uneven=119,burst=2)
    if shape in expected:
        # Brute-force minimum on observed words. True addresses are
        # not used to fit or select the columns.
        require(all(q[5]<=expected[shape] for q in info),"residual above generator")
        if shape!="burst":
            require(not any(q[-1] for q in info),"split recovery disagrees")
    return axes,masks,sizes,parts,info


def check_axes(words,axes,masks,sizes):
    require(peel.partition(words,"peel16")== (masks,masks,sizes),"partition")
    residuals = set(words)
    for truth,mask in zip(axes,masks,strict=True):
        part = {}
        for x in residuals:
            v = x&mask
            part[v] = part.get(v,x)&x
        require(set(part.values())==set(truth),"original dictionary")
        residuals = {x^part[x&mask] for x in residuals}
    require(residuals=={0},"uncovered row")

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
        name = f"splitvote-{shape}-{m}"
        axes,masks,sizes,parts,info = shapes[shape]
        if name in prior:
            r = prior[name]
            require(int(r["m"])==m and int(r["k"])==128 and r["shape"]==shape and
                    r["order"]=="sample","shape")
            words = None
            if args.saved:
                words = mend.grid.sf.raw_words(r,(FIXTURES/(name+".pmm1")).read_bytes())
        else:
            r,words = fixture(name,m,shape,axes)
        if words is not None:
            check_axes(words,axes,masks,sizes)
        plan,ordinary = peel.schedule(r,"peel16",masks,masks,sizes)
        work = {"peel16":ordinary}
        for method in NAMES[4:]:
            if method=="small":
                work[method] = dict(ordinary,method=method)
            elif method.startswith("word"):
                width = 4 if method=="word4" else 8
                groups = 128//width
                slots = groups*(1<<width)
                work[method] = dict(case=name,method=method,groups=groups,keys=slots,words=slots,
                                    pitch=1<<width,left_B=16*m,work_B=8*slots,
                                    work_read_B=8*(slots+groups*(m-1)),work_write_B=8*slots)
            else:
                work[method] = mend.schedule(r,method,parts[method],ordinary)
                plan[method] = int(None not in parts[method])
        for i,k in enumerate(("distance","last","search","onebit","residual","budget"),1):
            plan[k] = " ".join(str(q[i]) for q in info)
        for i,key in enumerate(("full","positive","negative","copies")):
            plan[key] = " ".join(str(z[i]) for z in parts["near"] if z is not None)
        plans.append(plan)
        jobs[name] = None,r,work
        print(name,"verified",flush=True)
    peel.run(ROOT,"splitvote",NAMES,jobs,plans,args)
    if not args.plan and not args.smoke:
        rows = {(r["case"],r["method"]):r for r in read(ROOT/"arm/counts.csv") if r["phase"]=="full"}
        for name in jobs:
            for a,b in (("near","copynear"),("learn","window"),("near","window"),("word4","fast4"),("word-rot","rot8")):
                for field in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B"):
                    require(rows[name,a][field]==rows[name,b][field],f"reader changed {name} {field}")


if __name__=="__main__":
    main(peel.options(__doc__,"splitvote",NAMES))
