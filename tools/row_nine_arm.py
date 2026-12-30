"""Cross-check exact 9-table address formats, pivot corrections and ARMv6 traffic."""
from array import array
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_bundle_arm as bundle
import row_jump_arm as jump
import row_peel_arm as peel
import row_regscan_arm as ref
import row_relay_arm as relay
import row_votes_arm as votes


ROOT = relay.ROOT.parent/"nine"
NAMES = tuple("direct-or-csr word-rot track word wide wide-dag keep events profit bundle row9 triple double pipe mirror seed zero copypipe pipe-bundle zero-bundle".split())
BASE = NAMES[6:10]
READERS = NAMES[10:]
PUBLIC = {f"corpus-mnist-{x}" for x in range(2,5)}
SIZES = dict(fixed=(257,258,259,260,1021,4096,12931),full=(257,258,259,260,1021,4096,12931),
             added=(1021,4096,12931),mixed=(1021,4096,12931))
EXTRA = {f"nine-{kind}-{m}":(kind,m) for kind,sizes in SIZES.items() for m in sizes}
SMOKE = {"corpus-mnist-2","nine-fixed-258","nine-full-257","nine-full-260","nine-added-1021","nine-mixed-1021"}


def band(c):
    return "public" if c in PUBLIC else EXTRA[c][0]


def synthetic(c):
    kind,m = EXTRA[c]
    rng = Random(202612290922+10000*list(SIZES).index(kind)+m)
    cols = [bytes(m) for _ in range(16)]
    if kind in ("fixed","added"):
        for j in range(9):
            col = [1+i%255 for i in range(m)]
            col[255:257] = (1,2) if j%2==0 else (2,1)
            cols[j+2] = bytes(col)
        if kind=="added":
            cols[11] = bytes(int(i%255<32 and i//255%2==0) for i in range(m))
    elif kind=="full":
        for j in range(9):
            cols[j+2] = bytes(((i if i<256 else j%2)^(j*27+1)) for i in range(m))
        cols[11] = bytes(int(i<31) for i in range(m))
    elif kind=="mixed":
        for j,q in enumerate((188,249,202,180,218,255,211,171,235)):
            v = [1+i%q for i in range(m)]
            rng.shuffle(v)
            cols[j+2] = bytes(v)
        cols[11] = bytes(0 if i%4 else rng.randint(1,31) for i in range(m))
    rhs = array("b",[x for _ in range(128) for x in (-128,127,rng.randrange(-128,128),rng.randrange(-128,128))])
    frame = bytes(peel.sf.trio.frame_for(cols,rhs))
    t = peel.sf.trio.measure_case(c,kind,frame,m,128)
    return dict({k:t[k] for k in jump.KEYS},band=kind),frame


def inputs(args):
    for r in read(ref.ROOT/"cases.csv"):
        c = r["case"]
        if c in PUBLIC and (not args.smoke or c in SMOKE):
            pieces = None if args.offline or args.saved else peel.sf.raw_words(r,(FIXTURES/(c+".pmm1")).read_bytes())
            yield r,pieces
    for c in EXTRA:
        if args.smoke and c not in SMOKE:
            continue
        r,data = synthetic(c)
        if not args.offline:
            path = FIXTURES/(c+".pmm1")
            if not path.exists():
                path.write_bytes(data)
            require(path.read_bytes()==data,"changed artificial fixture")
        yield r,peel.sf.raw_words(r,data)


def ingredients(r,plan,a,books,prior):
    q = list(map(int,plan["sizes"].split()))
    add = list(map(int,a["added"].split()))
    h = [i for i in range(len(q)) if i!=int(a["drop"])]
    counts = [q[i]+add[i] for i in h]
    require(len(h)==9 and max(counts)<=256,"wrong number of tables "+r["case"])
    _,_,order = peel.sf.placement(counts,"weave")
    h = [h[j] for j in order]
    sizes = [q[j]+add[j] for j in h]
    widths = [(int(x)+7)//8 for x in plan["widths"].split()]
    shared = [j for j in range(1,8,2) if sizes[j]==sizes[j-1]==256]
    zero = ([i for i in h if 0 in books[i]] if books is not None else
            list(map(int,prior["zero"].split())))
    require(len(set(zero))==len(zero) and set(zero)<=set(h),"zero pivot group")
    both = [j for j in shared if h[j-1] in zero and h[j] in zero]
    gap = max(0,255-sizes[6])
    mode = band(r["case"])
    if mode=="full":
        require(len(shared)==len(both)==4,"all shared")
    if mode=="fixed":
        require(sizes==[255]*9 and not shared and int(a["drop"])<0,"fixed addresses")
    if mode=="added":
        # With only 2-3 uses per pair, the priced policy skips the
        # extra entries at 1021 rows. Keep this as a negative control.
        skip = a["method"]=="bundle" and int(r["m"])==1021
        require(sizes==[255 if skip else 256]*9 and not both,"no common zero pivot")
    return dict(case=r["case"],method=a["method"],order=" ".join(map(str,h)),
                sizes=" ".join(map(str,sizes)),zero=" ".join(map(str,zero)),gap=gap,
                shared=len(shared),common=len(both)),(q,widths,h,shared,both,gap)


def detail(r,base,v,name):
    q,widths,h,shared,both,gap = v
    m = int(r["m"])
    w = dict(base,method=name)
    if name in ("pipe","double","triple","copypipe","pipe-bundle"):
        # When m is odd, any existing correction stream has one pad
        # byte after its 9-byte rows. Three whole words need none.
        w["left_B"] += 3*m-(m%2 if base["positive"] else 0)
    elif name.startswith("zero") or name in ("seed","mirror"):
        if name.startswith("zero"):
            shared = [j for j in shared if j not in both]
        end = base["keys"]+gap
        w["work_B"] += 8*(end-base["words"])
        w.update(words=end,pitch=0)
        adjusted = shared+([8] if shared else [])
        if name=="mirror":
            changes = sum(q[h[j]] for j in adjusted)
            reads = 2*len(shared)
        else:
            changes = 16*len(adjusted)
            reads = sum(1+2*widths[h[j]] for j in shared)
        w["work_read_B"] += 8*(reads+changes)
        w["work_write_B"] += 8*changes
    else:
        require(name=="row9","unknown reader")
    return w


def main(args):
    frozen = {(p["case"],p["method"]):p for p in read(ref.ROOT/"plans.csv")}
    saved,prev = {},{}
    if args.offline or args.saved:
        saved,prev = ({(p["case"],p["method"]):p for p in read(ROOT/(file+".csv"))}
                      for file in ("assign","layout"))
    jobs,plans,assignments,layouts = {},[],[],[]
    for r,words in inputs(args):
        c,m = r["case"],int(r["m"])
        plan,short = peel.prepare(r,"prefix16",words,frozen)
        if c in PUBLIC:
            require(all(str(v)==frozen[c,"prefix16"][k] for k,v in plan.items()),"partition drift")
        plans.append(plan)
        tasks = {"word-rot":ref.fixed(r,"word-rot"),"track":dict(short,method="track")}
        for name in ("word","wide","wide-dag"):
            base = short["left_B"]
            size = base+(short["groups"]*m-base)%4+(2*m if short["groups"]==10 and name!="word" else 0)
            tasks[name] = dict(short,method=name,left_B=size)
        for item in tasks.values():
            item.update(positive=0,negative=0)
        books = None
        if words is not None:
            books,ids = relay.classify(words,plan)
        layout = {}
        for name in BASE:
            if words is None:
                a = saved[c,name]
            elif name=="bundle":
                a = bundle.assign(c,words,books,ids,name,profit)
            else:
                a = relay.assign(c,words,books,ids,name)
            assignments.append(a)
            tasks[name] = relay.work(r,plan,a)
            if name=="profit":
                profit = a
            if name in ("profit","bundle"):
                rec,layout[name] = ingredients(r,plan,a,books,prev.get((c,name)))
                layouts.append(rec)
        for name in READERS:
            base = "bundle" if name.endswith("-bundle") else "profit"
            tasks[name] = detail(r,tasks[base],layout[base],name)
        jobs[c] = None,r,tasks
        print(c,"checked",flush=True)
    require(len(jobs)==(len(SMOKE) if args.smoke else len(PUBLIC)+len(EXTRA)),"input roster")
    if not args.smoke:
        for file,rows in (("cases",(r for _,r,_ in jobs.values())),("plans",plans),("assign",assignments),
                          ("layout",layouts),("arm/work",(p for _,_,w in jobs.values() for p in w.values()))):
            output(ROOT/(file+".csv"),rows,args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate interval")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="nine",roster=NAMES,
                             layout=peel.sf.corpus.signed.shape)
    votes.verify(jobs,counts,NAMES)
    for c in jobs:
        for phase in ("setup","full"):
            a,b = (counts[c,phase,k] for k in ("pipe","copypipe"))
            for key in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B","allocated_B"):
                require(a[key]==b[key],f"{c} {phase} changed duplicate {key}")
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per direction")


if __name__=="__main__":
    main(peel.options(__doc__,"nine",NAMES))
