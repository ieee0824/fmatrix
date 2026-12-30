"""Recover two binary dictionaries and check Walsh costs without using stored coordinates."""
from functools import reduce
from operator import or_

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
import row_grid_arm as grid
import row_peel_arm as peel

ROOT = grid.ROOT.parent/"found"
NAMES = ("raw4","peel16","known2","walsh2","matched","scalar","found","copyfound")


def columns(terms):
    # Enumerate all binary linear combinations. This uses no Go pivot
    # positions, row addresses or labels. Equality of the dense projections
    # is equivalent to equality of the Walsh addresses before copying.
    mask = events = 0
    span = {0}
    for j in range(128):
        key = sum(((x>>j)&1)<<i for i,x in enumerate(terms))
        if key.bit_count()<=2:
            events += key.bit_count()
            continue
        mask |= 1<<j
        if key not in span:
            span |= {x^key for x in span}
            require(len(span)<=256,"rank > 8")
    dups = len(terms)-len({x&mask for x in terms})
    return len(span).bit_length()-1,mask.bit_count(),dups,events


def infer(words):
    # Recover each set of prototypes by intersection on the residual
    # words. A held-out synthetic legend is used only to check the result.
    cores,_,sizes = peel.partition(words,"peel16")
    require(sizes==[256,256],"complete dictionaries")
    rows = set(words)
    for core in cores:
        part = {}
        for x in rows:
            key = x&core
            part[key] = part.get(key,x)&x
        yield sorted(part.values())
        rows = {x^part[x&core] for x in rows}
    require(rows=={0},"uncovered row")


def account(r,terms):
    nr,nw,left = 2*int(r["m"]),0,2*int(r["m"])
    parts = []
    for group in terms:
        rank,full,dups,extra = columns(group)
        parts.append((rank,full,dups,extra))
        n = 1<<rank
        # Zero the span, scatter, transform plus signed conversion,
        # duplicate, then correct the sparse columns. DC is read once.
        traffic = n*(rank+1) if rank else 0
        nr += full+traffic+int(rank>0)+dups+extra
        nw += n+full+traffic+dups+extra
        left += 5+2*(full+dups+extra)
    layout = dict(case=r["case"],method="found",groups=2,keys=512,words=512,pitch=256,
                  left_B=left,work_B=4096,work_read_B=8*nr,work_write_B=8*nw)
    plan = dict(case=r["case"])
    for label,seq in zip(("rank","full","dups","extra"),zip(*parts),strict=True):
        plan[label] = " ".join(map(str,seq))
    return layout,plan

def main(args):
    jobs,plans = {},[]
    table = {(r["case"],r["method"]):r for r in read(grid.ROOT/"arm/work.csv")}
    for r in read(grid.ROOT/"cases.csv"):
        name,m,shape = r["case"],int(r["m"]),r["shape"]
        if args.smoke and m!=1021:
            continue
        axes,_ = grid.coordinates(shape)
        if shape=="parity":
            axes.reverse()
        axes = [sorted(x) for x in axes]
        if not args.offline:
            words = grid.sf.raw_words(r,(FIXTURES/(name+".pmm1")).read_bytes())
            require(list(infer(words))==axes,"actual dictionaries "+name)
        work = peel.legacy(r,table,NAMES[:4])
        work["matched"] = dict(work["peel16"],method="matched")
        fresh,p = account(r,axes)
        for k in NAMES[5:]:
            work[k] = dict(fresh,method=k)
        jobs[name] = None,r,work
        plans.append(p)
    require(len(jobs)==(2 if args.smoke else 10),"case count")
    peel.run(ROOT,"found",NAMES,jobs,plans,args)


if __name__=="__main__":
    main(peel.options(__doc__,"found",NAMES))
