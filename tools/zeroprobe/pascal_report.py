"""Post-hoc best old reader per shape, separate from the prespecified comparisons."""
from argparse import ArgumentParser
from collections import Counter
from fractions import Fraction
from statistics import median

from effects import BASE, by_name, fmt, main as verify, pascal_groups, read, require, output

PRIOR = ("direct","lookup","broom","half","long","over8","over10","over12")


def compare(times,pairs,count):
    rows = []
    for case,band in pascal_groups().items():
        results = [pairs[case,"p8",j]["result"] for j in PRIOR]
        faster = results.count("faster")
        slower = results.count("slower")
        verdict = "faster" if faster==len(PRIOR) else "slower" if slower else "held"
        r = dict(case=case,band=band,m=times[case,"p8"]["m"],won=faster,lost=slower,
                 held=results.count("held"),result=verdict)
        for i in range(1,count+1):
            def time(j,field="ns"):
                return float(times[case,j][field+str(i)])
            best = min(PRIOR,key=time)
            speed = min(float(pairs[case,"p8",j]["speed"+str(i)]) for j in PRIOR)
            r["best"+str(i)] = best
            r["old_ns"+str(i)] = fmt(time(best))
            r["p8_ns"+str(i)] = fmt(time("p8"))
            r["ratio"+str(i)] = fmt(time(best)/time("p8"))
            r["min_paired"+str(i)] = fmt(speed)
            # First number of products after which p8 beats all eight
            # affine totals strictly, at the separately measured medians.
            def exact(j,field):
                return Fraction(times[case,j][field+str(i)])
            first = 1
            for j in PRIOR:
                diff = exact(j,"ns")-exact("p8","ns")
                extra = 1000*(exact("p8","setup_us")-exact(j,"setup_us"))
                if diff<0 or (diff==0 and extra>=0):
                    first = None
                    break
                if diff>0:
                    first = max(first,int(extra//diff)+1)
            r["cross"+str(i)] = first if first is not None else ""
        rows.append(r)
    return rows


def main(check):
    verify("pascal",True)
    folder = BASE/"pascal"
    times = by_name(read(folder/"timings.csv"),("case","method"))
    pairs = by_name(read(folder/"paired.csv"),("case","method","reference"))
    count = len(read(folder/"clock.csv"))
    require(count in (2,4),"series")
    rows = compare(times,pairs,count)
    output(folder/"prior.csv",rows,check)
    for band in ("all","prior","boundary","new"):
        group = [r for r in rows if band=="all" or r["band"]==band]
        print(band,Counter(r["result"] for r in group))
        for key in ("ratio","min_paired"):
            print(key,*[fmt(median(float(r[key+str(i)]) for r in group)) for i in range(1,count+1)])


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    main(ap.parse_args().check)
