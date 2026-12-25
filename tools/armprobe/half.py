"""Hold the ARMv6 left stream fixed and vary the right representation."""
import argparse
import csv
import struct
import sys

if __package__:
    from . import cover_cases as cc, probe
    from .report import counts, require
else:
    import cover_cases as cc
    import probe
    from report import counts, require

pc = cc.pc
WIDTHS = (512,1024,1536,1792,2048,2304,2560,2816,3072,3328,3584,3840,4096,4608,
          6144,8192,8208,16400)
HEIGHTS = (1,2,4,8,16,32,64)
KINDS = ("thin","scatter","bands")
SHIFTS = (0,32,1024,2048)
SUITES = {"rows":35,"width":54,"chain":12,"shuffle":12,"coverwide":8,"zipcase":12,"public":4}
NAMES = ("full","half","raw")
PHASES = ("fresh","core")
LEFT = ("retained_B","records","dense_pairs","dense_segments","mixed","extra")
HEADER = ("suite","case","kind","m","k","n","nnz","inputs","answer")+LEFT


def synthetic(suite,kind,m,k):
    seed = f"right-{suite}-{kind}-{k:05}"
    size = {"few":12,"thin":k//16,"scatter":k//4,"bands":k//4,"dense":k}[kind]
    def locations(_,rng):
        if kind=="dense":
            return range(k)
        if kind!="bands":
            return rng.sample(range(k),size)
        out = []
        for i in range(8):
            width = size//8+int(i<size%8)
            start = rng.randint(k*i//8+8,k*(i+1)//8-8-width)
            out.extend(range(start,start+width))
        return out
    return cc.chains.ci.tc.generated(seed+f"-{m:02}",m,k,4,locations,seed)


def problems(suite):
    if suite=="rows":
        for kind in ("few",*KINDS,"dense"):
            for m in HEIGHTS:
                yield kind,synthetic(suite,kind,m,3072)
    elif suite=="width":
        for k in WIDTHS:
            for kind in KINDS:
                yield kind,synthetic(suite,kind,37,k)
    else:
        for p in cc.problems(suite):
            if p.k%16==0:
                yield "permuted" if p.case.endswith("-shuffle") else "original",p


def shifts(suite,k):
    return SHIFTS if suite=="width" and k in (2048,3072,4096) else (0,)


def geometry(p):
    """Independent suffix tiling. No estimates from the measured assembly."""
    g = dict.fromkeys(LEFT,0)
    for cells,step in cc.chains.pieces(p,False):
        _,size,h,d,e = cc.chains.solve(cells,step,False)
        g["retained_B"] += 4+size
        g["records"] += e
        g["dense_pairs"] += 8*d
        g["dense_segments"] += int(h>0)
        g["mixed"] += int(h>0 and e>0)
        g["extra"] += max(0,h-1)
    return g


def series(suite):
    data = bytearray(32)
    cases = []
    for kind,p in problems(suite):
        frame,h,y = pc.frame(p)
        require(p.n==4 and p.k%16==0 and p.m>0,"bad shape")
        struct.pack_into("<I",frame,20,int(len(shifts(suite,p.k))>1))
        data += frame
        cases.append(dict(suite=suite,case=p.case,kind=kind,m=p.m,k=p.k,n=p.n,
                          nnz=sum(v!=0 for v in p.a),inputs=h,answer=y,**geometry(p)))
    require(len(data)<=96<<20 and len(cases)==SUITES[suite],"bad half-table suite")
    struct.pack_into("<4I",data,0,pc.MAGIC,len(data),len(cases),64)
    return data,cases


def run(out,markers,suite,data,cases,reverse,timeout):
    label = f"{suite}-{int(reverse)}"
    path = out/(label+".bin")
    struct.pack_into("<I",data,12,64+int(reverse))
    path.write_bytes(data)
    rows = []

    def order(items):
        return reversed(items) if reverse else items

    def receive(read):
        for i,meta in enumerate(cases,1):
            case,k = meta["case"],meta["k"]
            require(read(1)==(i,),f"not reached: {case}")
            for off in order(shifts(suite,k)):
                require(read(1)==(off,),f"wrong shift: {case}")
                val = read(len(LEFT))
                require(val==tuple(meta[t] for t in LEFT),f"wrong plan: {case} {val}")
                for j in order(range(3)):
                    name,work = NAMES[j],(2-j)*4*k
                    require(read(2)==(j,work),f"wrong workspace: {case} {name}")
                    for phase in PHASES:
                        err, = read(1)
                        if err:
                            a,b = read(2)
                            raise ValueError(f"{case} {name} {phase} element {err-1}: {a} != {b}")
                        rows.append(dict(**meta,shift=off,method=name,phase=phase,work_B=work))
    traces = probe.boot(out,markers,label,path,receive,timeout,shift=7 if reverse else 3,detail=True)
    probe.validate_branches(traces[3])
    for r,c in zip(rows,traces[4:],strict=True):
        counts(c)
        require(c["dst_write_B"]==16*r["m"] and not c["dst_read_B"],"output traffic")
        r.update(c)
    return sorted(rows,key=lambda r:(r["case"],r["shift"],r["method"],r["phase"]))


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("suites",nargs="*")
    ap.add_argument("--timeout",type=float,default=1800)
    args = ap.parse_args()
    out,markers = probe.build()
    writer = None
    for s in args.suites or SUITES:
        payload,cases = series(s)
        a,b = (run(out,markers,s,payload,cases,rev,args.timeout) for rev in (False,True))
        if a!=b:
            diff = next((x,y) for x,y in zip(a,b,strict=True) if x!=y)
            raise ValueError(f"order dependence: {diff}")
        if writer is None:
            writer = csv.DictWriter(sys.stdout,list(a[0]),lineterminator="\n")
            writer.writeheader()
        writer.writerows(a)
        sys.stdout.flush()
        print(f"{s}: {len(cases)} inputs, {len(a)} products, {sum(4*r['m'] for r in a)} elements, "
              "identical traces",file=sys.stderr,flush=True)


if __name__=="__main__":
    main()
