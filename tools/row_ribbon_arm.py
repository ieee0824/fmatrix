"""Check shared row lengths, exact repeats and selector words crossing a row boundary."""
from armprobe.report import require
from row_compact import read
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
from row_sprout_arm import arbor
import row_sprout_arm as sprout
import ribbon_oracle as oracle

ROOT = sprout.ROOT.parent/"ribbon"
SCANS = oracle.METHODS
NAMES = ("dense","index","word4","word-rot","early","sized","choose")+SCANS


def jobs_for(smoke=False,offline=False,saved=False):
    jobs = sprout.jobs_for(smoke,offline)
    disk = {}
    if offline or saved:
        for r in read(ROOT/"plans.csv"):
            maps = disk.setdefault(r["case"],{})
            require(r["method"] not in maps,"duplicate plan")
            maps[r["method"]] = r
        require(set(jobs)==set(disk),"plan roster")
    out = {}
    for c,items in jobs.items():
        jump,row = items[0]["jump"],items[1]
        book = disk[c] if disk else {r["method"]:r for r in oracle.plan(
            (arbor.FIXTURES/(c+".pmm1")).read_bytes(),row)}
        require(tuple(book)==SCANS and book["plain"]["sha256"]==jump["sha256"],"plan inventory")
        header = int(jump["left_B"])-int(row["m"])-int(row["hint"])
        for x in book.values():
            left,terms,g,rpt,nl,nx,ordinary,copies,words,tails,scan = (
                int(x[k]) for k in ("left_B","terms","groups","repeats","lines","crosses",
                                    "plain","copies","words","tails","scan"))
            require(left==header+terms+g+rpt and terms==4*words+tails and g==rpt+nl+nx+ordinary
                    and rpt<=copies<=254*rpt and scan>0 and len(bytes.fromhex(x["sha256"]))==32,
                    "bad counts")
        def cost(name):
            return int(book[name]["scan"])
        for a,b in (("single","plain"),("lines","single"),("repeat","plain"),("together","repeat"),
                    ("together","lines"),("cross","together"),("cross","greedy"),("expand","cross")):
            require(cost(a)<=cost(b),"option dominance")
        out[c] = (*items,book)
    return out


def shape(name,items):
    if name in SCANS:
        return int(items[4][name]["left_B"]),int(items[2]["center"]["work_B"]),0,0,0
    return sprout.shape(name,items[:4])


def arena(name,items):
    # On the ARM probe the bump allocator rounds each object to 8 bytes.
    # Include both plans and the first stream even after repacking it.
    align = lambda n:(n+7)&~7
    n = sprout.arena("sized",items[:4])+32
    if name=="plain":
        return n
    m = int(items[1]["m"])
    return (n+align(int(items[1]["hint"]))+align(4*(m+1))+8*(m+1)
            +align(int(items[4][name]["left_B"])))


def save_plans(jobs,check):
    output(ROOT/"cases.csv",[v[1] for v in jobs.values()],check)
    output(ROOT/"plans.csv",[x for v in jobs.values() for x in v[4].values()],check)

def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"missing trace")
    reference = {(r["case"],r["method"]):r for r in read(sprout.ROOT/"arm/counts.csv")
                 if r["phase"]=="full"}
    for c,items in jobs.items():
        m,d = int(items[1]["m"]),int(items[2]["center"]["pairs"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                require(int(x["insns"])>0 and (int(x["m"]),int(x["k"]),int(x["left_B"]),
                        int(x["work_B"]))==(m,128,left,work),f"{c} {name} {phase} shape")
                require(int(x["dst_read_B"])==0,"destination read")
                if phase=="setup":
                    require(int(x["allocated_B"])>=left and not int(x["dst_write_B"]),"setup data")
                    if name in SCANS:
                        require(int(x["allocated_B"])==arena(name,items),"scan allocation")
                    continue
                require(int(x["allocated_B"])==0 and int(x["dst_write_B"])==16*m,"destination")
                if name not in SCANS:
                    ref = reference[c,name]
                    for f in ("insns","loads","stores","read_B","write_B","bcc","taken",
                              "work_read_B","work_write_B"):
                        require(int(x[f])==int(ref[f]),f"control {c} {name} {f} {x[f]} != {ref[f]}")
                    continue
                p = items[4][name]
                expected = (1650 if d else 1631)+14*d+int(p["scan"])
                require(int(x["insns"])==expected,f'{c} {name}: {x["insns"]} expected {expected}')
                require(int(x["work_write_B"])==work and
                        int(x["work_read_B"])==8*(2*d+m-int(p["copies"])+int(p["terms"])),
                        "table traffic"+c+" "+name)
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        save_plans(jobs,args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="ribbon",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"ribbon",NAMES))
