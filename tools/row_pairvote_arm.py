"""Learn dictionary parities from pairs and audit every residual independently."""
from functools import reduce
from operator import or_
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
import row_mend_arm as mend
import row_peel_arm as peel

ROOT = mend.ROOT.parent/"pairvote"
NAMES = tuple("direct-or-csr fast4 rot8 peel16 packed small word4 word8 word-rot vote1 vote7 vote73 retry copyvote".split())
SHAPES = tuple("clean two early three pilot all2 all4 burst heavy".split())
LENGTHS = (1021,4093,12289)
STRESS = (("all4",32749),("heavy",32749))


def make_axis(side,shape):
    if shape in mend.SHAPES:
        return mend.make_axis(side,shape)
    clean = mend.make_axis(side,"clean")
    rows = clean.copy()
    coords = mend.indices(side)
    rng = Random(710065+side)
    if shape=="burst":
        # Two addresses have almost all their data erased. They share
        # a fitted address with zero and need their own corrections.
        for x in (1,2):
            rows[x] = 1<<coords[x-1]
        return rows
    used = {0}
    for j,k in enumerate(coords):
        if j<8:
            # An exchange along an edge preserves the prefix bijection.
            # Start at small addresses so short prefixes of the voting
            # pairs see an intentionally concentrated error pattern.
            for _ in range(1 if shape=="all2" else 2):
                v = 1<<j
                x = next(u for u in range(256) if u not in used and u^v not in used)
                used.update((x,x^v))
                rows[x] ^= 1<<k
                rows[x^v] ^= 1<<k
        else:
            t = dict(pilot=0,all2=2,all4=4,heavy=24)[shape]
            for x in rng.sample(range(1,256),t):
                rows[x] ^= 1<<k
    require(len(set(rows))==256 and rows[0]==0,"axis")
    return rows


def vote(terms,side,n):
    # Scalar majority per column, no bit planes. Use a brute force
    # search for each row even if the observed address is close.
    js = mend.indices(side)
    def key(w):
        return sum(((w>>k)&1)<<j for j,k in enumerate(js[:8]))
    obs = {key(x):x for x in terms}
    require(len(obs)==256,"complete observed addresses")
    labels = [0]*64
    for i in range(8):
        pairs = [obs[u]^obs[u^(1<<i)] for u in range(256) if u&(1<<i)==0][:n]
        for j,k in enumerate(js):
            if 2*sum((p>>k)&1 for p in pairs)>n:
                labels[j] |= 1<<i
    guess = [sum((((v&u).bit_count()&1)<<j) for j,v in zip(js,labels,strict=True))
             for u in range(256)]
    require(len(set(guess))==256,"address columns")
    d = min(x.bit_count() for x in guess[1:])
    plus = minus = slow = 0
    assigned = set()
    for u,x in obs.items():
        costs = [(x^y).bit_count() for y in guess]
        slow += int(2*costs[u]>d)
        y = guess[u if costs[u]==min(costs) else costs.index(min(costs))]
        assigned.add(y)
        plus += (x&~y).bit_count()
        minus += (y&~x).bit_count()
    part = (sum(v!=0 for v in labels),plus,minus,256-len(assigned))
    return (None if max(plus,minus)>256 else part),d,slow,plus+minus


def describe(shape):
    axes = [make_axis(s,shape) for s in range(2)]
    masks = [sum(1<<j for j in mend.indices(s)) for s in range(2)]
    require([reduce(or_,a) for a in axes]==masks,"column coverage")
    old = [mend.exhaustive(a,True) for a in axes]
    info = {n:[vote(a,i,n) for i,a in enumerate(axes)] for n in (1,7,73)}
    parts = {"packed":old}
    for n,records in info.items():
        parts[f"vote{n}"] = [q[0] for q in records]
    parts["retry"] = [x or y for x,y in zip(old,parts["vote73"],strict=True)]
    parts["copyvote"] = parts["vote73"]
    require(all((v is None)==(shape=="heavy") for v in parts["vote73"]),"coverage")
    cap = dict(clean=0,two=112,early=4,three=168,pilot=32,all2=128,all4=256,burst=2)
    if shape in cap:
        for x in info[73]:
            require(x[3]==cap[shape],"observed residual")
            require(x[0][3]==(2 if shape=="burst" else 0),"copied address")
    return axes,masks,parts,info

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
        name = f"pairvote-{shape}-{m}"
        axes,masks,parts,info = shapes[shape]
        if name in prior:
            r = prior[name]
            require(int(r["m"])==m and int(r["k"])==128 and r["shape"]==shape and
                    r["order"]=="sample","shape")
            words = None
            if args.saved:
                words = mend.grid.sf.raw_words(r,(FIXTURES/(name+".pmm1")).read_bytes())
        else:
            r,words = mend.fixture(name,m,shape,axes)
        if words is not None:
            require(list(mend.found.infer(words))==[sorted(x) for x in axes],"dictionaries")
            require(peel.partition(words,"peel16")== (masks,masks,[256,256]),"grouping")
        plan,ordinary = peel.schedule(r,"peel16",masks,masks,[256,256])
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
        for n,records in info.items():
            for i,key in enumerate(("distance","search","residual"),1):
                plan[key+str(n)] = " ".join(str(z[i]) for z in records)
        for i,key in enumerate(("full","positive","negative","copies")):
            plan[key] = " ".join(str(z[i]) for z in parts["vote73"] if z is not None)
        plans.append(plan)
        jobs[name] = None,r,work
        print(name,"verified",flush=True)
    peel.run(ROOT,"pairvote",NAMES,jobs,plans,args)
    if not args.plan and not args.smoke:
        rows = {(r["case"],r["method"]):r for r in read(ROOT/"arm/counts.csv") if r["phase"]=="full"}
        for name in jobs:
            for a,b in (("vote73","copyvote"),("word4","fast4"),("word-rot","rot8")):
                for field in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B"):
                    require(rows[name,a][field]==rows[name,b][field],f"reader changed {name} {field}")


if __name__=="__main__":
    main(peel.options(__doc__,"pairvote",NAMES))
