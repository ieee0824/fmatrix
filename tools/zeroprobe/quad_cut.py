"""Explore a post hoc four-term split. This is not a validation cohort."""
from argparse import ArgumentParser
from collections import Counter
from decimal import Decimal
from statistics import median

from build_probe import ROOT, require
from row_compact import read
from row_order import output
from schedule import BASE


def rows():
    directory = ROOT/"results/row-order/quads"
    cases = read(directory/"cases.csv")
    plans = {r["case"]:r for r in read(directory/"plans.csv") if r["method"]=="jump"}
    trials = [r for r in read(BASE/"quads/paired.csv") if r["method"] in ("jump","prime")
              and r["reference"]=="early"]
    actual = {(r["case"],r["method"]):r for r in trials}
    require(len(cases)==len(plans)==42 and len(actual)==len(trials)==84,"missing controls")
    for case in cases:
        name = case["case"]
        m = int(case["m"])
        t,q,r = (int(plans[name][k]) for k in ("terms","groups","tails"))
        require(t==4*q+r and r<=3*m,"inconsistent term count")
        for method in ("jump","prime"):
            v = actual[name,method]
            require(int(v["m"])==m,"case mismatch")
            yield dict(case=name,band=case["band"],method=method,m=m,terms=t,words=q,tails=r,
                       terms_per_row=f"{Decimal(t)/m:.6f}",cut="long" if t>=4*m else "short",
                       insn=v["insn_decision"],speed1=v["speed1"],speed2=v["speed2"],result=v["result"])


def main(check):
    data = list(rows())
    output(BASE/"quads/cut.csv",data,check)
    for method in ("jump","prime"):
        for cut in ("short","long"):
            part = [v for v in data if v["cut"]==cut and v["method"]==method]
            print(method,cut,len(part),min(v["terms"]/v["m"] for v in part),
                  max(v["terms"]/v["m"] for v in part),
                  *(median(Decimal(v["speed"+i]) for v in part) for i in ("1","2")),
                  Counter(v["result"] for v in part))


if __name__=="__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("--check",action="store_true")
    main(p.parse_args().check)
