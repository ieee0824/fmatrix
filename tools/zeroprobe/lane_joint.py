"""Compare measured and additive lane times without pairing distinct runs."""
import argparse
from decimal import Decimal

from analyze import BASE
from build_probe import LANE_USES, require
from lane_cost import LIMITS, pool
from row_compact import read
from row_order import output

METHODS = ("lane1", "lane2", "lane4")
CONTRASTS = (("lane2","lane1"), ("lane4","lane2"), ("lane4","lane1"))


def observations(family):
    rows = read(BASE/family/"timings.csv")
    series = [r["series"] for r in read(BASE/family/"clock.csv")]
    require(series in (["1","2"],["1","2","3","4"]),family+" series")
    by_key = {(v["case"],v["method"]): v for v in rows if v["method"] in METHODS}
    require(len(by_key)==42*len(METHODS), "incomplete timings")
    return series, by_key


def speed(a,b):
    require(a>0 and b>0, "missing clock")
    return "%.6f" % (b/a)


def reports():
    s0, baseline = observations("lanebatch")
    detail, totals = [], []
    require(sorted(LANE_USES.values())==[1,2,3,4], "reuse grid")
    for family, uses in sorted(LANE_USES.items(),key=lambda pair:pair[1]):
        s1, joint = observations(family)
        require(joint.keys()==baseline.keys(), "shape or method changed")
        for key,x in sorted(baseline.items()):
            tag,method = key
            y = joint[key]
            require(all(x[k]==y[k] for k in ("m","k","left_B","work_B")), "plan changed")
            for i in s0:
                setup = Decimal(x["setup_us"+i])
                mul = Decimal(x["ns"+i])/1000
                predicted = setup+uses*mul
                for j in s1:
                    measured = Decimal(y["ns"+j])/1000
                    detail.append(dict(case=tag,m=x["m"],method=method,uses=uses,
                                       estimate_series=i,joint_series=j,setup_us=setup,
                                       mul_us=mul,estimate_us=predicted,measured_us=measured,
                                       measured_over_estimate=speed(predicted,measured)))
        reference = {(q["lo"],q["hi"],q["method"],q["reference"],q["series"]):q
                     for q in pool(family)}
        for lo,hi,count in LIMITS:
            for a,b in CONTRASTS:
                for i in s0:
                    for j in s1:
                        group = [d for d in detail if d["uses"]==uses and lo<=int(d["m"])<=hi
                                 and d["estimate_series"]==i and d["joint_series"]==j]
                        require(len(group)==count*len(METHODS), "incomplete pool")
                        def get(k):
                            return [sum(d[k] for d in group if d["method"]==c) for c in (a,b)]
                        va,vb = get("estimate_us")
                        ma,mb = get("measured_us")
                        ref = reference[lo,hi,a,b,j]
                        require((ma,mb)==(ref["time_us"],ref["ref_us"]), "joint time mismatch")
                        totals.append(dict(family=family,uses=uses,lo=lo,hi=hi,cases=count,
                            method=a,reference=b,estimate_series=i,joint_series=j,
                            estimate_us=va,ref_estimate_us=vb,estimate_speed=speed(va,vb),
                            measured_us=ma,ref_measured_us=mb,measured_speed=speed(ma,mb),
                            opposite=int((vb-va)*(mb-ma)<0)))
    return detail,totals


if __name__=="__main__":
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--check",action="store_true")
    check=ap.parse_args().check
    detail,totals = reports()
    output(BASE/"lanetrio"/"joint.csv",detail,check)
    output(BASE/"lanetrio"/"joint_totals.csv",totals,check)
    print(len(detail),"individual and",len(totals),"pooled comparisons")
