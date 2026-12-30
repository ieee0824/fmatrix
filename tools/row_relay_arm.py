"""Independently assign an omitted dictionary to spare slots and audit the ARM products."""
from array import array
from collections import Counter
from hashlib import sha256
from random import Random

from armprobe.report import require
import row_a32_arm as signed
from row_compact import read
import row_jump_arm as jump
from row_match import FIXTURES
from row_order import output
import row_peel_arm as peel
import row_regscan_arm as ref
from row_states_arm import measure
import row_votes_arm as votes

ROOT = ref.ROOT.parent/"relay"
NAMES = tuple("direct-or-csr fast4 rot8 word4 word8 word-rot track live word wide sign-all keep events cover profit space rewrite copyprofit".split())
POLICIES = NAMES[11:]
KINDS = ("single","joint","sparse","crowded","none")
LENGTHS = (512,1021,4096)
EXTRA = {f"relay-{kind}-{m}":(kind,m) for kind in KINDS for m in LENGTHS}
SMOKE = {"corpus-uci-tic","corpus-mnist-5",*(c for c,p in EXTRA.items() if p[1]==512)}


def band(c):
    if c.startswith("corpus-"):
        return "public"
    return EXTRA[c][0]


def synthetic(c):
    kind,m = EXTRA[c]
    rng = Random(202612290837+m+10000*KINDS.index(kind))
    cols = [bytes(m) for _ in range(16)]
    if kind=="single":
        host = [i%200+1 for i in range(m)]
        donor = [int(x>=160 or x<=80 and (i//200)%2) for i,x in enumerate(host)]
        groups = [host,donor]
    elif kind=="crowded":
        # Both tables are full. All 256 rows of tile zero need repair.
        groups = [[i%256 for i in range(m)],
                  [1+i%255 if i<256 else 0 for i in range(m)]]
    else:
        qs = {"joint":(180,211,192),"sparse":(243,250,179,233,182,222,231),
              "none":(169,196,211)}[kind]
        groups = []
        for q in qs:
            x = [1+i%q for i in range(m)]
            rng.shuffle(x)
            groups.append(x)
        if kind!="none":
            donor = []
            for i,x in enumerate(groups[-1]):
                if kind=="joint":
                    y = 1+(groups[0][i]%3) if x%3==0 else 0
                else:
                    y = rng.randrange(1,32) if i%6==0 else 0
                donor.append(y)
            groups.append(donor)
    for i,col in enumerate(groups):
        cols[2+i] = bytes(col)
    rhs = array("b",[x for _ in range(128) for x in (-128,127,rng.randrange(-128,128),rng.randrange(-128,128))])
    frame = bytes(peel.sf.trio.frame_for(cols,rhs))
    t = peel.sf.trio.measure_case(c,kind,frame,m,128)
    return dict({k:t[k] for k in jump.KEYS},band=kind),frame


def inputs(args):
    for r in read(ref.ROOT/"cases.csv"):
        c = r["case"]
        if r["band"]!="public" or args.smoke and c not in SMOKE:
            continue
        words = None if args.offline else peel.sf.raw_words(r,(FIXTURES/(c+".pmm1")).read_bytes())
        yield r,words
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


def classify(words,plan):
    # Group membership and values by first appearance, using full
    # 128-bit masks. No bit packing, address placement or finite heaps.
    books,ids = [],[]
    for key,n in zip(plan["cores"].split(),plan["sizes"].split(),strict=True):
        core = int(key,16)
        vals = [x&core for x in words]
        index = {x:i for i,x in enumerate(dict.fromkeys(vals))}
        require(len(index)==int(n),"prefix cardinality")
        books.append(list(index))
        ids.append([index[x] for x in vals])
    require([sum(b[x] for x,b in zip(v,books,strict=True)) for v in zip(*ids,strict=True)]==words,"input rebuild")
    return books,ids


def assign(name,words,books,ids,mode):
    m,k = len(words),len(books)
    d = -1
    eligible = [j for j,b in enumerate(books) if 0 in b]
    if k>1 and mode!="keep" and eligible:
        d = max(eligible,key=lambda j:ids[j].count(books[j].index(0)))
    hosts = [h for h in range(k) if h!=d]
    order = sorted(hosts,key=lambda j:len(books[j]))
    hist = [0]*k
    extra,swap = [0]*k,[0]*k
    initially = todo = set()
    if d>=0:
        initially = {i for i,x in enumerate(ids[d]) if books[d][x]}
        todo = set(initially)
    tables = {h:books[h][:] for h in hosts}
    codes = {h:ids[h][:] for h in hosts}
    recipes = []
    if mode not in ("keep","events") and d>=0:
        price = dict(cover=0,profit=1,copyprofit=1,space=5,rewrite=1)[mode]
        for h in order:
            counts = Counter((ids[h][i],ids[d][i]) for i in todo)
            orig = Counter(ids[h])
            winners = {(x,z) for (x,z),n in counts.items() if mode=="rewrite" and n==orig[x] and n>price}
            swap[h] = len(winners)
            ranked = sorted((p for p,n in counts.items() if n>price and p not in winners),
                            key=lambda p:(-counts[p],p))
            take = ranked[:256-len(books[h])]
            extra[h] = len(take)
            recipes.append((h,take,sorted(winners)))
            lookup = {}
            for x,z in take:
                lookup[x,z] = len(tables[h])
                tables[h].append(books[h][x]+books[d][z])
            for x,z in winners:
                lookup[x,z] = x
                tables[h][x] = books[h][x]+books[d][z]
            require(len(tables[h])<=256,"ID overflow")
            winners.update(take)
            handled = {i for i in todo if (ids[h][i],ids[d][i]) in winners}
            hist[h] = len(handled)
            for i in handled:
                codes[h][i] = lookup[ids[h][i],ids[d][i]]
            todo -= handled
    answer = [sum(tables[h][codes[h][i]] for h in hosts) for i in range(m)]
    for i in todo:
        answer[i] += books[d][ids[d][i]]
    require(answer==words and len(initially)==sum(hist)+len(todo),"repair reconstruction")
    text = ";".join(f"{h}="+",".join(f"{x}.{z}" for x,z in a)+"/"+",".join(f"{x}.{z}" for x,z in b)
                    for h,a,b in recipes)
    text += "|"+",".join(f"{i}.{ids[d][i]}" for i in sorted(todo))
    return dict(case=name,method=mode,drop=d,nonzero=len(initially),events=len(todo),
                added=" ".join(map(str,extra)),replaced=" ".join(map(str,swap)),
                covered=" ".join(map(str,hist)),digest=sha256(text.encode()).hexdigest())


def work(r,plan,a):
    m = int(r["m"])
    q = list(map(int,plan["sizes"].split()))
    n = len(q)
    d,events,initial = (int(a[k]) for k in ("drop","events","nonzero"))
    add,swap,used = [list(map(int,a[k].split())) for k in ("added","replaced","covered")]
    require(-1<=d<n and len(add)==len(swap)==len(used)==n,"assignment shape")
    require(0<=events<=initial<=m and events+sum(used)==initial,"coverage count")
    for i,v in enumerate(q):
        require(0<=add[i]<=256-v and 0<=swap[i]<=v and add[i]+swap[i]<=used[i],"pair counts")
    require((d<0 and not initial) or (d>=0 and used[d]==0 and n>1),"donor")
    regular = [v+add[i] for i,v in enumerate(q) if i!=d]
    g = len(regular)
    length,pitch,_ = peel.sf.placement(regular,"weave")
    length += q[d] if d>=0 else 0
    lanes = [(int(w)+7)//8 for w in plan["widths"].split()]
    masks = sum(x*y for x,y in zip(lanes,q,strict=True))
    s,recipes = sum(lanes),sum(add)+sum(swap)
    size = 8+6*n+8*s+masks
    size = ((size+1)//2+recipes+1)//2*4+g*m
    if events:
        size = (size+1)//2*2+2*(events+(m+255)//256)
    return dict(case=r["case"],method=a["method"],groups=g,keys=sum(q)+sum(add),words=length,pitch=pitch,
                left_B=size,work_B=256*max(lanes)+8*length,
                work_read_B=8*(30*s+2*masks+2*recipes+g*m+events),
                work_write_B=8*(32*s+sum(q)+recipes),positive=events,negative=0)


def controls(r,words,short,old,prior,*,artificial=False):
    c,m = r["case"],int(r["m"])
    if c not in EXTRA and not artificial:
        tasks = peel.legacy(r,old,NAMES[3:10])
        p = prior[c,"sign-all"]
    else:
        tasks = {k:ref.fixed(r,k) for k in NAMES[3:6]}
        tasks["track"] = dict(short,method="track")
        _,rows = peel.sf.intervals(r,words,"live",{})
        _,tasks["live"] = peel.sf.schedule(r,"live",*peel.sf.solve(rows,1))
        for k in ("word","wide"):
            g = short["groups"]
            size = short["left_B"]+(g*m-short["left_B"])%4+(2*m if g==10 and k=="wide" else 0)
            tasks[k] = dict(short,method=k,left_B=size)
        hot = signed.ref.hot
        p = hot.pack(c,"sign-all",signed.ref.solve(hot.project(words))["sign-all"])
    for detail in tasks.values():
        detail.update(positive=0,negative=0)
    tasks["sign-all"] = signed.detail(r,p)
    return tasks


def main(args):
    old = {(p["case"],p["method"]):p for p in read(ref.ROOT/"arm/work.csv")}
    prior = {(p["case"],p["method"]):p for p in read(signed.ROOT/"plans.csv")}
    frozen = {(p["case"],p["method"]):p for p in read(ref.ROOT/"plans.csv")}
    saved = {(p["case"],p["method"]):p for p in read(ROOT/"assign.csv")} if args.offline or args.saved else {}
    jobs,plans,assignments = {},[],[]
    for r,words in inputs(args):
        c = r["case"]
        if args.saved and c not in EXTRA:
            words = None
        plan,short = peel.prepare(r,"prefix16",words,frozen)
        if c not in EXTRA:
            require(all(str(v)==frozen[c,"prefix16"][k] for k,v in plan.items()),"partition drift")
        plans.append(plan)
        tasks = controls(r,words,short,old,prior)
        if words is not None:
            books,ids = classify(words,plan)
        for name in POLICIES:
            a = assign(c,words,books,ids,name) if words is not None else saved[c,name]
            tasks[name] = work(r,plan,a)
            assignments.append(a)
        jobs[c] = None,r,tasks
        print(c,"checked",flush=True)
    require(len(jobs)==(len(SMOKE) if args.smoke else 29),"input roster")
    if not args.smoke:
        for file,rows in (("cases",(r for _,r,_ in jobs.values())),("plans",plans),("assign",assignments),
                          ("arm/work",(p for _,_,w in jobs.values() for p in w.values()))):
            output(ROOT/(file+".csv"),rows,args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate interval")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="relay",roster=NAMES,
                             layout=peel.sf.corpus.signed.shape)
    votes.verify(jobs,counts,NAMES)
    for c in jobs:
        for phase in ("setup","full"):
            a,b = (counts[c,phase,k] for k in ("profit","copyprofit"))
            for key in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B","allocated_B"):
                require(a[key]==b[key],f"{c} {phase} changed duplicate {key}")
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per direction")


if __name__=="__main__":
    main(peel.options(__doc__,"relay",NAMES))
