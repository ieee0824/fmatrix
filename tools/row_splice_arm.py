"""Cross-check exact per-block route changes against the same linked reader."""
from armprobe.report import require
from row_compact import read
from row_order import output
from row_peel_arm import options
from row_splice_plan import BASE, NAMES, ROOT, TRIT, verify_roster
from row_states_arm import measure
from row_trit_arm import SMOKE, check_frame, reservation, shape

PAIRS = (("join","path"),("fold","join"),("fwd","join"),("turn","fwd"),
         ("flat","fwd"),("mix","turn"),("flat","fold"),("mix","flat"),("mix","fold"))


def jobs_for(smoke=False,offline=False,saved=False):
    verify_roster()
    inputs,plans = read(ROOT/"cases.csv"),iter(read(ROOT/"plans.csv"))
    jobs = {}
    for r in inputs:
        c,m = r["case"],int(r["m"])
        require(1<=m<=4096 and int(r["k"])==128 and int(r["degree"])==0
                and int(r["aux_B"])==80+36*m and int(r["frame_B"])==
                576+128*m+((16*m+31)&~31)+((80+36*m+31)&~31),"case bounds")
        book = {n:next(plans) for n in NAMES}
        for n,p in book.items():
            require((p["case"],p["method"])==(c,n),"sequence")
            if n in ("dense","csr"):
                continue
            g,t,d,rvs = map(int,(p[k] for k in ("groups","terms","refs","reverse")))
            require(0<=rvs<=d<g<=m and 0<=t<=128*g and int(p["plan_B"])==2*m
                    and int(p["left_B"])==2+2*m+g+2*t and
                    int(p["work_B"])==(4096 if n.endswith("4") else 2048),"plan "+n)
            if n not in ("straight","step2","step4"):
                expected = "unique" if n[:-1] in ("fold","flat","mix") or n=="unique" else "path2"
                require(p["groups"]==book[expected]["groups"],"copy count")
        if smoke and "trit-"+c[7:] not in SMOKE:
            continue
        if not offline:
            check_frame(c,r,book)
        jobs[c] = book,r
    require(len(jobs)==(len(SMOKE) if smoke else 26) and next(plans,None) is None,"roster")
    return jobs


def price(c,n,items):
    p = items[0][n]
    if n in ("dense","csr"):
        raise ValueError("no route")
    m = int(items[1]["m"])
    right = 1203 if n.endswith("4") else 616
    return right+7+5*m+14*int(p["groups"])+4*int(p["terms"])


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"case count")
    old = {(r["case"][5:],r["method"]):r for r in read(TRIT/"arm/counts.csv") if r["phase"]=="full"}
    for c,items in jobs.items():
        book,row = items
        m = int(row["m"])
        for n,p in book.items():
            tag = c+" "+n
            left,work = shape(n,items)[:2]
            setup,x = (counts[c,k,n] for k in ("setup","full"))
            require(int(x["allocated_B"])==0 and int(setup["allocated_B"])==reservation(n,items)>=left
                    and int(x["dst_write_B"])==16*m and not int(setup["dst_write_B"]),"memory "+tag)
            for y in (setup,x):
                require((int(y["m"]),int(y["k"]),int(y["left_B"]),int(y["work_B"]))==(m,128,left,work)
                        and int(y["insns"])>0 and not int(y["dst_read_B"]),"shape "+tag)
            if n in ("dense","csr"):
                expected = int(old[c[7:],n]["insns"])
                reads = 1024*m if n=="dense" else 0
            else:
                expected = price(c,n,items)+(168 if n.endswith("4") else 166)
                reads = 8*int(p["terms"])
            require(int(x["insns"])==expected,"instruction count "+tag)
            require(int(x["work_read_B"])==reads and int(x["work_write_B"])==work,"traffic "+tag)
        for k in ("2","4"):
            for a,b in PAIRS:
                first,second = book[a+k],book[b+k]
                dt = int(first["terms"])-int(second["terms"])
                dg = int(first["groups"])-int(second["groups"])
                gap = int(counts[c,"full",a+k]["insns"])-int(counts[c,"full",b+k]["insns"])
                require(dt<=0 and dg<=0 and gap==14*dg+4*dt,"prefix comparison "+c+a+b+k)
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
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="splice",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"splice",NAMES))
