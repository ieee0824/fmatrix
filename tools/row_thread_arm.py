"""Compare small-buffer ribbon encoders with exact and greedy reference streams."""
from hashlib import sha256

from armprobe.report import require
from row_compact import read
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
import row_ribbon_arm as ribbon
from row_ribbon_arm import arbor, oracle
from ribbon_ratio import steps

ROOT = ribbon.ROOT.parent/"thread"
CONTROLS = ("dense","index","word4","word-rot","sized","choose","cross","greedy")
PACKERS = ("clasp","reed-go","reed","thread","bridge","gap","protect","pair")
NAMES = CONTROLS+PACKERS


def reserve(job):
    _,row,book,_,_ = job[:5]
    m,t,d = int(row["m"]),int(row["hint"]),int(book["center"]["pairs"])
    start = (17+2*d+3)&~3
    return start+(min(m+t,4*t+2*((m+31)//32)) if d or t<128 else m+t)


def plan(c,job):
    p = oracle.unpack_frame((arbor.FIXTURES/(c+".pmm1")).read_bytes(),job[1])
    decoder = oracle.Decoder(p)
    bs = []
    for i in range(0,len(p.rows),32):
        bs.extend(steps(p.rows[i:i+32],"greedy"))
    plans = {"reed":bs, "bridge":steps(p.rows,"greedy"),
             "clasp":oracle.split_cross(p.rows,p.weights)[0],
             "pair":steps(p.rows,"pair"),"protect":steps(p.rows,"protect")}
    buf = {}
    for name,selected in plans.items():
        stats,left = oracle.pack(p,name,selected)
        decoder.check(left,stats)
        buf[name] = stats,left
    aliases = {"thread":"bridge","gap":"bridge","reed-go":"reed"}
    records = {}
    for kind in PACKERS:
        rec,left = buf[aliases.get(kind,kind)]
        rec = dict(rec,method=kind)
        cap = len(left) if kind=="clasp" else reserve(job)
        gap = cap-len(left)
        require(gap>=0,"short hint")
        rec.update(backing_B=cap,stop=0,moved_B=0)
        lo = len(p.prefix)+4*rec["words"]
        if kind=="gap" and gap:
            data = left[:lo]+bytes(gap-1)+bytes([256-57])+left[lo:]
            require(data[:lo]+data[lo+gap:]==left and data[lo+gap-1]==199,"gap tag")
            rec.update(left_B=len(data),sha256=sha256(data).hexdigest(),stop=1,scan=rec["scan"]+6)
        elif gap:
            rec["moved_B"] = len(left)-lo
        records[kind] = {k:str(v) for k,v in rec.items()}
    return records


def validate(c,job,plans):
    require(tuple(plans)==PACKERS,"plans")
    r = job[4]
    start = int(r["plain"]["left_B"])-int(job[1]["m"])-int(job[1]["hint"])
    for name,p in plans.items():
        length,cap,t,words,tails,g,copies,reps,lines,crosses,ordinary,stop,moved,scan = (
            int(p[k]) for k in ("left_B","backing_B","terms","words","tails","groups","copies",
                                "repeats","lines","crosses","plain","stop","moved_B","scan"))
        size = start+t+g+reps
        require(p["case"]==c and t==4*words+tails and g==reps+ordinary+lines+crosses and
                reps<=copies<=254*reps and int(p["opened"])==0 and len(bytes.fromhex(p["sha256"]))==32,
                "bad stream")
        require(cap==(size if name=="clasp" else reserve(job)) and size<=cap,"backing size")
        require(stop==int(name=="gap" and size<cap) and length==(cap if stop else size) and
                moved==(length-start-4*words if size<cap and not stop else 0),"tail move")
        require(scan>=int(r["cross"]["scan"]),"suboptimal DP")
    for name,expected in (("thread",r["greedy"]),("bridge",r["greedy"]),("clasp",r["cross"]),
                          ("reed-go",plans["reed"])):
        require(all(plans[name][k]==v for k,v in expected.items() if k!="method"),"changed stream")
    x,y = plans["gap"],plans["bridge"]
    require(int(x["scan"])==int(y["scan"])+6*int(x["stop"]) and all(
        v==y[k] for k,v in x.items() if k not in ("method","sha256","left_B","scan","moved_B","stop")),
        "different rows")
    require(int(x["stop"]) or x["sha256"]==y["sha256"],"unneeded stop")
    for name,a,b in (("protect",61,49),("pair",55,49)):
        require(b*int(plans[name]["scan"])<=a*int(r["cross"]["scan"]),"ratio")


def jobs_for(smoke=False,offline=False,saved=False):
    jobs = ribbon.jobs_for(smoke,offline=offline,saved=True)
    disk = {}
    if offline or saved:
        for r in read(ROOT/"plans.csv"):
            series = disk.setdefault(r["case"],{})
            require(r["method"] not in series,"duplicate plan")
            series[r["method"]] = r
        require(set(jobs)==set(disk),"plan roster")
    data = {}
    for c,job in jobs.items():
        records = disk[c] if disk else plan(c,job)
        validate(c,job,records)
        data[c] = (*job,records)
    return data


def shape(name,items):
    if name in PACKERS:
        return int(items[5][name]["left_B"]),int(items[2]["center"]["work_B"]),0,0,0
    return ribbon.shape(name,items[:5])


def arena(name,items):
    align = lambda n:(n+7)&~7
    if name!="clasp":
        return 32+align(reserve(items))
    old = int(items[4]["plain"]["left_B"])
    new = int(items[4]["cross"]["left_B"])
    return 24+32+align(old)+(align(new) if new<old else 0)


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"missing trace")
    reference = {(r["case"],r["method"]):r for r in read(ribbon.ROOT/"arm/counts.csv")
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
                    if name in PACKERS:
                        require(int(x["allocated_B"])==arena(name,items),
                                f'{c} {name} arena {x["allocated_B"]} != {arena(name,items)}')
                    continue
                require(int(x["allocated_B"])==0 and int(x["dst_write_B"])==16*m,"destination")
                if name in PACKERS:
                    p = items[5][name]
                    expected = (1650 if d else 1631)+14*d+int(p["scan"])
                    require(int(x["insns"])==expected,f'{c} {name}: {x["insns"]} != {expected}')
                    require(int(x["work_write_B"])==work and int(x["work_read_B"])==
                            8*(2*d+m-int(p["copies"])+int(p["terms"])+int(p["stop"])),
                            "table traffic "+c+" "+name)
                alias = {"clasp":"cross","thread":"greedy","bridge":"greedy"}.get(name,name)
                if alias in CONTROLS:
                    ref = reference[c,alias]
                    for f in ("insns","loads","stores","read_B","write_B","bcc","taken",
                              "work_read_B","work_write_B"):
                        require(int(x[f])==int(ref[f]),f"control {c} {name} {f} {x[f]} != {ref[f]}")
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"cases.csv",[v[1] for v in jobs.values()],args.check)
        output(ROOT/"plans.csv",[x for v in jobs.values() for x in v[5].values()],args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="thread",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"thread",NAMES))
