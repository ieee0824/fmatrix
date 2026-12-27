"""Supplementary correctness probes suggested in review, outside the timed roster."""
from argparse import ArgumentParser
import csv
import io
import subprocess

from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
import row_translate as family
from row_translate_arm import ROOT,shape

METHODS=("count","pair","blend","window","pair-go","window-go")


def cases():
    for c in range(2):
        masks=[1<<i|3<<126 for i in range(9)]
        masks+=[1<<(8-i)|((1<<126) if i%2==c else 0) for i in range(9)]
        yield "mixed",str(c),128,masks
    yield "tie","9",9,[0,1,510,511,510,511]
    yield "tie","3",3,[1,2,5,6,5,6]
    yield "trap","5",5,[1,2,4,9,10,12,16,9]


def prepare(check):
    items=[family.build(*v) for v in cases()]
    output(ROOT/"edge-cases.csv",items,check)
    proc=subprocess.run(["go","run","./tools/translatecheck"]+
                        [str(family.FIXTURES/(r["case"]+".pmm1")) for r in items],
                        cwd=family.REPO,stdout=subprocess.PIPE,check=True,text=True)
    output(ROOT/"edge-plans.csv",csv.DictReader(io.StringIO(proc.stdout)),check)


def main(args):
    if not args.offline:
        prepare(args.check)
    rows=read(ROOT/"edge-cases.csv")
    entries=read(ROOT/"edge-plans.csv")
    require(len(rows)==5 and len(entries)==60,"edge fixtures")
    jobs={}
    for r in rows:
        name=r["case"]
        r.update({p["method"]:p for p in entries if p["case"]==name})
        jobs[name]=None,r
        if r["source"]=="mixed":
            p=r["count"]
            require([int(p[k]) for k in ("left_B","records","reverses","alternating","direct_deltas","adds","reads")]
                    ==[45,10,1,1,1,38,9],"mixed anchor/delta")
        if r["source"]=="tie":
            # At k=9 both parses use four records. At k=3 taking
            # the first four rows literally saves bytes: one more
            # record is better than encoding two short corrections.
            wanted = {"3":(5,16,8),"9":(4,23,13)}[r["layout"]]
            require(r["count"]["records"]=="4" and
                    tuple(int(r["window"][k]) for k in ("records","left_B","adds"))==wanted and
                    int(r["window"]["left_B"])<int(r["count"]["left_B"]),"source tie")
        if r["source"]=="trap":
            require(r["count"]["records"]=="5" and r["signed"]["records"]=="6","two periods")
    path=ROOT/"edge-counts.csv"
    if args.offline:
        saved=read(path)
        counts={(r["case"],r["phase"],r["method"]):r for r in saved}
        require(len(counts)==len(saved),"duplicate edge")
    else:
        counts,_,_=measure(jobs,methods=METHODS,replay=False,experiment="translate",
                           roster=family.NAMES,layout=shape)
    require(len(counts)==2*len(METHODS)*len(rows),"edge results")
    for name,items in jobs.items():
        for method in METHODS:
            m=int(items[1]["m"])
            p=items[1][method.removesuffix("-go")]
            c=counts[name,"full",method]
            require(int(c["dst_read_B"])==16*int(p["reads"]) and int(c["dst_write_B"])==16*m and
                    int(c["work_B"])==0 and int(c["allocated_B"])==0,"edge traffic")
            require(int(counts[name,"setup",method]["left_B"])==int(c["left_B"])==int(p["left_B"]),"edge storage")
    output(path,counts.values(),args.check)
    print("checked five supplementary inputs and 30 products in each boot order")


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--offline",action="store_true")
    main(ap.parse_args())
