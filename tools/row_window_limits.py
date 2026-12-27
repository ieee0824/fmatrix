"""Construct a shortest full local support and test sharp ARM1176 switch points."""
from argparse import ArgumentParser
from collections import Counter
from math import gcd

from armprobe.report import require
import row_compact
import row_match
from row_order import output
import row_shape_limits as shapes
import row_windows as win

LIMITS = win.ROOT/"limits"


def cover(n, p, h):
    """2p selected out of 2p+h. Return lifted positions in anchored order."""
    require(h >= 1 and p >= 2 and n >= 2*(2*p+h)-1, "window geometry")
    for u in range(h//2+1):
        v = h-u
        t, starts = 1, range(n)
        if u == v:
            t = next((j for j in range(1, p) if (n//gcd(n, u+2*j))%2 == 0), None)
            if t is None:
                raise ValueError("no even-cycle midpoint arrangement")
            step = u+2*t
            g = gcd(n, step)
            starts = [(i+j*step)%n for i in range(g) for j in range(0, n//g, 2)]
        for x in starts:
            row = []
            for j in range(p):
                gap = 1+(u if j == 0 else v if j == t else 0)
                row.extend((x, x+gap))
                x += gap+1
            yield row


def verify(n, p, h):
    support = Counter()
    count = 0
    for row in cover(n, p, h):
        require(len(set(row)) == len(row) == 2*p and sorted(row) == row and
                row[-1]-row[0] == 2*p+h-1, "incorrect span")
        for i, j in zip(row[::2], row[1::2], strict=True):
            support[i%n, j-i] += 1
        count += 1
    require(len(support) == n*(h+1) and all(1 <= d <= h+1 for _, d in support), "incomplete cover")
    require(all(v == 1 for (_, d), v in support.items() if d > 1), "repeated positive cost")
    require(2*count == n*(h+1), "lower bound")
    return count


def general():
    tests = 0
    for p in range(2, 10):
        for h in range(1, 13):
            for n in range(2*(2*p+h)-1, 2*(2*p+h)+15):
                if h%2 == 0 and not any(n//gcd(n, h//2+2*j)%2 == 0 for j in range(1, p)):
                    continue
                verify(n, p, h)
                tests += 1
    require(verify(128, 8, 8) == 576, "specific bound")
    print(tests, "parameter triples and the target case verified")


def predict(r):
    m, b, u, k = (int(r[t]) for t in ("m", "bands", "U", "Kmin"))
    require(4 <= k <= 32*b and 8 <= u <= 4*k and 1 <= b <= 9, "window support")
    costs = dict(local6=47*m+12141, circle=44*m+55458, radius=44*m+902+968*b,
                 shape4=44*m+915+7*(u+k), triple7=39*m+65676,
                 win8=32*m+16565, win6=34*m+16565, win4=59*m+16566,
                 direct16=71*m+72, dense=444*m+986)
    require(tuple(costs) == win.ARM and 999 <= costs["shape4"]-44*m <= 10995, "envelope")
    for candidate, low, high in (("win8", 580, 1298), ("win6", 696, 1557)):
        best_other = min(x for t, x in costs.items() if t not in win.NEW)
        require(m >= low or best_other < costs[candidate], "impossible early lead")
        require(m < high or best_other > costs[candidate], "universal threshold")
    return costs


def summary(r):
    c = predict(r)
    best = min(c[t] for t in c if t not in win.NEW)
    return {**{t: r[t] for t in ("case", "m", "inputs", "bands", "U", "Kmin")}, **c,
            "winners": " ".join(k for k in c if c[k] == min(c.values())),
            "best_old": " ".join(t for t in c if t not in win.NEW and c[t] == best),
            "old_minus_win8": best-c["win8"], "old_minus_win6": best-c["win6"]}


def controls():
    full = [tuple(sorted(x%128 for x in row)) for row in cover(128, 8, 8)]
    for label, rows, sizes in (("full", full, (575, 576, 579, 580, 695, 696)),
                                ("repeat", [tuple(range(16))], (1297, 1298, 1556, 1557))):
        for m in sizes:
            stat = shapes.make_case(f"window-{label}-{m}", rows, m, 20261227107+m)
            raw = (row_match.FIXTURES/(stat["case"]+".pmm1")).read_bytes()
            more = win.support(raw, m)
            require(all(more[t] == stat[t] for t in ("U", "Kmin", "bands")), "pair mismatch")
            if label == "full":
                require(stat["U"] == (1150 if m == 575 else 1152) and stat["Kmin"] == 288, "coverage limit")
            else:
                require((stat["U"], stat["Kmin"]) == (8, 4), "smallest descriptors")
            yield {**stat, **more}


def observed(path, ledger):
    rows = row_compact.read(path)
    prod = {(r["case"], r["method"]):r for r in rows if r["phase"] == "full"}
    require(2*len(prod) == len(rows) == 2*len(ledger)*len(win.ARM), "guest cohort")
    for key, r in ledger.items():
        for name, v in predict(r).items():
            a = prod[key, name]
            require(v == int(a["insns"]), f"{key}/{name}: {a['insns']} vs {v}")
            if name in win.NEW:
                require(int(a["work_read_B"]) == 40*int(r["m"])+2208, "incorrect pair or window accesses")
    print(len(prod), "guest counts exact")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--predict", action="store_true", help="write fixed predictions before guest run")
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--offline", action="store_true")
    args = parser.parse_args()
    general()
    cases = win.archive()
    observed(win.ROOT/"armv6.csv", {k: v for k, v in cases.items() if int(v["m"]) <= 16384})
    rows = list(controls())
    ledger = {r["case"]: r for r in rows}
    output(LIMITS/"inputs.csv", rows, args.check or not args.predict)
    estimates = list(map(summary, [*cases.values(), *rows]))
    require([int(r["old_minus_win8"]) for r in estimates[-8:-6]+estimates[-4:-2]] == [-3, 9, -2, 10], "8 B edges")
    require([int(r["old_minus_win6"]) for r in estimates[-6:-4]+estimates[-2:]] == [-1, 9, -6, 4], "6 B edges")
    output(LIMITS/"predicted.csv", estimates, args.check or not args.predict)
    if not args.predict:
        if not args.offline:
            output(LIMITS/"armv6.csv", shapes.run_cases(ledger, win.ARM, "window"), args.check)
        observed(LIMITS/"armv6.csv", ledger)
