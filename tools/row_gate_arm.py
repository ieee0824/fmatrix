"""Hold the ordered selector stream fixed and change only row boundaries on ARM1176."""
from array import array
from collections import Counter,defaultdict
from functools import lru_cache
from hashlib import sha256
from struct import pack,pack_into,unpack_from

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
from row_strips_arm import binary_frame
import row_alternating_arm as alt

ROOT = alt.ROOT.parent/"gate"
NAMES = ("dense","index","word4","word-rot","early","pair","jump","prime",
         "mean","tail","shadow","flags","pull")
M = 4096
SLOTS = 1088
ORDERS = ("repeat","runs","mixed")
FOUR = ((3,5),(2,6),(1,7),(0,8),(2,4,4,6),(1,5,5,5),
        (1,1,1,1,4,8,8,8),(1,1,1,1,6,6,8,8),(1,1,1,1,6,6,6,10))
FIVE = ((4,4,4,8),(4,4,6,6),(3,7),(2,8),(1,9))
SMOKE = {"gate-flat-0","gate-four-35-runs","gate-four-c2-mixed","gate-flat-16","gate-ramp-525"}


def patterns():
    for w in (*range(10),12,16):
        yield f"gate-flat-{w}","flat",(w,),"repeat"
    for w in (3,4,5):
        for j in (1,2,3):
            yield f"gate-ramp-{100*w+25*j}","ramp",(w,)*(4-j)+(w+1,)*j,"mixed"
    for kind,rows in (("four",FOUR),("five",FIVE)):
        for i,row in enumerate(rows):
            key = "".join(map(str,row)) if len(row)<8 else f"c{i-5}"
            for order in ORDERS:
                yield f"gate-{kind}-{key}-{order}",kind,row,order


@lru_cache(maxsize=None)
def perm(n,panel):
    # No dependence on the iteration order or RNG of a Python installation.
    return tuple(sorted(range(n),key=lambda i:sha256(b"gate-20261228"+pack("<III",n,panel,i)).digest()))


def split_rows(widths,order):
    size = 8 if sum(widths)>8*len(widths) else 16
    base = widths*(size//len(widths))
    require(len(base)==size and sum(base)<=128,"oversized segment")
    for block in range(M//size):
        seq = base
        if order=="runs":
            seq = sorted(base)
        if order=="mixed":
            seq = [base[k] for k in perm(size,block)]
        ids = sorted(perm(128,block)[:sum(seq)])
        start = 0
        for t in seq:
            yield bytes(ids[start:start+t])
            start += t
        require(start==len(ids),"segment boundary")


def make(case,band,widths,order,materialize):
    rows = list(split_rows(widths,order))
    lengths = bytes(map(len,rows))
    ids = b"".join(rows)
    require(len(rows)==M and all(list(r)==sorted(set(r)) for r in rows),"unsorted row")
    left = bytearray(128*M)
    for i,row in enumerate(rows):
        for j in row:
            left[128*i+j] = 1
    rhs = array("b",[-128,127]+[((103*j+31*(j//13))%256)-128 for j in range(510)])
    frame = binary_frame(M,left,rhs)
    end = 64+128*M+512
    # Recompute the dense answers via the ordered IDs. Include all empty rows.
    for i,row in enumerate(rows):
        expected = tuple(sum(rhs[4*j+k] for j in row) for k in range(4))
        require(unpack_from("<4i",frame,end+16*i)==expected,"reference output")
    frame.extend(bytes(4*M))
    pack_into("<I",frame,4,len(frame))
    pack_into("<I",frame,32,len(frame)-32)
    pack_into("<I",frame,48,SLOTS)
    if materialize:
        path = FIXTURES/(case+".pmm1")
        if not path.exists():
            with path.open("xb") as out:
                out.write(frame)
        require(path.read_bytes()==frame,"different frame "+case)
    t = len(ids)
    q,r,o,h = (sum(f(x) for x in lengths) for f in
               (lambda x:x//4,lambda x:x%4,lambda x:x%2,lambda x:x>=4))
    mean = "prime" if t>=4*M else "early"
    tail = "prime" if 4*q>2*r+M else "early"
    return dict(case=case,m=M,k=128,degree=0,nnz=t,minimum=min(lengths),maximum=max(lengths),
                inputs=sha256(frame[64:end]).hexdigest(),answer=sha256(frame[end:end+16*M]).hexdigest(),
                band=band,order=order,pattern=" ".join(map(str,widths)),words=q,tails=r,odd=o,
                large=h,score=4*q-2*r-M,mean=mean,tail=tail,
                ids=sha256(ids).hexdigest(),widths=sha256(lengths).hexdigest(),
                parity=sha256(bytes(x&1 for x in lengths)).hexdigest(),frame=sha256(frame).hexdigest())


def validate(rows):
    require(len(rows)==63 and Counter(r["band"] for r in rows)=={"flat":12,"ramp":9,"four":27,"five":15},
            "gate roster")
    by_total = defaultdict(set)
    parity = defaultdict(set)
    for r,(case,band,pattern,order) in zip(rows,patterns(),strict=True):
        require((r["case"],r["band"],r["order"],r["pattern"])==
                (case,band,order," ".join(map(str,pattern))),"gate identity")
        lengths = list(split_rows(pattern,order))
        w = bytes(map(len,lengths))
        t,q,b = int(r["nnz"]),int(r["words"]),int(r["tails"])
        require(int(r["m"])==M and int(r["k"])==128 and t==4*q+b==sum(w) and
                (q,b,int(r["odd"]),int(r["large"]))==tuple(
                sum(fn(x) for x in w) for fn in (lambda x:x//4,lambda x:x%4,lambda x:x%2,lambda x:x>=4)),
                "term partition")
        require(r["widths"]==sha256(w).hexdigest() and r["ids"]==sha256(b"".join(lengths)).hexdigest()
                and r["parity"]==sha256(bytes(x&1 for x in w)).hexdigest(),"split stream")
        score = 4*q-2*b-M
        require(int(r["score"])==score and (r["mean"],r["tail"])==
                ("prime" if t>=4*M else "early","prime" if score>0 else "early"),"choice")
        by_total[t].add(r["ids"])
        if len(pattern)==8:
            parity[order].add(r["parity"])
    require(all(len(v)==1 for v in by_total.values()) and len(parity)==3 and
            all(len(v)==1 for v in parity.values()),"unmatched groups")
    require(all(len({r[k] for r in rows})==63 for k in ("case","inputs","widths","frame")),"duplicate")
    require(SMOKE<=set(r["case"] for r in rows),"smoke coverage")


def jobs_for(smoke=False,offline=False,saved=False):
    if offline or saved:
        rows = read(ROOT/"cases.csv")
        if saved:
            for r in rows:
                data = (FIXTURES/(r["case"]+".pmm1")).read_bytes()
                require(sha256(data).hexdigest()==r["frame"],"changed fixture")
    else:
        FIXTURES.mkdir(parents=True,exist_ok=True)
        rows = [make(*x,True) for x in patterns()]
    validate(rows)
    return {r["case"]:(None,r) for r in rows if not smoke or r["case"] in SMOKE}


def resolved(name,r):
    return r[name] if name in ("mean","tail") else name


def shape(name,items):
    r = items[1]
    name = resolved(name,r)
    if name in NAMES[:4]:
        return alt.shape(name,items)
    size = {"early":17,"pair":18}.get(name,20)
    return size+int(r["m"])+int(r["nnz"]),1032,0,0,0


def variable(name,r):
    m,t,q,b,h,o = (int(r[k]) for k in ("m","nnz","words","tails","large","odd"))
    if name in ("early","pair"):
        return 13*m+(12 if name=="early" else 11)*((t-o)//2)+5*o
    extra = {"jump":0,"prime":h,"shadow":h,"flags":h+m,"pull":h+2*m-o}
    return 13*m+19*q+5*b+extra[name]


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"incomplete gate counters")
    overhead = defaultdict(set)
    hist = defaultdict(set)
    for c,items in jobs.items():
        r = items[1]
        m,t = int(r["m"]),int(r["nnz"])
        for name in NAMES:
            key = resolved(name,r)
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                require(int(x["insns"])>0 and (int(x["m"]),int(x["k"]),int(x["left_B"]),
                        int(x["work_B"]))==(m,128,left,work),f"{c} {name} {phase} shape")
                require(int(x["dst_read_B"])==0,"destination read")
                if phase=="setup":
                    require(int(x["allocated_B"])>=left and not int(x["dst_write_B"]),"setup data")
                    continue
                require(int(x["allocated_B"])==0 and int(x["dst_write_B"])==16*m,"destination")
                if name in NAMES[:4]:
                    continue
                require(int(x["work_write_B"])==work and int(x["work_read_B"])==8*(t+m),"gate table")
                overhead[key].add(int(x["insns"])-variable(key,r))
                hist[r["band"],r["pattern"],key].add(int(x["insns"]))
                if name!=key:
                    ref = counts[c,phase,key]
                    for field in ("insns","loads","stores","read_B","write_B","work_read_B","work_write_B"):
                        require(int(x[field])==int(ref[field]),"changed scheduled path "+field)
    require(all(len(v)==1 for v in hist.values()),"order changed the instruction total")
    fixed = {"early":1586,"pair":1636,"jump":1636,"prime":1636,"shadow":1601,"flags":1601,"pull":1601}
    require(all(values=={fixed[k]} for k,values in overhead.items()) and set(overhead)==set(fixed),
            f"wrong fixed terms {overhead}")
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"cases.csv",[job[1] for job in jobs.values()],args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="gate",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"gate",NAMES))
