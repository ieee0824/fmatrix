"""Test the same two-base loop and memory budget at three scratch positions."""
from array import array
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_jump_arm as jump
import row_nine_arm as nine
import row_peel_arm as peel
import row_regscan_arm as ref
import row_relay_arm as relay
import row_votes_arm as votes


ROOT = nine.ROOT.parent/"gap"
NAMES = tuple("direct-or-csr word-rot track word wide wide-dag profit pipe zero front middle back auto ranked middle-rank copyauto".split())
PLACES = NAMES[9:]
KINDS = ("clash","inverse","uniform","spread")
EXTRA = {f"gap-{k}-{m}": (k,m) for k in KINDS for m in (1021,4096,12289)}
SMOKE = {"gap-inverse-1021","gap-clash-1021"}


def band(c):
    return EXTRA[c][0] if c in EXTRA else nine.band(c)


def synthetic(c):
    kind,m = EXTRA[c]
    rng = Random(202612297500+100000*KINDS.index(kind)+m)
    cols = [bytes(m) for _ in range(16)]
    for j in range(9):
        # The first 257 rows force 9 separate octets, regardless of
        # later skew. From then on sample local, first-appearance IDs.
        v = list(range(256))+[j&1]
        first = {"clash":0,"inverse":224 if j>=5 else 0,
                 "spread":(j*28)%256,"uniform":0}[kind]
        for i in range(m-257):
            cold = rng.randrange(16)
            k = rng.randrange(256)
            v.append(k if kind=="uniform" or cold==0 else first+k%4)
        cols[j+2] = bytes(x^(j*27+1) for x in v)
    cols[11] = bytes(int(i<31) for i in range(m))
    rhs = array("b",[x for _ in range(128) for x in (-128,127,rng.randrange(-128,128),rng.randrange(-128,128))])
    frame = bytes(peel.sf.trio.frame_for(cols,rhs))
    t = peel.sf.trio.measure_case(c,kind,frame,m,128)
    return dict({k:t[k] for k in jump.KEYS},band=kind),frame


def inputs(args):
    yield from nine.inputs(args)
    for c in EXTRA:
        if args.smoke and c not in SMOKE:
            continue
        r,frame = synthetic(c)
        if not args.offline:
            path = FIXTURES/(c+".pmm1")
            if not path.exists():
                path.write_bytes(frame)
            require(path.read_bytes()==frame,"changed synthetic input "+c)
        yield r,peel.sf.raw_words(r,frame)

def geometry(r,plan,profit,w,books,prior):
    c = r["case"]
    if c in EXTRA:
        # These also have four pairs with a common zero but do not
        # belong to the earlier test's list of generated examples.
        q = list(map(int,plan["sizes"].split()))
        widths = list(map(int,plan["widths"].split()))
        require(q==[256]*9+[2] and widths==[8]*9+[1] and int(profit["drop"])==9 and
                int(profit["events"])==31 and int(w["pitch"])==256,"holdout geometry "+c)
        hosts = list(range(9))
        record = dict(case=c,method="profit",order=" ".join(map(str,hosts)),sizes=" ".join(["256"]*9),
                      zero=" ".join(map(str,hosts)),gap=0,shared=4,common=4)
        spec = q,[1]*10,hosts,[1,3,5,7],[1,3,5,7],0
    else:
        record,spec = nine.ingredients(r,plan,profit,books,prior)
    pitch = w["pitch"]
    scratch = w["work_B"]//8-w["words"]
    ends = []
    sizes = list(map(int,record["sizes"].split()))
    for h,n in enumerate(sizes):
        ends.append(max(pitch*h,ends[-1] if h else 0)+n)
        require(ends[-1]<=pitch*h+256,"outside byte lane")
    tmp = ends[5]-sizes[5]
    require(ends[4]<=tmp and scratch==max(spec[1])*32,"scratch")
    require(ends[8]+(spec[0][int(profit["drop"])] if int(profit["drop"])>=0 else 0)==w["words"],"donor")
    return dict(record,pitch=pitch,scratch_B=8*scratch,middle_at_B=8*tmp,back_at_B=8*ends[-1],
                second_B=40*pitch,middle_second_B=40*pitch+8*scratch,
                phase_lines=scratch//4%128,auto="middle" if pitch==256 else "front"),spec


def jobs_for(args):
    frozen = {(p["case"],p["method"]):p for p in read(ref.ROOT/"plans.csv")}
    saved,prev = {},{}
    if args.offline or args.saved:
        saved,prev = ({p["case"]:p for p in read(ROOT/(file+".csv"))} for file in ("assign","layout"))
    jobs,plans,assignments,layouts = {},[],[],[]
    for r,words in inputs(args):
        c,m = r["case"],int(r["m"])
        plan,short = peel.prepare(r,"prefix16",words,frozen)
        if c in nine.PUBLIC:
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
            profit = relay.assign(c,words,books,ids,"profit")
        else:
            profit = saved[c]
        assignments.append(profit)
        w = tasks["profit"] = relay.work(r,plan,profit)
        rect,spec = geometry(r,plan,profit,w,books,prev.get(c))
        layouts.append(rect)
        for name in ("pipe","zero"):
            tasks[name] = nine.detail(r,w,spec,name)
        for name in PLACES:
            tasks[name] = dict(tasks["pipe"],method=name)
        jobs[c] = None,r,tasks
        print(c,"checked",flush=True)
    require(len(jobs)==(len(nine.SMOKE|SMOKE) if args.smoke else len(nine.PUBLIC)+len(nine.EXTRA)+len(EXTRA)),"roster")
    if not args.smoke:
        for file,rows in (("cases",(r for _,r,_ in jobs.values())),("plans",plans),("assign",assignments),
                          ("layout",layouts),("arm/work",(p for _,_,w in jobs.values() for p in w.values()))):
            output(ROOT/(file+".csv"),rows,args.check)
    return jobs


def controls(jobs,counts):
    votes.verify(jobs,counts,NAMES)
    for c in jobs:
        for phase in ("setup","full"):
            x = counts[c,phase,"auto"]
            y = counts[c,phase,"copyauto"]
            for key in ("insns","loads","stores","left_B","work_B","work_read_B","work_write_B","allocated_B"):
                require(x[key]==y[key],f"{c} {phase} duplicate {key}")
        # Placements and frequency order all call the same symbol. The
        # byte counts here include construction and residual correction.
        for key in ("insns","loads","stores","read_B","write_B","left_B","work_B","work_read_B","work_write_B",
                    "dst_read_B","dst_write_B","bcc","taken"):
            require(len({counts[c,"full",name][key] for name in PLACES})==1,f"{c} product changed {key}")


def main(args):
    jobs = jobs_for(args)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate interval")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="gap",roster=NAMES,
                             layout=peel.sf.corpus.signed.shape)
    controls(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"products per direction")


if __name__=="__main__":
    main(peel.options(__doc__,"gap",NAMES))
