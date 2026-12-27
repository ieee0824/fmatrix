"""Compare matched shelf transforms in both ARM1176 boot orders."""
from argparse import ArgumentParser
from functools import partial

from armprobe.report import require
import row_shelf
import row_mirror
import row_overlay
from row_compact import read
from row_order import output
from row_states_arm import measure

STUDIES = {"shelf": row_shelf, "overlay": row_overlay}


def layout(family,method,items):
    left,work=family.costs(items[1])[method]
    return left,2*work if method=="dense" else work,0,0,0


def verify(family,jobs,counts):
    require(len(counts)==2*len(family.NAMES)*len(jobs),"layer ARM counters")
    for case,items in jobs.items():
        m,k=int(items[1]["m"]),int(items[1]["k"])
        parents={r["method"]:r["parents"] for r in row_mirror.stats(items[1])}
        volume={r["method"]:r["work_write_B"] for r in family.stats(items[1])}
        for method in family.NAMES:
            left,work,*_=layout(family,method,items)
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
    family=STUDIES[args.study]
    cases=family.archive()
    jobs={n:(None,r) for n,r in cases.items() if int(r["m"])<=16384}
    if args.smoke:
        jobs={n:v for n,v in jobs.items() if n in ("colex-8-4","colex-16-8","colex-22-3")}
        require(len(jobs)==3,"smoke cases")
    path=family.ROOT/"arm"/"counts.csv"
    if args.offline:
        saved=read(path)
        counts={(r["case"],r["phase"],r["method"]):r for r in saved}
        require(len(saved)==len(counts),"duplicate counter")
    else:
        family.archive(True)
        counts,_,_=measure(jobs,methods=family.NAMES,replay=False,experiment=args.study,
                           roster=family.NAMES,layout=partial(layout,family))
    verify(family,jobs,counts)
    if not args.smoke:
        output(path,counts.values(),args.check)
    print("verified",len(jobs),args.study,"shapes,",len(counts)//2,"products in each boot order")


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--study",choices=STUDIES,default="shelf")
    ap.add_argument("--offline",action="store_true")
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--smoke",action="store_true")
    main(ap.parse_args())
