"""Trace the costs of tiled and contiguous sign passes in both orders."""
from row_signbands_plan import ROOT, NAMES, KINDS, SIZES, FIXTURES, digest, read, output, require, metadata
from row_peel_arm import options
from row_states_arm import measure
from row_trit_arm import shape

SMOKE=("independent-65","changes-256","eight-257","independent-1024","changes-4096")


def jobs_for(smoke=False,offline=False):
    panels=read(ROOT/"cases.csv")
    plans=iter(read(ROOT/"plans.csv"))
    jobs={}
    require([r["case"] for r in panels]==[f"signbands-{k}-{m}" for m in SIZES for k in KINDS],"panels")
    for r in panels:
        c,m=r["case"],int(r["m"])
        require(c==f'signbands-{r["band"]}-{m}' and int(r["k"])==128 and int(r["degree"])==0 and int(r["nnz"])==128*m
                and int(r["aux_B"])==0 and int(r["frame_B"])==576+128*m+((16*m+31)&~31),"shape")
        if not offline:
            data=(FIXTURES/(c+".pmm1")).read_bytes()
            end=576+128*m
            require(len(data)==int(r["frame_B"]) and digest(data)==r["frame"]
                    and digest(data[64:end])==r["inputs"] and digest(data[end:end+16*m])==r["answer"],
                    "input "+c)
        book={n:next(plans) for n in NAMES}
        for n,p in book.items():
            require(p["case"]==c and len(p["left_sha"])==64 and
                    all(p[k]==str(v) for k,v in metadata(n,m).items()),"plan "+c+" "+n)
        for s in ("2","4"):
            require(book["rows"+s]["left_sha"]==book["signs67"+s]["left_sha"],"control bytes")
        if not smoke or c.removeprefix("signbands-") in SMOKE:
            jobs[c]=book,r
    require(next(plans,None) is None and len(jobs)==(len(SMOKE) if smoke else 42),"roster")
    return jobs


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"count")
    for c,items in jobs.items():
        plans,row=items
        for n,p in plans.items():
            tag=c+" "+n
            left,work=shape(n,items)[:2]
            a,x=(counts[c,phase,n] for phase in ("setup","full"))
            for y in (a,x):
                require((int(y["m"]),int(y["k"]),int(y["left_B"]),int(y["work_B"]))==
                        (int(row["m"]),128,left,work) and int(y["insns"])>0,"shape "+tag)
            require(int(x["allocated_B"])==0 and not int(a["dst_read_B"]) and not int(a["dst_write_B"]),"allocation "+tag)
            for k,alt in (("dst_read_B","read"),("dst_write_B","write"),
                          ("work_read_B","table_read"),("work_write_B","table_write")):
                require(int(x[k])==int(p[alt]),k+" "+tag)
            # Go dispatch overhead from the smoke run, additional to
            # the independently derived ARM scan and builder prices.
            wrapper = 115 if n.startswith("signs") else 59+142*int(p["blocks"])
            obj = 24 if n.startswith("signs") else 32
            require(int(x["insns"])==int(p["kernel"])+wrapper,"cost "+tag)
            require(int(a["allocated_B"])==((left+7)&~7)+obj,"reserve "+tag)
    return len(jobs)*len(NAMES)


if __name__=="__main__":
    args=options(__doc__,"signbands",NAMES)
    jobs=jobs_for(args.smoke,args.offline)
    dest=ROOT/"arm/counts.csv"
    if args.plan:
        raise SystemExit
    if args.offline:
        rows=read(dest)
        counts={(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate trace")
    else:
        counts,_,_=measure(jobs,methods=NAMES,replay=False,experiment="signbands",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)
