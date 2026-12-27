"""Public 128-column panels with byte-level zero controls. Raw data remain in build/."""
from argparse import ArgumentParser
from array import array
from itertools import combinations
from random import Random

from armprobe.columns import public_rows
from armprobe.report import require
import row_categories
from row_digits import SOURCES
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_hinge_arm as signed
import row_trios_arm as trio
import row_twins_arm as twins
import row_strips_arm as ref
from zeroprobe.build_probe import method_names

ROOT = ref.DATA/"corpus128"
NAMES = ("dense","direct-or-csr","fast4","fast8","rot8","fast-tight","fast-pair","greedy","match",
         "solo","ops","space","fit","join","active1","active2","active3")
UCI = dict(tic=(958,27,9),mushroom=(8124,117,22),nursery=(12960,27,8),connect=(4096,126,42),
           car=(1728,21,6),balance=(625,20,4),chess=(3196,73,36))
ROSTER = {"corpus-uci-"+k:("uci",*v) for k,v in UCI.items()}
ROSTER.update({f"corpus-mnist-{j}":("image" if j<6 else "tail",10000,min(128,784-128*j),0)
               for j in range(7)})
SMOKE = ("corpus-uci-balance","corpus-uci-connect","corpus-mnist-0","corpus-mnist-6")


def samples(smoke):
    for ds in (*row_categories.DATA,*SOURCES,None):
        key = "corpus-uci-"+(ds.name if ds else "chess")
        if smoke and key not in SMOKE:
            continue
        _,m,width,n = ROSTER[key]
        rows = ds.data() if ds else public_rows("chess")
        blocks,cur = [],0
        for group in zip(*rows,strict=True):
            blocks.append({val:cur+j for j,val in enumerate(sorted(set(group)))})
            cur += len(blocks[-1])
        require(len(blocks)==n and cur==width and len(rows)>=m,"one-hot domains")
        left = bytearray(m*128)
        for i,row in enumerate(rows[:m]):
            for value,block in zip(row,blocks,strict=True):
                left[128*i+block[value]] = 1
        yield key,left
    digits = public_rows("mnist")
    convert = bytes([0]*128+[1]*128)
    for j in range(7):
        key = f"corpus-mnist-{j}"
        if smoke and key not in SMOKE:
            continue
        yield key,b"".join(row[128*j:128*(j+1)].translate(convert).ljust(128,b"\0") for row in digits)


def inspect(key,left,rhs):
    band,m,width,degree = ROSTER[key]
    data = ref.binary_frame(m,left,rhs)
    path = FIXTURES/(key+".pmm1")
    if not path.exists():
        path.write_bytes(data)
    require(path.read_bytes()==data,"changed input "+key)
    rec = ref.inspect(key,"prior",data,m)
    rec["profile"] = band
    rec["width"] = width
    rec["edge"] = twins.observed(rec,data)
    count = trio.measure_case(key,band,data,m,128)
    for field in ("inputs","answer","nnz","minimum","maximum"):
        require(rec[field]==count[field],"inconsistent "+field)
    rec.update({f:count[f] for f in ("single","pair","triple")})
    require(not degree or rec["minimum"]==rec["maximum"]==degree,"constant degree")
    require(all(not any(left[i+width:i+128]) for i in range(0,len(left),128)),"padding")
    for size,label in ((8,"active"),(16,"adjacent")):
        nonempty = [len({bytes(left[x:x+size]) for x in range(g,len(left),128)}-{bytes(size)})
                    for g in range(0,128,size)]
        rec[label] = " ".join(map(str,nonempty))
    return rec


def fixtures(offline,smoke):
    if offline:
        yield from read(ROOT/"cases.csv")
        return
    FIXTURES.mkdir(exist_ok=True,parents=True)
    rng = Random(2026122821)
    rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    for key,left in samples(smoke):
        yield inspect(key,left,rhs)


def ids(r):
    keep = [j for j,v in enumerate(map(int,r["active"].split())) if v]
    return keep or [0]


def plans(r):
    profile,m,width,d = ROSTER[r["case"]]
    require((profile,m,width,128)==(r["profile"],int(r["m"]),int(r["width"]),int(r["k"])),"shape")
    if d:
        require(int(r["minimum"])==int(r["maximum"])==d and int(r["nnz"])==m*d,"degrees")
    require(r["single"]==r["sizes"] and r["pair"]==" ".join(str(min(int(x),257)) for x in r["edge"].split()),
            "same projections")
    for field,total in (("active","sizes"),("adjacent","pair_sizes")):
        require(all(y-x in (0,1) and x>=0 for x,y in zip(signed.numbers(r,field),signed.numbers(r,total),strict=True)),
                "zero word")
    card = trio.unpack(r)
    keep = ids(r)
    reduced = {part:card[tuple(keep[j] for j in part)]
               for a in (1,2,3) for part in combinations(range(len(keep)),a)}
    result = {}
    for name in NAMES[5:]:
        if name in NAMES[5:9]:
            p = twins.schedule(name,r)
        elif name in ("fit","join"):
            p = signed.plan(name,r)
        elif name.startswith("active"):
            kind = {"active1":"solo","active2":"pair-ops","active3":"ops"}[name]
            p = trio.solve(dict(r,k=len(keep)*8),kind,reduced)
            p["method"] = name
            p["parts"] = " ".join("+".join(str(keep[int(j)]) for j in group.split("+")) for group in p["parts"].split())
            require(sorted(map(int,p["parts"].replace("+"," ").split()))==keep,"active cover")
        else:
            p = trio.solve(r,name,card)
        fields = ("case","method","groups","keys","pitch","words","gaps","left_B","work_B",
                  "work_read_B","work_write_B","parts","mask_B","ops","scratch_B")
        result[name] = {k:p.get(k,"") for k in fields}
    for label,control in (("active3","ops"),("active1","solo")):
        require(result[label]["ops"]<=result[control]["ops"],"projection bound")
        if len(keep)==16:
            require(dict(result[label],method=control)==result[control],"changed full cover")
    return result


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"coverage")
    for case,items in jobs.items():
        m = int(items[1]["m"])
        for name in NAMES:
            left,work = signed.shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[case,phase,name]
                expect = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expect.update(allocated_B=0,dst_write_B=16*m)
                    if name in items[2]:
                        expect.update({k:items[2][name][k] for k in ("work_read_B","work_write_B")})
                    elif name in ("fast4","fast8","rot8"):
                        expect.update(work_read_B=work+8*(128//int(name[-1]))*(m-1),work_write_B=work)
                else:
                    require(int(x["allocated_B"])>=left,"missing left copy")
                require(int(x["insns"])>0,"empty interval")
                for k,v in expect.items():
                    require(int(x[k])==v,f"{case} {phase} {name} {k}: {x[k]} != {v}")


def main(args):
    require(not args.offline or args.check,"--offline requires --check")
    require(not (args.smoke and args.check),"--smoke uses guest")
    require(tuple(method_names("corpus128"))==NAMES,"guest order")
    jobs = {}
    for r in fixtures(args.offline,args.smoke):
        require(r["case"] not in jobs,"duplicate input")
        jobs[r["case"]] = (None,r,plans(r))
    require(set(jobs)==set(SMOKE if args.smoke else ROSTER),"dataset coverage")
    print("checked",len(jobs),"inputs",flush=True)
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(x["case"],x["phase"],x["method"]):x for x in rows}
        require(len(rows)==len(counts),"duplicate counters")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="corpus128",roster=NAMES,layout=signed.shape)
    verify(jobs,counts)
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"plans.csv",(p for _,_,plans in jobs.values() for p in plans.values()),args.check)
        output(dest,counts.values(),args.check)
    print("verified",len(counts)//2,"public panel products per order")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--offline","--smoke"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
