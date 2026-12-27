"""Check delayed witness construction without assuming a future query count."""
from collections import Counter, defaultdict

from armprobe.report import require
from row_compact import read
import row_parents_arm as base

ROOT = base.ROOT.parent/"warm"
NAMES = ("plain","two","all32","top32","all64","top64","mean32","mean64")


def verify_rows(rows):
    old = {(r["case"],r["method"]): r for r in read(base.ROOT/"go.csv")}
    cases = sorted({k[0] for k in old})
    index = {(r["case"],r["method"]): r for r in rows}
    require(len(index)==len(rows)==len(NAMES)*14 and len(cases)==14,"warm coverage")
    totals = defaultdict(Counter)
    for case in cases:
        values = {}
        for mode in NAMES:
            x = index[case,mode]
            if mode in ("plain","two"):
                require(all(x[k]==v for k,v in old[case,mode].items()),"warm control")
            ref = old[case,"two"]
            require(all(x[k]==ref[k] for k in ("m","n","queries","raw_rows")),"changed traversal")
            v = {k:int(y) for k,y in x.items() if k not in ("case","method")}
            m,p,e,t = (v[k] for k in ("m","built","extensions","queries"))
            require(0<=e<=p<=m and (e==0)==(p==0),"extension bounds")
            require(0<=v["candidates"]<=int(ref["candidates"]) and
                    v["hashed"]+v["skipped"]==v["raw_rows"] and
                    int(ref["hashed"])<=v["hashed"]<=v["raw_rows"],"probe bounds")
            if not p:
                require(v["candidates"]==v["skipped"]==0,"empty prefix")
            if mode not in ("two","plain"):
                require(e<=max(0,t-1),"premature preparation")
                b = int(mode[-2:])
                if mode.startswith("top"):
                    require(b*p<=v["raw_rows"] and (not p or t>b),"unpaid rows")
                if mode.startswith("all"):
                    require(p in (0,m) and e<=1 and (not p or v["raw_rows"]>b*m),"delayed full")
            values[mode] = v
            totals[mode].update(v)
        for lo,hi in (("top32","top64"),("all32","all64"),("mean32","mean64"),
                      ("mean32","top32"),("mean64","top64")):
            for k in ("built","candidates","skipped"):
                require(values[lo][k]>=values[hi][k],(case,lo,hi,k))
    for k,v in totals.items():
        print(k,v,flush=True)


if __name__=="__main__":
    base.run(base.options(__doc__),"warm",ROOT,NAMES,verify_rows)
