"""Reconcile per-pair and per-host work with the linked ARMv6 relay loop."""
from pathlib import Path

from armprobe.report import require
from row_compact import read


ROOT = Path(__file__).resolve().parents[1]/"results/row-order/relay"


def extra(m,remaining,added,replaced):
    # 48 extra instructions in the caller and 13 in the out-of-line
    # body per host with any pair. The correction call and prologue
    # together cost 26 + 7. These constants belong to this build.
    active = sum(bool(x or y) for x,y in zip(added,replaced,strict=True))
    pairs = 61*active+10*sum(added)+11*sum(replaced)
    events = 0 if remaining==0 else 33+6*((m+255)//256)+13*remaining
    return pairs+events


def check(rows,counts):
    checked = closed = 0
    for r in rows:
        c,method = r["case"],r["method"]
        if method in ("keep","events"):
            continue
        original = counts[c,"full","events"]
        actual = counts[c,"full",method]
        m,n,e = int(actual["m"]),int(r["nonzero"]),int(r["events"])
        a,w,h = (list(map(int,r[k].split())) for k in ("added","replaced","covered"))
        require(len(a)==len(w)==len(h) and sum(h)==n-e and 0<=e<=n<=m,"bad allocation")
        require(all((x+y>0)==(z>0) and x+y<=z for x,y,z in zip(a,w,h,strict=True)),"bad host")
        saving = extra(m,n,(),())-extra(m,e,a,w)
        delta = int(original["insns"])-int(actual["insns"])
        require(delta==saving,f"{c}/{method}: ARM cost changed, linked {delta}, predicted {saving}")
        require(int(actual["dst_read_B"])==16*e and int(actual["dst_write_B"])==16*(m+e),
                f"{c}/{method}: unexpected output traffic")
        checked += 1
        closed += n>0 and e==0
    return checked,closed


if __name__=="__main__":
    counts = {(r["case"],r["phase"],r["method"]):r for r in read(ROOT/"arm/counts.csv")}
    checked,closed = check(read(ROOT/"assign.csv"),counts)
    require((checked,closed)==(145,5),"incomplete ARM cost audit")
    print(checked,"instruction differences matched,",closed,"nonempty streams eliminated")
