"""Estimate a Zero product price with a disjoint calibration panel.

This is a retrospective development comparison. All choices use counts
from the left, and series 1 for calibration. Held-out costs are separate.
"""
from argparse import ArgumentParser
from collections import defaultdict
from fractions import Fraction
from statistics import median

from book_report import BASE, ROOT, fmt, output, read, require, score, unique, value
from limits_report import choices

POLICIES = ("count","pool","height","near1","near3","near5","near7")


def ratio(x,y):
    require(min(x,y)>0,"nonpositive feature")
    return Fraction(max(x,y),min(x,y))


def distance(x,y):
    m,k=x
    n,l=y
    return ratio(m,n)*ratio(k*n,l*m)


def predict(x,rows):
    m,k=x
    require(len(rows)>=7,"too few calibration anchors")
    def key(row):
        return distance(x,row[0])
    nearest=sorted(rows,key=key)
    by_height=min(rows,key=lambda z:ratio(m,z[0][0]))
    def cpi(row):
        return Fraction(row[1],row[0][1])
    return dict(count=Fraction(k),pool=k*median(map(cpi,rows)),height=k*cpi(by_height),
                **{"near"+str(i):k*median(map(cpi,nearest[:i])) for i in (1,3,5,7)})


def prices(cases,plans,calibration,cycles):
    require(calibration and set(calibration)<set(cases),"empty panel")
    train=defaultdict(list)
    for c in cases:
        if c not in calibration:
            continue
        for name,x in plans[c].items():
            train[name].append((x,cycles[c,name]))
    return {(c,n):predict(x,train[n]) for c in cases if c not in calibration for n,x in plans[c].items()}


def evaluate(panels,plan_rows,samples):
    raw=unique(samples,("case","method"))
    require(raw.keys()==unique(plan_rows,("case","method")).keys(),"measurement roster")
    cases=[r["case"] for r in panels]
    kernel=defaultdict(dict)
    for r in plan_rows:
        c,n=r["case"],r["method"]
        kernel[c][n]=(int(raw[c,n]["m"]),int(r["kernel"]))
    limits=[(r,legal) for r,legal in choices("narrow",panels,plan_rows) if r["scope"]=="all"]
    results=[]
    groups=defaultdict(list)
    for train,test in (("book","hold"),("hold","book")):
        anchors=[c for c in cases if c.startswith(train+"-")]
        require(len(anchors)==(26 if train=="book" else 30) and len(cases)==56,"calibration split")
        calibration={(c,n):value(r["cycles1"]) for (c,n),r in raw.items() if c in anchors}
        predicts=prices(cases,kernel,anchors,calibration)
        for row,legal in limits:
            c=row["case"]
            if c in anchors:
                continue
            require(c.startswith(test+"-") and len(legal)>0,"test split or budget")
            cap,left=row["cap_B"],row["left_per_row"]
            for policy in POLICIES:
                name=min(legal,key=lambda n:predicts[c,n][policy])
                require(policy!="count" or name==row["method"],"baseline changed")
                for i in (1,2):
                    costs={n:value(raw[c,n]["ns"+str(i)]) for n in legal}
                    best=min(legal,key=costs.__getitem__)
                    price,opt=costs[name],costs[best]
                    if i==2:
                        results.append(dict(train=train,test=test,case=c,cap_B=cap,left_per_row=left,
                                            policy=policy,chosen=name,best=best,ns=fmt(price),
                                            best_ns=fmt(opt),excess_pct=fmt(100*(price/opt-1))))
                    for tag in ((cap,left),("all","all")):
                        groups[train,test,i,*tag,policy].append((price,opt))
    summary=[]
    for (train,test,i,cap,left,policy),rows in groups.items():
        total=sum(p for p,q in rows)
        best=sum(q for p,q in rows)
        summary.append(dict(train=train,test=test,series=i,cap_B=cap,left_per_row=left,policy=policy,
                            **score([p/q for p,q in rows]),ms=fmt(total/1000000),best_ms=fmt(best/1000000),
                            weighted_pct=fmt(100*(total/best-1))))
    return results,summary


def main(check):
    data=ROOT/"results/row-order/narrow"
    folder=BASE/"narrow"
    detail,rates=evaluate(read(data/"cases.csv"),read(data/"plans.csv"),read(folder/"timings.csv"))
    output(folder/"calibrated.csv",detail,check)
    output(folder/"calibration.csv",rates,check)
    print(len(detail),"choices,",len(rates),"aggregate comparisons")


if __name__=="__main__":
    cli=ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
