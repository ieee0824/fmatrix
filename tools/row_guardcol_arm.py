"""Check exact and sampled selection on source and reordered one-column panels."""
from row_guardcol_plan import NAMES, ROOT, ORIGINAL, STRESS, SIZES, FIXTURES, digest, require, read, output
from row_peel_arm import options
from row_states_arm import measure
from row_trit_arm import shape
from row_onecol_arm import adapter

SMOKE = ("book-corpus-uci-tic","book-sign-509","book-uniform-509","hold-width43-1021",
         "marked-509","holes-509","front-509","stall-4096")


def jobs_for(smoke=False,offline=False,saved=False):
    plans = iter(read(ROOT/"plans.csv"))
    jobs = {}
    src = {r["source"]:r for r in read(ORIGINAL/"cases.csv")}
    controlled = {f"{tag}-{m}":m for m in SIZES for tag in STRESS}
    labels = set()
    for r,meta in zip(read(ROOT/"cases.csv"),read(ROOT/"decisions.csv"),strict=True):
        c,m,key = r["case"],int(r["m"]),r["source"]
        require(c=="guardcol-"+key and key not in labels,"case "+c)
        labels.add(key)
        if key in src:
            require(r["band"]=="source" and all(r[k]==src[key][k] for k in
                    ("m","k","nnz","inputs","answer","frame_B","frame")),"source "+c)
        else:
            require(r["band"]=="stress" and controlled.get(key)==m,"stress "+c)
        require(meta["case"]==c and int(meta["m"])==m and 1<=int(meta["stop"])<=m and
                1<=int(meta["blocks"])<=int(meta["stop"]) and int(meta["census_blocks"])==(m+127)//128,
                "stopping "+c)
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
            if n in ("one","fewopt","pick","sample","guard","census"):
                require(left<=32*m and work in (0,2048),"compressed cap")
            if n in ("pick","sample","guard","census"):
                require(p["reader"] in ("one","fewopt") and p==dict(book[p["reader"]],method=n),"choice")
            if n=="raw":
                require(left==2*m+int(r["nnz"]),"list")
        winner = min(("one","fewopt"),key=lambda k:(int(book[k]["kernel"]),int(book[k]["left_B"])))
        require(all(book[n]["reader"]==winner for n in ("pick","guard","census"))
                and meta["pick"]==winner and meta["sample"]==book["sample"]["reader"], "exact decision")
        require(4*int(meta["picked"])==int(book["pick"]["kernel"]) and
                4*int(meta["sampled"])==int(book["sample"]["kernel"]),"prices")
        if not smoke or r["source"] in SMOKE:
            jobs[c]=book,r
    require(labels==set(src)|set(controlled) and next(plans,None) is None and
            len(jobs)==(len(SMOKE) if smoke else 72),"input count")
    return jobs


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
    args=options(__doc__,"guardcol",NAMES)
    jobs=jobs_for(args.smoke,args.offline,args.saved)
    dest=ROOT/"arm/counts.csv"
    if args.plan:
        raise SystemExit
    if args.offline:
        rows=read(dest)
        counts={(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate trace")
    else:
        counts,_,_=measure(jobs,methods=NAMES,replay=False,experiment="guardcol",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)
