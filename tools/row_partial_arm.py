"""Check ARM1176 instruction counts and replay all data-line references for selected table layouts."""
from argparse import ArgumentParser

from armprobe.report import require
from row_compact import read
from row_order import output
import row_partial as family
from row_states_arm import measure, Samples, summarize

ROOT=family.ROOT/"arm"
SMOKE=("cart-synth-32-binary","tr-subsets-uniform-64","tr-subsets-almost-64")
RUN=("cart-connect-512-original","cart-connect-4096-original","cart-synth-32-binary",
     "cart-synth-4096-binary","digit-copies","digit-iid","tr-cycle-65","tr-oriented-both") + tuple(
     f"tr-subsets-{k}-{n}" for n in (256,4096) for k in family.KINDS)
REPLAY=tuple(f"tr-subsets-{k}-4096" for k in ("uniform","four","opposite"))
METHODS=family.NAMES[4:12]
PAIRS="wide16/build8 half15/wide16 half14/wide16 mixed16/wide16 mixed15/half15 half16/wide16 half16/fast4".split()


def shape(label,items):
    left,work=family.costs(items[1])[label]
    return left,2*work if label=="dense" else work,0,0,0


def verify(inputs,counts,methods):
    require(len(counts)==len(inputs)*len(methods)*2,"partial ARM roster")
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
            if label in family.NAMES[2:]:
                groups,entries=family.layout(label)
                # One read for every entry after the seed in each
                # group, then one per row and group with no replay.
                want=8*(entries-groups+m*groups)
                require(int(r["work_read_B"])==want and int(r["work_write_B"])==work,
                        f"{n} {label} work read/write {r['work_read_B']}/{r['work_write_B']}, expected {want}/{work}")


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
        counts,seen,lines=measure(inputs,methods=methods,replay=args.replay,experiment="partial",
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
