"""Compare matched shelf transforms in both ARM1176 boot orders."""
from argparse import ArgumentParser

from armprobe.report import require
import row_shelf as family
from row_compact import read
from row_order import output
from row_states_arm import measure

ROOT = family.ROOT/"arm"


def layout(method,items):
    left,work=family.costs(items[1])[method]
    return left,2*work if method=="dense" else work,0,0,0


def verify(jobs,counts):
    require(len(counts)==2*len(family.NAMES)*len(jobs),"shelf ARM counters")
    for case,items in jobs.items():
        m,k=int(items[1]["m"]),int(items[1]["k"])
        parents={r["method"]:r["parents"] for r in family.row_mirror.stats(items[1])}
        volume={r["method"]:r["work_write_B"] for r in family.stats(items[1])}
        for method in family.NAMES:
            left,work,*_=layout(method,items)
            for phase in ("setup","full"):
                r=counts[case,phase,method]
                for key,want in (("m",m),("k",k),("left_B",left),("work_B",work)):
                    require(int(r[key])==want,f"{case} {method} {key}")
                alloc=int(r["allocated_B"])
                require(int(r["insns"])>0 and (alloc>=left if phase=="setup" else alloc==0),"allocation")
            label=case+" "+method
            parents_read=parents.get(method.removesuffix("-go"),0)
            reads=16*parents_read
            require(int(r["dst_write_B"])==16*m,label+" writes")
            require(int(r["dst_read_B"])==reads,label+" parent reads")
            if method.endswith("-table") or method=="lookup":
                require(int(r["work_write_B"])==work,label+" table size")
            if method not in family.CONTROLS:
                want=volume[method.removesuffix("-go")]
                require(int(r["work_write_B"])==want,f"{label} table and stack writes {r['work_write_B']} != {want}")


def main(args):
    require(not args.smoke or not (args.check or args.offline),"smoke uses guest")
    cases=family.archive()
    jobs={n:(None,r) for n,r in cases.items() if int(r["m"])<=16384}
    if args.smoke:
        jobs={n:v for n,v in jobs.items() if n in ("colex-8-4","colex-16-8","colex-22-3")}
        require(len(jobs)==3,"smoke cases")
    path=ROOT/"counts.csv"
    if args.offline:
        saved=read(path)
        counts={(r["case"],r["phase"],r["method"]):r for r in saved}
        require(len(saved)==len(counts),"duplicate counter")
    else:
        family.archive(True)
        counts,_,_=measure(jobs,methods=family.NAMES,replay=False,experiment="shelf",
                           roster=family.NAMES,layout=layout)
    verify(jobs,counts)
    if not args.smoke:
        output(path,counts.values(),args.check)
    print("verified",len(jobs),"shelf shapes,",len(counts)//2,"products in each boot order")


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--offline",action="store_true")
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--smoke",action="store_true")
    main(ap.parse_args())
