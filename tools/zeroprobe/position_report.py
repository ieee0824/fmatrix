"""Separate physical-order effects from paired method decisions on the same input."""
from argparse import ArgumentParser
from decimal import Decimal
from fractions import Fraction
from statistics import median

from analyze import fmt
from build_probe import require
from effects import by_name
from row_order import output
from row_position_arm import NAMES, ORIGINS, ORDERS, ROOT, read
from schedule import BASE

OUT = BASE/"position"
DOUBLE = "half/serial"


def evaluate(cases,times,series):
    require(series in (2,4),"series count")
    grid = by_name(cases,("source","band"))
    src = [x.removeprefix("pairs512-") for x in ORIGINS]
    require(set(grid)=={(s,v) for s in src for v in ORDERS},"order roster")
    time = by_name(times,("case","method"))
    require(set(time)=={(r["case"],name) for r in cases for name in NAMES},"time roster")
    rows,summary = [],[]
    for mode in ("original","far"):
        for name in (*NAMES,DOUBLE):
            batch = []
            for s in src:
                near,other = grid[s,"near"],grid[s,mode]
                require(near["stream"]==other["stream"] and near["m"]==other["m"] and
                        int(other["distance"])>=int(near["distance"])==int(near["m"])//2,
                        "different grouped inputs")
                r = dict(source=s,order=mode,method=name,gaps=other["distance"],near_gaps=near["distance"])
                ratios = []
                for j in range(1,series+1):
                    def val(row,method,k):
                        z = Decimal(time[row["case"],method][k+str(j)])
                        require(z.is_finite() and (z>0 if k=="ns" else z>=0),"bad observation")
                        return z
                    def ratio(method):
                        x,y = val(other,method,"ns"),val(near,method,"ns")
                        return Fraction(x)/Fraction(y)
                    q = ratio("half")/ratio("serial") if name==DOUBLE else ratio(name)
                    ratios.append(q)
                    r["time_ratio"+str(j)] = fmt(Decimal(q.numerator)/q.denominator)
                    for k in ("dep","miss"):
                        diff = None if name==DOUBLE else val(other,name,k)-val(near,name,k)
                        r[k+"_change"+str(j)] = fmt(diff)
                # Cross-input comparisons, not same-frame paired decisions.
                r["direction"] = ("higher" if min(ratios)>Fraction(21,20) else
                                  "lower" if max(ratios)<Fraction(20,21) else "within")
                batch.append(r)
            rows.extend(batch)
            z = dict(order=mode,method=name,n=len(batch))
            for direction in ("higher","lower","within"):
                z[direction] = sum(r["direction"]==direction for r in batch)
            for k in ("time_ratio","dep_change","miss_change"):
                for j in range(1,series+1):
                    field = k+str(j)
                    values = [Decimal(r[field]) for r in batch if r[field]!=""]
                    z[field] = fmt(median(values)) if values else ""
            summary.append(z)
    return rows,summary


def main(check):
    series = len(read(OUT/"clock.csv"))
    rows,summary = evaluate(read(ROOT/"cases.csv"),read(OUT/"timings.csv"),series)
    output(OUT/"orders.csv",rows,check)
    output(OUT/"placements.csv",summary,check)
    print(len(rows),"cross-order comparisons",len(summary),"summaries")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
