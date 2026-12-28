"""Check physical-slot reuse, 3/4-item grouping and work-table traffic on ARM1176."""
from collections import Counter, defaultdict
from hashlib import sha256
from struct import pack, iter_unpack

from armprobe.report import require
from fourtop_words import scan_cost as fourtop
from pairs512_review import p4
from reclaim_table_words import table_cost
from rival_review_iv import center,entry,pack_words
import row_compact512_arm as compact
from row_compact512_arm import pairs
from row_match import FIXTURES
from row_order import output
from row_pairs512_arm import read
from row_peel_arm import options
from row_reclaim_plan import ROOT,patch
from row_states_arm import measure

CONTROLS = ("dense","index","word4","sized","bridge","triple","half","fast-half","fast-top")
OLD = ("four","old3","oldtop","old4top")
REUSED = ("reuse4","reuse3","top3","top4")
PACKERS = OLD+REUSED+("pack-old","pack-reuse")
NAMES = CONTROLS+PACKERS
AFTER = REUSED+("pack-reuse",)


def reserve(m,t):
    """Translate the piecewise Go bound including signed division toward zero."""
    l = (m+255)//256
    g = 2*compact.distinct(m,t)
    base = 4*m+t
    f = t-5*m
    trunc = lambda a,b: a//b if a>=0 else -((-a)//b)
    cap = min(129*m+min(8*l,g),base+min(93*l,g),base+trunc(f+16*l,4),
              base+trunc(f+180*l,16),base+trunc(f+680*l,32),base+trunc(125*m-t+20*l,4))
    if t<=5*m:
        cap = min(cap,(5*m+8*t+min(34*l,5*g))//5)
    return l+cap


def remap(rows,code):
    """Row-wise set replacements, independent of the block-oriented Go implementation."""
    cache = {}
    used = set()
    triples = tuple(iter_unpack("BBB",code))
    for x,y,z in triples:
        require(1<=x<y<=255 and 1<=z<=255 and used.isdisjoint((x,y,z)),"invalid program")
        used.add(z)
    for row in rows:
        key = tuple(row)
        if key not in cache:
            now = set(row)
            for x,y,z in triples:
                hit = x in now and y in now
                if hit:
                    now.remove(x)
                    now.remove(y)
                require(z not in now,"replacement would discard an old term")
                if hit:
                    now.add(z)
            cache[key] = tuple(sorted(now))
        yield cache[key]


def encode(rows,width,top):
    if not top:
        return pack_words(rows,width)
    body,tail = bytearray(),bytearray()
    bits = 8 if width==4 else 9
    for base in range(0,len(rows),256):
        groups = defaultdict(list)
        for i,row in enumerate(rows[base:base+256]):
            groups[len(row)].append((i,row))
        tail.append(len(groups))
        for t,group in sorted(groups.items()):
            tail.extend((entry(t,width),len(group)-1))
            for i,row in group:
                if t in (1,2):
                    body.extend(pack("<I",i<<24 | row[-1]<<9 | (row[0] if t==2 else 0)))
                    continue
                if t==0 or t>=width:
                    tail.append(i)
                slots = [0]*(-t%width)+list(row)
                if t==3 and width==4:
                    slots[0] = i
                for j in range(0,len(slots),width):
                    word = sum(slots[j+k]<<(k*bits) for k in range(width))
                    body.extend(pack("<I",word))
    return bytes(body+tail[::-1])


def group(rows):
    widths = list(map(len,rows))
    m = len(rows)
    count = Counter(widths)
    groups = Counter(t for i in range(0,m,256) for t in set(widths[i:i+256]))
    return dict(terms=sum(widths),zeros=count[0],ones=count[1],twos=count[2],
                words3=sum((t+2)//3 for t in widths),tiles=(m+255)//256,
                groups=sum(groups.values()),empty_groups=groups[0],
                short_groups=groups[1]+groups[2],scan4=p4(widths)[0])


def cost(stat,m,width,top):
    z,n1,n2,t,l,g,g0,g12,w = (int(stat[k]) for k in ("zeros","ones","twos","terms","tiles",
                                      "groups","empty_groups","short_groups","words3"))
    if width==4:
        return int(stat["scan4"])-top*(n1+2*n2)
    return 10+4*l+19*g-4*g0-7*g12+10*m-5*z+4*t+w-top*(n1+n2)


def plans(row,v,raw):
    d,_,old,_ = center(raw,row)
    m = len(old)
    at = 64+128*m+512+((16*m+31)&~31)
    payload = bytes.fromhex(v["hex"])
    base = raw[at+546:at+562+2*d]
    book = {}
    for names,code in ((OLD,b""),(REUSED,payload)):
        rows = list(remap(old,code))
        stat = group(rows)
        count = len(code)//3
        head = pack("<H",d+count)+base+code
        head += bytes(-len(head)%4)
        for name,width,top in zip(names,(4,3,3,4),(False,False,True,True),strict=True):
            encoded = encode(rows,width,top)
            scan = cost(stat,m,width,top)
            if width==4:
                require((scan,len(encoded))==(fourtop if top else p4)(list(map(len,rows))),"four cost")
            data = head+encoded
            r = dict(case=row["case"],method=name,base=d,writes=count,left_B=len(data),backing_B=len(data),
                     sha256=sha256(data).hexdigest(),scan=scan,table=table_cost(count),**stat)
            book[name] = {k:str(x) for k,x in r.items()}
    for fast,source in (("pack-old","four"),("pack-reuse","reuse4")):
        p = book[source]
        n = ((21+2*d+3*int(p["writes"]))&~3)+reserve(m,int(p["terms"]))
        book[fast] = dict(p,method=fast,backing_B=str(n))
    return book


def validate(row,book,prior):
    require(tuple(book)==PACKERS,"plan names")
    m = int(row["m"])
    d = int(prior["four"]["pairs"])
    for name,p in book.items():
        count = int(row["writes"]) if name in AFTER else 0
        n,cap = int(p["left_B"]),int(p["backing_B"])
        header = (21+2*d+3*count)&~3
        require(p["case"]==row["case"] and p["method"]==name and
                int(p["base"])==d and int(p["writes"])==count and
                int(p["table"])==table_cost(count) and 0<=count<=254 and (count==0 or d==127) and
                p["terms"]==row["remainder" if name in AFTER else "hint"] and
                len(bytes.fromhex(p["sha256"]))==32 and
                cap>=n>header and int(p["tiles"])==(m+255)//256,"reclaim shape "+name)
        if name in ("pack-old","pack-reuse"):
            src = book["four" if name=="pack-old" else "reuse4"]
            require(all(src[k]==v for k,v in p.items() if k not in ("method","backing_B")) and
                    cap==header+reserve(m,int(p["terms"])),"fast pack")
        else:
            require(n==cap,"row materialization")
        width = 3 if name in ("old3","oldtop","reuse3","top3") else 4
        require(cost(p,m,width,"top" in name)==int(p["scan"]),"unmatched scan")
        if name in OLD[:3]:
            require(all(prior[name][k]==p[k] for k in ("left_B","terms","sha256","scan")),"old stream")
    for a,b in zip(OLD,REUSED,strict=True):
        if not int(row["writes"]):
            require(all(book[a][k]==v for k,v in book[b].items() if k!="method"),"empty program")
    for a,b,c,d0 in (OLD,REUSED):
        q = book[a]
        require(int(book[d0]["left_B"])==int(q["left_B"])+2*int(q["ones"])+int(q["twos"]) and
                book[b]["left_B"]==book[c]["left_B"],"short positions")


def jobs_for(smoke=False,offline=False,saved=False):
    prior = compact.jobs_for(offline=True)
    saved_rows = iter(read(ROOT/"plans.csv")) if offline or saved else None
    jobs = {}
    for row,v,(source,x) in zip(read(ROOT/"cases.csv"),read(ROOT/"programs.csv"),prior.items(),strict=True):
        c = row["case"]
        require(v["case"]==c=="reclaim-"+row["source"] and source==v["source"] and
                row["writes"]==v["count"] and row["remainder"]==v["after"] and
                all(row[k]==value for k,value in x[1].items() if k not in ("case","recipe_sha")),
                "source and recipe metadata")
        if smoke and row["source"] not in ("corpus-uci-tic","corpus-uci-mushroom","corpus-mnist-0",
                                           "alternating-piece1-509","held-cloud-509"):
            continue
        if not offline:
            expect,h = patch((FIXTURES/(source+".pmm1")).read_bytes(),int(row["m"]),x[1],v)
            raw = (FIXTURES/(c+".pmm1")).read_bytes()
            require(raw==expect and h==row["recipe_sha"] and sha256(raw).hexdigest()==row["frame"],"frame")
        book = {name:next(saved_rows) for name in PACKERS} if saved_rows else plans(row,v,raw)
        validate(row,book,x[6])
        jobs[c] = x[0],row,*x[2:],book
    require(len(jobs)==(5 if smoke else 42) and
            (saved_rows is None or next(saved_rows,None) is None),"reclaim roster")
    return jobs


def shape(name,items):
    if name in CONTROLS:
        return compact.shape(name,items[:8])
    p = items[8][name]
    return int(p["left_B"]),8*(129+int(p["base"])),0,0,0


def verify(jobs,counts):
    """Reconcile each full trace with the row stream, not just its output digest."""
    require(len(counts)==2*len(NAMES)*len(jobs),"case count")
    def reference(source):
        return {(r["case"],r["phase"],r["method"]):r for r in read(source/"arm/counts.csv")}
    refs = reference(pairs.ROOT)
    fast = reference(compact.ROOT)
    align = lambda n:(n+7)&~7
    for c,items in jobs.items():
        row,book = items[1],items[8]
        src = "pairs512-"+row["source"]
        m = int(row["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            ctrl = fast if name in ("fast-half","fast-top") else refs
            tag = c+" "+name
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                require((int(x["m"]),int(x["k"]),int(x["left_B"]),int(x["work_B"]))==(m,128,left,work)
                        and int(x["insns"])>0 and not int(x["dst_read_B"]),"shape "+tag)
            setup = counts[c,"setup",name]
            x = counts[c,"full",name]
            require(int(x["allocated_B"])==0 and int(x["dst_write_B"])==16*m and
                    int(setup["dst_write_B"])==0,"output "+tag)
            y = None
            if name in CONTROLS:
                arena = int(ctrl[src,"setup",name]["allocated_B"])
                y = ctrl[src,"full",name]
            else:
                p = book[name]
                d,count,terms = (int(p[k]) for k in ("base","writes","terms"))
                arena = 24+align(int(p["backing_B"]))
                if name.startswith("pack-"):
                    y = counts[c,"full","four" if name=="pack-old" else "reuse4"]
                else:
                    arena += align(4*(m+1))+align(2*terms)
                fixed = 1627 if d==0 else 1655 if d<127 else 1656 if not count else 1669
                expected = fixed+14*d+int(p["scan"])+int(p["table"])+int(name in ("top4","old4top"))
                require(int(x["insns"])==expected,"instructions "+tag)
                reads = 2*(d+count)+m+terms-int(p["zeros"])+int(p["empty_groups"])
                require(int(x["work_read_B"])==8*reads and int(x["work_write_B"])==work+8*count,
                        "table traffic "+tag)
            require(int(setup["allocated_B"])==arena and arena>=left,"reservation "+tag)
            if y is not None:
                for field in compact.PRODUCT:
                    require(int(x[field])==int(y[field]),f"{tag} changed {field}")
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"plans.csv",(v for x in jobs.values() for v in x[8].values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate counts")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="reclaim",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"reclaim",NAMES))
