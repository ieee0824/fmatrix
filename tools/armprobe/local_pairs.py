"""Measure the public LocalPairs entry including preparation on QEMU raspi0."""
import argparse
import csv
import struct
import sys

if __package__:
    from . import cells as c
else:
    import cells as c

cc,pc,probe,require = c.h.cc,c.h.pc,c.probe,c.require
CONTROLS = cc.TOTALS | cc.ZIP | cc.VOTES
SIZES = ((130,4),(131,7),(8195,4),(16410,4))
TYPES = ("ac","ab","ad","per16","per4")
SMALL = tuple((k,4) for k in (2,3,4,5,7,8,9,12,13,15,16,17,20,24,32,48,64,96,128))
SMALL_TYPES = ("ac","ab")
TINY = {"tiny":len(SMALL)*len(SMALL_TYPES)*4}
SUITES = CONTROLS | {"ragged":len(TYPES)*len(SIZES)*4}
NAMES = ("dense","csr","local-chain","local-pairs")
KINDS = (0,1,cc.NAMES.index("local-chain"),len(cc.NAMES))
BASE = c.BASE+("b_skew",)
INFO = ("retained_B","records","dense_pairs","dense_segments","right_B","table_B",
        "temp_B","arena_B","mixed","second","extra","tag_B")
PHASES = ("left","fresh")


def ragged(tiny=False):
    """Force all three codes through both indexed and dense rows."""
    label = "tiny" if tiny else "ragged"
    for k,n in SMALL if tiny else SIZES:
        m = 9
        b = [(101*i)%256-128 for i in range(k*n)]
        for kind in SMALL_TYPES if tiny else TYPES:
            a = [0]*(m*k)
            for i in range((k+3)//4):
                j = dict(ac=2,ab=1,ad=3,per16=1+2*(i//4%2),per4=1+2*(i%2))[kind]
                start = (i%8)*k+4*i
                a[start] = -128
                if 4*i+j<k:
                    a[start+j] = 127
            for j in range(k):
                a[8*k+j] = ((7*j+141)%256-128)|1
            for offset in range(4):
                yield pc.Problem(f"{label}-{k}-{kind}-{offset}",m,k,n,a,b),offset


def series(suite):
    data,cases = bytearray(32),[]
    inputs = ragged(suite=="tiny") if suite in ("ragged","tiny") else ((p,0) for p in cc.problems(suite))
    for p,offset in inputs:
        frame,x,y = pc.frame(p)
        if offset:
            start = (32+p.m*p.k+31)&~31
            end = start+p.k*p.n
            cut = (end+31)&~31
            frame = frame[:start]+bytes(offset)+frame[start:end]+bytes(-(end+offset)%32)+frame[cut:]
            struct.pack_into("<I",frame,0,len(frame))
            struct.pack_into("<I",frame,20,offset)
        data.extend(frame)
        cases.append(dict(suite=suite,case=p.case,m=p.m,k=p.k,n=p.n,
                          nnz=sum(v!=0 for v in p.a),inputs=x,answer=y,b_skew=offset))
    require(len(data)<=96<<20 and len(cases)==(SUITES|TINY)[suite],"invalid pair study")
    struct.pack_into("<4I",data,0,pc.MAGIC,len(data),len(cases),256)
    return data,cases


def run(out,markers,suite,data,cases,reverse,timeout):
    label = f"local-pairs-{suite}-{int(reverse)}"
    path = out/(label+".bin")
    struct.pack_into("<I",data,12,256+int(reverse))
    path.write_bytes(data)
    rows = []

    def receive(read):
        for i,meta in enumerate(cases,1):
            case = meta["case"]
            require(read(1)==(i,),f"wrong frame {case}")
            order = range(len(NAMES))
            for j in reversed(order) if reverse else order:
                method = NAMES[j]
                require(read(1)==(KINDS[j],),f"wrong mode {case} {method}")
                fields = dict(zip(INFO,read(len(INFO)),strict=True))
                for t in ("table_B","temp_B"):
                    fields[t] *= 4
                err, = read(1)
                if err:
                    actual,want = read(2)
                    raise ValueError(f"{case} {method} output {err-1}: {actual} != {want}")
                for phase in PHASES:
                    rows.append(dict(**meta,method=method,phase=phase,**fields))
    traces = probe.boot(out,markers,label,path,receive,timeout,shift=7 if reverse else 3,detail=True)
    probe.validate_branches(traces[3])
    for r,counts in zip(rows,traces[4:],strict=True):
        c.h.counts(counts)
        require(counts["dst_write_B"]==(0 if r["phase"]=="left" else 4*r["m"]*r["n"]) and
                not counts["dst_read_B"],"output traffic")
        r.update(counts)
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
        products = [r for r in a if r["phase"]=="fresh"]
        print(f"{s}: {len(cases)} inputs, {len(products)} products, {sum(r['n']*r['m'] for r in products)} "
              "elements, identical traces",file=sys.stderr,flush=True)


if __name__=="__main__":
    main()
