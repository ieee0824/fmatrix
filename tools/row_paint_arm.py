"""Check ARM1176 instruction counts and replay all data-line references for selected table layouts."""
from argparse import ArgumentParser

from armprobe.report import require
from row_compact import read
from row_order import output
import row_paint as family
from row_states_arm import measure, Samples, summarize

ROOT=family.ROOT/"arm"
SMOKE=("tr-paint-plain-96","tr-paint-parts-257","tr-paint-shuffled-3840")
RUN=tuple(f"tr-paint-{kind}-{m}" for m in (257,3840) for kind in family.KINDS)+(
     "tr-paint-sorted-15360","tr-paint-shuffled-15360")
REPLAY=tuple(f"tr-paint-{k}-3840" for k in ("sorted","shuffled","half","shared"))
METHODS=family.NAMES[4:11]
PAIRS="paint16/plus16 paint12/plus12 pocket/pick16 paint12/paint16 paint16/pick16 paint12/pocket pick16/pick24".split()


def shape(label,items):
    left,work=family.costs(items[1])[label]
    return left,2*work if label=="dense" else work,0,0,0


def verify(inputs,counts,methods):
    require(len(counts)==len(inputs)*len(methods)*2,"paint ARM roster")
    for n,items in inputs.items():
        m=int(items[1]["m"])
        for label in methods:
            left,work,*_=shape(label,items)
            for phase in ("setup","full"):
                r=counts[n,phase,label]
                for k,v in (("m",m),("k",128),("left_B",left),("work_B",work),
                            ("dst_read_B",0),("dst_write_B",16*m if phase=="full" else 0)):
                    require(int(r[k])==v,f"{n} {label} {phase} {k}: {r[k]} != {v}")
                size=int(r["allocated_B"])
                require(int(r["insns"])>0 and (size>=left if phase=="setup" else size==0),"ARM allocation")
            variant=label.removesuffix("-go")
            rank,edges=int(items[1]["rank"]),int(items[1]["root_edges"])
            if variant.startswith("paint"):
                want,put=16*m+8*(3*rank-edges),8*(120+2*rank)
            elif variant.startswith("plus"):
                want,put=16*m,work
            elif variant.startswith("pick") or variant=="pocket":
                want,put=0,0
            else:
                continue
            actual=int(r["work_read_B"]),int(r["work_write_B"])
            require(actual==(want,put),f"{n} {label} work {actual} != {(want,put)}")


def main(args):
    require(not args.smoke or not (args.check or args.offline or args.replay),"smoke uses the guest")
    refs=family.archive(not args.offline)
    keys=SMOKE if args.smoke else REPLAY if args.replay else RUN
    path=ROOT/("replay" if args.replay else "")
    methods=METHODS if args.replay else family.NAMES
    inputs={n:(None,refs[n]) for n in keys}
    if args.offline:
        saved=read(path/"counts.csv")
        counts={(r["case"],r["phase"],r["method"]):r for r in saved}
        require(len(counts)==len(saved),"duplicate counter")
        if args.replay:
            seen=read(path/"traces.csv")
            lines=Samples(inputs,methods)
            lines.load(path/"samples.csv.gz")
    else:
        counts,seen,lines=measure(inputs,methods=methods,replay=args.replay,experiment="paint",
                                  roster=family.NAMES,layout=shape)
    verify(inputs,counts,methods)
    if not args.smoke:
        output(path/"counts.csv",counts.values(),args.check)
    if args.replay:
        # Standalone boots can change absolute allocation addresses.
        # Keep their own counters and validate the unshifted LRU trace.
        summary,ratios=summarize(inputs,counts,seen,lines,pairs=PAIRS)
        output(path/"traces.csv",seen,args.check)
        if not args.offline:
            lines.save(path/"samples.csv.gz",args.check)
        output(path/"policies.csv",summary,args.check)
        output(path/"differences.csv",ratios,args.check)
        print("checked",lines.count,"cache layouts and seeds")
    print("verified",len(keys),"inputs,",len(counts)//2,"products per boot order")


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--smoke",action="store_true")
    ap.add_argument("--offline",action="store_true")
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--replay",action="store_true")
    main(ap.parse_args())
