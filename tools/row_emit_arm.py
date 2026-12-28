"""Measure full and staged 255-slot readers and a matched 511-slot control."""
from collections import Counter,defaultdict
from hashlib import sha256
from struct import unpack_from

from armprobe.report import require
from row_compact import read
from row_emit_plan import ROOT,READERS,METHODS,stage_rows
from row_match import FIXTURES
from row_order import output
from row_peel_arm import options
import row_reclaim_arm as prior
import row_ribbon_arm as ribbon
from row_states_arm import measure

CONTROLS = ("dense","index","word4","sized","bridge","half","fast-half","fast-top","top4","pack-reuse","expand")
NAMES = CONTROLS+READERS


def stage_data(root=ROOT):
    bank = defaultdict(list)
    for r in read(root/"stages.csv"):
        bank[r["case"],r["task"]].append(r)
    for (c,task),seq in bank.items():
        def decode(r):
            hist = Counter({int(t):int(n) for t,n in (v.split("=") for v in r["widths"].split())})
            return int(r["delta"]),hist
        for r,s in zip(seq,stage_rows(c,task,map(decode,seq)),strict=True):
            require(r=={k:str(v) for k,v in s.items()},"stage model")
    return bank


def check_frame(c,row,book):
    raw = (FIXTURES/(c+".pmm1")).read_bytes()
    m = int(row["m"])
    at = 64+128*m+512+((16*m+31)&~31)
    end = at+int(row["aux_B"])
    require(len(raw)==int(row["frame_B"])==(end+31)&~31 and not any(raw[end:]) and
            sha256(raw).hexdigest()==row["frame"] and
            sha256(raw[at:at+1088]).hexdigest()==row["recipe_sha"] and
            unpack_from("<I",raw,48)==(end-at,),"frame")
    sizes = unpack_from("<4I",raw,at+1088)
    at += 1104
    for task,size in zip(METHODS,sizes,strict=True):
        blob = raw[at:at+size]
        at += size
        for v in ("a","c"):
            p = book[task+"-"+v]
            require(size==int(p["packet_B"]) and sha256(blob).hexdigest()==p["packet_sha"],"packet")
    require(at==end,"trailing bytes")


def jobs_for(smoke=False,offline=False,saved=False):
    ref = prior.jobs_for(offline=True)
    saved_rows = iter(read(ROOT/"plans.csv"))
    bank = stage_data()
    jobs = {}
    for row,(source,x) in zip(read(ROOT/"cases.csv"),ref.items(),strict=True):
        c = row["case"]
        require(c=="emit-"+row["source"] and source=="reclaim-"+row["source"] and
                all(row[k]==v for k,v in x[1].items() if k not in ("case","frame")), "roster")
        book = {k:next(saved_rows) for k in READERS}
        for k,r in book.items():
            task = k.split("-")[0]
            ss = bank[c,task]
            field = "scan_a" if k.endswith("-a") else "scan_c"
            d = int(x[8]["top4"]["base"])+(int(row["extra"]) if task=="global" else 0)
            require(r["case"]==c and r["method"]==k and len(ss)==int(r["stages"])>0
                    and int(r["base"])==d and r["rows"]==row["m"]
                    and int(row["after"])<=int(r["terms"])<=int(row["remainder"])
                    and int(r["updates"])==sum(int(s["delta"])>0 for s in ss)
                    and int(r["commands"])==sum(int(s["delta"]) for s in ss)
                    and int(r["bodies"])==sum(int(s[field])+int(s["update"]) for s in ss)
                    and all(int(r[t])==sum(int(s[t]) for s in ss) for t in ("rows","groups","terms","zeros")),
                    "accounting "+c+" "+k)
            r["empty_groups"] = sum((int(s["zeros"])+255)//256 for s in ss)
        if smoke and row["source"] not in ("corpus-uci-tic","corpus-uci-mushroom","corpus-mnist-5",
                                           "alternating-piece1-509","held-cloud-509"):
            continue
        if not offline:
            check_frame(c,row,book)
        jobs[c] = x[0],row,*x[2:],book
    require(len(jobs)==(5 if smoke else 42) and len(bank)==42*5 and next(saved_rows,None) is None,"roster")
    return jobs


def shape(name,items):
    if name=="expand":
        return ribbon.shape(name,items[:5])
    if name in CONTROLS:
        return prior.shape(name,items[:9])
    p = items[9][name]
    return int(p["left_B"]),8*(129+int(p["base"])),0,0,0


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"case count")
    def ref(root):
        return {(x["case"],x["phase"],x["method"]):x for x in read(root/"arm/counts.csv")}
    old,ex = ref(prior.ROOT),ref(ribbon.ROOT)
    for c,items in jobs.items():
        row = items[1]
        m = int(row["m"])
        for name in NAMES:
            tag = c+" "+name
            left,work = shape(name,items)[:2]
            setup,x = (counts[c,k,name] for k in ("setup","full"))
            for y in (setup,x):
                require((int(y["m"]),int(y["k"]),int(y["left_B"]),int(y["work_B"]))==(m,128,left,work)
                        and int(y["insns"])>0 and not int(y["dst_read_B"]),"shape "+tag)
            require(int(x["allocated_B"])==0 and int(x["dst_write_B"])==16*m
                    and int(setup["dst_write_B"])==0,"output "+tag)
            if name in CONTROLS:
                data,pre = (ex,"sprout-") if name=="expand" else (old,"reclaim-")
                src = pre+row["source"]
                arena = int(data[src,"setup",name]["allocated_B"])
                for field in prior.compact.PRODUCT:
                    require(int(data[src,"full",name][field])==int(x[field]),tag+" changed "+field)
            else:
                p = items[9][name]
                d,n,h,u,t,z,g = (int(p[k]) for k in (
                    "base","commands","stages","updates","terms","zeros","empty_groups"))
                cap = left
                if name=="global":
                    cap += 2*((m+255*min(m,129))//256-int(p["groups"]))
                    require(left<=cap<=left+256,"global bound "+tag)
                arena = 24+((cap+7)&~7)
                # Loop and dispatch outside the three A32 kernels. Fixed
                # terms calibrated on this Go build, not a CPU cycle model.
                expected = 1611+24*bool(d)+14*d+54*h+21*u+int(p["bodies"])
                require(int(x["insns"])==expected,"instruction balance "+tag)
                require(int(x["work_read_B"])==8*(2*(d+n)+m+t-z+g)
                        and int(x["work_write_B"])==work+8*n,"table traffic "+tag)
            require(int(setup["allocated_B"])==arena>=left,"reservation "+tag)
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate counts")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="emit",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"emit",NAMES))
