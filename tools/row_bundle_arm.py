"""Test the frozen instruction model on new shapes, with an exhaustive host oracle."""
from array import array
from collections import Counter
from hashlib import sha256
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_a32_arm as signed
import row_jump_arm as jump
import row_peel_arm as peel
import row_regscan_arm as ref
import row_relay_arm as relay
import row_relay_cost as cost
import row_votes_arm as votes

ROOT = relay.ROOT.parent/"bundle"
NAMES = tuple("direct-or-csr fast4 rot8 word4 word8 word-rot track live word wide sign-all keep events cover profit fill trim paid bundle copybundle".split())
POLICIES = NAMES[11:]
KINDS = ("edge","release","many","mixed","full")
LENGTHS = (513,1023,4099)
NEW = {f"bundle-{kind}-{m}":(kind,m) for kind in KINDS for m in LENGTHS}
OLD = {c:t for c,t in relay.EXTRA.items() if t[0]=="sparse"}
EXTRA = {**OLD,**NEW}
SMOKE = {"corpus-mnist-3","corpus-uci-balance","relay-sparse-1021",
         *(c for c,p in NEW.items() if p[1]==513)}


def band(c):
    return "public" if c.startswith("corpus-") else EXTRA[c][0]


def synthetic(c):
    if c in OLD:
        return relay.synthetic(c)
    kind,m = NEW[c]
    rng = Random(202612290856+10000*KINDS.index(kind)+m)
    cols = [bytes(m) for _ in range(16)]
    if kind in ("edge","release"):
        q,r = (212,240) if kind=="edge" else (242,246)
        a = [1+i%q for i in range(m)]
        b = [1+(i+i//q)%r for i in range(m)]
        n = 59+LENGTHS.index(m)
        if kind=="release":
            n = 80
            a[0] = 2
            b[:15] = [7]*15
        groups = [a,b,[int(i<n) for i in range(m)]]
    elif kind=="full":
        groups = [[i%256 for i in range(m)],
                  [1+(i*37)%255 if i<255 else 0 for i in range(m)]]
    else:
        qs = (250,246,245,247,237,238,229,252) if kind=="many" else (167,233,192,221,240,201)
        groups = []
        for q in qs:
            x = [i%q+1 for i in range(m)]
            rng.shuffle(x)
            groups.append(x)
        if kind=="many":
            d = [rng.randint(1,48) if i%6==0 else 0 for i in range(m)]
        else:
            d = [(1+x%5 if x%4 else 1+groups[2][i]%11) if i%3==0 else 0
                 for i,x in enumerate(groups[3])]
        groups.append(d)
    for j,g in enumerate(groups):
        cols[j+2] = bytes(g)
    b = array("b",[v for _ in range(128) for v in (-128,127,rng.randrange(-128,128),rng.randrange(-128,128))])
    frame = bytes(peel.sf.trio.frame_for(cols,b))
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


def exhaust(hs,books,hits,recipes,total,m,mode):
    # Compare every subset in terms of rows, pairs and real opening
    # charges. No DP and no assumption about individually forced hosts.
    allowed = sum(1<<h for h in hs if len(books[h])<256)
    locked = sum(1<<h for h in hs if recipes[h])
    if mode=="fill":
        return allowed
    choices = []
    mask = allowed
    while True:
        got = [h for h in hs if mask>>h&1]
        n = sum(len(hits[h]) for h in got)
        a = sum(len(recipes[h]) for h in got)
        slots = sum(256-len(books[h]) for h in got)-a
        single = 0 if mode=="trim" else min(total-n,slots)
        score = 13*(n+single)-10*(a+single)-61*len(got)
        if n+single==total and total>0:
            score += 33+6*((m+255)//256)
        if mode!="paid" or mask&locked==locked:
            # For equal gains keep the same cost, headroom and ID order
            # as the Go optimizer. Trim never adds singletons.
            tie = (-mask,) if mode=="trim" else (10*(n-a)-61*len(got),n+slots,-mask)
            choices.append((score,tie,mask))
        if mask==0:
            return max(choices)[2]
        mask = (mask-1)&allowed


def assign(name,words,books,ids,mode,profit):
    k,m,d = len(books),len(words),int(profit["drop"])
    if d<0:
        return dict(profit,method=mode)
    hs = [j for j in range(k) if j!=d]
    initial = {i for i,z in enumerate(ids[d]) if books[d][z]}
    todo = set(initial)
    recipes,hits = [[] for _ in books],[{} for _ in books]
    for h in sorted(hs,key=lambda j:len(books[j])):
        histogram = Counter((ids[h][i],ids[d][i]) for i in todo)
        order = sorted((p for p in histogram if histogram[p]>=2),key=lambda p:(-histogram[p],p))
        recipes[h] = order[:256-len(books[h])]
        lookup = {p:len(books[h])+j for j,p in enumerate(recipes[h])}
        hits[h] = {i:lookup[ids[h][i],ids[d][i]] for i in todo if (ids[h][i],ids[d][i]) in lookup}
        todo.difference_update(hits[h])
    require([len(a) for a in hits]==list(map(int,profit["covered"].split())),"repeat partition")
    # Before closing hosts every remaining pair in a non-full host is unique.
    for h in hs:
        if len(books[h])+len(recipes[h])<256:
            require(len(set((ids[h][i],ids[d][i]) for i in todo))==len(todo),"missed repeat")
    mask = exhaust(hs,books,hits,recipes,len(initial),m,mode)
    for h in hs:
        if not (mask>>h&1):
            todo.update(hits[h])
            hits[h].clear()
            recipes[h].clear()
    if mode!="trim":
        for h in hs:
            if not (mask>>h&1):
                continue
            for i in sorted(todo)[:256-len(books[h])-len(recipes[h])]:
                hits[h][i] = len(books[h])+len(recipes[h])
                recipes[h].append((ids[h][i],ids[d][i]))
                todo.remove(i)
    # Check every bit of the reconstructed left operand before asking
    # the ARM guest to independently check the four output lanes.
    answer = [0]*m
    for h in hs:
        table = books[h]+[books[h][x]+books[d][z] for x,z in recipes[h]]
        require(len(table)<=256,"too many host entries")
        for i,x in enumerate(ids[h]):
            answer[i] += table[hits[h].get(i,x)]
    for i in todo:
        answer[i] += books[d][ids[d][i]]
    require(answer==words and sum(map(len,hits))+len(todo)==len(initial),"inconsistent bundles")
    text = ";".join(str(h)+"="+",".join(f"{x}.{z}" for x,z in recipes[h]) for h in hs)
    text += "|"+",".join(f"{i}.{ids[d][i]}" for i in sorted(todo))
    return dict(case=name,method=mode,drop=d,nonzero=len(initial),events=len(todo),
                added=" ".join(str(len(r)) for r in recipes),replaced=" ".join(["0"]*k),
                covered=" ".join(str(len(r)) for r in hits),digest=sha256(text.encode()).hexdigest())


def check_shape(c,plan,ids):
    if c not in NEW:
        return
    kind,m = NEW[c]
    q = list(map(int,plan["sizes"].split()))
    if kind=="edge":
        require(q==[212,240,2] and ids[2].count(0)==59+LENGTHS.index(m),"edge fixture")
    if kind=="release":
        require(q==[242,246,2],"release fixture")
    if kind=="full":
        require(q==[256,256],"saturation")


def audit(assignments,counts,jobs):
    for kind,pool in (("development",set(jobs)-NEW.keys()),("validation",set(jobs)&NEW.keys())):
        z,closed = cost.check([r for r in assignments if r["case"] in pool],counts)
        require(z==len(pool)*(len(POLICIES)-2),"audit roster")
        for c in pool:
            for name in ("events","profit","fill","trim","paid"):
                base = int(counts[c,"full",name]["insns"])
                best = int(counts[c,"full","bundle"]["insns"])
                require(best<=base,f"{c} dominated by {name}")
        print(kind,len(pool),"cases,",z,"predictions,",closed,"closed")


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
        tasks = relay.controls(r,words,short,old,prior,artificial=c in NEW)
        if words is not None:
            books,ids = relay.classify(words,plan)
            check_shape(c,plan,ids)
        for name in POLICIES:
            if words is None:
                a = saved[c,name]
            elif name in relay.POLICIES:
                a = relay.assign(c,words,books,ids,name)
            else:
                a = assign(c,words,books,ids,name,profit)
            if name=="profit":
                profit = a
            tasks[name] = relay.work(r,plan,a)
            assignments.append(a)
        jobs[c] = None,r,tasks
        print(c,"checked",flush=True)
    require(len(jobs)==(len(SMOKE) if args.smoke else 32),"input roster")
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
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="bundle",roster=NAMES,
                             layout=peel.sf.corpus.signed.shape)
    votes.verify(jobs,counts,NAMES)
    for c in jobs:
        for phase in ("setup","full"):
            a,b = (counts[c,phase,k] for k in ("bundle","copybundle"))
            for key in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B","allocated_B"):
                require(a[key]==b[key],f"{c} {phase} changed duplicate {key}")
    if not args.smoke:
        output(dest,counts.values(),args.check)
    audit(assignments,counts,jobs)
    print("checked",len(counts)//2,"products per direction")


if __name__=="__main__":
    main(peel.options(__doc__,"bundle",NAMES))
