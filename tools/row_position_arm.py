"""Generate three physical orders, then check identical grouped selector streams on ARM1176."""
from hashlib import sha256
from struct import pack

from armprobe.report import require
import ahead512_words as ahead
import pairs512_review as review
import rotate512_words as rotate4
import rotate3_512_words as rotate3
import row_pairs512_arm as pairs
from row_pairs512_arm import arbor, oracle, output, read, thread
from row_peel_arm import options
from row_states_arm import measure

ROOT = pairs.ROOT.parent/"position"
ORIGINS = tuple("pairs512-"+x for x in """
corpus-uci-tic corpus-uci-mushroom corpus-uci-nursery corpus-uci-connect corpus-uci-chess
corpus-mnist-0 corpus-mnist-1 corpus-mnist-2 corpus-mnist-4 corpus-mnist-6
alternating-piece1-4093 held-few-4093 held-cloud-4093 held-iid-4093
""".split())
ORDERS = ("original","near","far")
CONTROLS = ("dense","word4","sized","bridge")
PACKERS = ("four","oldtop","serial","half","top","join8","rotate4","rotate-old3","rotate3","ahead")
NAMES = CONTROLS+PACKERS
SAME = {"rotate4":"four","rotate-old3":"oldtop","rotate3":"top","ahead":"serial"}
GROUPED = ("half","top","rotate3","join8")
SMOKE = ORIGINS[0],ORIGINS[1],ORIGINS[5],ORIGINS[10],ORIGINS[-1]


def digest(data):
    return sha256(data).hexdigest()


def reorder(data,offset,stride,order):
    return b"".join(data[offset+stride*i:offset+stride*(i+1)] for i in order)


def frame(data,row,expanded,mode):
    """Change A and the reference C, preserving B, alignment and all metadata."""
    m = int(row["m"])
    require(m==len(expanded),"row count")
    sizes = list(map(len,expanded))
    order = review.permutation(sizes,mode)
    require(sorted(order)==list(range(m)) and all(i//256==j//256 for i,j in enumerate(order)),
            "order not a tile permutation")
    grouped = []
    gap = adjacent = 0
    for i in range(0,m,256):
        part = order[i:i+256]
        widths = [sizes[j] for j in part]
        ranked = sorted(part,key=sizes.__getitem__)
        require(ranked==sorted(range(i,i+len(part)),key=sizes.__getitem__),"unstable group")
        grouped.extend(ranked)
        dist,count = review.distance(widths)
        gap += dist
        adjacent += count
    end = 64+128*m
    start = end+512
    dest = start+16*m
    result = data[:64]+reorder(data,64,128,order)+data[end:start]+reorder(data,start,16,order)+data[dest:]
    c = "position-"+mode+"-"+row["source"]
    path = arbor.FIXTURES/(c+".pmm1")
    if not path.exists():
        with path.open("xb") as out:
            out.write(result)
    require(path.read_bytes()==result,"stale frame "+c)
    # Include lengths to make this a digest over rows, not just concatenated terms.
    stream = b"".join(pack("<B"+"H"*sizes[i],sizes[i],*expanded[i]) for i in grouped)
    meta = {k:row[k] for k in ("m","k","degree","nnz","minimum","maximum","source","recipe_sha","hint","extra","after")}
    r = dict(case=c,**meta,band=mode,inputs=digest(result[64:start]),answer=digest(result[start:dest]),
             frame=digest(result),permutation=digest(pack(f"<{m}H",*order)),stream=digest(stream),
             distance=gap,adjacent=adjacent,last=sizes[order[-1]])
    return result,{k:str(v) for k,v in r.items()},[expanded[i] for i in order]


def plans(data,row,wide):
    c = row["case"]
    panel = thread.oracle.unpack_frame(data,row)
    bridge,raw = thread.oracle.pack(panel,"bridge",thread.steps(panel.rows,"greedy"))
    thread.oracle.Decoder(panel).check(raw,bridge)
    source = pairs.plan(c,row,wide)
    pairs.validate(row,source)
    out = {name:source[name] for name in PACKERS if name not in SAME}
    old = list(map(len,panel.rows))
    widths = list(map(len,wide))
    for name,other in SAME.items():
        p = out[other]
        if name=="ahead":
            cost = ahead.scan_cost(widths)
        else:
            lhs,cost,_,_,_ = (rotate4 if name=="rotate4" else rotate3).diagnostics(
                widths if name=="rotate3" else old)
            require(lhs==int(p["scan"]),c+" "+name+" alternate reference")
        out[name] = dict(p,method=name,scan=str(cost))
    return {k:str(v) for k,v in bridge.items()},out


def validate(row,book,bridge):
    require(tuple(book)==PACKERS and bridge["case"]==row["case"] and bridge["method"]=="bridge" and
            0<=int(row["hint"])-int(bridge["terms"])<=128*int(bridge["copies"]) and
            int(bridge["opened"])==0,"control stream")
    for name,p in book.items():
        orig = SAME.get(name,name)
        t = "hint" if orig in ("four","oldtop") else "after"
        require(p["case"]==row["case"] and p["method"]==name and p["terms"]==row[t] and
                p["backing_B"]==p["left_B"] and 0<=int(p["pairs"])<=383 and
                len(bytes.fromhex(p["sha256"]))==32 and 0<int(p["scan"]),"plan fields")
        if name not in SAME:
            continue
        q = book[orig]
        require(all(q[k]==v for k,v in p.items() if k not in ("method","scan")),"stream alias")
        z,g,g0,g12 = (int(p[k]) for k in ("zeros","groups","empty_groups","short_groups"))
        inc = int(p["scan"])-int(q["scan"])
        if name=="ahead":
            require(inc==1+2*z+2*(int(row["last"])>0),"last position cost")
        elif name=="rotate4":
            require(0<=inc<=5*(g-g0-g12) and inc%5==0,"four-word rotation")
        else:
            require(inc==5*(g-g0-g12),"triple rotation")


def compare(ordered,source):
    require(tuple(ordered)==ORDERS,"order list")
    items = ordered["original"]
    m = int(items[1]["m"])
    base = m//2
    require(int(ordered["near"][1]["distance"])==int(ordered["near"][1]["adjacent"])==base and
            base<=int(items[1]["distance"])<=int(ordered["far"][1]["distance"]),"rank gap bounds")
    for mode,r in ordered.items():
        row,book = r[1],r[6]
        require(row["case"]=="position-"+mode+"-"+source[1]["source"] and row["band"]==mode and
                row["stream"]==items[1]["stream"] and 0<=int(row["last"])<=128 and
                all(row[k]==v for k,v in source[1].items() if k in row and k not in
                    ("case","band","inputs","answer")),"frame identity")
        require(all(len(bytes.fromhex(row[k]))==32 for k in
                    ("permutation","inputs","answer","stream","frame")),"bad digest")
        if mode=="original":
            require(all(row[k]==source[1][k] for k in ("inputs","answer")),"original frame")
            for name in PACKERS:
                if name not in SAME:
                    require(all(v==source[6][name][k] for k,v in book[name].items() if k!="case"),
                            "original layout")
            require(r[5]["bridge"]["sha256"]==source[5]["bridge"]["sha256"],"original bridge")
        for name in PACKERS:
            skip = ("case","sha256","scan") if name=="ahead" else ("case","sha256")
            require(all(v==items[6][name][k] for k,v in book[name].items() if k not in skip),
                    "changed groups "+name)


def jobs_for(smoke=False,offline=False,saved=False):
    sources = pairs.jobs_for(offline=True)
    use = SMOKE if smoke else ORIGINS
    cache = offline or saved
    if cache:
        cases = iter(read(ROOT/"cases.csv"))
        records = iter(read(ROOT/"plans.csv"))
        bridges = iter(read(ROOT/"bridge.csv"))
    else:
        stream = oracle.fixtures(set(use))
    out = {}
    for origin in use:
        source = sources[origin]
        if not cache:
            c,_,_,expanded = next(stream)
            require(c==origin,"source order")
            data = (arbor.FIXTURES/(origin+".pmm1")).read_bytes()
        ordered = {}
        for mode in ORDERS:
            if cache:
                row = next(cases)
                bridge = next(bridges)
                book = {name:next(records) for name in PACKERS}
                if not offline:
                    raw = (arbor.FIXTURES/(row["case"]+".pmm1")).read_bytes()
                    require(digest(raw)==row["frame"],"bad fixture")
            else:
                raw,row,wide = frame(data,source[1],expanded,mode)
                bridge,book = plans(raw,row,wide)
            validate(row,book,bridge)
            ordered[mode] = (source[0],row,*source[2:5],{"bridge":bridge},book)
            out[row["case"]] = ordered[mode]
        compare(ordered,source)
    if cache:
        require(all(next(v,None) is None for v in (cases,records,bridges)),"excess rows")
    require(len(out)==3*len(use),"roster size")
    return out


def shape(name,items):
    return pairs.shape(SAME.get(name,name),items)


# Fixed Go dispatch and table setup, after subtracting 24 for nonempty
# pairs and 14 per pair. Calibrated on the three-case smoke run.
FIXED = dict(zip(PACKERS,(1585,1587,1585,1587,1589,1585,1587,1584,1588,1587),strict=True))
INVARIANT = ("insns","loads","stores","read_B","write_B","work_read_B","work_write_B","bcc","taken")


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"missing phase")
    base = {(r["case"],r["method"]):r for r in read(pairs.ROOT/"arm/counts.csv") if r["phase"]=="full"}
    streams = {}
    for c,items in jobs.items():
        row = items[1]
        m = int(row["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                require(int(x["insns"])>0 and int(x["dst_read_B"])==0 and
                        tuple(int(x[k]) for k in ("m","k","left_B","work_B"))==(m,128,left,work),
                        f"{c} {name} {phase} layout")
                if phase=="setup":
                    size = int(x["allocated_B"])
                    require(size>=left and not int(x["dst_write_B"]),"setup bounds")
                    if name in PACKERS:
                        require(size==pairs.arena(name,items[6][name],m),"allocation "+name)
                    if name=="bridge":
                        require(size==thread.arena(name,items),"bridge capacity")
                    continue
                require(not int(x["allocated_B"]) and int(x["dst_write_B"])==16*m,"output writes")
                if name in CONTROLS[:3]:
                    ref = base["pairs512-"+row["source"],name]
                    require(all(int(x[k])==int(ref[k]) for k in INVARIANT),"control "+c+" "+name)
                    continue
                if name=="bridge":
                    y = items[5][name]
                    d = int(items[2]["center"]["pairs"])
                    reads = 2*d+m-int(y["copies"])+int(y["terms"])
                    cost = int(y["scan"])+1631+19*(d>0)+14*d
                else:
                    y = items[6][name]
                    d,z,g0 = (int(y[k]) for k in ("pairs","zeros","empty_groups"))
                    reads = 2*d+m+int(y["terms"])-(0 if name in ("serial","ahead") else z-g0)
                    cost = int(y["scan"])+FIXED[name]+24*(d>0)+14*d
                require(int(x["work_write_B"])==work and int(x["work_read_B"])==8*reads,
                        "right table "+c+" "+name)
                require(int(x["insns"])==cost,f'{c} {name} {x["insns"]} != {cost}')
                if name in GROUPED:
                    signature = tuple(int(x[k]) for k in INVARIANT+("flips","model_mispredict"))
                    require(streams.setdefault((name,row["source"]),signature)==signature,
                            "unstable grouped scan")
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"cases.csv",(x[1] for x in jobs.values()),args.check)
        output(ROOT/"bridge.csv",(x[5]["bridge"] for x in jobs.values()),args.check)
        output(ROOT/"plans.csv",(p for x in jobs.values() for p in x[6].values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        data = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in data}
        require(len(counts)==len(data),"duplicate rows")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="position",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"position",NAMES))
