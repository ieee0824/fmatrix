"""Test the frozen four-versus-two instruction crossover on unseen nested grids."""
from array import array
from functools import reduce
from operator import or_
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_grid_arm as grid
import row_suffixes_arm as sf
from zeroprobe.build_probe import method_names

ROOT = grid.ROOT.parent/"margin"
NAMES = ("raw4","peel16","known2","walsh2")
TARGETS = {"q28":1916,"q38":1896,"q136":1691,"parity":3058}
FIXED = (768,1024,1536,2048,2560,3072,4096,8192,16384)


def lengths(tag):
    t = TARGETS[tag]
    return sorted(FIXED+(t-1,t,t+1))


def predicted(tag,m):
    if tag=="parity":
        raw,plain,walsh = 68992,105684,40940
    else:
        raw,plain,walsh = 64958+25*int(tag[1:]),88648,47049
    return dict(raw4=34*m+raw,peel16=22*m+plain,known2=22*m+plain,walsh2=22*m+walsh)


def sequence(tag):
    shape = "parity" if tag=="parity" else "general"
    axes,masks = grid.coordinates(shape)
    pairs = grid.coordinates_used(axes,shape)
    rng = Random(202612281900+list(TARGETS).index(tag))
    b = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    common = [(x,y) for x,y in pairs if not x or not y]
    choices = [(x,y) for x,y in pairs if x and y]
    rng.shuffle(choices)
    require(len(common)==511,"both axes")
    if shape=="general":
        def two(pair):
            x,y = pair
            v = axes[0][x] | axes[1][y]
            return {(i,v&mask) for i,mask in enumerate(masks[2:])}
        seen = set().union(*(two(p) for p in common))
        require(len(seen)==28,"axis supports")
        limit = int(tag[1:])
        for p in choices:
            if len(seen)==limit:
                break
            extra = two(p)-seen
            if extra and len(seen)+len(extra)<=limit:
                seen.update(extra)
                common.append(p)
        require(len(seen)==limit and len(common)<=768,"target")
        used = set(common)
        choices = [p for p in choices if p not in used and two(p)<=seen]
    pool = common+choices
    first = pool[:768]
    rng.shuffle(first)
    pool = first + pool[768:max(FIXED)]
    require(len(pool)==len(set(pool))==max(FIXED),"nested rows")
    return shape,axes,masks,b,pool


def original(smoke):
    for tag in TARGETS:
        shape,axes,masks,b,pairs = sequence(tag)
        for m in lengths(tag):
            if smoke and m!=TARGETS[tag]-1:
                continue
            name = f"margin-{tag}-{m}"
            r,words = grid.assemble(name,shape,tag,m,axes,pairs[:m],b)
            raw = [len({x&mask for x in words}) for mask in masks]
            if tag=="parity":
                require(raw==[128,256,129,256],"inner-product keys")
            else:
                require(raw[:2]==[256,256] and sum(raw[2:])==int(tag[1:]),"fixed mixed keys")
            ps = {}
            _,ps["raw4"] = grid.describe(r,"raw4",[v.bit_count() for v in masks],raw)
            plan,ps["peel16"] = grid.peel.prepare(r,"peel16",words,None)
            _,ps["known2"] = grid.describe(r,"known2",[reduce(or_,v).bit_count() for v in axes],[256,256])
            ps["walsh2"] = grid.walsh(r)
            require(plan["parts"]==2 and plan["sizes"]=="256 256","automatic factors")
            require(dict(ps["peel16"],method="known2")==ps["known2"],"same plan traffic")
            yield None,r,ps
        print("sampled",tag,flush=True)


def saved(offline):
    tables = {(r["case"],r["method"]):r for r in read(ROOT/"arm/work.csv")}
    for r in read(ROOT/"cases.csv"):
        if not offline:
            sf.raw_words(r,(FIXTURES/(r["case"]+".pmm1")).read_bytes())
        yield None,r,grid.peel.legacy(r,tables,NAMES)


def verify(jobs,counts):
    sf.wide.verify(jobs,counts,NAMES)
    for case,(_,r,_) in jobs.items():
        tag,m = r["order"],int(r["m"])
        require(m in lengths(tag) and case==f"margin-{tag}-{m}","margin label")
        expect = predicted(tag,m)
        require((expect["raw4"]>expect["peel16"])==(m>=TARGETS[tag]),"crossover")
        for label,v in expect.items():
            insn = int(counts[case,"full",label]["insns"])
            yield dict(case=case,m=m,method=label,expected=v,measured=insn,delta=insn-v)


def main(args):
    require(tuple(method_names("grid"))==grid.NAMES and tuple(method_names("margin"))==NAMES,"common guest")
    source = saved(args.offline) if args.offline or args.saved else original(args.smoke)
    jobs = {r["case"]:(p,r,work) for p,r,work in source}
    require(len(jobs)==(4 if args.smoke else 48),"new input set")
    require(set(jobs).isdisjoint(r["case"] for r in read(grid.ROOT/"cases.csv")),"prior cases")
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"arm/work.csv",(row for _,_,work in jobs.values() for row in work.values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate traces")
    else:
        # Retain the original ARM guest and its method IDs. Only the input changes.
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="grid",roster=grid.NAMES,
                             layout=sf.corpus.signed.shape)
    result = list(verify(jobs,counts))
    if not args.smoke:
        output(dest,counts.values(),args.check)
        output(ROOT/"predictions.csv",result,args.check)
    print("checked",len(result),"forecasts; mismatches",sum(r["delta"]!=0 for r in result))


if __name__=="__main__":
    main(grid.peel.options(__doc__,"margin",NAMES))
