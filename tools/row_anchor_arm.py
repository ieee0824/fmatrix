"""Use distinct row sets to audit saturated and majority dictionary assignments."""
from array import array
from collections import Counter,defaultdict
from functools import reduce
from hashlib import sha256
from operator import and_,or_
from random import Random

from armprobe.report import require
from row_anchored_residuals import anchored as solve_full
from row_compact import read
import row_grid_arm as grid
from row_match import FIXTURES
from row_order import output
import row_peel_arm as peel
from row_states_arm import measure
from row_strips_arm import MASKS,binary_frame
import row_suffixes_arm as sf

ROOT = grid.ROOT.parent/"anchor"
NAMES = ("direct-or-csr","rot8","live","prefix0","peel0","fixed8","full","dense")
ACTIVE = NAMES[-3:]
STATUS = ("skipped","single","impossible","unknown","saturated","majority")
OLD = ("corpus-uci-tic","trap-prefix-0")
KEYS = ("case","m","k","degree","nnz","minimum","maximum","inputs","answer")
SLACK = (0,1,32,85,86)
GROUPS = (18,64,256)


def prior(smoke):
    for base in (peel.ROOT,grid.ROOT):
        work = {(r["case"],r["method"]):r for r in read(base/"arm/work.csv")}
        for row in read(base/"cases.csv"):
            name = row["case"]
            if base==grid.ROOT and row["order"]!="sorted":
                continue
            if smoke and name not in OLD:
                continue
            words = sf.raw_words(row,(FIXTURES/(name+".pmm1")).read_bytes())
            tag = "grid" if base==grid.ROOT else ("public" if name.startswith("corpus-") else "prior")
            r = dict({k:row[k] for k in KEYS},band=tag)
            yield r,words,peel.legacy(r,work,NAMES[2:5])


def triples():
    words = []
    for x in range(256):
        for y in range(256):
            if x&y:
                continue
            tail = [z for i in range(8) for z in (y>>i&1,1-(y>>i&1),(x+y)>>i&1)]
            words.append(x+sum(v<<j for j,v in enumerate(tail,8)))
    require(len(words)==6561,"ternary example")
    return words


def mixed():
    (left,right),_ = grid.coordinates("general")
    order = list(range(8))+[54]+list(range(8,54))+list(range(55,128))
    def move(w):
        return sum((w>>j&1)<<i for i,j in enumerate(order))
    p,q = [[move(v) for v in a] for a in (left,right)]
    words = [x|y for u,x in enumerate(p) for y in q if not x&y and (u!=200 or y&256)]
    require(len(words)==65388,"missing edges")
    return words


def dense(g,s):
    out = []
    for x in list(range(g-1))+[255]:
        for y in range(256):
            if ((y-x)%256<s if s else x!=255 and x==y):
                continue
            high = int(y!=0)<<16
            markers = sum(((x==j)+(y==j))<<(16+j) for j in range(1,17))
            out.append(x+(y<<8)+high+markers)
    require(len(set(out))==len(out)==g*(256-max(1,s))+(s==0),"slack group size")
    return out


def make_rhs(g,s):
    rng = Random(202612282000+g*1000+s)
    return rng,array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])


def materialize(name,tag,words,rhs):
    m = len(words)
    data = bytearray()
    for w in words:
        data.extend(b"".join(MASKS[v] for v in w.to_bytes(16,"little")))
    frame = bytes(binary_frame(m,data,rhs))
    path = FIXTURES/(name+".pmm1")
    if not path.exists():
        path.write_bytes(frame)
    require(path.read_bytes()==frame,"changed "+name)
    deg = list(map(int.bit_count,words))
    r = dict(case=name,m=m,k=128,degree=0,nnz=sum(deg),minimum=min(deg),maximum=max(deg),
             inputs=sha256(frame[64:64+128*m+512]).hexdigest(),
             answer=sha256(frame[64+128*m+512:64+144*m+512]).hexdigest(),band=tag)
    require(sf.raw_words(r,frame)==words,"bit encoding")
    return r


def new_inputs(smoke):
    for i,source in enumerate((triples,mixed),1):
        if smoke and i==2:
            continue
        words = source()
        rng,b = make_rhs(i,0)
        tag = source.__name__
        for order in ("sorted","shuffled"):
            if order=="shuffled":
                rng.shuffle(words)
            name = f"anchor-{tag}-{order}-{len(words)}"
            yield materialize(name,tag,words,b),words,{}
    for g in GROUPS:
        for s in SLACK:
            if smoke and not (g==18 and s in (1,85,86)):
                continue
            words = dense(g,s)
            rng,b = make_rhs(g,s)
            rng.shuffle(words)
            name = f"anchor-g{g}-s{s}-{len(words)}"
            tag = "outside" if s==86 else ("tight" if s==0 else "near")
            yield materialize(name,tag,words,b),words,{}


def saturated(rows,common,residuals,p):
    # Independently try each distinct translation allowed by one
    # representative row. Verify the existence decision by vote counting.
    table = residuals[p]
    shifts = []
    for a,r in zip(common,residuals,strict=True):
        x = min(r)
        options = {z&a for z in table if z&~a==x}
        valid = [t for t in options if all(y|t in table for y in r)]
        if not valid:
            shifts = None
            break
        shifts.append(min(valid,key=lambda t:(t.bit_count(),t)))
    witness = solve_full(rows,256,required=[a&255 for a in common])
    require((witness is None)==(shifts is None),"vote mismatch")
    return shifts


def strict(common,residuals,p):
    # Count full projection frequencies, not cancellation candidates.
    a,b = [],[]
    for i in range(len(common)):
        for out,dst,src in ((a,i,p),(b,p,i)):
            keys = residuals[src]
            value,n = Counter(r&common[dst] for r in keys).most_common(1)[0]
            if 2*n<=len(keys):
                return None
            out.append(value)
    combined = reduce(or_,b)
    return [x|(combined&mask) for x,mask in zip(a,common,strict=True)]


def selection(label,rows,common,residuals,p):
    counts = list(map(len,residuals))
    zero = [0]*len(rows)
    if all(r=={0} for r in residuals):
        return "single",zero
    if label=="fixed8":
        return "skipped",zero
    if counts[p]>256:
        return "impossible",zero
    if label=="dense" and 2*min(counts)>512-counts[p]:
        shifts = strict(common,residuals,p)
        status = "majority"
    elif counts[p]==256:
        shifts = saturated(rows,common,residuals,p)
        status = "saturated"
    else:
        return "unknown",zero
    if shifts is None:
        return "impossible",zero
    require(all(t&a==t and not t&255 for t,a in zip(shifts,common,strict=True)),"mandatory mask")
    table = {x|t for o,t in zip(residuals,shifts,strict=True) for x in o}
    return (status,shifts) if len(table)<=256 else ("impossible",zero)


def describe(r,words):
    groups = defaultdict(set)
    for w in words:
        groups[w&255].add(w)
    rows = [groups[x] for x in sorted(groups)]
    common = [reduce(and_,x) for x in rows]
    residuals = [{v^q for v in x} for x,q in zip(rows,common,strict=True)]
    sizes = list(map(len,residuals))
    p = sizes.index(max(sizes))
    for label in ACTIVE:
        status,shifts = selection(label,rows,common,residuals,p)
        terms = [a^t for a,t in zip(common,shifts,strict=True)]
        tail = {v^q for x,q in zip(rows,terms,strict=True) for v in x}
        require(all(v&q==q for x,q in zip(rows,terms,strict=True) for v in x),"invalid factor")
        supports,q = [reduce(or_,terms) or 1],[len(terms)]
        if tail!={0}:
            if len(tail)<=256:
                supports.append(reduce(or_,tail))
                q.append(len(tail))
            else:
                _,other,counts = peel.partition(tail,"peel0")
                supports.extend(other)
                q.extend(counts)
        digest = sha256(b"".join(x.to_bytes(16,"little") for x in terms)).hexdigest()
        widths = [s.bit_count() for s in supports]
        rec = dict(case=r["case"],method=label,status=status,classes=len(rows),least=min(sizes),most=max(sizes),
                   changed=sum(t!=0 for t in shifts),bits=sum(t.bit_count() for t in shifts),
                   first=digest,tail=len(tail),widths=" ".join(map(str,widths)),sizes=" ".join(map(str,q)))
        yield rec


def schedule(r,rec):
    name,status = rec["method"],rec["status"]
    require(name in ACTIVE and status in STATUS and rec["case"]==r["case"],"assignment")
    widths,sizes = [list(map(int,rec[k].split())) for k in ("widths","sizes")]
    least,most = int(rec["least"]),int(rec["most"])
    require(1<=least<=most<=int(r["m"]) and sizes[0]==int(rec["classes"]) and
            len(rec["first"])==64 and 0<=int(rec["changed"])<=sizes[0],"class sizes")
    if status in ("majority","saturated"):
        require(len(sizes)==2 and sizes[1]==int(rec["tail"]),"second table")
    if status=="majority":
        require(most<=256 and 2*least>512-most and name=="dense","majority regime")
    if status=="saturated":
        require(most==int(rec["tail"])==256 and name!="fixed8","saturation")
    if status in ("skipped","unknown","impossible"):
        require(int(rec["bits"])==int(rec["changed"])==0,"fallback changed terms")
    return grid.describe(r,name,widths,sizes)[1]


def source(smoke):
    yield from prior(smoke)
    yield from new_inputs(smoke)


def fresh(smoke):
    for r,words,work in source(smoke):
        if not work:
            ids = list(sf.ref.bits(reduce(or_,words)))
            live = list(sf.projections(set(words),ids))
            _,work["live"] = sf.schedule(r,"live",*sf.solve(live,1))
            for method in ("prefix0","peel0"):
                _,work[method] = peel.prepare(r,method,words,None)
        yield r,work,list(describe(r,words))


def saved(offline):
    records = {(p["case"],p["method"]):p for p in read(ROOT/"plans.csv")}
    work = {(p["case"],p["method"]):p for p in read(ROOT/"arm/work.csv")}
    require(len(records)==153 and len(work)==306,"coverage")
    for r in read(ROOT/"cases.csv"):
        if not offline:
            sf.raw_words(r,(FIXTURES/(r["case"]+".pmm1")).read_bytes())
        yield r,peel.legacy(r,work,NAMES[2:5]),[records[r["case"],k] for k in ACTIVE]


def layout(name,items):
    # Here 'dense' is the majority solver, not the dense matrix control
    # of earlier suites. Never infer its length from m alone.
    if name in ACTIVE:
        p = items[2][name]
        return p["left_B"],p["work_B"],0,0,0
    return sf.corpus.signed.shape(name,items)


def split(jobs):
    part,n = {},32
    for c,it in jobs.items():
        size = 576+144*int(it[1]["m"])+32
        if n+size>80<<20:
            yield part
            part,n = {},32
        part[c],n = it,n+size
    if part:
        yield part


def main(args):
    jobs,plans = {},[]
    records = saved(args.offline) if args.offline or args.saved else fresh(args.smoke)
    for r,work,parts in records:
        c = r["case"]
        require([x["method"] for x in parts]==list(ACTIVE),"order")
        for rec in parts:
            label = rec["method"]
            work[label] = schedule(r,rec)
            if rec["status"] in ("unknown","impossible"):
                require(dict(work[label],method="fixed8")==work["fixed8"],"fallback")
        jobs[c] = None,r,work
        plans.extend(parts)
        if not args.offline:
            print(c,parts[-1]["status"],work["fixed8"]["groups"],work["dense"]["groups"],flush=True)
    require(len(jobs)==(7 if args.smoke else 51),"inputs")
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"plans.csv",plans,args.check)
        output(ROOT/"arm/work.csv",(p for _,_,w in jobs.values() for p in w.values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate traces")
    else:
        counts = {}
        for chunk in split(jobs):
            d,_,_ = measure(chunk,methods=NAMES,replay=False,experiment="anchor",roster=NAMES,layout=layout)
            counts.update(d)
    sf.wide.verify(jobs,counts,NAMES,layout=layout)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products per direction")


if __name__=="__main__":
    main(peel.options(__doc__,"anchor",NAMES))
