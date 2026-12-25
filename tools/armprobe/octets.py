"""Measure row-local blocks of eight positions under ARMv6."""
import argparse
import csv
import struct
import sys

if __package__:
    from . import cells as c
else:
    import cells as c

h,require,probe = c.h,c.require,c.probe
BASE,PHASES = c.BASE,c.PHASES
WIDTHS = (8192,24576)
COUNTS = (1,4,7,8,9,15,16,17)
SUITES = c.SUITES | {"octetedge":len(WIDTHS)*len(COUNTS)}
NAMES = ("words-4","words-8","index-16","index-12")
INFO = h.LEFT+("groups8","work_B","arena_B","checksum")


def series(suite):
    if suite!="octetedge":
        return c.series(suite)
    data,meta = bytearray(32),[]
    for k in WIDTHS:
        m,n = 4,4
        b = [(93*j)%256-128 for j in range(k*n)]
        for count in COUNTS:
            a = [0]*(m*k)
            # Each segment ends at slot 4095. No dense block spans two
            # active cells. A record has both coefficients in use.
            for end in range(8192,m*k+1,8192):
                for j in range(count):
                    pos = end-3-128*j
                    a[pos],a[pos+2] = -128,127
            name = f"octetedge-{k}-{count}"
            frame,x,y = h.pc.frame(h.pc.Problem(name,m,k,n,a,b))
            data.extend(frame)
            meta.append(dict(suite=suite,case=name,m=m,k=k,n=n,nnz=2*count*m*(k//8192),inputs=x,answer=y))
    struct.pack_into("<4I",data,0,h.pc.MAGIC,len(data),len(meta),512)
    return data,meta


def run(out,markers,suite,data,cases,reverse,timeout,*,names=NAMES,info=INFO,flag=512,entries=None,
        phases=PHASES,traffic=None):
    label = f"octets-{flag}-{suite}-{int(reverse)}"
    path = out/(label+".bin")
    struct.pack_into("<I",data,12,flag+int(reverse))
    path.write_bytes(data)
    rows = []

    def receive(read):
        for i,meta in enumerate(cases,1):
            case = meta["case"]
            require(read(1)==(i,),f"wrong frame {case}")
            order = range(len(names))
            for j in reversed(order) if reverse else order:
                method = names[j]
                require(read(1)==(j,),f"wrong mode {case} {method}")
                fields = dict(zip(info,read(len(info)),strict=True))
                for phase in phases:
                    if phase!="left":
                        err, = read(1)
                        if err:
                            actual,want = read(2)
                            raise ValueError(f"{case} {method} {phase} output {err-1}: {actual} != {want}")
                    rows.append(dict(**meta,method=method,phase=phase,**fields))
    traces = probe.boot(out,markers,label,path,receive,timeout,shift=7 if reverse else 3,detail=True,entries=entries)
    probe.validate_branches(traces[3])
    for r,c in zip(rows,traces[4:],strict=True):
        h.counts(c)
        if traffic is None:
            require(c["dst_write_B"]==(0 if r["phase"]=="left" else 16*r["m"]) and
                    not c["dst_read_B"],"output traffic")
        else:
            traffic(r,c)
        r.update(c)
    return sorted(rows,key=lambda r:(r["case"],r["method"],r["phase"]))


def main(suites=SUITES,generate=series,**options):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("suites",nargs="*")
    ap.add_argument("--timeout",type=float,default=1800)
    args = ap.parse_args()
    out,markers = probe.build()
    if "audit" in options:
        options["entries"] = options.pop("audit")(out/"bench.elf")
    writer = None
    for s in args.suites or suites:
        data,cases = generate(s)
        a,b = (run(out,markers,s,data,cases,rev,args.timeout,**options) for rev in (False,True))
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
