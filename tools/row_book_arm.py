"""Account for the live table and every selector in the two signed dictionary readers."""
from struct import unpack_from

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
from row_trit_arm import SMOKE, reservation as control_reservation, shape
from row_book_plan import NAMES, CONTROLS, BASE, ORIGINAL, ROOT, TRIT, HEADER, digest
from trit_book_review import cost, selections


def check_frame(c,r,book):
    m = int(r["m"])
    raw = (FIXTURES/(c+".pmm1")).read_bytes()
    require(len(raw)==int(r["frame_B"]) and digest(raw)==r["frame"],"frame hash")
    aux = int(r["aux_B"])
    require(unpack_from("<3I",raw)==(0x314d4d50,len(raw),1) and
            unpack_from("<5I",raw,32)==(len(raw)-32,m,128,4,aux),"dimensions")
    end = 576+128*m
    at = end+((16*m+31)&~31)
    h = raw[at:at+aux]
    require(digest(raw[64:end])==r["inputs"] and digest(raw[end:end+16*m])==r["answer"]
            and len(h)==aux and not any(raw[at+aux:]),"operands")
    for idx,p in enumerate(book.values()):
        target = tuple(int(p[k]) for k in ("left_B","slots","updates","offset","hints_B"))
        require(unpack_from("<IHHII",h,16*idx)==target,"directory")
        _,_,d,s,n = target
        require(digest(h[s:s+4*d])==p["program_sha"] and digest(h[s+4*d:s+4*d+n])==p["hint_sha"],
                "program and hint digests")


def jobs_for(smoke=False,offline=False,saved=False):
    panels,plans = read(ROOT/"cases.csv"),iter(read(ROOT/"plans.csv"))
    previous = {(r["case"][5:],r["method"]):r for r in read(TRIT/"plans.csv")}
    previous.update({(r["case"][7:],r["method"]):r for r in read(TRIT.parent/"splice/plans.csv")})
    return roster(panels,plans,read(TRIT/"cases.csv"),previous,26,SMOKE if smoke else (),offline)


def roster(panels,plans,source,previous,total,subset,offline):
    jobs = {}
    for r,v in zip(panels,source,strict=True):
        c,m = r["case"],int(r["m"])
        size = int(r["aux_B"])
        require(1<=m<=4096 and int(r["k"])==128 and int(r["degree"])==0
                and HEADER<=size<=1<<20 and int(r["frame_B"])==
                576+128*m+((16*m+31)&~31)+((size+31)&~31),"case bounds")
        require((c==v["case"] if previous is None else c[5:]==v["case"][5:])
                and all(r[k]==v[k] for k in v
                if k not in ("case","aux_B","frame","frame_B")),"fixed operands")
        book = {n:next(plans) for n in NAMES}
        off = HEADER
        for n,p in book.items():
            require((p["case"],p["method"])==(c,n) and p["zero"]==book["csr"]["zero"],"sequence")
            cost(r,p)
            d,h = int(p["updates"]),int(p["hints_B"])
            require(0<=d<=4096 and 0<=h<=65536 and int(p["offset"])==off,"program span")
            off += 4*d+h
            if n in CONTROLS:
                require(d==0 and h==(2*m if n in ("ref2","ref4","mix2","mix4") else 0)
                        and int(p["slots"])==0 and int(p["dual"])==0,"signed control span")
                if previous is None:
                    continue
                prior = previous[c[5:],n]
                require(all(p[k]==prior[k] for k in prior if k not in ("case","plan_B","plan_sha")) and
                        p["hint_sha"]==prior["plan_sha"] and d==0 and h==int(prior["plan_B"]),"unchanged control")
            else:
                require((h>0)==n.startswith("lut"),"no row metadata for pair substitutions")
                if n in ORIGINAL:
                    require(all(book[ORIGINAL[n]][k]==p[k] for k in p if k not in ("method","offset")),
                            "control stream differs")
        require(off==size,"end of hints")
        if subset and v["case"] not in subset:
            continue
        if not offline:
            check_frame(c,r,book)
        jobs[c] = book,r
    require(len(panels)==total and len(jobs)==(len(subset) if subset else total)
            and next(plans,None) is None,"roster")
    return jobs


def reservation(n,items):
    if n in CONTROLS:
        return control_reservation(n,items)
    align = lambda x:(x+7)&~7
    p = items[0][n]
    # One owned image, temporary logical instructions and the plan object.
    return align(int(p["left_B"]))+align(4*int(p["updates"]))+32


WRAPPERS = dict(dense=302,csr=192,raw=107,split=146,half=154,ref2=160,ref4=154,mix2=166,mix4=168)


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"case count")
    for c,items in jobs.items():
        book,row = items
        m = int(row["m"])
        for n,p in book.items():
            tag = c+" "+n
            left,work = shape(n,items)[:2]
            setup,x = (counts[c,k,n] for k in ("setup","full"))
            require(int(x["allocated_B"])==0 and int(setup["allocated_B"])==reservation(n,items)>=left
                    and int(x["dst_write_B"])==16*m and not int(setup["dst_write_B"])
                    and not int(setup["dst_read_B"]),"memory "+tag)
            for y in (setup,x):
                require((int(y["m"]),int(y["k"]),int(y["left_B"]),int(y["work_B"]))==(m,128,left,work)
                        and int(y["insns"])>0,"shape "+tag)
            d,u,t = (int(p[k]) for k in ("updates","dual","terms"))
            # The update loop reads two 8-byte entries and stores one
            # result, or two sign variants. Recycled slots count each time.
            reads = dict(dense=1024*m,raw=0,csr=0).get(n,8*t+16*d)
            writes = work if n in CONTROLS else (1+u)*(1024+8*d)
            dispatch = WRAPPERS.get(n,137+2*u+10*(d>0))
            require(int(x["insns"])==cost(row,p)["total"]+dispatch,"instruction count "+tag)
            require(int(x["work_read_B"])==reads and int(x["work_write_B"])==writes
                    and int(x["dst_read_B"])==16*int(p["refs"])*(n in ("ref2","ref4")),"traffic "+tag)
        for a,b in ORIGINAL.items():
            for k in ("insns","work_read_B","work_write_B","left_B","work_B","dst_write_B"):
                require(counts[c,"full",a][k]==counts[c,"full",b][k],"same reader "+c+a+b+k)
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if args.plan:
        return
    output(ROOT/"selected.csv",selections(read(ROOT/"cases.csv"),read(ROOT/"plans.csv")),True)
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate count")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="book",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"book",NAMES))
