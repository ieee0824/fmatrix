"""Measure exact signed corrections when approximate binary columns share a span."""
from array import array
from functools import reduce
from operator import or_
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
import row_grid_arm as grid
import row_peel_arm as peel
import row_found_arm as found

ROOT = grid.ROOT.parent/"mend"
NAMES = ("direct-or-csr","fast4","rot8","peel16","found","scalar","mend","copymend")
SHAPES = ("clean","add","remove","both","two","three","early")
LENGTHS = (1021,4093,12289)
STRESS = (("two",32749),("three",32749))
START = 16
K = 128


def indices(side):
    return [(START+side*64+j)%K for j in range(64)]


def make_axis(side,shape):
    # All variants share the same clean labels; the decoder receives only
    # the matrix. The first eight clean bits are a bijection onto 0..255.
    rng = Random(710063+side)
    labels = [1<<j for j in range(8)]
    labels += rng.sample([x for x in range(1,256) if x not in labels],56)
    words = [0]*256
    for j,(k,t) in enumerate(zip(indices(side),labels,strict=True)):
        column = [(t&x).bit_count()%2 for x in range(256)]
        if shape=="early" and j==0:
            # Exchange two pairs of complete row addresses. Cardinality
            # and the two factor dictionaries are unchanged, but a greedy
            # basis can be forced to miss later columns by four bits.
            errors = [2,3,4,5]
        elif j<8 or shape in ("clean","early"):
            errors = []
        else:
            changes = {"add":[0],"remove":[1],"both":[0,1],
                       "two":[j%2,j%2],"three":[0,1,j%2]}[shape]
            errors = []
            for bit in changes:
                options = [x for x in range(1,256) if column[x]==bit and x not in errors]
                errors.append(rng.choice(options))
        for x in errors:
            column[x] ^= 1
        for x,v in enumerate(column):
            words[x] |= v<<k
    require(len(set(words))==256 and words[0]==0,"axis labels")
    return words


def cases(smoke):
    for shape in SHAPES:
        for m in LENGTHS:
            if not smoke or m==LENGTHS[0]:
                yield shape,m
    if not smoke:
        yield from STRESS


def fixture(name,m,shape,axes):
    # Keep the same row coordinates and right input at equal M. Force
    # both axes to appear completely, then sample distinct interior rows.
    rng = Random(202612290063+m)
    b = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    pair = [(0,x) for x in range(256)] + [(x,0) for x in range(1,256)]
    pair += [(1+i//255,1+i%255) for i in rng.sample(range(255*255),m-511)]
    rng.shuffle(pair)
    return grid.assemble(name,shape,"sample",m,axes,pair,b)


def exhaustive(terms,repair):
    # No pivot rows or bit labels. Enumerate the entire span at each
    # insertion. Every accepted match in these fixtures must be unique.
    cols = [sum(((w>>j)&1)<<i for i,w in enumerate(terms)) for j in range(K)]
    order = indices(0)+indices(1) if repair else range(K)
    span = {0}
    full = pos = neg = 0
    clean = []
    for j in order:
        x = cols[j]
        matches = [a for a in span if (x^a).bit_count()<=2] if repair else (
            [0] if x.bit_count()<=2 else [x] if x in span else [])
        require(len(matches)<=1,"ambiguous fit")
        if matches:
            v = matches[0]
            pos += (x&~v).bit_count()
            neg += (v&~x).bit_count()
        elif len(span)==256:
            return None
        else:
            span |= {a^x for a in span}
            v = x
        full += int(v!=0)
        clean.append(v)
    require(len(span)==256 and len({tuple(x>>j&1 for x in clean) for j in range(256)})==256,
            "expected distinct full-rank slots")
    return full,pos,neg

def schedule(r,name,parts,ordinary):
    if any(t is None for t in parts):
        return dict(ordinary,method=name)
    m = int(r["m"])
    events = sum(sum(t) for t in parts)
    # Two full rank-eight transforms, each including the DC read.
    traffic = 2*256*9
    header = 10 if name=="found" else 14
    return dict(case=r["case"],method=name,groups=2,keys=512,words=512,pitch=256,
                left_B=2*m+header+2*events,work_B=4096,
                work_read_B=8*(2*m+traffic+2+events),
                work_write_B=8*(512+traffic+events))


def describe(shape):
    axes = [make_axis(j,shape) for j in range(2)]
    masks = [sum(1<<i for i in indices(j)) for j in range(2)]
    require(masks[0]^masks[1]==grid.LIMIT and
            [reduce(or_,a) for a in axes]==masks,"column coverage")
    methods = [[exhaustive(g,repair) for g in axes] for repair in (False,True)]
    for parts,ok in zip(methods,(shape=="clean",shape not in ("early","three")),strict=True):
        require(all((p is not None)==ok for p in parts),"acceptance "+shape)
    if methods[1][0] is not None:
        costs = {"clean":(0,0),"add":(56,0),"remove":(0,56),"both":(56,56),"two":(56,56)}
        require(methods[1]==[(64,*costs[shape])]*2,"event counts")
    return axes,masks,methods


def main(args):
    jobs,plans = {},[]
    prior = {}
    if args.offline or args.saved:
        prior = {r["case"]:r for r in read(ROOT/"cases.csv")}
        require(len(prior)==len(SHAPES)*len(LENGTHS)+len(STRESS),"fixture count")
    shapes = {s:describe(s) for s in SHAPES}
    for shape,m in cases(args.smoke):
        name = f"mend-{shape}-{m}"
        axes,masks,(prev,fix) = shapes[shape]
        if name in prior:
            r = prior[name]
            require(int(r["m"])==m and int(r["k"])==K and r["shape"]==shape and
                    r["order"]=="sample","shape")
            words = None
            if args.saved:
                words = grid.sf.raw_words(r,(FIXTURES/(name+".pmm1")).read_bytes())
        else:
            r,words = fixture(name,m,shape,axes)
        if words is not None:
            require(list(found.infer(words))==[sorted(x) for x in axes],"observed dictionaries")
            require(peel.partition(words,"peel16")== (masks,masks,[256,256]),"grouping")
        plan,ordinary = peel.schedule(r,"peel16",masks,masks,[256,256])
        plan["found"] = int(prev[0] is not None)
        plan["mend"] = int(fix[0] is not None)
        for i,k in enumerate(("full","positive","negative")):
            plan[k] = " ".join(str(p[i]) for p in fix if p is not None)
        plans.append(plan)
        work = {"peel16":ordinary,"found":schedule(r,"found",prev,ordinary)}
        for method in NAMES[5:]:
            work[method] = schedule(r,method,fix,ordinary)
        jobs[name] = None,r,work
        print(name,"verified",flush=True)
    require(len(jobs)==(len(SHAPES) if args.smoke else len(SHAPES)*len(LENGTHS)+len(STRESS)),
            "case count")
    peel.run(ROOT,"mend",NAMES,jobs,plans,args)


if __name__=="__main__":
    main(peel.options(__doc__,"mend",NAMES))
