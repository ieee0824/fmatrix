"""Three-way observed keys: independently optimize the cover and validate QEMU products."""
from argparse import ArgumentParser
from array import array
from functools import cache
from hashlib import sha256
from itertools import combinations
from random import Random
from struct import pack_into
import sys

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_pair_marginals as marginals
import row_strips_arm as ref
import row_twins_arm as pairs
from zeroprobe.build_probe import method_names

ROOT = ref.DATA/"trios"
NAMES = ("dense","direct-or-csr","fast4","fast8","solo","pair","pair-ops","third","ops","space","safe")
REVERSE = {row:i for i,row in enumerate(ref.MASKS)}


def frame_for(cols,rhs):
    n,m = len(cols),len(cols[0])
    data = b"".join(ref.MASKS[b] for row in zip(*cols,strict=True) for b in row)
    k = 8*n
    if k==128:
        return ref.binary_frame(m,data,rhs)
    require(k==64 and len(rhs)==256,"dimensions")
    want = array("i")
    for i in range(m):
        pos = [j for j,v in enumerate(data[i*k:i*k+k]) if v]
        want.extend(sum(rhs[4*j+d] for j in pos) for d in range(4))
    if sys.byteorder!="little":
        want.byteswap()
    out = bytearray(64)
    for part in (data,rhs.tobytes(),want.tobytes()):
        out.extend(part)
        out.extend(bytes(-len(out)%32))
    pack_into("<3I",out,0,0x314d4d50,len(out),1)
    pack_into("<4I",out,32,len(out)-32,m,k,4)
    return out


def extra(smoke):
    rows = list(marginals.base())
    for t in ((1,) if smoke else (1,16,60)):
        rng = Random(202612280100+t)
        rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(254)])
        for name,masks in (("four",marginals.LAYERS),("three",(15,51,240,204))):
            cols = [bytes(v)*t for v in zip(*marginals.codes(rows,masks),strict=True)]
            yield f"trios-{name}-{257*t}","cross",cols,rhs
    for m in ((509,) if smoke else (509,4093,12289)):
        rng = Random(202612280200+m)
        rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
        core = []
        for j in range(6):
            x = list(range(128))+rng.choices(range(128),k=m-128)
            rng.shuffle(x)
            core.append(x)
        cols = []
        for i in range(16):
            palette = rng.sample(range(256),128)
            cols.append(bytes(palette[x] for x in core[i%5 if i<15 else 5]))
        yield f"trios-linked-{m}","linked",cols,rhs
        mixed = [bytes(rng.sample(x,len(x))) for x in cols]
        yield f"trios-loose-{m}","linked",mixed,rhs


def measure_case(case,band,frame,m,k):
    left = bytes(frame[64:64+m*k])
    degrees = [sum(left[x:x+k]) for x in range(0,len(left),k)]
    stride = k//8
    stream = bytes(REVERSE[left[x:x+8]] for x in range(0,len(left),8))
    columns = [stream[x::stride] for x in range(stride)]
    card = {}
    for size in (1,2,3):
        for S in combinations(range(stride),size):
            # Keep exact counts below the ceiling and a common marker above it.
            found = set()
            for v in zip(*(columns[i] for i in S),strict=True):
                found.add(v)
                if len(found)>256:
                    break
            card[S] = len(found)
    names = ("single","pair","triple")
    return dict(case=case,band=band,m=m,k=k,degree=0,minimum=min(degrees),maximum=max(degrees),nnz=sum(degrees),
                inputs=sha256(frame[64:64+m*k+k*4]).hexdigest(),
                answer=sha256(frame[64+m*k+k*4:64+m*k+k*4+16*m]).hexdigest(),
                **{name:" ".join(str(q) for S,q in card.items() if len(S)==d) for d,name in enumerate(names,1)})


def fixtures(offline,smoke):
    old = read(pairs.ROOT/"cases.csv")
    if offline:
        saved = read(ROOT/"cases.csv")
        require(len(saved)==72,"record length")
    require(len(old)==60,"controls")
    for j,rec in enumerate(old):
        key = rec["case"]
        if smoke and key not in ("tr-paint-sorted-257","strips-uniform-509","twins-broken-509"):
            continue
        band = "prior" if j<30 else "strips" if j<48 else "twins"
        if offline:
            v = saved[j]
        else:
            frame = (FIXTURES/(key+".pmm1")).read_bytes()
            v = measure_case(key,band,frame,int(rec["m"]),128)
        require(all(str(v[x])==rec[x] for x in ("case","inputs","answer","m","k","nnz","minimum","maximum")),"old data")
        require(v["band"]==band and v["single"]==rec["sizes"],"old sizes")
        require(list(map(int,v["pair"].split()))==[min(257,q) for q in map(int,rec["edge"].split())],"old pair support")
        yield v
    for key,band,cols,rhs in extra(smoke):
        frame = frame_for(cols,rhs)
        if not offline:
            path = FIXTURES/(key+".pmm1")
            if not path.exists():
                path.write_bytes(frame)
            require(path.read_bytes()==frame,"changed case "+key)
        yield measure_case(key,band,frame,len(cols[0]),8*len(cols))


def unpack(r):
    n = int(r["k"])//8
    card = {}
    for d,label in enumerate(("single","pair","triple"),1):
        for S,q in zip(combinations(range(n),d),map(int,r[label].split()),strict=True):
            require(1<=q<=257,"support range")
            if d>1:
                for i in S:
                    sub = card[tuple(u for u in S if u!=i)]
                    require(sub<=q<=sub*card[i,],"inconsistent support")
            card[S] = q
    return card

def solve(r,name,card):
    n,m = int(r["k"])//8,int(r["m"])
    limit = 1 if name=="solo" else 2 if name in ("pair","pair-ops") else 3
    # Different from the Go solver: remove the highest vertex. The low
    # digits of the score encode the desired lexicographic tie order.
    choices = [[] for _ in range(n)]
    parts = {}
    for S,q in card.items():
        k = len(S)
        if k>limit or q>256:
            continue
        if name=="safe" and k==3 and min(card[j,]*card[tuple(i for i in S if i!=j)] for j in S)>256:
            continue
        key = sum(1<<i for i in S)
        cost = (12*k+1)*q
        if name=="space":
            cost = m+4+(8+k)*q
        elif name in ("pair","third"):
            cost += 1<<22
        else:
            cost += 6*m
        tag = (k-1)*256+(16*S[1] if k>1 else 0)+(S[2] if k>2 else 0)
        choices[S[-1]].append((key,(cost<<(10*n))+(tag<<(10*(n-1-S[0])))))
        parts[key] = S
    @cache
    def dp(mask):
        if not mask:
            return 0
        return min(cost+dp(mask^key) for key,cost in choices[mask.bit_length()-1] if mask&key==key)
    groups = []
    mask = (1<<n)-1
    while mask:
        value = dp(mask)
        key = next(key for key,cost in choices[mask.bit_length()-1] if mask&key==key and cost+dp(mask^key)==value)
        groups.append(parts[key])
        mask ^= key
    dp.cache_clear()
    groups.sort()
    require(sorted(i for g in groups for i in g)==list(range(n)),"invalid partition")
    sizes = [card[S] for S in groups]
    words,pitch,order = ref.placement(sizes,"weave")
    keys,ng = sum(sizes),len(groups)
    part = " ".join("+".join(map(str,groups[i])) for i in order)
    masks = sum(len(S)*card[S] for S in groups)
    scratch = 256*max(map(len,groups))
    return dict(case=r["case"],method=name,groups=ng,parts=part,keys=keys,mask_B=masks,
                ops=ng*6*m+12*masks+keys,pitch=pitch,words=words,gaps=words-keys,scratch_B=scratch,
                left_B=5+4*ng+masks+m*ng,work_B=8*words+scratch,
                work_write_B=8*(32*n+keys),work_read_B=8*(30*n+2*masks+ng*m))


def shape(name,items):
    r = items[1]
    m,k,z = (int(r[key]) for key in ("m","k","nnz"))
    direct = z if r["minimum"]==r["maximum"] else 2*z+4*m
    base = {"dense":(m*k,8*k),"direct-or-csr":(direct,0),
            "fast4":(m*k//8,32*k),"fast8":(m*k//8,256*k)}
    if name in base:
        return *base[name],0,0,0
    row = items[2][name]
    return row["left_B"],row["work_B"],0,0,0


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"incomplete counters")
    for case,items in jobs.items():
        m,k = int(items[1]["m"]),int(items[1]["k"])
        if items[1]["band"]=="cross":
            p = items[2]["third"]
            want = 3 if "-three-" in case else 4
            require(p["groups"]==want,"counterexample")
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[case,phase,name]
                exp = dict(m=m,k=k,left_B=left,work_B=work,dst_read_B=0,
                           dst_write_B=16*m if phase=="full" else 0)
                if phase=="full" and name in items[2]:
                    exp.update({key:items[2][name][key] for key in ("work_read_B","work_write_B")})
                if phase=="full" and name in ("fast4","fast8"):
                    ng = k//int(name[-1])
                    exp.update(work_write_B=work,work_read_B=work-8*ng+8*ng*m)
                for key,value in exp.items():
                    require(int(x[key])==value,f"{case} {name} {phase} {key}: {x[key]} vs {value}")
                alloc = int(x["allocated_B"])
                require(int(x["insns"])>0 and (alloc>=left if phase=="setup" else alloc==0),"arena")


def main(args):
    require(not args.offline or args.check,"--offline needs --check")
    require(not (args.smoke and args.check),"smoke uses guest")
    require(tuple(method_names("trios"))==NAMES,"guest order")
    jobs = {}
    for r in fixtures(args.offline,args.smoke):
        card = unpack(r)
        jobs[r["case"]] = (None,r,{n:solve(r,n,card) for n in NAMES[4:]})
    require(len(jobs)==(7 if args.smoke else 72),"case count")
    print("reconstructed",len(jobs),"cases",flush=True)
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(x["case"],x["phase"],x["method"]):x for x in rows}
        require(len(rows)==len(counts),"duplicate counters")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="trios",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"plans.csv",(p for _,_,plans in jobs.values() for p in plans.values()),args.check)
        output(dest,counts.values(),args.check)
    print(len(jobs),"cases,",len(counts)//2,"products per order and exact working-table traffic")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    for opt in ("--check","--offline","--smoke"):
        cli.add_argument(opt,action="store_true")
    main(cli.parse_args())
