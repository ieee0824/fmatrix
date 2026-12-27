"""Audit the exact uniform-stride orders by placing multisets from the right."""
from argparse import ArgumentParser
from collections import Counter
from functools import lru_cache
from itertools import accumulate
import json
from math import prod
from statistics import median
import subprocess
from pathlib import Path

from armprobe.report import require
from row_compact import read
from row_order import output

ROOT = Path(__file__).resolve().parents[1]
TABLES = ROOT/"results/row-order/strips"
REPORT = TABLES/"order"
LABELS = ("narrow","short","quick")
EXAMPLES = {"forced-256":[256]*9+[1]*7,"last-hole":[256]*8+[255]+[1]*7,
            "shorter-at-256":[256]*2+[255]*13+[1]}


def checked(q,order,step):
    require(0<=step<=256 and sorted(order)==list(range(16)),"invalid permutation")
    end = 0
    for i,g in enumerate(order):
        end = max(i*step,end)+q[g]
        require(end<=i*step+256,"invalid offset")
    return end


@lru_cache(maxsize=512)
def feasible(q,step,length):
    # Place the rightmost remaining group as late as possible. A state
    # records how many groups of each size are not yet placed. Retain
    # the latest start among possible suffixes, independent of order.
    if step<0 or sum(q)>length or step*15+min(q)>length:
        return False
    histogram = Counter(q)
    sizes,freq = tuple(histogram),tuple(histogram.values())
    radix = [v+1 for v in freq]
    gap = list(accumulate(radix,lambda x,y:x*y,initial=1))[:-1]
    require(prod(radix)<=65536,"multiset cardinality")
    states = {prod(radix)-1:length}
    for i in range(15,-1,-1):
        earlier = {}
        left = step*i
        right = left+256
        for state,end in states.items():
            cap = min(end,right)
            for j,num in enumerate(sizes):
                pos = cap-num
                if pos>=left and (state//gap[j])%radix[j]:
                    k = state-gap[j]
                    if pos>earlier.get(k,-1):
                        earlier[k] = pos
        if not earlier:
            return False
        states = earlier
    return 0 in states


def prove(sizes,narrow,short):
    q = tuple(sorted(sizes))
    p,w = narrow
    best,length = short
    require(best>=p and length<=w and length>=sum(q),"objective order")
    require(not feasible(q,p-1,4096) and not feasible(q,p,w-1),"narrow optimum")
    for test in range(p,257):
        # A smaller tied step is also an improvement.
        bound = length if test<best else length-1
        if test*15+min(q)>bound or sum(q)>bound:
            break
        require(not feasible(q,test,bound),f"shorter or smaller tied placement {q} {test}")
    total = sum(q)
    lower = max(0,(total-256+14)//15)
    require(137*p<=256*lower and p-lower<=119,"pitch bound")
    require(2310*length<=3841*total and length-total<=1531,"extent bound")
    require((p-lower==119)==(q==tuple(sorted(EXAMPLES["forced-256"]))),"pitch equality")
    require((length-total==1531)==(q==tuple(sorted(EXAMPLES["last-hole"]))),"length equality")


def source():
    rows = read(TABLES/"cases.csv")
    require(len(rows)==48 and len(set(r["case"] for r in rows))==48,"rows")
    jobs = [(r["case"],"prior" if r["profile"]=="prior" else "new",
             list(map(int,r["sizes"].split()))) for r in rows]
    jobs.extend((name,"example",q) for name,q in EXAMPLES.items())
    return jobs


def generate(jobs,offline):
    if offline:
        old = read(REPORT/"orders.csv")
        require(len(old)==len(jobs),"saved orders")
        for r,(name,_,_) in zip(old,jobs,strict=True):
            require(r["case"]==name,"reordered results")
            yield [dict(Step=int(r[k+"_pitch"]),Words=int(r[k+"_words"]),
                        Order=list(map(int,r[k+"_order"].split()))) for k in LABELS]
        return
    data = "".join(json.dumps(q)+"\n" for _,_,q in jobs)
    result = subprocess.run(["go","run","./cmd/striporder"],cwd=ROOT,input=data,text=True,
                            capture_output=True,check=True)
    yield from map(json.loads,result.stdout.splitlines())


def main(args):
    require(not args.offline or args.check,"use --offline with --check")
    jobs = source()
    old = {(r["case"],r["method"]):r for r in read(TABLES/"plans.csv")}
    records,results,bands = [],[],[]
    for (name,group,q),plans in zip(jobs,generate(jobs,args.offline),strict=True):
        require(len(q)==16 and min(q)>0 and max(q)<=256,"demands")
        r = dict(case=name,group=group,keys=sum(q),lower=max(0,(sum(q)-242)//15))
        for label,p in zip(LABELS,plans,strict=True):
            require(checked(q,p["Order"],p["Step"])==p["Words"],"inconsistent plan")
            r[label+"_pitch"] = p["Step"]
            r[label+"_words"] = p["Words"]
            r[label+"_order"] = " ".join(map(str,p["Order"]))
        a,b = ((p["Step"],p["Words"]) for p in plans[:2])
        prove(q,a,b)
        r.update(gaps=b[1]-sum(q),cost_of_min_pitch=a[1]-b[1])
        records.append(r)
        if group=="example":
            continue
        for label in ("peak","tight","weave","quick"):
            if label=="quick":
                words,step = r["quick_words"],r["quick_pitch"]
            else:
                plan = old[name,label]
                words,step = int(plan["words"]),int(plan["pitch"])
                require(checked(q,list(map(int,plan["order"].split())),step)==words,"wrong reference")
            require(words>=b[1] and step>=a[0],"wrong optimum")
            results.append(dict(case=name,group=group,method=label,keys=sum(q),pitch=step,
                                words=words,optimum=b[1],gap=words-sum(q),extra=words-b[1],
                                ratio=f"{words/b[1]:.7f}",equal=int(words==b[1])))
    for group in ("prior","new"):
        for method in ("peak","tight","weave","quick"):
            samples = [r for r in results if r["group"]==group and r["method"]==method]
            require(len(samples)==(30 if group=="prior" else 18),"coverage")
            ratios = [r["words"]/r["optimum"] for r in samples]
            bands.append(dict(group=group,method=method,n=len(samples),exact=sum(r["equal"] for r in samples),
                              median_gap=median(r["gap"] for r in samples),
                              median_extra=median(r["extra"] for r in samples),max_extra=max(r["extra"] for r in samples),
                              median_ratio=f"{median(ratios):.7f}",max_ratio=f"{max(ratios):.7f}"))
    for file,rows in (("orders",records),("overhead",results),("summary",bands)):
        output(REPORT/(file+".csv"),rows,args.check)
    print(len(records),"optima checked from the right,",len(results),"heuristic comparisons")
    print("positive loss at minimum pitch",Counter(r["group"] for r in records if r["cost_of_min_pitch"]))


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--offline",action="store_true")
    main(ap.parse_args())
