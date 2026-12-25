"""Vary SDOT dependency chains and add independent scalar work at a fixed dot count."""
from collections import Counter
import argparse
from math import sqrt
from pathlib import Path
from statistics import median

import overlap as ov

require,fmt = ov.require,ov.fmt
N = 4096
DEFAULT = ov.DEFAULT.parent/"chain-capacity"
BUILD = ov.BUILD.parent/"chain-capacity"
PROGRAM = ov.PROGRAM.parent/"capacitybench"
WIDTHS = {1:"dot1",2:"dot2",4:"dot4",8:"dotOnly",16:"dot16"}
DOSES = (8,16,32,64,128)
KINDS = ("mac","add")


def combine(a,b,step):
    """An independent GPR instruction precedes each run of 'step' vector ops."""
    return [v for i in range(0,128,step) for v in (a[(i//step)%8],*b[i:i+step])]


def code():
    original = dict(ov.expected())
    all_dots = ov.eight("dot")+ov.eight("vec")
    for d,name in WIDTHS.items():
        yield name,[all_dots[:d]*(128//d)]
    for name in ("macOnly","addOnly","vecThenDot","vecMix"):
        yield name,original[name]
    b = all_dots*8
    yield "vecRound",[b,b]
    for kind in KINDS:
        a = ov.eight(kind)
        yield kind+"ThenDot",original[kind+"ThenDot"]
        yield kind+"Mix",original[kind+"Mix"]
        yield kind+"ThenDot16",[a*16,b]
        yield "dotThen"+kind.title()+"16",[b,a*16]
        both = combine(a,b,1)
        yield kind+"Mix16",[both[:128],both[128:]]
        for extra in DOSES:
            yield kind+"Plus"+str(extra),[combine(a,b,128//extra)]


def permutations():
    yield ("vecThenDot","vecMix","vecRound")
    for kind in KINDS:
        yield (kind+"ThenDot",kind+"Mix")
        # Same two loops, reverse control and distribution.
        yield (kind+"ThenDot16","dotThen"+kind.title()+"16",kind+"Mix16")


PLAN = tuple(dict(window=w,loops=N,order_seed=7490037+13*w) for w in range(ov.WINDOWS))
STUDY = ov.Study(tuple(code()),tuple(permutations()),PLAN,("-capacity",),"base_ops")


def instructions():
    vector = set(ov.eight("dot")+ov.eight("vec"))
    integer = set(ov.eight("add")+ov.eight("mac"))
    for name,loops in STUDY.code:
        counts = Counter(x for loop in loops for x in loop)
        require(not counts.keys()-vector-integer,"unknown operation")
        yield dict(method=name,loops=len(loops),times=N,
                   gpr_ops=N*sum(counts[x] for x in integer),
                   dot_ops=N*sum(counts[x] for x in vector),
                   vector_sums=len(counts.keys() & vector),
                   gpr_sums=len(counts.keys() & integer))


def comparisons():
    # Explicit numerator/denominator to distinguish speedups from time added.
    for d in (1,2,4,8):
        yield "speed",WIDTHS[d],WIDTHS[d*2]
    yield "speed","vecThenDot","vecMix"
    yield "speed","vecThenDot","vecRound"
    yield "control","vecRound","vecMix"
    for kind in KINDS:
        for d in ("","16"):
            yield "speed",kind+"ThenDot"+d,kind+"Mix"+d
        yield "speed","dotThen"+kind.title()+"16",kind+"Mix16"
        yield "control",kind+"Plus128",kind+"Mix16"
        yield "control",kind+"Mix16",kind+"Only"
        for dose in DOSES:
            yield "cost",kind+"Plus"+str(dose),"dot16"


def compare(blocks,role,top,base):
    rows = []
    for w,block in enumerate(blocks):
        for pair in range(ov.PAIRS):
            a,b = ([block[pair,p][name] for p in (0,1)] for name in (top,base))
            def t(batch,clock="wall_ns"):
                x,y = (int(r[clock])/int(r["reps"]) for r in batch)
                return sqrt(x*y)
            u,v = t(a),t(b)
            rows.append(dict(role=role,numerator=top,denominator=base,window=w,pair=pair,
                             stable=int(ov.admissible(a+b,5,10)),strict=int(ov.admissible(a+b,2,5)),
                             num_ns=u,den_ns=v,ratio=u/v,thread_ratio=t(a,"thread_ns")/t(b,"thread_ns")))
    ok = [r for r in rows if r["stable"]]
    strict = [r for r in rows if r["strict"]]
    supported = len(ok)>=12 and len({r["window"] for r in ok})==ov.WINDOWS
    def center(group,k="ratio"):
        return median(r[k] for r in group)
    windows = [center([r for r in rows if r["window"]==w]) for w in range(ov.WINDOWS)]
    close = (supported and role=="cost" and max(*windows,center(rows),center(ok))<=1.05)
    gain = (supported and role=="speed" and min(windows)>1 and center(rows)>1.05 and center(ok)>1)
    out = dict(role=role,numerator=top,denominator=base,groups=len(rows),passed=len(ok),
               strict_n=len(strict),supported=int(supported),
               ratio=fmt(center(rows)),stable=fmt(center(ok)) if ok else "NA",
               strict=fmt(center(strict)) if strict else "NA",
               thread_ratio=fmt(center(rows,"thread_ratio")),
               num_ns=fmt(center(rows,"num_ns")),den_ns=fmt(center(rows,"den_ns")),
               **{"window_"+str(i):fmt(x) for i,x in enumerate(windows)},
               within_budget=int(close) if role=="cost" else "",
               speed_gain=int(gain) if role=="speed" else "")
    return out,[{k:fmt(v) if isinstance(v,float) else v for k,v in r.items()} for r in rows]


def render(folder):
    blocks = ov.read(folder,STUDY)[N]
    summary,paired = [],[]
    for key in comparisons():
        row,rows = compare(blocks,*key)
        summary.append(row)
        paired.extend(rows)
    return {k+".csv":ov.cn.csv_text(v) for k,v in
            (("summary",summary),("paired",paired),("counts",list(instructions())))}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dir",type=Path)
    ap.add_argument("--program",type=Path,default=PROGRAM)
    ap.add_argument("--audit",action="store_true")
    ap.add_argument("--run",action="store_true")
    ap.add_argument("--check",action="store_true")
    args = ap.parse_args()
    folder = args.dir or (BUILD if args.run else DEFAULT)
    if args.audit:
        print(ov.cn.csv_text(ov.audit(args.program,STUDY)),end="")
        return
    if args.run:
        ov.run(args.program,folder,STUDY)
    for name,text in render(folder).items():
        if args.check:
            require((folder/name).read_text()==text,"stale "+name)
        else:
            (folder/name).write_text(text)


if __name__=="__main__":
    main()
