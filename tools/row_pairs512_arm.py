"""Count 8- and 9-bit selectors, aligned 16-bit offsets and four-row packs on ARM1176."""
from hashlib import sha256
from struct import pack

from armprobe.report import require
from four512_words import scan_cost
import pair_stream as oracle
from rival_review_iv import center, fixed, pack_words, unpack_words
from row_compact import read
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
from row_pairs512_plan import SIZE, payload
import row_thread_arm as thread
from row_sprout_arm import arbor

ROOT = thread.ROOT.parent/"pairs512"
CONTROLS = ("dense","index","word4","word-rot","sized","choose","bridge")
PACKERS = ("four","old3","empty3","oldtop","serial","half","triple","top","join8","save8","batch")
NAMES = CONTROLS+PACKERS
SMALL = ("four","old3","oldtop")
WIDE = ("serial","half")
TRIPLES = dict(old3="p3",oldtop="top",empty3="p3",triple="p3",top="top",join8="join8",save8="save8",batch="top")


def reserve(m,t):
    tiles = (m+255)//256
    groups = 0
    remaining = t
    for j in range(129):
        n = tiles-int(j>=m-256*(tiles-1))
        can = n if j==0 else min(n,remaining//j)
        groups += can
        remaining -= can*j
        if can<n:
            break
    return tiles+min(a*m+b*t+min(c*tiles,6*groups)
                     for a,b,c in ((519,0,12),(11,4,339),(7,5,19),(3,9,12)))//3


def offsets(rows,serial):
    data = bytearray()
    sizes = []
    for start in range(0,len(rows),256):
        tile = rows[start:start+256]
        if serial:
            sizes.extend(map(len,tile))
            order = tile
        else:
            groups = {}
            for i,row in enumerate(tile):
                groups.setdefault(len(row),[]).append(i)
            sizes.append(len(groups))
            order = []
            for t,ids in sorted(groups.items()):
                sizes.extend((t,len(ids)-1,*ids))
                order.extend(tile[j] for j in ids)
        for row in order:
            data.extend(pack(f"<{len(row)}H",*(8*j for j in row)))
    return bytes(data)+bytes(reversed(sizes))


def plan(c,rec,expanded):
    frame = (arbor.FIXTURES/(c+".pmm1")).read_bytes()
    m = int(rec["m"])
    at = 64+128*m+512+((16*m+31)&~31)
    book = frame[at:at+4*SIZE]
    base = book[2*SIZE:3*SIZE]
    d,_,old,_ = center(frame,rec)
    old = [tuple(row) for row in old]
    e = int(rec["extra"])
    require(d==base[0] and len(old)==len(expanded)==m,"old size")
    records = {}
    for name in PACKERS:
        prior = name in SMALL or name=="empty3"
        rows = old if prior else expanded
        count = d if name in SMALL else d+e
        head = pack("<H",count)+base[2:18+2*d]+book[10:10+2*(count-d)]
        if name not in WIDE:
            head += bytes(-len(head)%4)
        sizes = [len(v) for v in rows]
        t,z = sum(sizes),sizes.count(0)
        l = (m+255)//256
        sets = [set(sizes[i:i+256]) for i in range(0,m,256)]
        g,g0 = sum(map(len,sets)),sum(0 in x for x in sets)
        g12 = sum(len({1,2}&x) for x in sets)
        small = sizes.count(1)+sizes.count(2)
        special = bank = quad = 0
        if name in WIDE:
            buf = offsets(rows,name=="serial")
            if name=="serial":
                g = g0 = g12 = 0
                scan = 6+11*m+4*t
            else:
                scan = 7+4*l+11*g+g0+10*m-5*z+4*t
            require(len(buf)==2*t+m+(2*g+l if name=="half" else 0),"offsets")
        elif name=="four":
            buf = pack_words(rows,4)
            require(unpack_words(buf,m,4)==[list(r) for r in rows],"old bytes")
            scan = scan_cost(sizes)[1]
        else:
            mode = TRIPLES[name]
            stats,buf = oracle.measure(rows,count,mode,capture=True)
            g,special,bank,quad = (stats[k] for k in ("groups","special","bank","quad"))
            g12 = stats["check"]-g0
            # Replace the earlier modeled common headers by their emitted
            # costs. A short-group test was included twice for join/save.
            scan = stats["ops"]-fixed(count)+10-l-2*g0-g12-special
            if mode in ("join8","save8"):
                scan -= 2*(g0+g12)
            if mode in ("p3","top"):
                require(scan==10+4*l+19*g-4*g0-7*g12+10*m-5*z+4*t+
                        sum((w+2)//3 for w in sizes)-(small if mode=="top" else 0),"triple count")
        data = head+buf
        result = dict(case=c,method=name,left_B=len(data),sha256=sha256(data).hexdigest(),
                      backing_B=len(head)+reserve(m,t) if name=="batch" else len(data),
                      pairs=count,terms=t,zeros=z,short=small,groups=g,empty_groups=g0,
                      short_groups=g12,special=special,bank_rows=bank,quad_rows=quad,scan=scan)
        records[name] = {k:str(v) for k,v in result.items()}
    return records


def validate(row,book):
    require(tuple(book)==PACKERS,"plan order")
    m = int(row["m"])
    for name,p in book.items():
        d,t,z,s,g,g0,g12,j,b,q,scan,n,cap = (int(p[k]) for k in ("pairs","terms","zeros","short",
            "groups","empty_groups","short_groups","special","bank_rows","quad_rows","scan","left_B","backing_B"))
        require(p["case"]==row["case"] and t==int(row["hint" if name in SMALL+("empty3",) else "after"])
                and 0<=z+s<=m and 0<=d<=383 and len(bytes.fromhex(p["sha256"]))==32,"plan identity")
        require(d==int(book["four"]["pairs"])+(0 if name in SMALL else int(row["extra"])) and
                g>=g0+g12+j and g0<=(m+255)//256 and scan>0 and
                (j==0 or name in ("join8","save8")) and b%4==q%4==0 and 4*j<=b+q<=m,"plan counts")
        require(cap>=n>18+2*d and cap==(((21+2*d)&~3)+reserve(m,t) if name=="batch" else n),"retained bytes")
    for a,b in (("old3","oldtop"),("triple","top")):
        require(int(book[a]["scan"])-int(book[b]["scan"])==int(book[a]["short"]) and
                book[a]["left_B"]==book[b]["left_B"],"short position delta")
    require(book["old3"]["scan"]==book["empty3"]["scan"],"empty scan")
    require(all(book["batch"][k]==v for k,v in book["top"].items() if k not in ("method","backing_B")),"batch")


def jobs_for(smoke=False,offline=False,saved=False):
    jobs = thread.jobs_for(offline=offline,saved=True)
    cases = read(ROOT/"cases.csv")
    extra = read(ROOT/"extra.csv")
    keys = {"arbor-"+x["source"]:x for x in read(arbor.ROOT/"cases.csv")}
    bases = {x["case"]:bytes.fromhex(x["hex"])[2*SIZE:3*SIZE] for x in read(arbor.ROOT/"recipes.csv")}
    bank = {}
    if offline or saved:
        for p in read(ROOT/"plans.csv"):
            batch = bank.setdefault(p["case"],{})
            require(p["method"] not in batch,"duplicate plan")
            batch[p["method"]] = p
        require(list(bank)==[x["case"] for x in cases],"plan cases")
    only = {x["case"] for x in cases if "arbor-"+x["source"] in arbor.SMOKE} if smoke else None
    stream = None if bank else oracle.fixtures(only)
    out = {}
    for row,r,(old,items) in zip(cases,extra,jobs.items(),strict=True):
        c = row["case"]
        key = "arbor-"+row["source"]
        require(c==r["case"]=="pairs512-"+row["source"] and key in keys and
                all(v==row[k] for k,v in items[1].items() if k not in ("case","recipe_sha")),"case list")
        e,d,m = int(row["extra"]),int(r["base"]),int(row["m"])
        x = bytes.fromhex(r["hex"])
        require(len(x)==2*e==2*int(r["count"]) and r["after"]==row["after"] and
                d==int(items[2]["center"]["pairs"]),"extra count")
        aux = payload(int(row["hint"]),int(row["after"]),x,bases[key])
        require(sha256(aux).hexdigest()==row["recipe_sha"],"book hash")
        if smoke and key not in arbor.SMOKE:
            continue
        if stream is not None:
            case,_,total,expanded = next(stream)
            require(c==case and total==d+e,"expanded roster")
        if not offline:
            start = 64+128*m+512+((16*m+31)&~31)
            original = (arbor.FIXTURES/(old+".pmm1")).read_bytes()
            require((arbor.FIXTURES/(c+".pmm1")).read_bytes()==original[:start]+aux+original[start+len(aux):],
                    "changes outside the recipe")
        plans = bank[c] if bank else plan(c,row,expanded)
        validate(row,plans)
        require(int(plans["four"]["pairs"])==d,"base count")
        out[c] = (items[0],row,*items[2:],plans)
    require(len(out)==(len(arbor.SMOKE) if smoke else 42),"suite size")
    return out


def shape(name,items):
    if name in PACKERS:
        p = items[6][name]
        return int(p["left_B"]),8*(129+int(p["pairs"])),0,0,0
    return thread.shape(name,items[:6])


def arena(name,p,m):
    align = lambda v:(v+7)&~7
    base = 24+align(int(p["backing_B"]))
    return base if name=="batch" else base+align(4*(m+1))+align(2*int(p["terms"]))


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"missing trace")
    reference = {(r["case"],r["method"]):r for r in read(thread.ROOT/"arm/counts.csv")
                 if r["phase"]=="full"}
    for c,items in jobs.items():
        m = int(items[1]["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                require(int(x["insns"])>0 and (int(x["m"]),int(x["k"]),int(x["left_B"]),
                        int(x["work_B"]))==(m,128,left,work),f"{c} {name} {phase} shape")
                require(int(x["dst_read_B"])==0,"destination read")
                if phase=="setup":
                    require(int(x["allocated_B"])>=left and not int(x["dst_write_B"]),"setup data")
                    if name in PACKERS:
                        size = arena(name,items[6][name],m)
                        require(int(x["allocated_B"])==size,
                                f'{c} {name} arena {x["allocated_B"]} != {size}')
                    continue
                require(int(x["allocated_B"])==0 and int(x["dst_write_B"])==16*m,"destination")
                if name in PACKERS:
                    p = items[6][name]
                    d,t,z,g0 = (int(p[k]) for k in ("pairs","terms","zeros","empty_groups"))
                    reads = 2*d+t+m-(0 if name=="serial" else z-g0)
                    require(int(x["work_write_B"])==work and int(x["work_read_B"])==8*reads,
                            f'{c} {name} table {x["work_read_B"]} expected {8*reads}')
                    offset = int(x["insns"])-14*d-int(p["scan"])
                    # Non-scanner Go path (including the mode switch), table origin,
                    # 128 right rows and optional pair-loop entry. The 14 instructions
                    # per pair have been subtracted above.
                    dispatch = {"triple":1,"old3":2,"oldtop":2,"empty3":2,"batch":2,"join8":2}
                    expected = 1625+24*int(d>0)+dispatch.get(name,0)
                    require(offset==expected,f"{c} {name} fixed {offset} != {expected}")
                else:
                    ref = reference["sprout-"+items[1]["source"],name]
                    for f in ("insns","loads","stores","read_B","write_B","bcc","taken",
                              "work_read_B","work_write_B"):
                        require(int(x[f])==int(ref[f]),f"control {c} {name} {f} {x[f]} != {ref[f]}")
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"plans.csv",[x for v in jobs.values() for x in v[6].values()],args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="pairs512",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"pairs512",NAMES))
