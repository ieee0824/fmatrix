"""Count the same colex product in the fixed and rotating output arms."""
from argparse import ArgumentParser
from math import comb

from armprobe.report import require
import row_colex
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
from zeroprobe.build_probe import method_names

ROOT = row_colex.ROOT.parent/"boundary"
HOLDOUT = sorted(((n,a) for n in range(8,23) for a in range(3,n//2+1)
                  if 500<=comb(n,a)<=2500 and (n,a) not in row_colex.SHAPES),
                 key=lambda s:comb(*s))
REPEAT = [(16,3),(19,3),(22,3),(16,4),(16,8)]
NAMES = ("dense","direct","broom","half","long","broom-turn","half-turn","long-turn")


def cases(write):
    require(len(HOLDOUT)==10 and len(set(HOLDOUT+REPEAT))==15,"boundary selection")
    old = row_colex.archive()
    if write:
        FIXTURES.mkdir(exist_ok=True,parents=True)
    for n,a in HOLDOUT+REPEAT:
        row,data = row_colex.make(n,a)
        key = row["case"]
        if (n,a) in REPEAT:
            require(all(str(v)==old[key][k] for k,v in row.items()), "repeat differs")
        else:
            require(key not in old,"leaked training case")
        if write:
            path = FIXTURES/(key+".pmm1")
            if path.exists():
                require(path.read_bytes()==data,"changed fixture "+key)
            else:
                path.write_bytes(data)
        yield dict(row,group="repeat" if key in old else "holdout",
                   predict="broom" if row["m"]<=1024 else "half")


def layout(name,items):
    left,work = row_colex.costs(items[1])[name.removesuffix("-turn")]
    return left,2*work if name=="dense" else work,0,0,0


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"counter coverage")
    for case,items in jobs.items():
        r = items[1]
        m = int(r["m"])
        for name in NAMES:
            left,work = layout(name,items)[:2]
            reads = 16*(m-1) if name.startswith("broom") else 0
            for phase in ("setup","full"):
                x = counts[case,phase,name]
                for k,value in (("m",m),("k",int(r["k"])),("left_B",left),("work_B",work),
                                ("dst_read_B",reads if phase=="full" else 0),
                                ("dst_write_B",16*m if phase=="full" else 0)):
                    require(int(x[k])==value,f"{case} {phase} {name} {k}")
                alloc = int(x["allocated_B"])
                require(int(x["insns"])>0 and (alloc>=left if phase=="setup" else alloc==0),"arena")
            if name.endswith("-turn"):
                y = counts[case,"full",name[:-5]]
                for k in x:
                    if k!="method":
                        require(x[k]==y[k],f"single product differs {case} {name} {k}")


def main(args):
    require(tuple(method_names("boundary"))==NAMES,"guest order")
    require(not args.offline or args.check,"use --offline with --check")
    jobs = {r["case"]:(None,r) for r in cases(not args.offline)}
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(x["case"],x["phase"],x["method"]):x for x in rows}
        require(len(rows)==len(counts),"duplicate row")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="boundary",roster=NAMES,layout=layout)
    verify(jobs,counts)
    output(ROOT/"cases.csv",(r for _,r in jobs.values()),args.check)
    output(dest,counts.values(),args.check)
    print(len(jobs),"cases,",len(counts)//2,"products in each boot order")


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--offline",action="store_true")
    ap.add_argument("--check",action="store_true")
    main(ap.parse_args())
