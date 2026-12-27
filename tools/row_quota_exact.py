"""Finite edge bounds for guaranteed disjoint pairs in every d-subset."""
import argparse
import csv
from functools import cache
from math import comb

from armprobe.report import require
import row_order
from row_quota_bound import ROOT, balanced, bounds


def easy(n, r, p):
    d = 2*p+r-1
    return bounds(n, d, p)[0] if n >= d else 0


def residual(n, r, p, x, refine):
    """Cost of deleting the closed neighborhood, assuming e<T(n,r)."""
    m, s = n-x, max(0, x-2*p+2)
    # At least s distinct vertices touch the independent r-set in R.
    # The degree sum pays for at least half of all crossing edges.
    basic = (s+1)//2
    if not refine or basic == s:
        return comb(x, 2)+basic
    remaining_limit = balanced(n, r)-1-comb(x, 2)-basic
    # A missing edge in D isolates two centres simultaneously on Y.
    # Exclude every vertex in R touched by one of those two endpoints.
    y = m
    while y > 0 and easy(y, r-2, p) > remaining_limit:
        y -= 1
    cut = m-y+max(0, s-2)
    # When D is complete the full crossing count s is additional.
    return comb(x, 2)+max(basic, min(s, (cut+1)//2))


@cache
def lower(n, r, p, refine=True):
    if n < 2*p+r-1:
        return 0
    trivial = easy(n, r, p)
    if r == 1:
        return trivial
    u = balanced(n, r)
    if r == 2:
        # If the complement has more than n^2/4 edges, its maximum book
        # is at least 2m/n - n/3 (Edwards), and at most 2p-2 here.
        complement_limit = n*(n+6*(p-1))//6
        return max(trivial, min(u, comb(n, 2)-complement_limit))
    # For a graph strictly below u, a minimum-degree vertex has
    # closed neighborhood x with 1 <= x <= floor((n-1)/r).
    ans = u
    for x in range(1, (n-1)//r+1):
        cost = residual(n, r, p, x, refine)
        ans = min(ans, cost+lower(n-x, r-1, p, refine))
    return max(trivial, ans)


def summary():
    for p in range(1, 9):
        k, d = 128, 16
        r = d-2*p+1
        lo = lower(k, r, p)
        # For p=8, H_{113,128} is 112-factor-critical, by Zhang et al.
        upper = balanced(k, r) if r > 1 else k*(k-d+1)//2
        require(lo == upper, "open edge gap for "+str(p))
        yield dict(pairs=p, groups=r, elementary=easy(k, r, p), book_cut=lower(k, r, p, False),
                   strengthened=lo, upper=upper, construction="balanced" if r > 1 else "Harary")


def roots():
    for p in range(1, 8):
        k, r = 128, 17-2*p
        for x in range(1, (k-1)//r+1):
            a = residual(k, r, p, x, True)
            b = lower(k-x, r-1, p)
            require(a+b >= balanced(k, r), "root branch remains open")
            yield dict(pairs=p, removed=x, incident=a, remaining=b, total=a+b,
                       excess=a+b-balanced(k, r))


def closed_proof():
    # Separate certificate for the paper proof: retain just the number
    # h of vertices when r reaches two. No calls to the recursive bound.
    def t(n, r):
        return sum(comb((n+i)//r, 2) for i in range(r))

    for p in range(1, 8):
        g = 17-2*p
        first = 1+(254+g-1)//g
        if p in (1, 2, 3, 7):
            require(first >= 12*(p-1), "book threshold")
            continue
        degree = {4: 2, 5: 6, 6: 9}[p]
        a = degree+p-2
        for q in range(2, g):
            minimum = 1+(127*q+g-1)//g
            for m in range(minimum, 129):
                require(m >= a*q and m-degree+1 >= 2*p+q-2, "range of Y")
                require(t(m-a, q-1)-t(m, q) >= comb(p, 2), "outside degree")
        for h in range(first, 12*(p-1)):
            require((128-h)//(g-2) >= 2*p+degree-4, "wrong side of kink")
            base = t(128-h, g-2)
            extra = (128-h-(g-2)*(2*p-degree)+1)//2
            last = comb(h, 2)-(h*h+6*h*(p-1))//6
            require(base+extra+last >= t(128, g), "closed proof failed")
            yield dict(pairs=p, remaining=h, base=base, incident_extra=extra,
                       residual=last, total=base+extra+last, target=t(128, g))


def checks():
    with (ROOT/"small.csv").open() as f:
        small = list(csv.DictReader(f))
    require(len(small) == 22, "missing small exact instances")
    for row in small:
        n, d, p, exact = (int(row[k]) for k in ("k", "d", "pairs", "exact"))
        require(lower(n, d-2*p+1, p) <= exact, "exhaustive contradiction")
    # Every size has a balanced upper bound. Do not assume equality.
    for d in range(2, 17):
        for p in range(1, d//2+1):
            r = d-2*p+1
            for n in range(d, 129):
                old, new = lower(n, r, p, False), lower(n, r, p)
                require(easy(n, r, p) <= old <= new <= balanced(n, r), "nesting failed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    checks()
    row_order.output(ROOT/"exact.csv", summary(), args.check)
    row_order.output(ROOT/"root-bounds.csv", roots(), args.check)
    row_order.output(ROOT/"closed-bounds.csv", closed_proof(), args.check)
