"""Recheck loads, matrix dimensions and both orders of the lambda-M experiment."""
import argparse
import csv
from pathlib import Path
import single

ROOT = Path(__file__).resolve().parents[1] / "results/weight-program"
TYPES = {"dense":(470,0,3760,True),"stream":(470,47,0,True),"indexed":(470,47,2880,True),
         "grouped":(360,47,2880,False),"compact":(360,83,0,False),"duplicate":(470,0,3760,True)}


def report(prefix, runs, pairs, first):
    for run in range(1,runs+1):
        filename = f"{prefix}{run}.csv"
        with (ROOT/filename).open(newline="") as file:
            raw = list(csv.DictReader(file))
        if len(raw)!=4*pairs*len(TYPES):
            raise ValueError("wrong number of samples")
        for r in raw:
            phase = ("score","image").index(r["case"])
            order = first+2*(run-1)+phase
            terms,ids,coef,fp = TYPES[r["method"]]
            values = [int(r[k]) for k in ("order_seed","images","products","index_bytes","coefficient_bytes")]
            if values!=[order,10000,terms,ids,coef] or r["fp_exact"]!=str(fp).lower() or int(r["thread_ns"])<=0:
                raise ValueError("changed method or schedule")
        groups = single.collect(raw)
        if len(groups)!=2 or any(len(g)!=2*pairs or set(g[0,0])!=set(TYPES) for g in groups.values()):
            raise ValueError("phase, repetitions, method")
        for item in single.summarize(groups,"dense"):
            yield dict(file=filename,**item)
        for item in single.summarize(groups,"stream"):
            if item["method"]=="compact":
                yield dict(file=filename,**item)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    rows = list(report("run",4,8,752901))+list(report("long",2,12,753001))
    dest = ROOT/"summary.csv"
    data = [{k:format(v,".9g") if isinstance(v,float) else str(v)
             for k,v in item.items() if k not in ("seed","span","radius","ns_per_mac","input_bytes",
                "scratch_bytes","max_abs","max_scaled","restore_adds","retained_bytes","route")} for item in rows]
    if parser.parse_args().check:
        with dest.open(newline="") as file:
            if list(csv.DictReader(file))!=data:
                raise ValueError("changed summary")
    else:
        with dest.open("x",newline="") as file:
            out = csv.DictWriter(file,list(data[0]),lineterminator="\n")
            out.writeheader()
            out.writerows(data)
    print(len(data),"comparisons including reference rows")


if __name__=="__main__":
    main()
