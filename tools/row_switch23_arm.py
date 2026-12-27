"""Check order-preserving scan selection against constant-bit interval costs."""
from argparse import ArgumentParser
from array import array
from itertools import chain, groupby
from random import Random
from struct import pack

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_rows23_arm as ref
from zeroprobe.build_probe import method_names

ROOT = ref.DATA/"switch23"
NAMES = ref.NAMES[:6]+("one","dp32","dp128","dp512")
SIZES = (1021,6144,13317)
FRACTIONS = (2,6,8,9,10,14)
COST = ((74,90,76),(None,90,99))


def solve(flags,name):
    """One best label per maximal constant-bit interval, not per quartet."""
    if name=="one":
        k = sum(flags)
        return [0 if not k else 2 if k*16<=len(flags)*9 else 1]*len(flags)
    fee = int(name[2:])
    costs,trace = {0:0,1:0,2:0},[]
    for bit,group in groupby(flags):
        size = sum(1 for _ in group)
        scores,back = {},{}
        for state,cost in enumerate(COST[bit]):
            if cost is None:
                continue
            base,_,back[state] = min((v+fee*(j!=state),j!=state,j) for j,v in costs.items())
            scores[state] = base+size*cost
        trace.append((size,back))
        costs = scores
    end = min(costs,key=lambda i:(costs[i],i))
    path = []
    for size,back in reversed(trace):
        path.extend([end]*size)
        end = back[end]
    return path[::-1]


def plan(key,rows,flags,name):
    path = solve(flags,name)
    start,body,runs = 0,0,0
    code = bytearray()
    for state,group in groupby(path):
        end = start+sum(1 for _ in group)
        words = end-start if state==1 else sum(flags[start:end])
        require(0<end-start<32768 and (state!=0 or not words),"run length")
        code.extend(pack("<I",state+4*(end-start)+(words<<17)))
        runs += 1
        for j in range(start,end):
            block = rows[4*j:4*j+4]
            body += COST[flags[j]][state]
            if state==1:
                for row in block:
                    code.extend(row)
                    if len(row)==2:
                        code.append(0)
            else:
                at = len(code)
                for row in block:
                    code.extend(row[:2])
                if flags[j]:
                    code[at] += 128
                    code.extend(row[2] if len(row)==3 else 0 for row in block)
        start = end
    for row in rows[4*len(flags):]:
        code.extend(row)
        if len(row)==2:
            code.append(0)
    check = 2166136261
    for byte in code:
        check = ((check^byte)*16777619)&0xffffffff
    require(start==len(flags),"tail")
    return dict(case=key,method=name,empty=path.count(0),pred=path.count(1),block=path.count(2),
                runs=runs,body=body,score=body+int(name[2:])*runs if name!="one" else "",
                left_B=len(code),fnv=check)


def records(write):
    if write:
        FIXTURES.mkdir(exist_ok=True,parents=True)
    for m in SIZES:
        n = m//4
        for d in (0,16,*FRACTIONS):
            rng = Random(202612280032+100*m+d)
            active = (n*d+8)//16
            def row(third):
                return tuple(sorted(rng.sample(range(128),2+int(third))))
            blocks = []
            for i in range(n):
                count = 4 if d==16 else rng.randrange(1,5) if i<active else 0
                has = set(rng.sample(range(4),count))
                blocks.append(tuple(row(k in has) for k in range(4)))
            tail = [row(d==16) for _ in range(m%4)]
            rhs = array("b",[-128,127,0,1]+[rng.randrange(-128,128) for _ in range(508)])
            if d in (0,16):
                profiles = [("all2" if not d else "all3",blocks)]
            else:
                chunks = [blocks[j:j+32] for j in range(0,n,32)]
                rng.shuffle(chunks)
                spread = blocks.copy()
                rng.shuffle(spread)
                profiles = [("front"+str(d),blocks),("patch"+str(d),list(chain(*chunks))),
                            ("spread"+str(d),spread)]
            for profile,data in profiles:
                key = f"switch23-{profile}-{m}"
                require(sorted(data)==sorted(blocks),"quartet multiset")
                rows = list(chain(*data))+tail
                flags = [int(any(len(x)==3 for x in q)) for q in data]
                require(sum(flags)==active and len(rows)==m,"population")
                r = ref.inspect(key,profile,m,ref.make_frame(rows,rhs),write)
                require(r["blocks"]==active,"input degree")
                r.update(numer=d,runs=sum(1 for _ in groupby(flags)))
                plans = {name:plan(key,rows,flags,name) for name in NAMES[6:]}
                yield plans,r


def shape(name,items):
    if name in NAMES[:6]:
        return ref.shape(name,items)
    r = items[0][name]
    return r["left_B"],0,r["fnv"],r["runs"],r["body"]


def main(args):
    require(not args.offline or args.check,"--offline requires --check")
    require(not args.smoke or not args.check,"--smoke and --check")
    require(tuple(method_names("switch23"))==NAMES,"guest order")
    jobs = {r["case"]:(p,r) for p,r in records(not args.offline)}
    require(len(jobs)==60,"input count")
    if args.smoke:
        jobs = {k:v for k,v in jobs.items() if k.endswith("-1021") and
                v[1]["profile"] in ("all2","all3","front8","spread9","patch6","spread14")}
    names = NAMES[6:] if args.into else NAMES
    experiment = "switch23into" if args.into else "switch23"
    require(not args.initial or args.into and args.offline,"--initial requires --into --offline")
    # The original byte reader is archived at commit 6d0b06a2.
    path = ROOT/"arm"/("into.csv" if args.initial else "chunk.csv" if args.into else "counts.csv")
    if args.offline:
        rows = read(path)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate record")
    else:
        counts,_,_ = measure(jobs,methods=names,replay=False,experiment=experiment,roster=NAMES,layout=shape)
    ref.verify(jobs,names,counts,shape)
    if args.into:
        base = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm"/"counts.csv")}
        for key,r in counts.items():
            old = base[key]
            require(all(int(r[k])==int(old[k]) for k in ("left_B","work_B")),"plan mismatch")
            if r["phase"]=="setup":
                m = int(r["m"])
                capacity = 3*m+4
                require(int(r["left_B"])<=capacity<=int(r["allocated_B"])<int(old["allocated_B"]),"arena reduction")
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r in jobs.values()),args.check)
        output(ROOT/"plans.csv",(r for p,_ in jobs.values() for r in p.values()),args.check)
        output(path,counts.values(),args.check)
    print(len(jobs),"inputs,",len(counts)//2,"products per order, four scan plans per input")


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    for flag in ("--smoke","--offline","--check","--into","--initial"):
        parser.add_argument(flag,action="store_true")
    main(parser.parse_args())
