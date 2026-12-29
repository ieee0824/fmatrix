"""Exploratory cross-checks after recording the signed circuits trial.

Keep the new pairs separate from the original decision roster.
"""
import argparse
from collections import Counter
from statistics import median

from analyze import BASE, append_series, fmt, paired, run
from build_probe import ROOT, require
from effects import bands
from reuse import report
from row_compact import read
from row_order import output

EXTRA = ("pipe/lead4", "pipe/tuned", "pipe/index", "pipe/direct-or-csr")
FOLDER = BASE/"circuit"


def detail(inputs, table, sessions):
    for case in inputs:
        name = case["case"]
        info = {key:int(case[key]) for key in ("m","groups","tails","rows_with_words","closed","rows_with_closed")}
        require(4*info["groups"] + info["tails"] == int(case["signed"]), "terms")
        require(info["closed"] <= info["groups"], "closed")
        row = dict(case=name, band=case["band"], **info)
        decisions = set()
        for series, values in enumerate(sessions, 1):
            met = paired(values, name, "pipe", "lead4")
            decisions.add(met["decision"])
            append_series(row, met, series)
            for a,b in [("last","stagger"),("tail","stagger"),("both","stagger"),("lead4","both"),
                        ("chain","both"),("ring","chain"),("pipe","ring"),("pipe","lead4")]:
                for key in ("cycles", "dep", "miss", "setup_us"):
                    k = key+str(series)
                    row[a+"_"+b+"_"+k] = fmt(float(table[name,b][k])-float(table[name,a][k]))
        row["result"] = decisions.pop() if len(decisions)==1 else "held"
        yield row


def show(rows, table, sessions):
    for band, test in (("all",lambda r:True),("public",lambda r:r["band"]=="public"),
                       ("closed",lambda r:r["closed"]>0),("open",lambda r:r["closed"]==0)):
        selected = list(filter(test, rows))
        print(band, len(selected), Counter(r["result"] for r in selected),
              [fmt(median(float(r["speed"+str(i)]) for r in selected))
               for i in range(1,len(sessions)+1)])
    for j in range(1,len(sessions)+1):
        for pair,den in (("last_stagger","groups"),("tail_stagger","tails"),
                         ("both_stagger","groups"),("lead4_both","groups"),
                         ("chain_both","closed"),("ring_chain","closed"),("pipe_ring","closed")):
            population = [v for v in rows if v[den]]
            def delta(r,key):
                return float(r[pair+"_"+key+str(j)])
            print(j, pair, "per", den, len(population), "median, weighted (cycles, dep)",
                  *[(fmt(median(delta(r,k)/r[den] for r in population)),
                     fmt(sum(delta(r,k) for r in population)/sum(r[den] for r in population)))
                    for k in ("cycles","dep")])
        for method in ("dense","direct-or-csr","index","tuned","stagger","both","lead4","chain","ring","pipe"):
            sample = [v for (case,label),v in table.items() if label==method]
            print(j, method, "sum ms (prepare, product)",
                  *(fmt(sum(float(v[k+str(j)]) for v in sample)/units)
                    for k,units in (("setup_us",1000),("ns",1e6))))


def main(check):
    cases, sessions = run("circuit",True)
    inputs = read(ROOT/"results/row-order/circuit/cases.csv")
    records = read(FOLDER/"timings.csv")
    table = {(r["case"],r["method"]):r for r in records}
    require(len(inputs)==len(cases)==45 and len(table)==len(records)==540,"roster")
    require({r["case"] for r in inputs}=={r["case"] for r in cases},"input mismatch")
    rows = list(detail(inputs,table,sessions))
    show(rows,table,sessions)
    output(FOLDER/"intervals.csv", rows, check)
    for name, data in report(cases,sessions,EXTRA,bands).items():
        output(FOLDER/("extra_"+name+".csv"),data,check)


if __name__=="__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    main(p.parse_args().check)
