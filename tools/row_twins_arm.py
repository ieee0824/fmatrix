"""Partially paired dictionaries: exact costs, full-byte group counts and ARM traffic."""
from argparse import ArgumentParser
from array import array
from functools import cache
from itertools import combinations
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_strips_arm as ref
from zeroprobe.build_probe import method_names

ROOT = ref.DATA/"twins"
NAMES = ("dense","direct-or-csr","lut4","lut8","tight","pair","fast4","fast8",
         "fast-tight","fast-pair","greedy","bound","match","rent")
EXTRA = ("adjacent","hidden","broken","bridge")
VERTICES = range(16)
PAIRS = list(combinations(VERTICES,2))


def additional(m):
    rng = Random(202612272500+100*m)
    colors = [rng.sample(range(256),128) for _ in VERTICES]
    def stream():
        values = list(range(128))+rng.choices(range(128),k=m-128)
        rng.shuffle(values)
        return values
    coupled = [stream() for j in range(8)]
    extra = stream()
    bridge = [[rng.randrange(4096) for _ in range(m)] for _ in range(4)]
    rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    for profile in EXTRA:
        order = list(VERTICES)
        if profile in ("hidden","broken"):
            order = order[::2]+order[1::2]
        data = bytearray(16*m)
        right = array("b")
        for k,g in enumerate(order):
            right.extend(rhs[32*g:32*(g+1)])
            if profile=="bridge":
                shift = (2,4,0,6)[g%4]
                values = (v>>shift&63 for v in bridge[g//4])
            else:
                values = extra if profile=="broken" and g==15 else coupled[g//2]
            data[k::16] = bytes(colors[g][y] for y in values)
        frame = ref.binary_frame(m,b"".join(ref.MASKS[x] for x in data),right)
        key = f"twins-{profile}-{m}"
        row = ref.inspect(key,"prior",frame,m)
        if profile=="adjacent":
            answer = row["answer"]
        if profile=="hidden":
            require(row["answer"]==answer,"changing the group order changed a sum")
        row["profile"] = profile
        yield row,frame


def observed(r,frame):
    m = int(r["m"])
    raw = frame[64:64+128*m]
    packed = [bytes(sum(raw[i+j]<<j for j in range(8)) for i in range(8*g,len(raw),128))
              for g in VERTICES]
    require(list(map(int,r["sizes"].split()))==[len(set(v)) for v in packed],"singleton support")
    edge = {(i,j):len(set(zip(packed[i],packed[j],strict=True))) for i,j in PAIRS}
    require([edge[i,i+1] for i in range(0,16,2)]==list(map(int,r["pair_sizes"].split())),"adjacent pairs")
    return " ".join(map(str,edge.values()))


def group_inputs():
    """Check all lookup loops without changing the timed roster."""
    m = 521
    rng = Random(2026122788)
    rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    for want in range(8,17):
        data = bytearray(16*m)
        for i in VERTICES:
            col = [v&255 for v in range(m)]
            rng.shuffle(col)
            if i>=8 and i-8<16-want:
                col = [v^213 for v in data[i-8::16]]
            data[i::16] = bytes(col)
        frame = ref.binary_frame(m,b"".join(ref.MASKS[x] for x in data),rhs)
        key = f"twins-groups-{want}"
        r = ref.inspect(key,"prior",frame,m)
        rec = dict(r,edge=observed(r,frame))
        require(schedule("match",rec)["groups"]==want,"group fixture")
        path = FIXTURES/(key+".pmm1")
        if not path.exists():
            path.write_bytes(frame)
        require(path.read_bytes()==frame,"changed fixture")
        yield rec


def records(offline,smoke):
    if offline:
        old = read(ref.ROOT/"cases.csv")
        archived = read(ROOT/"cases.csv")
        require(len(archived)==60 and len(old)==48,"archived count")
        for a,b in zip(old,archived[:48],strict=True):
            require(all(b[k]==v for k,v in a.items()),"reference fixture")
        for b in archived[:48]:
            yield b
    else:
        for r in ref.cases(True):
            if smoke and r["case"] not in ("strips-uniform-509","strips-spike-509","strips-full-509"):
                continue
            frame = (FIXTURES/(r["case"]+".pmm1")).read_bytes()
            yield dict(r,edge=observed(r,frame))
    for m in ((509,) if smoke else (509,4093,12289)):
        for r,frame in additional(m):
            if not offline:
                path = FIXTURES/(r["case"]+".pmm1")
                if not path.exists():
                    path.write_bytes(frame)
                require(path.read_bytes()==frame,"changed fixture")
            yield dict(r,edge=observed(r,frame))


def matching(q,edge,name,m):
    weight = {**edge,**{(i,i):q[i] for i in VERTICES}}
    if name=="bound":
        weight.update({(i,j):q[i]*q[j] for i,j in PAIRS})
    # Optimize a pair of integers, taking the highest free vertex.
    # The Go routine uses the opposite end and one shifted cost.
    def charge(x,y,prior):
        z = weight[x,y]
        return (prior[0]+((m+7)//8+z if name=="rent" else 1),prior[1]+(0 if name=="rent" else z))
    @cache
    def solve(mask):
        if not mask:
            return (0,0)
        i = mask.bit_length()-1
        return min(charge(j,i,solve(mask&~((1<<j)|(1<<i)))) for j in range(i+1)
                   if mask>>j&1 and weight[j,i]<=256)
    groups = []
    mask = 65535
    while mask:
        i = (mask&-mask).bit_length()-1
        opts = [j for j in range(i,16) if mask>>j&1 and weight[i,j]<=256]
        if name=="greedy":
            j = opts[1] if len(opts)>1 else i
        else:
            best = solve(mask)
            j = next(j for j in opts if charge(i,j,solve(mask&~((1<<i)|(1<<j))))==best)
        groups.append((i,j))
        mask &= ~((1<<i)|(1<<j))
    solve.cache_clear()
    return groups


def schedule(name,r):
    q = list(map(int,r["sizes"].split()))
    edge = dict(zip(PAIRS,map(int,r["edge"].split()),strict=True))
    m = int(r["m"])
    require(all(max(q[i],q[j])<=z<=min(m,q[i]*q[j]) for (i,j),z in edge.items()),"supports")
    if name in ("fast-tight","fast-pair"):
        adj = [(i,i+1) for i in range(0,16,2)]
        groups = adj if name=="fast-pair" and max(edge[p] for p in adj)<=256 else [(i,i) for i in VERTICES]
        placement = "tight"
    else:
        groups = matching(q,edge,name,m)
        placement = "weave"
    n = len(groups)
    sizes = [q[i] if i==j else edge[i,j] for i,j in groups]
    require(8<=n<=16 and max(sizes)<=256,"invalid pair")
    words,step,order = ref.placement(sizes,placement)
    keys = sum(sizes)
    masks = sum(s*(1+(x!=y)) for s,(x,y) in zip(sizes,groups,strict=True))
    plan = " ".join(f"{groups[g][0]}+{groups[g][1]}" for g in order)
    return dict(case=r["case"],method=name,groups=n,parts=plan,keys=keys,mask_B=masks,
                pitch=step,words=words,gaps=words-keys,left_B=5+3*n+masks+m*n,
                work_B=8*words+(256 if n==16 else 512),work_write_B=8*(512+keys),
                work_read_B=8*(32*15+2*masks+n*m))


def shape(name,items):
    if name in ("fast4","fast8"):
        return ref.shape("lut"+name[-1],items)
    if name in ("tight","pair"):
        return ref.shape("fast-"+name,items)
    return ref.shape(name,items)


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"counter coverage")
    for case,items in jobs.items():
        m = int(items[1]["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[case,phase,name]
                exp = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,
                           dst_write_B=16*m if phase=="full" else 0)
                if phase=="full" and name in items[2]:
                    exp.update({k:items[2][name][k] for k in ("work_read_B","work_write_B")})
                if phase=="full" and name in ("fast4","fast8"):
                    ng = 128//int(name[-1])
                    exp.update(work_write_B=work,work_read_B=work-8*ng+8*ng*m)
                for key,value in exp.items():
                    require(int(x[key])==value,f"{case} {name} {phase} {key}: got {x[key]}, expected {value}")
                alloc = int(x["allocated_B"])
                require(int(x["insns"])>0 and (alloc>=left if phase=="setup" else alloc==0),"arena")


def main(args):
    require(not args.offline or args.check,"--offline requires --check")
    require(sum((args.smoke,args.groups,args.check))<=1,"choose one execution mode")
    require(tuple(method_names("twins"))==NAMES,"guest order")
    jobs = {r["case"]:(None,r,{name:schedule(name,r) for name in NAMES[8:]})
            for r in (group_inputs() if args.groups else records(args.offline,args.smoke))}
    require(len(jobs)==(9 if args.groups else 7 if args.smoke else 60),"job count")
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(x["case"],x["phase"],x["method"]):x for x in rows}
        require(len(rows)==len(counts),"duplicate row")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="twins",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not (args.smoke or args.groups):
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"plans.csv",(p for _,_,plans in jobs.values() for p in plans.values()),args.check)
        output(dest,counts.values(),args.check)
    print(len(jobs),"inputs,",len(counts)//2,"products and exact ARM table traffic per boot order")


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    for flag in ("--smoke","--check","--offline","--groups"):
        parser.add_argument(flag,action="store_true")
    main(parser.parse_args())
