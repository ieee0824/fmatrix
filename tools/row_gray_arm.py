"""Replay the two-bit candidates and charge every intermediate output access."""
from row_book_arm import reservation as book_reservation
from row_gray_plan import (ROOT,NAMES,CONTROLS,SOURCES,SMOKE,WALKS,FIXTURES,read,output,
                           digest,source,require)
from row_peel_arm import options
from row_states_arm import measure
from row_trit_arm import shape
from trit_book_review import cost


def jobs_for(smoke=False,offline=False,saved=False):
    jobs = {}
    plans = iter(read(ROOT/"plans.csv"))
    panels = read(ROOT/"cases.csv")
    for r,(previous,old) in zip(panels,source(),strict=True):
        c,m = r["case"],int(r["m"])
        require(r==previous and c not in jobs,"original operands")
        if not offline:
            f = (FIXTURES/(c+".pmm1")).read_bytes()
            require(digest(f)==r["frame"] and len(f)==int(r["frame_B"]),"changed packet "+c)
        book = {n:next(plans) for n in NAMES}
        for n,p in book.items():
            require(c==p["case"] and n==p["method"] and int(p["passes"])>0,"order")
            left,work = int(p["left_B"]),int(p["work_B"])
            if n in CONTROLS:
                orig = old[c,n]
                require(all(orig[k]==p[k] for k in ("left_B","work_B","left_sha","terms"))
                        and cost(r,orig)["total"]==int(p["kernel"]),"control changed")
                p["updates"] = orig["updates"]
            else:
                require(0<left<=32*m and len(p["left_sha"])==64 and int(p["kernel"])>0,"representation")
                if n!="walk20":
                    require(0<work<=(2048 if n.endswith("2") else 4096),"table cap")
                if n.startswith("walk"):
                    g = WALKS[n][0]
                    require(work==648*g and int(p["passes"])==(31+g)//g,"walk passes")
                if not n.startswith("skip"):
                    require(left==m*(30 if n.startswith("tri") else 32),"fixed width")
        if not smoke or c in SMOKE:
            jobs[c] = book,r
    require(len(panels)==56 and len(jobs)==(4 if smoke else 56) and next(plans,None) is None,"roster")
    return jobs


# Fixed entry, argument, alignment and tail dispatch instructions, measured
# with the indicated Go toolchain. The kernel model in plans.csv excludes
# this constant term and includes building every single lookup table.
WRAPPERS = dict(mask2=118,mask4=122,skip2=156,skip4=126,walk2=115,walk4=115,
                walk20=115,delta2=122,delta4=124,tri2=122,tri4=121)


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"record count")
    previous = {(v["case"],v["method"]):v for folder in SOURCES
                for v in read(folder/"arm/counts.csv") if v["phase"]=="full"}
    for c,items in jobs.items():
        book,row = items
        m = int(row["m"])
        for n,p in book.items():
            tag = c+" "+n
            left,work = shape(n,items)[:2]
            setup,x = (counts[c,k,n] for k in ("setup","full"))
            for y in (setup,x):
                require((int(y["m"]),int(y["k"]),int(y["left_B"]),int(y["work_B"]))==(m,128,left,work)
                        and int(y["insns"])>0,"shape "+tag)
            require(int(x["allocated_B"])==0 and int(setup["dst_write_B"])==0
                    and int(setup["dst_read_B"])==0,"memory "+tag)
            if n in CONTROLS:
                require(int(setup["allocated_B"])==book_reservation(n,items),"control arena "+tag)
                for k in ("insns","loads","stores","read_B","write_B","work_read_B","work_write_B",
                          "dst_read_B","dst_write_B","bcc","taken","flips","arena_read_B"):
                    require(x[k]==previous[c,n][k],"control "+tag+" "+k)
                continue
            obj = 16 if n.startswith(("mask","walk")) else 24
            require(int(setup["allocated_B"])==((left+7)&~7)+obj,"arena "+tag)
            require(int(x["insns"])==int(p["kernel"])+WRAPPERS[n],"kernel "+tag)
            # Each intermediate output holds four signed halfwords. All
            # slots are rewritten as many times as they are reused.
            carry = 8*m*(int(p["passes"])-1)
            writes = 4096 if n.startswith(("mask","skip")) else 32*81*8 if n in WALKS else (9+42*27)*8
            require(int(x["dst_read_B"])==carry and int(x["dst_write_B"])==16*m+carry
                    and int(x["work_read_B"])==8*int(p["terms"]) and int(x["work_write_B"])==writes,
                    "traffic "+tag)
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
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="gray",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"gray",NAMES))
