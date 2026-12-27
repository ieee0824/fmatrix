"""An explicit sufficient threshold for odd-page generalized books.

The certificate uses the absence of g isolated vertices on a fixed d-set
only. It therefore applies to both a Turan number and a matching quota.
"""
import argparse
from itertools import combinations
from math import comb

from armprobe.report import require
import row_order
from row_quota_bound import ROOT, balanced


def floor_size(n, g, q):
    return 1+((n-1)*q+g-1)//g


def crossing(n, g, p, degree):
    # L=2 is automatic: each endpoint of a missing edge in the
    # min-degree neighborhood needs at least one external neighbor.
    if degree == 2:
        return True
    a = degree+p-2
    for q in range(2, g):
        m = floor_size(n, g, q)
        if m < a*q or m-degree+1 < 2*p+q-2:
            return False
        if balanced(m-a, q-1)-balanced(m, q) < comb(p, 2):
            return False
    return True


def certificate(n, g, p, max_degree=None):
    require(g >= 2 and n >= g+2*p-1 and p >= 1, "parameter range")
    h0, stop = floor_size(n, g, 2), 12*(p-1)
    if h0 >= stop:
        return 0, []
    if g == 2:
        return None
    limit = 2
    while (max_degree is None or limit < max_degree) and crossing(n, g, p, limit+1):
        limit += 1
    rows = []
    for h in range(h0, stop):
        # For larger n some h disappear and none are added. Ignoring
        # h>n would invalidate the monotone extension beyond this n.
        if n-h < g-2:
            return None
        touched = max(0, n-h-(g-2)*(2*p-2))
        bonus = (touched*(limit-1)+limit-1)//limit
        deficit = (h*h+6*h*(p-1))//6-h*h//4
        if bonus < deficit:
            return None
        rows.append(dict(groups=g, pairs=p, threshold=n, degree=limit, remaining=h,
                         payment=bonus, deficit=deficit, spare=bonus-deficit))
    return limit, rows


def first(g, p):
    for n in range(g+2*p-1, 1+6*g*max(1, p-1)+g):
        proof = certificate(n, g, p)
        if proof is not None:
            return n, proof
    raise ValueError("book threshold not reached")


def unique_at_128():
    """A non-strict first step, then the strict residual estimates."""
    for p in range(1, 8):
        n, g = 128, 17-2*p
        require(n%g != 0 and n//g > 2*p-2, "first cut at equality")
        x = n//g
        require(n-x >= floor_size(n, g, g-1), "first residual too small")
        degree, cuts = certificate(n, g, p, 4)
        margin = min((r["spare"] for r in cuts), default=None)
        require(margin is None or margin > 0, "non-strict bound cannot prove uniqueness")
        target = balanced(n, g)
        for i in range(1, x+1):
            cost = comb(i, 2)+balanced(n-i, g-1)
            require(cost >= target and (cost > target or i == x), "wrong equality split")
        yield dict(pairs=p, groups=g, degree_sum_lower=(7232+g-1)//g, optimum=target,
                   smallest_clique=x, survivors_min=floor_size(n, g, 2), cut_degree=degree,
                   extra_margin=margin if cuts else "empty")


def verify_small():
    checked = 0
    for n in range(3, 7):
        # In the complement, look for g mutually adjacent vertices
        # with at least 2p-1 common neighbors, ignoring other edges.
        edges = list(combinations(range(n), 2))
        tests = [(g, p) for g in range(2, n) for p in range(1, (n-g+1)//2+1)
                 if certificate(n, g, p) is not None]
        values = {k: 0 for k in tests}
        for mask in range(1 << len(edges)):
            adj = [0]*n
            for i, (x, y) in enumerate(edges):
                if mask >> i & 1:
                    adj[x] |= 1 << y
                    adj[y] |= 1 << x
            for g, p in tests:
                if mask.bit_count() <= values[g, p]:
                    continue
                for centers in combinations(range(n), g):
                    common = (1 << n)-1
                    for v in centers:
                        if not common >> v & 1:
                            break
                        common &= adj[v]
                    else:
                        if common.bit_count() >= 2*p-1:
                            break
                else:
                    values[g, p] = mask.bit_count()
            checked += 1
        for (g, p), got in values.items():
            require(got == comb(n, 2)-balanced(n, g), "small book contradiction")
    return checked


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    summary, details = [], []
    for p in range(1, 8):
        g = 17-2*p
        n, (length, rows) = first(g, p)
        require(n <= 128 and certificate(128, g, p) is not None, "fixed size not covered")
        short = certificate(128, g, p, 4)
        require(short is not None and (not short[1] or short[0] == 4), "uniform cut at n=128")
        for k in range(n, max(129, 6*g*max(p-1, 1)+2)):
            require(certificate(k, g, p) is not None, "range regression")
        summary.append(dict(groups=g, pages=2*p-1, pairs=p, sufficient_n=n, degree=length,
                            cases=len(rows), turan_128=comb(128, 2)-balanced(128, g)))
        details.extend(rows)
    print("exhaustive graphs", verify_small())
    row_order.output(ROOT/"book-threshold.csv", summary, args.check)
    row_order.output(ROOT/"book-cuts.csv", details, args.check)
    row_order.output(ROOT/"book-unique.csv", unique_at_128(), args.check)


if __name__ == "__main__":
    main()
