"""Audit ternary reader costs and run complete PMM1 plans in both orders."""
from struct import unpack_from

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
from row_trit_plan import NAMES,PARENTS,ROUTES,ROOT,WIDE,digest

SMOKE = ("trit-corpus-uci-tic","trit-corpus-mnist-6","trit-sign-509","trit-echo-4093")


def check_frame(c,r,book):
    m = int(r["m"])
    raw = (FIXTURES/(c+".pmm1")).read_bytes()
    require(len(raw)==int(r["frame_B"]) and digest(raw)==r["frame"],"input fingerprint "+c)
    aux = int(r["aux_B"])
    require(unpack_from("<3I",raw)==(0x314d4d50,len(raw),1) and
            unpack_from("<5I",raw,32)==(len(raw)-32,m,128,4,aux),"dimensions")
    end = 576+128*m
    at = end+((16*m+31)&~31)
    h = raw[at:at+aux]
    require(digest(raw[64:end])==r["inputs"] and digest(raw[end:end+16*m])==r["answer"]
            and len(h)==aux and not any(raw[at+aux:]),"operands")
    require(unpack_from(f"<{len(book)}I",h)==tuple(int(p["left_B"]) for p in book.values()),"reservations")
    off = 4*len(book)
    for name,p in book.items():
        size = int(p["plan_B"])
        require(digest(h[off:off+size])==p["plan_sha"],"hint "+name)
        off += size
    require(off==len(h),"hint end")


def jobs_for(smoke=False,offline=False,saved=False):
    inputs,plans = read(ROOT/"cases.csv"),iter(read(ROOT/"plans.csv"))
    jobs = {}
    for r in inputs:
        c,m = r["case"],int(r["m"])
        require(1<=m<=4096 and int(r["k"])==128 and int(r["degree"])==0
                and int(r["aux_B"])==64+18*m and int(r["frame_B"])==
                576+128*m+((16*m+31)&~31)+((64+18*m+31)&~31),"case bounds")
        book = {n:next(plans) for n in NAMES}
        for n,p in book.items():
            g,t,d,rvs,z = map(int,(p[k] for k in ("groups","terms","refs","reverse","zero")))
            require((p["case"],p["method"])==(c,n) and 0<=rvs<=d<g<=m and 0<=t<=128*g
                    and 0<=z<=m and int(p["plan_B"])==2*m*(n in ROUTES+PARENTS),"header "+n)
            work = dict(dense=1024,csr=0,raw=0,split=1024).get(n,4096 if n in WIDE else 2048)
            size = dict(dense=128*m,csr=4*(m+t),raw=2*m+t,split=2*(m+t)).get(n,
                2+2*m+g+2*t if n in ROUTES else m+d+2*t)
            require(int(p["left_B"])==size and int(p["work_B"])==work,"layout "+n)
            if n not in ROUTES:
                require(g==m and not rvs and (n in PARENTS or not d and t==int(r["nnz"])),"rows")
        if smoke and c not in SMOKE:
            continue
        if not offline:
            check_frame(c,r,book)
        jobs[c] = book,r
    require(len(jobs)==(len(SMOKE) if smoke else 26) and next(plans,None) is None,"roster")
    return jobs


def shape(name,items):
    p = items[0][name]
    return int(p["left_B"]),int(p["work_B"]),0,0,0


def reservation(n,items):
    sizes,row = items
    m = int(row["m"])
    align = lambda x: (x+7)&~7
    if n=="dense":
        return ((128*m+8191)&~8191)+72
    if n=="csr":
        return align(4*m)+align(4*int(row["nnz"]))+80
    return align(int(sizes[n]["left_B"]))+24


# The scanner prices exclude Go's dispatch and alignment checks. The latter
# are fixed offsets calibrated on this particular linked experiment.
WRAPPER = dict(raw=107,split=146,half=154,wide=154,prev=160,ref2=160,ref4=154,
               straight=166,unique=166,step2=166,step4=164,path2=166,path4=168)
WRAPPER["ref-zero"] = 160


def body(n,p,m):
    t,r,g,z = (int(p[k]) for k in ("terms","refs","groups","zero"))
    if n=="raw":
        return 4+17*m+4*t
    if n=="split":
        return 315+4+15*m+4*t
    table = 1203 if n in WIDE else 616
    if n in ("half","wide"):
        return table+4+11*m+4*t-z
    if n in PARENTS+("ref-zero",):
        return table+4+13*m+4*t+5*r
    require(n in ROUTES,"route")
    return table+7+5*m+14*g+4*t


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"case count")
    for c,items in jobs.items():
        sizes,row = items
        m,f,nnz = (int(row[k]) for k in ("m","fours","nnz"))
        z = int(sizes["csr"]["zero"])
        require(0<nnz<=m*128 and 0<=nnz-4*f<=3*(m-z) and 0<=f<=32*(m-z),"csr tails")
        for n,p in sizes.items():
            tag = c+" "+n
            left,work = shape(n,items)[:2]
            setup,x = (counts[c,k,n] for k in ("setup","full"))
            require(int(x["allocated_B"])==0 and int(setup["allocated_B"])==reservation(n,items)>=left
                    and int(x["dst_write_B"])==16*m and not int(setup["dst_write_B"])
                    and not int(setup["dst_read_B"]),"memory "+tag)
            for y in (setup,x):
                require((int(y["m"]),int(y["k"]),int(y["left_B"]),int(y["work_B"]))==(m,128,left,work)
                        and int(y["insns"])>0 and int(p["zero"])==z,"shape "+tag)
            reads = 8*int(p["terms"]) if work else 0
            if n=="dense":
                expected,reads = 986+444*m,1024*m
            elif n=="csr":
                expected = 205+17*m+4*(m-z)+35*f+11*(nnz-4*f)
            else:
                expected = WRAPPER[n]+body(n,p,m)
            require(int(x["insns"])==expected,"instruction count "+tag)
            require(int(x["work_read_B"])==reads and int(x["work_write_B"])==work
                    and int(x["dst_read_B"])==16*int(p["refs"])*(n in PARENTS),"traffic "+tag)
        for a,b in (("step4","step2"),("step2","straight"),("unique","straight")):
            require(int(sizes[a]["terms"])<=int(sizes[b]["terms"]),"route bound "+c)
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
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="trit",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"trit",NAMES))
