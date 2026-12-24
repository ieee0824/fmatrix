"""Check feasibility via odd blocks, independently of the guest alternating sum."""
from fractions import Fraction

if __package__:
    from . import windows
    from .report import counts, require
else:
    import windows
    from report import counts, require


def feasible(t):
    """Rank is half the total of the block lengths plus the odd-block count."""
    k, h = len(t)-1, sum(t[0])
    if not k:
        return max(t[0]), h
    starts = []
    for a, b in zip(t, t[1:]):
        require(min(a) >= max(b), "invalid directions")
        u = a[0]-b[1], a[1]-b[0]
        require(sum(u) or not sum(b), "missing nonempty block")
        if starts:
            require(all(x <= y for x, y in zip(u, starts[-1])), "negative block count")
        starts.append(u)
    short = sum(sum(starts[i])-sum(starts[i+1]) for i in range(0, k-1, 2))
    v, w = t[-2:]
    n = sum(starts[-1])
    q = abs(w[0]-w[1]), min(sum(w), n-abs(v[0]-v[1]))
    require(0 <= q[0] <= q[1] <= n, "invalid odd tails")
    lo, hi = sorted(h+short+(n-u if k % 2 else u) for u in q)
    require(lo % 2 == hi % 2 == 0, "wrong block parity")
    return lo//2, hi//2


def summarize(rows):
    require(rows.keys() == set(windows.METHODS) | {"left", "right"}, "missing window method")
    last = rows["window3"]
    base = {k: last[k] for k in "suite case m k n za zb rank".split()}
    require(all(all(row[k] == v for k, v in base.items()) for row in rows.values()),
            "inconsistent identifier")
    m, n, k = (base[t] for t in "mnk")
    rank = base["rank"]
    require(0 < min(m, n, k) <= max(m, n, k) < 2**31 and base["za"] <= m*k and
            base["zb"] <= n*k and rank <= min(base["za"]*n, base["zb"]*m), "shape")
    require((rank == 0) == (last["p"] == 0), "zero rank")
    totals = [[last["h1"], last["h2"]]] + [
        [last[f"t{i}l"], last[f"t{i}r"]] for i in range(1, 4)]
    case = dict(Name=base["case"], Rank=rank, P=last["p"], Windows=totals)
    for side in ("left", "right"):
        require(all(rows[side][k] == 0 for k in windows.SCORES), "nonzero input counters")
    input_bytes = rows["left"]["arena_B"] + rows["right"]["arena_B"]
    for i, method in enumerate(windows.METHODS):
        row = rows[method]
        windows.check_method(case, i, [row[k] for k in windows.SCORES])
        lo, hi = row["lower"], row["upper"]
        draws = row["draws"]
        if i < 6:
            require((lo, hi) == feasible(totals[:1+windows.LIMIT[i]]), "wrong endpoints")
            value = Fraction(2*lo*hi, lo+hi or 1)
            worst = Fraction(hi-lo, hi+lo or 1)
            certified = f"{float(worst):.9f}"
        else:
            value = Fraction(sum(totals[0])*(2*draws-row["optional"]-row["odd"]), 2*draws or 1)
            certified, lo, hi = "", "", ""
        err = (value-rank)/(rank or 1)
        yield dict(base, method=method, p=last["p"], h1=last["h1"], h2=last["h2"],
                   lower=lo, upper=hi, error_bound=certified, draws=draws,
                   estimate_num=value.numerator, estimate_den=value.denominator,
                   relative_error=f"{float(err):.9f}", count_insns=row["insns"],
                   count_B=row["arena_B"], input_and_count_B=input_bytes+row["arena_B"],
                   cold_B=counts(row)["cold_B"])
