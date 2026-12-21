"""Post-hoc sensitivity check on v28 per-device times, with and without retry pairs."""
import argparse
from datetime import datetime, timedelta, timezone
from math import sqrt
import re
from statistics import median

from placement import PLAN, PREFIX, WORK, analyze, at, labels, paths, records, shape, shapes_of, write

OP=0x31504d46


def retries(rows,log,opcode=OP):
    # op 16 uploads happen before the group's warmup. Map each repeated
    # calculation to its measurement by the host-side transaction window.
    bad=set()
    for line in log.splitlines():
        if "retry after serial timeout" not in line:
            continue
        stamp,op=line.split(" +0000 UTC retry after serial timeout, op ")
        if op.startswith("16 index "):
            continue
        if not re.fullmatch(f"{opcode} index [0-7]",op):
            raise ValueError("unexpected retried request")
        t=datetime.fromisoformat(stamp[:26]).replace(tzinfo=timezone.utc)
        r,=[x for x in rows if at(x)-timedelta(microseconds=int(x["roundtrip_us"])+5000)<=t<=at(x)]
        j=int(r["round"])
        if j>=0:
            bad.add((shape(r),j//2))
    return bad


def effects(name,rows,log):
    case,method,spec=WORK[name]
    bad=retries(rows,log)
    for s in shapes_of(spec):
        data={(int(r["round"]),r["method"]):r for r in rows if shape(r)==s and int(r["round"])>=0}
        if len(data)!=24:
            raise ValueError("expected all four placements in six rounds")
        kept=[j for j in range(6) if (s,j//2) not in bad]
        def change(field,a,b):
            tags=labels(name)
            return [int(data[j,tags[a]][field])/int(data[j,tags[b]][field]) for j in range(6)]
        def factor(field,f):
            # Average the two effects in log space, holding the other
            # factor fixed once at either level. The old address is level 0.
            other=3-f
            return [sqrt(x*y) for x,y in zip(change(field,0,f),change(field,other,3))]
        def clean(values):
            return median(values[j] for j in kept) if kept else ""
        inp,out=factor("device_us",1),factor("device_us",2)
        all_=change("device_us",0,3)
        miss=change("l1d_miss",0,3)
        yield dict(case=case,m=s[0],k=s[1],n=s[2],method=method,
                   input_ratio=median(inp),output_ratio=median(out),
                   aligned_ratio=median(all_),minimum=min(all_),maximum=max(all_),
                   cycle_ratio=median(change("cycles",0,3)),
                   miss_change_pct=median((1/v-1)*100 for v in miss),
                   kept_rounds=len(kept),clean_input=clean(inp),clean_output=clean(out),
                   clean_aligned=clean(all_))


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--prefix",default=PREFIX)
    out=[]
    args=parser.parse_args()
    for name in WORK:
        if len(labels(name))==1:
            continue
        path,log=paths(args.prefix,name)
        data=records(path)
        list(analyze(name,data,log.read_text(),records(PLAN)))
        out.extend(effects(name,data,log.read_text()))
    write(out)


if __name__=="__main__":
    main()
