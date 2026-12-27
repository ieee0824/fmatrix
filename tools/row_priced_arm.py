"""Count the same shifted intervals in both ARM1176 boot orders."""
from argparse import ArgumentParser
from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
import row_priced as family
from row_translate_arm import RUN as OLD

ROOT=family.ROOT/"arm"
SMOKE=("tr-alternating-47","tr-priced-mixed","tr-distant-1","tr-nearest-257")
RUN=OLD+("tr-tie-9","tr-priced-mixed","tr-distant-0","tr-distant-1","tr-distant-2","tr-nearest-257")


def shape(method,items):
    left,work=family.costs(items[1])[method]
    return left,2*work if method=="dense" else work,0,0,0


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(family.NAMES),"priced roster")
    for name,items in jobs.items():
        ref=items[1]
        m,k=int(ref["m"]),int(ref["k"])
        for method in family.NAMES:
            left,work,*_=shape(method,items)
            for phase in ("setup","full"):
                r=counts[name,phase,method]
                for key,v in (("m",m),("k",k),("left_B",left),("work_B",work)):
                    require(int(r[key])==v,f"{name} {method} {key}")
                space=int(r["allocated_B"])
                require(int(r["insns"])>0 and (space>=left if phase=="setup" else space==0),"unaccounted allocation")
            if method not in family.raw.CONTROLS:
                p=ref[method.removesuffix("-go")]
                require(int(r["dst_read_B"])==16*int(p["reads"]),f"{name} {method} parent reads")
                require(int(r["dst_write_B"])==16*m,f"{name} {method} output writes")


def main(args):
    require(not args.smoke or not (args.check or args.offline),"smoke only uses guest")
    refs=family.archive(not args.offline)
    jobs={n:(None,refs[n]) for n in (SMOKE if args.smoke else RUN)}
    path=ROOT/"counts.csv"
    if args.offline:
        saved=read(path)
        counts={(r["case"],r["phase"],r["method"]):r for r in saved}
        require(len(counts)==len(saved),"duplicate ARM counter")
    else:
        counts,_,_=measure(jobs,methods=family.NAMES,replay=False,experiment="priced",roster=family.NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(path,counts.values(),args.check)
    print("verified",len(jobs),"inputs,",len(counts)//2,"products in each boot order")


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--smoke",action="store_true")
    ap.add_argument("--offline",action="store_true")
    ap.add_argument("--check",action="store_true")
    main(ap.parse_args())
