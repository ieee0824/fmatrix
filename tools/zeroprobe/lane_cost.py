"""Compare pooled setup and product times without averaging shape ratios."""
import argparse
from decimal import Decimal

from analyze import BASE
from build_probe import LANE_USES, require
from row_compact import read
from row_order import output


PAIRS = ("rawpass/signs44", "join4/rawpass", "lane2/lane1", "lane4/lane2",
         "lane4/lane1", "lane2/rawpass", "lane4/join4", "lane1/signs44")
LIMITS = ((65, 4096, 42), (65, 257, 15), (384, 4096, 24), (1024, 4096, 9))


def cross(delta_setup, saved_product):
    # Minimum integer u >= 1 with delta_setup < u * saved_product.
    # A negative slope can give a finite interval instead.
    if saved_product > 0:
        return max(1, int(delta_setup // saved_product)+1), ""
    if delta_setup >= saved_product:
        return "", ""
    if not saved_product:
        return 1, ""
    q, rem = divmod(-delta_setup, -saved_product)
    return 1, int(q) if rem else int(q)-1


def pool(family):
    folder = BASE/family
    series = [v["series"] for v in read(folder/"clock.csv")]
    require(series in (["1", "2"], ["1", "2", "3", "4"]), "series")
    rows = read(folder/"timings.csv")
    index = {(v["case"], v["method"]): v for v in rows}
    require(len(index) == len(rows) == 42*14, "lane trials")
    for lo, hi, count in LIMITS:
        cases = sorted({v["case"] for v in rows if lo <= int(v["m"]) <= hi})
        require(len(cases) == count, "cases")
        for pair in PAIRS:
            a, b = pair.split("/")
            for t in series:
                def total(method, k):
                    return sum(Decimal(index[c, method][k+t]) for c in cases)
                va, vb = (total(method, "ns")/1000 for method in (a,b))
                row = dict(series=t, lo=lo, hi=hi, cases=count, method=a, reference=b,
                           time_us=va, ref_us=vb, pooled_speed="%.6f" % (vb/va))
                if family not in LANE_USES:
                    sa, sb = (total(method, "setup_us") for method in (a,b))
                    start, end = cross(sa-sb, vb-va)
                    row.update(setup_us=sa, ref_setup_us=sb, start=start, end=end)
                    for u in (1,2,4):
                        row[f"pooled_{u}"] = "%.6f" % ((sb+u*vb)/(sa+u*va))
                yield row


def report(family, check):
    data = list(pool(family))
    output(BASE/family/"pooled.csv", data, check)
    print(family, len(data), "pooled comparisons")


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("family", choices=("lanes", "lanebatch", *LANE_USES))
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    report(args.family, args.check)
