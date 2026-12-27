"""Order-only and aligned-code controls for two and four lookup tables."""
from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_grid_arm as grid
import row_margin_arm as margin
import row_suffixes_arm as sf

ROOT = grid.ROOT.parent/"duo"
MODES = ("base","serial","issue","pad","word","early")
NAMES = tuple(f"{mode}{n}" for n in (2,4) for mode in MODES)


def cases(offline, smoke):
    for root in (margin.ROOT, grid.ROOT):
        tables = {(r["case"],r["method"]):r for r in read(root/"arm/work.csv")}
        for r in read(root/"cases.csv"):
            c,m = r["case"], int(r["m"])
            if smoke and c not in {"margin-q28-768","grid-parity-sample-1021"}:
                continue
            if not offline:
                sf.raw_words(r,(FIXTURES/(c+".pmm1")).read_bytes())
            original = grid.peel.legacy(r,tables,("raw4","peel16"))
            work = {}
            for n,source in ((2,"peel16"),(4,"raw4")):
                row = original[source]
                require(row["groups"]==n and row["left_B"]>m*n,"original plan")
                for mode in MODES:
                    name = f"{mode}{n}"
                    pad = (m*n-row["left_B"])%4 if mode in ("pad","word","early") else 0
                    work[name] = dict(row,method=name,left_B=row["left_B"]+pad,pad_B=pad)
            yield c,(None,r,work)


def layout(name,items):
    p = items[2][name]
    return p["left_B"],p["work_B"],0,0,0


def verify(jobs,counts):
    sf.wide.verify(jobs,counts,NAMES,layout=layout)
    # Outside the matched loops the dispatch can cost a few instructions.
    # Require constant instruction deltas across row counts and parities.
    for n in (2,4):
        for a,b in (("serial","issue"),("word","early")):
            differences = set()
            for c in jobs:
                x,y = (counts[c,"full",z+str(n)] for z in (a,b))
                differences.add(int(x["insns"])-int(y["insns"]))
                for field in ("read_B","write_B","loads","stores","work_read_B","work_write_B",
                              "stack_read_B","stack_write_B","dst_read_B","dst_write_B"):
                    require(x[field]==y[field], f"{c}: unmatched {field} {a}{n}/{b}{n}")
            require(len(differences)==1 and abs(next(iter(differences)))<=12,
                    f"schedule delta {a}{n} {differences}")


def main(args):
    jobs = dict(cases(args.offline,args.smoke))
    require(len(jobs)==(2 if args.smoke else 58),"grid and margin inputs")
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"arm/work.csv",(x for _,_,w in jobs.values() for x in w.values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate traces")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="duo",roster=NAMES,layout=layout)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"signed ARM products per direction")


if __name__=="__main__":
    main(grid.peel.options(__doc__,"duo",NAMES))
