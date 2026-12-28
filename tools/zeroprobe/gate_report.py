"""Evaluate the two frozen gate rules against paired board outcomes, including ties."""
from argparse import ArgumentParser
from collections import Counter,defaultdict
from decimal import Decimal
from statistics import median

from analyze import fmt
from build_probe import require
from effects import by_name
from row_gate_arm import ROOT, read, validate
from row_order import output
from schedule import BASE

RULES = ("early","prime","mean","tail")
CHOICES = ("mean","tail")
ROOT_OUT = BASE/"gate"


def evaluate(cases,times,pairs,series):
    validate(cases)
    require(series in (2,4),"incomplete series")
    t = by_name(times,("case","method"))
    z = [r for r in pairs if (r["method"],r["reference"])==("prime","early")]
    decisions = {r["case"]:r for r in z}
    require(len(z)==len(decisions)==len(cases),"comparison count")
    records = []
    groups = defaultdict(list)
    for r in cases:
        c = r["case"]
        decision = decisions[c]["result"]
        winner = {"faster":"prime","slower":"early","held":"held"}[decision]
        def value(method,k):
            v = Decimal(t[c,method][k])
            require(v.is_finite() and v>0,"missing gate timing")
            return v
        record = {k:r[k] for k in ("case","band","pattern","order","m","nnz","words","tails","odd","large","score")}
        record.update(mean=r["mean"],tail=r["tail"],result=decision,winner=winner)
        for rule in RULES:
            choice = r[rule] if rule in CHOICES else rule
            record[rule+"_result"] = "held" if winner=="held" else "hit" if winner==choice else "miss"
            for j in range(1,series+1):
                label = str(j)
                left,right = (value(a,"ns"+label) for a in ("early","prime"))
                best = min(left,right)
                tested = value(choice,"ns"+label)
                # The predeclared penalty uses the two directly measured
                # scans. Report actual dispatch and setup separately.
                record[rule+"_loss"+label] = fmt(tested/best-1)
                if rule in CHOICES:
                    record[rule+"_measured_loss"+label] = fmt(value(rule,"ns"+label)/best-1)
                    overhead = value(rule,"setup_us"+label)-value(choice,"setup_us"+label)
                    record[rule+"_setup_delta_us"+label] = fmt(overhead)
                record["speed"+label] = decisions[c]["speed"+label]
        records.append(record)
        for part in ("all",r["band"],"different" if r["tail"]!=r["mean"] else "same"):
            groups[part].append(record)
        groups["total-"+str(r["nnz"])].append(record)

    summary = []
    for group,rows in groups.items():
        wins = Counter(x["winner"] for x in rows)
        for rule in RULES:
            stats = Counter(x[rule+"_result"] for x in rows)
            row = dict(group=group,rule=rule,n=len(rows),early=wins["early"],prime=wins["prime"],
                       split=int(wins["early"]>0 and wins["prime"]>0),
                       hit=stats["hit"],miss=stats["miss"],held=stats["held"])
            for i in range(1,series+1):
                s = str(i)
                values = [Decimal(x[rule+"_loss"+s]) for x in rows]
                row["median_loss"+s] = fmt(median(values))
                row["max_loss"+s] = fmt(max(values))
                row["average_loss"+s] = fmt(sum(values)/len(values))
            summary.append(row)
    return records,summary


def main(check):
    series = len(read(ROOT_OUT/"clock.csv"))
    records,summary = evaluate(read(ROOT/"cases.csv"),read(ROOT_OUT/"timings.csv"),read(ROOT_OUT/"paired.csv"),series)
    output(ROOT_OUT/"choices.csv",records,check)
    output(ROOT_OUT/"rules.csv",summary,check)
    print(len(records),"cases",len(summary),"rule summaries")
    for r in summary:
        if r["rule"]=="tail" and r["split"] and r["group"].startswith("total-"):
            print(r["group"],"early",r["early"],"prime",r["prime"],"held",r["held"])


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
