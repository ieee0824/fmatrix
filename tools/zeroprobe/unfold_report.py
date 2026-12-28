"""Compare wider words against the same reader without long-row splits."""
from argparse import ArgumentParser
from collections import Counter
from decimal import Decimal
from statistics import median

from analyze import fmt
from build_probe import require
from effects import by_name
from row_order import output
from row_unfold_arm import CONTRASTS, ROOT, read
from schedule import BASE


def value(row,k):
    v = Decimal(row[k])
    require(v.is_finite() and (v>0 if k.startswith("cycles") else v>=0),"invalid "+k)
    return v


def evaluate(cases,plans,times,paired,series):
    require(series in (2,4),"incomplete series")
    ts = by_name(times,("case","method"))
    ps = by_name(plans,("case","method"))
    direct = by_name([r for r in paired if r["group"]=="focus"],("case","method","reference"))
    observed = by_name(cases,("case",))
    detail,summary = [],[]
    for a,b in CONTRASTS:
        data = []
        for c, in observed:
            t,u = ts[c,a],ts[c,b]
            p,q = ps[c,a],ps[c,b]
            n = int(p["wide"])
            require(0<=n==int(q["wide"])<=int(observed[c,]["m"]) and
                    int(p["scan"])-int(q["scan"])==int(t["insns"])-int(u["insns"])==4*n and
                    int(q["price"])-int(p["price"])==8*n and
                    int(t["left_B"])-int(u["left_B"])==n and
                    (p["sha256"]==q["sha256"])==(n==0),"contrast "+c)
            item = dict(case=c,band=observed[c,]["band"],method=a,reference=b,wide=n,
                        result=direct[c,a,b]["result"])
            for i in range(1,series+1):
                for k in ("cycles","dep","miss"):
                    key = k+str(i)
                    delta = value(u,key)-value(t,key)
                    item["saved_"+key] = fmt(delta)
                    item["per_row_"+key] = fmt(delta/n if n else None)
            data.append(item)
        detail.extend(data)
        for name in ("all","public"):
            for active in (True,False):
                group = [r for r in data if (name=="all" or r["band"]==name) and bool(r["wide"])==active]
                if not group:
                    continue
                n = sum(r["wide"] for r in group)
                r = dict(band=name,method=a,reference=b,active=int(active),n=len(group),wide=n)
                freq = Counter(row["result"] for row in group)
                require(set(freq)<={"faster","slower","held"},"pair decision")
                for k in ("faster","slower","held"):
                    r[k] = freq[k]
                for i in range(1,series+1):
                    for k in ("cycles","dep","miss"):
                        key = k+str(i)
                        delta = [Decimal(x["saved_"+key]) for x in group]
                        r["saved_"+key] = fmt(sum(delta))
                        r["per_row_"+key] = fmt(sum(delta)/n if n else None)
                        r["median_"+key] = fmt(median(d/x["wide"] for x,d in zip(group,delta)) if n else None)
                summary.append(r)
    return detail,summary


def main(check):
    out = BASE/"unfold"
    detail,summary = evaluate(read(ROOT/"cases.csv"),read(ROOT/"plans.csv"),read(out/"timings.csv"),
                              read(out/"paired.csv"),len(read(out/"clock.csv")))
    output(out/"wide.csv",detail,check)
    output(out/"wide_bands.csv",summary,check)
    print(len(detail),"long-tail contrasts",len(summary),"summaries")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
