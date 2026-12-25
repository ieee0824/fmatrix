"""Apply local cell matchings on raspi0 with unchanged dense regions."""
import argparse
import csv
import struct
import sys

if __package__:
    from . import half as h
else:
    import half as h

require,probe = h.require,h.probe
SUITES = dict(chain=12,shuffle=12,coverwide=8,public=6) | h.cc.ZIP | h.cc.VOTES
NAMES = ("natural","vote-one","vote-16","vote-4")
PHASES = ("left","fresh","core")
BASE = ("suite","case","m","k","n","nnz","inputs","answer")
INFO = h.LEFT+("groups","work_B","arena_B","tag_B")


def tag_size(method,k):
    return dict(zip(NAMES,(0,1,(k+15)//16,(k+3)//4)))[method]


def series(suite):
    data = bytearray(32)
    cases = []
    for p in h.cc.problems(suite):
        frame,a,y = h.pc.frame(p)
        require(p.k%4==0 and p.n==4,"invalid cell study shape")
        data.extend(frame)
        cases.append(dict(suite=suite,case=p.case,m=p.m,k=p.k,n=p.n,
                          nnz=sum(v!=0 for v in p.a),inputs=a,answer=y))
    require(len(data)<=96<<20 and len(cases)==SUITES[suite],"invalid cell inputs")
    struct.pack_into("<4I",data,0,h.pc.MAGIC,len(data),len(cases),128)
    return data,cases


def run(out,markers,suite,data,cases,reverse,timeout):
    label = f"cells-{suite}-{int(reverse)}"
    path = out/(label+".bin")
    struct.pack_into("<I",data,12,128+int(reverse))
    path.write_bytes(data)
    rows = []

    def receive(read):
        for i,meta in enumerate(cases,1):
            case,k = meta["case"],meta["k"]
            require(read(1)==(i,),f"wrong frame {case}")
            order = range(len(NAMES))
            for j in reversed(order) if reverse else order:
                method = NAMES[j]
                require(read(1)==(j,),f"wrong mode {case} {method}")
                fields = dict(zip(INFO,read(len(INFO)),strict=True))
                size = fields["tag_B"]
                require(size==tag_size(method,k),"wrong tag count")
                digits = []
                for pos in range(0,size,16):
                    v, = read(1)
                    for _ in range(min(16,size-pos)):
                        require((v&3)<3,"bad permutation")
                        digits.append(str(v&3))
                        v >>= 2
                    require(v==0,"nonzero code padding")
                for phase in PHASES:
                    if phase!="left":
                        err, = read(1)
                        if err:
                            actual,want = read(2)
                            raise ValueError(f"{case} {method} {phase} output {err-1}: {actual} != {want}")
                    rows.append(dict(**meta,method=method,phase=phase,**fields,codes="".join(digits) or "-"))
    traces = probe.boot(out,markers,label,path,receive,timeout,shift=7 if reverse else 3,detail=True)
    probe.validate_branches(traces[3])
    for r,c in zip(rows,traces[4:],strict=True):
        h.counts(c)
        require(c["dst_write_B"]==(0 if r["phase"]=="left" else 16*r["m"]) and
                not c["dst_read_B"],"output traffic")
        r.update(c)
    return sorted(rows,key=lambda r:(r["case"],r["method"],r["phase"]))


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("suites",nargs="*")
    ap.add_argument("--timeout",type=float,default=1800)
    args = ap.parse_args()
    out,markers = probe.build()
    writer = None
    for s in args.suites or SUITES:
        data,cases = series(s)
        a,b = (run(out,markers,s,data,cases,rev,args.timeout) for rev in (False,True))
        if a!=b:
            x,y = next((x,y) for x,y in zip(a,b,strict=True) if x!=y)
            raise ValueError(f"order dependence: {x} {y}")
        if writer is None:
            writer = csv.DictWriter(sys.stdout,list(a[0]),lineterminator="\n")
            writer.writeheader()
        writer.writerows(a)
        sys.stdout.flush()
        products = [r for r in a if r["phase"]!="left"]
        print(f"{s}: {len(cases)} inputs, {len(products)} products, {sum(4*r['m'] for r in products)} "
              "elements, identical traces",file=sys.stderr,flush=True)


if __name__=="__main__":
    main()
