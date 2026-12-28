"""Check unchanged binary readers on a disjoint set of 23 panels."""
from collections import Counter

from armprobe.report import require
from row_compact import read
from row_emit_arm import check_frame,stage_data
from row_emit_plan import READERS
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
from row_transfer_scan import DIRECT,LOCAL,EXTENDED
from transfer_data import BANDS,ROOT

NAMES = ("dense","index","word4","sized","bridge","expand","bank","round8","round","pad7","pad","fast-half","fast-top","global","single-a","fixed-a","drop-a","drop-c","advance-a","advance-c")
CONTRASTS = (("round","round8"),("pad","pad7"))


def jobs_for(smoke=False,offline=False,saved=False):
    bank = stage_data(ROOT)
    jobs = {}
    source = iter(read(ROOT/"inputs.csv"))
    layouts = iter(read(ROOT/"layouts.csv"))
    plans = iter(read(ROOT/"plans.csv"))
    scans = iter(read(ROOT/"scans.csv"))
    for r in read(ROOT/"cases.csv"):
        c,m = r["case"],int(r["m"])
        require(all(r[k]==v for k,v in next(source).items()),"immutable inputs")
        book = {n:next(plans) for n in READERS}
        for n,p in book.items():
            ss = bank[c,n.split("-")[0]]
            field = "scan_a" if n.endswith("-a") else "scan_c"
            require(p["method"]==n and p["case"]==c and len(ss)==int(p["stages"])>0
                    and int(p["updates"])==sum(int(s["delta"])>0 for s in ss)
                    and int(p["commands"])==sum(int(s["delta"]) for s in ss)
                    and int(p["bodies"])==sum(int(s[field])+int(s["update"]) for s in ss)
                    and int(r["after"])<=int(p["terms"])<=int(r["hint"]) and int(p["rows"])==m
                    and all(int(p[t])==sum(int(s[t]) for s in ss) for t in ("rows","groups","terms","zeros")),
                    "stage totals")
            p["empty_groups"] = sum((int(s["zeros"])+255)//256 for s in ss)
        sizes = {n:next(layouts) for n in NAMES}
        d = int(book["single-a"]["base"])
        for n,v in sizes.items():
            require((v["case"],v["method"])==(c,n) and int(v["backing_B"])>=int(v["left_B"])>0,
                    "storage "+c+" "+n)
            work = dict(dense=1024,index=0,word4=4096).get(n,8*(129+d+(
                int(r["extra"]) if n in ("global","fast-top","fast-half") else 0)))
            require(int(v["work_B"])==work,"work size")
            if n in book:
                p = book[n]
                require(p["left_sha"]==v["left_sha"] and p["left_B"]==v["left_B"] and
                        8*(129+int(p["base"]))==work,"host bytes versus independent layout")
        for target,base in CONTRASTS:
            extra = int(sizes[target]["left_B"])-int(sizes[base]["left_B"])
            require(0<=extra<=m,"long-tail bound")
        controls = {name:next(scans) for name in DIRECT+LOCAL+EXTENDED}
        for n,z in controls.items():
            require((z["case"],z["method"],z["sha256"])==(c,n,sizes[n]["left_sha"]),"control layout")
            if n in EXTENDED:
                require(int(z["pairs"])==d+int(r["extra"]) and z["terms"]==r["after"],"extended count")
            if n in LOCAL:
                require(int(z["pairs"])==d and int(z["terms"])>=0,"local count")
        if smoke and c not in ("transfer-pix-1","transfer-isolet-4","transfer-letters-1",
                               "transfer-width-11","transfer-mixed-shuffle"):
            continue
        if not offline:
            check_frame(c,r,book)
        jobs[c] = sizes,r,book,controls
    require(len(jobs)==(5 if smoke else 23) and len(bank)==23*5
            and all(next(x,None) is None for x in (source,plans,layouts,scans)),"integrity")
    require(smoke or Counter(r["band"] for _,r,_,_ in jobs.values())==BANDS,"bands")
    return jobs


def shape(name,items):
    p = items[0][name]
    return int(p["left_B"]),int(p["work_B"]),0,0,0


def reservation(n,items):
    sizes,row,_,_ = items
    m = int(row["m"])
    align = lambda x:(x+7)&~7
    cap = align(int(sizes[n]["backing_B"]))
    if n=="dense":
        return ((128*m+8191)&~8191)+72
    if n=="index":
        return cap+16*m+24
    if n=="word4":
        return cap+48
    if n=="expand":
        return (reservation("sized",items)+32+align(int(row["hint"]))+align(4*(m+1))
                +8*(m+1)+cap)
    if n in LOCAL and n!="sized":
        return cap+32
    return cap+24


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"case count")
    for c,items in jobs.items():
        sizes,row,book,controls = items
        m = int(row["m"])
        for n in NAMES:
            tag = c+" "+n
            left,work = shape(n,items)[:2]
            setup,x = (counts[c,k,n] for k in ("setup","full"))
            require(int(x["allocated_B"])==0 and int(setup["allocated_B"])==reservation(n,items)>=left
                    and int(x["dst_write_B"])==16*m and not int(setup["dst_write_B"]),"memory "+tag)
            for y in (setup,x):
                require((int(y["m"]),int(y["k"]),int(y["left_B"]),int(y["work_B"]))==(m,128,left,work)
                        and int(y["insns"])>0 and not int(y["dst_read_B"]),"shape "+tag)
            writes = work
            if n in book:
                p = book[n]
                d,k,h,u,t,z,g = (int(p[a]) for a in (
                    "base","commands","stages","updates","terms","zeros","empty_groups"))
                expected = 1611+24*bool(d)+14*d+54*h+21*u+int(p["bodies"])
                reads = 8*(2*(d+k)+m+t-z+g)
                writes += 8*k
            else:
                q = controls[n]
                d,t,discount,scan = (int(q[k]) for k in ("pairs","terms","discount","scan"))
                if n in DIRECT:
                    expected = scan
                    reads = dict(dense=1024*m,index=0,word4=3840+256*m)[n]
                    if n=="index":
                        g = int(q["groups"])
                        require(t==int(row["nnz"]) and 0<=t-4*g<=3*m and
                                scan==146+14*m+18*g+6*(t-4*g),"index count")
                else:
                    if n in EXTENDED:
                        fixed = 1625+24*bool(d)+2*(n=="fast-top")
                    else:
                        fixed = 1631+19*bool(d)+5*(n=="sized")
                    expected = fixed+14*d+scan
                    reads = 8*(2*d+m+t-discount)
            require(int(x["insns"])==expected,"instruction balance "+tag)
            require(int(x["work_read_B"])==reads and int(x["work_write_B"])==writes,"traffic "+tag)
        for a,b in CONTRASTS:
            n = int(sizes[a]["left_B"])-int(sizes[b]["left_B"])
            for field,delta in (("insns",4),("work_read_B",8),("work_write_B",0)):
                require(int(counts[c,"full",a][field])-int(counts[c,"full",b][field])==n*delta,
                        "tail contrast "+c+" "+a+" "+field)
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate count")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="transfer",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"transfer",NAMES))
