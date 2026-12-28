"""Compare two instruction orderings without changing centered dictionary operands."""
from armprobe.report import require
from row_compact import read
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
import row_arbor_arm as prior

ROOT = prior.ROOT.parent/"bias"
NAMES = ("dense","index","word4","word-rot","positive","center","control","early")
EXPECTED = {"arbor-corpus-mnist-2":46775,"arbor-corpus-mnist-6":33,"arbor-a32-columns-6":0}


def base(name):
    return "center" if name in ("control","early") else name


def shape(name,items):
    return prior.shape(base(name),items)


def pair_loops(c,row,p):
    """Apply only the frozen positive pair definitions, independently per row."""
    m = int(row["m"])
    data = (prior.FIXTURES/(c+".pmm1")).read_bytes()
    at = 64+128*m+512+((16*m+31)&~31)+2*prior.host.SIZE
    rec = data[at:at+prior.host.SIZE]
    require(rec[0]==int(p["pairs"]) and rec[1]==0,"center recipe")
    flip = int.from_bytes(rec[2:18],"little")
    merges = []
    for j in range(rec[0]):
        x,y = rec[18+2*j:20+2*j]
        require(x<y<128+j,"positive pair")
        merges.append(((1<<x)|(1<<y),1<<(128+j)))
    terms = pairs = odds = 0
    for i in range(m):
        raw = data[64+128*i:64+128*i+128]
        require(max(raw)<=1,"binary input")
        v = flip ^ sum(a<<j for j,a in enumerate(raw))
        for mask,bit in merges:
            if v&mask==mask:
                v ^= mask|bit
        n = v.bit_count()
        terms += n
        pairs += n//2
        odds += n%2
    require(terms==int(p["terms"])==2*pairs+odds,"row reconstruction")
    return pairs


def jobs_for(smoke=False,offline=False):
    jobs = prior.jobs_for(smoke,offline)
    saved = {r["case"]:r for r in read(ROOT/"cases.csv")} if offline else {}
    for c,(_,r,plans) in jobs.items():
        p = plans["center"]
        pairs = int(saved[c]["loops"]) if offline else pair_loops(c,r,p)
        terms = int(p["terms"])
        require(0<=terms-2*pairs<=int(r["m"]) and pairs>=0,"pair counts")
        require(c not in EXPECTED or pairs==EXPECTED[c],"preselected case")
        r.update(loops=pairs,tail=terms-2*pairs)
        if offline:
            require({k:str(v) for k,v in r.items()}==saved[c],"input roster")
    return jobs


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"counter coverage")
    old = {(r["case"],r["phase"],r["method"]):r for r in read(prior.ROOT/"arm/counts.csv")}
    for c,items in jobs.items():
        for name in NAMES:
            for phase in ("setup","full"):
                r = counts[c,phase,name]
                a = old[c,phase,base(name)]
                fields = ["m","k","left_B","work_B","dst_read_B","dst_write_B"]
                if phase=="full":
                    fields += ["allocated_B","work_write_B","work_read_B"]
                    require(int(r["allocated_B"])==0,"allocation during product")
                else:
                    require(int(r["allocated_B"])>=int(r["left_B"]),"short allocation")
                require(int(r["insns"])>0,"incomplete trace")
                for k in fields:
                    require(int(r[k])==int(a[k]),f"{c} {name} {phase} changed {k}")
        x,y = (counts[c,"full",name] for name in ("control","early"))
        for k in ("insns","loads","stores","read_B","write_B","bcc","taken","flips","arena_read_B"):
            require(int(x[k])==int(y[k]),f"{c} unequal {k}")


def main(args):
    jobs = jobs_for(args.smoke,args.offline)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(raw)==len(counts),"duplicate counter record")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="bias",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(ROOT/"cases.csv",[r for _,r,_ in jobs.values()],args.check)
        output(dest,counts.values(),args.check)
    print("verified",len(counts)//2,"products per direction, matched loop instructions and data loads")


if __name__=="__main__":
    main(options(__doc__,"bias",NAMES))
