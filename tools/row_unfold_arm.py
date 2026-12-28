"""Audit bounded splitting and optional word reads using the original unsigned and signed controls."""
from itertools import product

from armprobe.report import require
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
import row_thread_arm as thread
from row_thread_arm import read, arbor, ribbon, oracle
from unfold_bound import blocks
from unfold_cost import Price, best_plan, step_cost

ROOT = ribbon.ROOT.parent/"unfold"
CONTROLS = ("dense","index","word4","word-rot","sized","choose","cross","greedy","expand","reed","bridge")
PACKERS = ("free","one","bank","price","round8","round","pad3","pad7","pad")
NAMES = CONTROLS+PACKERS
PRICED = {"price":"same","round8":"short","round":"all"}
PAD = {"pad3":3,"pad7":7,"pad":123}
CONTRASTS = (("round","round8"),("pad","pad7"))


def capacity(m,t,d,name):
    start = (20+2*d)&~3
    size = m+t
    if d and name in PRICED:
        return start+size+min(5*m//2,2*t)
    if d and name in PAD:
        size += min(m,t//3)
    if d and name=="free":
        size += 3*m//4
    return start+(min(size,4*t+2*((m+31)//32)) if d or t<128 else size)


def local_law():
    # A winning group must beat every proper partition when the feasibility
    # intervals are shortened to that group's width. These proper partitions
    # remain available with any wider original interval. Ties lose to the
    # shorter final segment in the prefix DP.
    for policy,target in (("same",[0,3,4,10]),("short",[1,3,5,9])):
        maxima = []
        for n in range(1,5):
            largest = -1
            for ts in product(range(1,9),repeat=n):
                lo = max(ts)
                widths = [lo]
                if policy=="short" and n!=4 and lo%4==3:
                    widths.append(lo+1)
                for w in widths:
                    rows = [bytes([j])*t for j,t in enumerate(ts)]
                    path = best_plan(rows,[w]*n,policy)
                    if len(path)==1 and path[0].w==w:
                        delta = 1+n*w-n-sum(ts)
                        largest = max(largest,delta)
                        require(delta<=min(5*n//2,2*sum(ts)),"winning group too large")
            maxima.append(largest)
        require(maxima==target,"reservation bound")


def segment(p,name):
    # Each length and selector in this implementation comes from scalar
    # replay. Compare the resulting stream hash with the separate Go writer.
    if name in PACKERS[:3]:
        return blocks(p.rows,p.weights,mode="bank-one" if name=="bank" else name)
    if any(len(ids)==128 for ids in p.rows):
        return [oracle.PLAIN[len(ids)] for ids in p.rows]
    out = []
    for i in range(0,len(p.rows),32):
        part = p.rows[i:i+32]
        if name in PRICED:
            out.extend(best_plan(part,p.weights[i:i+32],PRICED[name]))
        else:
            opened = [oracle._open(ids,len(ids)+1,p.pairs)
                      if len(ids)%4==3 and len(ids)<=PAD[name] and ids[-1]>=128 else ids
                      for ids in part]
            out.extend(oracle.decide(opened,p.weights[i:i+32],"greedy"))
    return out


def plans(c,row):
    p = oracle.unpack_frame((arbor.FIXTURES/(c+".pmm1")).read_bytes(),row)
    decoder = oracle.Decoder(p)
    m = len(p.rows)
    data = {}
    wide = sum(8<len(ids)<127 and len(ids)%4==3 and ids[-1]>=128 for ids in p.rows)
    for name in PACKERS:
        path = segment(p,name)
        r,left = oracle.pack(p,name,path)
        decoder.check(left,r)
        r.update(backing_B=capacity(m,int(row["hint"]),len(p.pairs),name),
                 price=sum(map(step_cost,path)),wide=wide)
        data[name] = {k:str(x) for k,x in r.items()}
    return data


def validate(c,job,book):
    row = job[1]
    m,t,d = int(row["m"]),int(row["hint"]),int(job[2]["center"]["pairs"])
    require(tuple(book)==PACKERS,"packing order")
    for name,r in book.items():
        p = lambda k:int(r[k])
        require((r["case"],r["method"])==(c,name) and len(bytes.fromhex(r["sha256"]))==32,
                "case labels")
        require(p("left_B")==((20+2*d)&~3)+p("terms")+p("groups")+p("repeats") and
                p("terms")==4*p("words")+p("tails") and p("repeats")<=p("copies")<=31*p("repeats") and
                p("groups")==p("repeats")+p("plain")+p("lines")+p("crosses") and
                p("left_B")<=p("backing_B")==capacity(m,t,d,name),"physical length "+c+" "+name)
        price = Price(**{k:p(k) for k in Price.__annotations__ if k!="m"},m=m)
        require(price.cost==p("price") and p("wide")==int(book["free"]["wide"]) and
                0<=p("wide")<=m,"price or eligible count")
    get = lambda key,name:int(book[name][key])
    require(int(job[4]["expand"]["scan"])<=get("scan","free")<=get("scan","bank")<=get("scan","one"),
            "block scan bounds")
    require(get("price","round")<=get("price","round8")<=get("price","price")<=get("price","free"),
            "price monotonicity")
    for a,b in CONTRASTS:
        w = get("wide",a)
        for key,unit in (("price",-8),("scan",4),("left_B",1),("opened",1),("terms",1),("words",1),
                         ("tails",-3),("plain",0),("groups",0),("crosses",0),("lines",0),("copies",0)):
            require(get(key,a)-get(key,b)==unit*w,f"wide split delta {c} {a} {key}")
        require((book[a]["sha256"]==book[b]["sha256"])==(w==0),"empty contrast")


def jobs_for(smoke=False,offline=False,saved=False):
    jobs = thread.jobs_for(smoke,offline,True)
    source = read(ROOT/"plans.csv") if offline or saved else None
    store = {}
    if source is not None:
        for r in source:
            bank = store.setdefault(r["case"],{})
            require(r["method"] not in bank,"duplicate plan")
            bank[r["method"]] = r
        require(set(store)==set(jobs),"fixture roster")
    out = {}
    for c,job in jobs.items():
        book = store[c] if store else plans(c,job[1])
        validate(c,job,book)
        out[c] = (*job,book)
    return out


def shape(name,items):
    if name in PACKERS:
        return int(items[6][name]["left_B"]),int(items[2]["center"]["work_B"]),0,0,0
    return thread.shape(name,items[:6])


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"case count")
    def old(root):
        return {(r["case"],r["phase"],r["method"]):r for r in read(root/"arm/counts.csv")}
    base = old(thread.ROOT)
    other = old(ribbon.ROOT)
    for c,job in jobs.items():
        m,d = int(job[1]["m"]),int(job[2]["center"]["pairs"])
        for name in NAMES:
            left,work = shape(name,job)[:2]
            tag = c+" "+name
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                require(int(x["insns"])>0 and (int(x["m"]),int(x["k"]),int(x["left_B"]),
                        int(x["work_B"]))==(m,128,left,work) and not int(x["dst_read_B"]),"layout "+tag)
            setup,x = counts[c,"setup",name],counts[c,"full",name]
            require(not int(setup["dst_write_B"]) and not int(x["allocated_B"]) and
                    int(x["dst_write_B"])==16*m,"destination "+tag)
            if name in PACKERS:
                p = job[6][name]
                arena = 32+((int(p["backing_B"])+7)&~7)
                require(int(x["insns"])==1631+19*(d>0)+14*d+int(p["scan"]),"instructions "+tag)
                require(int(x["work_write_B"])==work and int(x["work_read_B"])==
                        8*(2*d+m-int(p["copies"])+int(p["terms"])),"table reads "+tag)
            else:
                source = base if name in thread.NAMES else other
                arena = int(source[c,"setup",name]["allocated_B"])
                for field in ("insns","loads","stores","read_B","write_B","bcc","taken",
                              "flips","model_mispredict","work_read_B","work_write_B"):
                    require(int(x[field])==int(source[c,"full",name][field]),f"{tag} {field}")
            require(int(setup["allocated_B"])==arena>=left,"reservation "+tag)
        for a,b in CONTRASTS:
            n = int(job[6][a]["wide"])
            for field,delta in (("insns",4),("work_read_B",8),("left_B",1),("work_write_B",0)):
                require(int(counts[c,"full",a][field])-int(counts[c,"full",b][field])==n*delta,
                        "long tail contrast "+c+" "+a+" "+field)
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"cases.csv",(v[1] for v in jobs.values()),args.check)
        output(ROOT/"plans.csv",(r for v in jobs.values() for r in v[6].values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="unfold",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"unfold",NAMES))
