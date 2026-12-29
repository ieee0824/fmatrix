"""Exact eligibility and four-group read models for independent symmetric trits."""
from argparse import ArgumentParser
from fractions import Fraction
from itertools import groupby, product
from math import exp, expm1, log1p

from tern_product import ROOT, require, rescue_profile, routing_profile, save


def exceptions():
    # Compute unwrapped projection values, independently of the SIMD classifier.
    h = ((1,-3,9,28,84), (3,-9,27,84,-4), (9,-27,81,-4,-12),
         (27,-81,-13,-12,-36), (82,10,-30,-8,-24))
    rows = [[0,0] for _ in range(6)]
    for w in product((-1,0,1), repeat=5):
        bad = any(not -128<=sum(x*y for x,y in zip(w,r))<=127 for r in h)
        rows[sum(x!=0 for x in w)][int(bad)]+=1
    return rows


def q(p):
    return p**3 * (16-13*p+2*p*p)/16


def ordered(groups, eligible):
    """Expected run count and right sweeps. Also accepts exact fractions."""
    g = eligible
    tiles = sum(h**i * (1+(groups-i)*(1-h))
                for i in range(4,groups+1,4) for h in (g,1-g))
    return 1+2*(groups-1)*g*(1-g), groups-3*tiles


def verify():
    counts = exceptions()
    require(counts==[[1,0],[10,0],[40,0],[72,8],[61,19],[22,10]],"veto polynomial")
    # Both sides are polynomials of degree at most five.
    for j in range(6):
        p = Fraction(j,5)
        require(sum(v[1]*(p/2)**d*(1-p)**(5-d) for d,v in enumerate(counts))==q(p),
                "exception probability")
    # Enumerate all binary schedules, reducing over the number of good groups.
    for g in range(1,17):
        runs, reads = [0]*(g+1),[0]*(g+1)
        for digits in product((0,1),repeat=g):
            ones = sum(digits)
            for _,same in groupby(digits):
                n = len(list(same))
                runs[ones]+=1
                reads[ones]+=n//4+n%4
        for j in range(g+1):
            p = Fraction(j,g)
            def total(table):
                return sum(v*p**t*(1-p)**(g-t) for t,v in enumerate(table))
            require(ordered(g,p)==(total(runs),total(reads)),"ordered sweep expectation")


def predict(groups,k,p):
    rate = float(q(p))
    x = log1p(-rate)
    ok = exp(2*k*x)
    runs,reads = ordered(groups,ok)
    def scanned(width):
        return groups*width*expm1(2*k*x)/expm1(width*x) if rate else 2*groups*k
    return dict(exceptions=2*k*groups*rate,eligible=groups*ok,runs=runs,reads=reads,
                scanned=scanned(1),vector_B=scanned(64))


def compare():
    for suite,book in (("rescue",rescue_profile()),("routing",routing_profile())):
        for pct in (5,10,20):
            p = Fraction(pct,100)
            band = ("r" if suite=="routing" else "")+f"iid{pct:02d}"
            rows = [r for _,r in book.values() if r["band"]==band and r["n"]=="1"]
            require(len(rows)==(9 if suite=="rescue" else 12),"left sample")
            expected = [predict(int(r["groups"]),int(r["k"]),p) for r in rows]
            row = dict(suite=suite,band=band,matrices=len(rows),p=pct,rate="%.12f"%q(p),
                       groups=sum(int(r["groups"]) for r in rows),
                       packed_B=sum(int(r["payload_B"]) for r in rows))
            for key in expected[0]:
                source = "original_reads" if key=="reads" else key
                row["expected_"+key]="%.6f"%sum(x[key] for x in expected)
                row[key]=sum(int(x[source]) for x in rows) if source in rows[0] else ""
            yield row


if __name__=="__main__":
    cli=ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    args=cli.parse_args()
    verify()
    save(ROOT/"independent28.csv",list(compare()),args.check)
    print("243 bytes, 131070 masks and 6 independent-input cohorts checked")
