"""Verify capped projections from an in-place fused bucket traversal."""
from collections import Counter, defaultdict

from armprobe.report import require
from row_compact import read
import row_parents_arm as base

ROOT = base.ROOT.parent/"buckets"
NAMES = ("plain","two","z1","z3","cut1","cut3","ord3")


def verify_rows(rows):
    prior = {r["case"]:r for r in read(base.ROOT/"go.csv") if r["method"]=="plain"}
    keys = defaultdict(set)
    for r in read(base.wide.ROOT/"keys.csv"):
        keys[r["case"]].add(int(r["mask"]))
    index = {(r["case"],r["method"]): r for r in rows}
    require(len(index)==len(rows)==70 and len(prior)==14,"coverage")
    totals = defaultdict(Counter)
    for case,ref in prior.items():
        n,m = int(ref["n"]),int(ref["m"])
        eligible = keys[case]|{0}
        depths = [(p&-p).bit_length()-1 if p else n for p in eligible]
        adds = sum((1<<u)-1 for u in depths)
        values = {}
        for mode in NAMES[2:]:
            row = index[case,mode]
            x = {k:int(v)for k,v in row.items() if k not in ("case","method")}
            require(x["n"]==n and x["m"]==m and 1<=n<=16 and 1<=m<=65535,"shape")
            require(x["moved"]<=x["split"]<=m*((1<<n)-1) and min(x.values())>=0,"row visits")
            require(x["adds"]<=n*(1<<(n-1)) and x["subset"]<=x["rejected"]<=(1<<n)-len(eligible)
                    and x["equal"]+x["rejected"]<=1<<n,"subcubes")
            if mode in ("z1","z3"):
                require(x["adds"]==adds and x["split"]<=sum(depths)*m and
                        x["rejected"]+len(eligible)==1<<n and not x["equal"]+x["subset"],"uncut counts")
            if mode.endswith("1"):
                require(not x["twos"]+x["threes"],"stopping size")
            values[mode] = x
            totals[mode].update(x)
        require(values["z3"]["split"]<=values["z1"]["split"],"stopping size and visits")
        for count in ("1","3"):
            for metric in ("split","moved","adds"):
                require(values["cut"+count][metric]<=values["z"+count][metric],"shortcut work")
    for k,v in totals.items():
        print(k,v,flush=True)


if __name__=="__main__":
    base.run(base.options(__doc__),"buckets",ROOT,NAMES,verify_rows)
