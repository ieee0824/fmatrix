"""Trace the one-byte and five-trit readers with the unchanged left-only hints."""
from row_book_arm import reservation as book_reservation
from row_gray_arm import SMOKE as DEV
from row_narrow_plan import (ROOT, NAMES, GRAY, BYTE, FIXTURES, LABELS, FOLDERS, materials, baseline,
                             inherited, record, digest, read, output, require)
from row_peel_arm import options
from row_states_arm import measure
from row_trit_arm import shape

SMOKE = dict(narrow=DEV,bipolar=("bipolar-sign-509","bipolar-changes-1","bipolar-eight-8",
                                 "bipolar-independent-31","bipolar-changes-257"))


def jobs_for(smoke=False,offline=False,saved=False,*,family="narrow"):
    root = FOLDERS[family]
    names = LABELS[family]
    panels = read(root/"cases.csv")
    plans = iter(read(root/"plans.csv"))
    gray = {(p["case"],p["method"]):p for p in read(GRAY/"plans.csv")}
    jobs = {}
    for row,(original,old) in zip(panels,materials(family),strict=True):
        c,m = row["case"],int(row["m"])
        require(c not in jobs and row==original and int(row["k"])==128 and 1<=m<=4096,"panels")
        if not offline:
            f = (FIXTURES/(c+".pmm1")).read_bytes()
            require(len(f)==int(row["frame_B"]) and digest(f)==row["frame"],"frame "+c)
        book = {n:next(plans) for n in names}
        for n,p in book.items():
            tag = c+" "+n
            left,work = shape(n,(book,row))[:2]
            require(c==p["case"] and n==p["method"] and int(p["kernel"])>0 and int(p["passes"])>=1
                    and left>0 and 0<=work<=4096,"roster "+tag)
            require(int(p["write"])>=16*m and (n in ("dense","csr") or len(p["left_sha"])==64),
                    "footprint "+tag)
            previous = None
            if (c,n) in old:
                src = old[c,n]
                previous = record(c,n,baseline(row,src),src["left_sha"])
            elif (c,n) in gray:
                src = gray[c,n]
                previous = record(c,n,inherited(src,m),src["left_sha"])
            if previous is not None:
                require(p=={k:str(v) for k,v in previous.items()},"control "+tag)
            if n in BYTE:
                base = old[c,BYTE[n]]
                lists = (2-int(base["dual"]))*(1+(work>2048))
                require(int(base["terms"])==int(p["terms"]) and int(base["work_B"])==work and
                        left==4*int(base["updates"])+lists*m+int(p["terms"]),"byte "+tag)
            if n.startswith("escape"):
                require(int(p["peak"])<=32 and left<=32*m and work==2048 and int(p["refs"])<=m and
                        int(p["copies"])<=int(p["refs"]) and int(p["read"])==16*int(p["refs"]),"escape "+tag)
            if n.startswith(("five","signs")):
                stride = 26 if n.startswith("five") else 16 if n.startswith("signs4") else 20
                require(left==stride*m and int(p["read"])==8*m*(int(p["passes"])-1)
                        and int(p["write"])==16*m+int(p["read"]),"stride "+tag)
            p["updates"] = old[c,BYTE.get(n,n)]["updates"] if (c,BYTE.get(n,n)) in old else "0"
        if not smoke or c in SMOKE[family]:
            jobs[c] = book,row
    total = 56 if family=="narrow" else 26
    require(len(panels)==total and len(jobs)==(len(SMOKE[family]) if smoke else total)
            and next(plans,None) is None,"input count")
    return jobs


def reservation(n,items):
    if n=="dense":
        # append(nil, A...) uses Go size classes up to 32 KiB and
        # rounds to whole 8192-byte pages for all larger inputs.
        size = 128*int(items[1]["m"])
        if size<=32768:
            return {128:128,1024:1024,3968:4096,8064:8192,16256:16384}[size]+72
    if n in ("dense","csr","raw","ref2","ref4","mix2","mix4",*BYTE.values(),*BYTE):
        return book_reservation(n,items)
    left = int(items[0][n]["left_B"])
    obj = 16 if n.startswith(("mask","walk","escape")) else 24
    return ((left+7)&~7)+obj


# Fixed overhead of the guest, argument checks and Go dispatch. All
# per-element work, including short/long jumps, is in the kernel price.
WRAPPERS = dict(dense=302,csr=192,raw=107,ref2=160,ref4=154,mix2=166,mix4=168,
                mask2=118,mask4=122,skip2=156,skip4=126,walk2=115,walk4=115,
                delta2=122,delta4=124,tri2=122,tri4=121,five2=112,five4=112,
                signs42=115,signs44=115,signs672=115,signs674=115,escape=124,escaperef=124)


def dispatch(n,p):
    update = int(p["updates"])>0
    if n in BYTE.values():
        return 137+2*n.startswith("tdual")+10*update
    if n in BYTE:
        return 136+2*n.startswith("bytedual")+10*update+(int(p["work_B"])>2048)
    return WRAPPERS[n]


def verify(jobs,counts,*,family="narrow"):
    names = LABELS[family]
    require(len(counts)==2*len(jobs)*len(names),"case count")
    for c,items in jobs.items():
        book,row = items
        for n,p in book.items():
            tag = c+" "+n
            left,work = shape(n,items)[:2]
            setup,x = (counts[c,k,n] for k in ("setup","full"))
            for y in (setup,x):
                require((int(y["m"]),int(y["k"]),int(y["left_B"]),int(y["work_B"]))==
                        (int(row["m"]),128,left,work) and int(y["insns"])>0,"shape "+tag)
            require(int(setup["allocated_B"])==reservation(n,items) and int(x["allocated_B"])==0 and
                    not int(setup["dst_read_B"]) and not int(setup["dst_write_B"]),"arena "+tag)
            for key,attr in (("dst_read_B","read"),("dst_write_B","write"),
                             ("work_read_B","table_read"),("work_write_B","table_write")):
                require(int(x[key])==int(p[attr]),key+" "+tag)
            require(int(x["insns"])==int(p["kernel"])+dispatch(n,p),"cost "+tag)
    return len(jobs)*len(names)


def run(family,description):
    names = LABELS[family]
    args = options(description,family,names)
    jobs = jobs_for(args.smoke,args.offline,args.saved,family=family)
    if args.plan:
        return
    dest = FOLDERS[family]/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(p["case"],p["phase"],p["method"]):p for p in rows}
        require(len(counts)==len(rows),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=names,replay=False,experiment=family,roster=names,layout=shape)
    print("verified",verify(jobs,counts,family=family),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    run("narrow",__doc__)
