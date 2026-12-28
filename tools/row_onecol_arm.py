"""Check four independent one-column products in one already-bounded frame."""
from row_onecol_plan import NAMES, ROOT, SOURCE, FIXTURES, digest, require, read, output
from row_peel_arm import options
from row_states_arm import measure
from row_trit_arm import shape

SMOKE = ("book-corpus-uci-tic","book-sign-509","book-uniform-509","hold-width43-1021")


def jobs_for(smoke=False,offline=False,saved=False):
    plans = iter(read(ROOT/"plans.csv"))
    jobs = {}
    for r,s in zip(read(ROOT/"cases.csv"), read(SOURCE/"cases.csv"), strict=True):
        c,m = r["case"],int(r["m"])
        require(c=="onecol-"+s["case"] and r["source"]==s["case"] and c not in jobs
                and all(r[k]==s[k] for k in ("m","k","nnz","band")),"case "+c)
        require(1<=m<=4096 and int(r["k"])==128 and int(r["aux_B"])==0
                and int(r["frame_B"])==576+128*m+((16*m+31)&~31),"frame size")
        if not offline:
            raw = (FIXTURES/(c+".pmm1")).read_bytes()
            end = 576+m*128
            require(len(raw)==int(r["frame_B"]) and digest(raw)==r["frame"]
                    and digest(raw[64:end])==r["inputs"] and digest(raw[end:end+m*16])==r["answer"],
                    "frame "+c)
        book = {n:next(plans) for n in NAMES}
        for n,p in book.items():
            left,work = shape(n,(book,r))[:2]
            require(p["case"]==c and p["method"]==n and len(p["left_sha"])==64
                    and int(p["calls"])==(1 if n.startswith("batch") else 4)
                    and int(p["kernel"])>0 and int(p["write"])==16*m and 0<left<=130*m,
                    "roster "+c+" "+n)
            if n in ("one","few","fewopt","pick","sample"):
                require(left<=32*m and work in (0,2048),"compressed cap")
            if n in ("pick","sample"):
                require(p["reader"] in ("one","fewopt") and p==dict(book[p["reader"]],method=n),"choice")
            if n in ("raw","padraw","batchraw"):
                require(left==2*m+int(r["nnz"]),"list")
        winner = min(("one","fewopt"),key=lambda k:(int(book[k]["kernel"]),int(book[k]["left_B"])))
        require(book["pick"]["reader"]==winner,"exact decision")
        if not smoke or r["source"] in SMOKE:
            jobs[c]=book,r
    require(len(jobs)==(len(SMOKE) if smoke else 56) and next(plans,None) is None,"input count")
    return jobs


def adapter(n,p,m):
    # Linked A32 dispatch residuals after subtracting the independently
    # priced kernels. Column transposition and scatter scale with m.
    if n.startswith("pad"):
        return 3776+48*m+10*n.endswith("five")
    if n.startswith("batch"):
        return 2590+38*m-5*n.endswith("five")
    if p["reader"]=="one":
        return 604 if int(p["left_B"])==24*m else 612
    if p["reader"] in ("few","fewopt"):
        return 664 if int(p["work_B"]) else 584
    return {"raw":380,"dense":576}[n]


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"case count")
    for c,items in jobs.items():
        book,row=items
        for n,p in book.items():
            tag=c+" "+n
            left,work=shape(n,items)[:2]
            a,x=(counts[c,phase,n] for phase in ("setup","full"))
            for y in (a,x):
                require((int(y["m"]),int(y["k"]),int(y["left_B"]),int(y["work_B"]))==
                        (int(row["m"]),128,left,work) and int(y["insns"])>0,"shape "+tag)
            obj=32 if p["reader"]=="one" or n=="dense" else 40
            require(int(a["allocated_B"])==((left+7)&~7)+obj and int(x["allocated_B"])==0
                    and not int(a["dst_read_B"]) and not int(a["dst_write_B"]),"allocation "+tag)
            for k,alt in (("dst_read_B","read"),("dst_write_B","write"),
                          ("work_read_B","table_read"),("work_write_B","table_write")):
                require(int(x[k])==int(p[alt]),k+" "+tag)
            require(int(x["insns"])==int(p["kernel"])+adapter(n,p,int(row["m"])),"kernel "+tag)
    return len(jobs)*len(NAMES)


if __name__=="__main__":
    args=options(__doc__,"onecol",NAMES)
    jobs=jobs_for(args.smoke,args.offline,args.saved)
    dest=ROOT/"arm/counts.csv"
    if args.plan:
        raise SystemExit
    if args.offline:
        rows=read(dest)
        counts={(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate trace")
    else:
        counts,_,_=measure(jobs,methods=NAMES,replay=False,experiment="onecol",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)
