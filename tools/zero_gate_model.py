"""Frozen four-ID vs two-ID decision on the original Zero quads cases only.

No timer, benchmark, new gate measurements or fitting. --fixtures also
reconstructs the exact sequence of lengths from the saved arbor frames.
"""
import argparse
from collections import Counter, defaultdict
from csv import DictReader
from dataclasses import dataclass
from hashlib import sha256
from itertools import pairwise
from pathlib import Path
from statistics import mean, median


ROOT = Path(__file__).resolve().parents[1]/"results"
ZERO = ROOT/"zero-ram/quads"
ROWS = ROOT/"row-order/quads"
ROSTER = "0610f43c3c5e6e3afdcaff31eb943344b337426c59e494ddd4294fd85dd50764"


def require(ok, why):
    if not ok:
        raise ValueError(why)


def score(m, q, r):
    """Use prime only for a strictly positive score. T=4Q+R."""
    return 4*q-2*r-m


def choose(lengths):
    total = 0
    for t in lengths:
        require(0 <= t <= 128, "invalid compressed length")
        total += t-3*(t & 3)-1
    return "prime" if total > 0 else "early"


def read(path, *keys):
    table = {}
    with path.open() as src:
        for row in DictReader(src):
            k = tuple(row[key] for key in keys)
            require(k not in table, "duplicate CSV key")
            table[k] = row
    return table


@dataclass(frozen=True)
class Case:
    name: str
    m: int
    q: int
    r: int
    large: int
    result: str
    early: float
    prime: float
    jump: float

    @property
    def t(self):
        return 4*self.q+self.r

    @property
    def margin(self):
        return score(self.m, self.q, self.r)

    @property
    def delta(self):
        return self.early-self.prime

    def errors(self):
        model = 15*self.q-6*self.r-self.m
        level = 32*self.m+32*self.q+14*self.r
        saved = 4.5*(self.q-self.large)
        return tuple(abs(x)/self.m for x in
                     (self.delta-model, self.prime-level, self.jump-self.prime-saved))


def cases():
    # The list is intentionally closed even if later runs add new inputs.
    roster = read(ROWS/"cases.csv", "case")
    names = [k for k, in roster]
    require(len(names) == 42 and sha256("\n".join(sorted(names)).encode()).hexdigest() == ROSTER,
            "use the original 42 quads cases only")
    plans = read(ROWS/"plans.csv", "case", "method")
    timers = read(ZERO/"timings.csv", "case", "method")
    paired = read(ZERO/"paired.csv", "case", "method", "reference")
    cut = read(ZERO/"cut.csv", "case", "method")
    for name in names:
        p = plans[name, "jump"]
        m = int(roster[name,]["m"])
        t, q, r, large = (int(p[k]) for k in ("terms", "groups", "tails", "large"))
        require(t == 4*q+r and 0 <= r <= 3*m and 0 <= large <= min(q, m), "plan")
        for method in ("prime", "jump"):
            a, b = cut[name, method], paired[name, method, "early"]
            require(tuple(int(a[k]) for k in ("m", "terms", "words", "tails")) == (m, t, q, r)
                    and all(a[k] == b[k] for k in ("result", "speed1", "speed2")), "cut/paired")
        require(cut[name, "prime"]["result"] == cut[name, "jump"]["result"], "different outcomes")

        def cycles(method):
            v = timers[name, method]
            require(int(v["m"]) == m and min(int(v["valid"+i]) for i in "12") > 0, "timings")
            return mean(float(v["cycles"+i]) for i in "12")

        yield Case(name, m, q, r, large, cut[name, "prime"]["result"],
                   cycles("early"), cycles("prime"), cycles("jump"))


def fixtures(samples):
    from rival_review_iv import RAW, center

    roster = read(ROWS/"cases.csv", "case")
    groups = defaultdict(set)
    for c in samples:
        rec = roster[c.name,]
        buf = (RAW/(c.name+".pmm1")).read_bytes()
        _, _, rows, _ = center(buf, rec)
        x = bytes(map(len, rows))
        require((len(x), sum(x), sum(t >> 2 for t in x), sum(t & 3 for t in x),
                 sum(t >= 4 for t in x)) == (c.m, c.t, c.q, c.r, c.large), "reconstruction")
        require((choose(x) == "prime") == (c.margin > 0), "row count decision")
        groups[bytes(sorted(x))].add(x)
    paired = sum(len(sequences) > 1 for sequences in groups.values())
    require(len(groups) == 33 and paired == 0, "no order-only comparisons expected")
    print("histograms", len(groups), "sequences", sum(map(len, groups.values())),
          "histograms with a distinct order", paired)


def spectrum(m, total):
    """All feasible tail sums for fixed m,T, assuming 0..128 per row."""
    cap = min(total, 3*m, 3*(128*m-total))
    return range(total % 4, cap+1, 4)


def witness(m, total, tail):
    """Concentrate the residuals first, then fill the complete words."""
    require(tail in spectrum(m, total), "unattainable residue sum")
    q = (total-tail)//4
    rows = []
    for _ in range(m):
        r = min(tail, 3)
        take = min(q, 32-int(r > 0))
        rows.append(4*take+r)
        q -= take
        tail -= r
    require(q == tail == 0 and sum(rows) == total, "construction failed")
    return rows


def selftest():
    # Bit r records an attainable residual sum r for the current T.
    dp = {0: 1}
    for m in range(1, 9):
        nxt = defaultdict(int)
        for total, mask in dp.items():
            for t in range(129):
                nxt[total+t] |= mask << (t % 4)
        dp = nxt
        for total, mask in dp.items():
            residues = spectrum(m, total)
            require(mask == sum(1 << r for r in residues), "incorrect spectrum")
            for r in residues:
                x = witness(m, total, r)
                s = score(m, (total-r)//4, r)
                require(s == total-3*r-m and (s > 0) == (choose(x) == "prime")
                        and all(0 <= t <= 128 for t in x) and sum(t % 4 for t in x) == r,
                        "invalid witness")
    print("checked all (m,T,R) for m=1..8 and 0..128 terms per row")
    for end in ((4, 8, 8, 8), (6, 6, 8, 8), (6, 6, 6, 10)):
        x = (1, 1, 1, 1)+end
        y = tuple(t for pair in zip(x[:4], x[4:]) for t in pair)
        q, r = sum(t//4 for t in x), sum(t % 4 for t in x)
        require(sum(x) == 32 and sum(t//2 for t in x) == 14 and
                choose(x) == choose(y) and [t >= 4 for t in x] == [False]*4+[True]*4,
                "order example")
        switches = [sum((a >= 4) != (b >= 4) for a, b in pairwise(z)) for z in (x, y)]
        print("example", x, "Q R score", q, r, score(8, q, r), choose(x), "switches", *switches)


def report(samples, detail):
    results = Counter((c.margin > 0, c.result) for c in samples)
    require(results == {(True, "faster"): 17, (False, "slower"): 21, (False, "held"): 4},
            "historical decisions changed")
    print("prime selected, paired outcome", dict(results))
    require(all((c.margin > 0) == (c.t >= 4*c.m) for c in samples), "historical threshold")
    for picked in (False, True):
        part = [c for c in samples if (c.margin > 0) == picked]
        anchor = min if picked else max
        print("prime" if picked else "early",
              "mean-length edge", anchor((c.t/c.m, c.name) for c in part),
              "score edge", anchor((c.margin/c.m, c.name) for c in part))
    active = [c for c in samples if c.q]
    print("implied word terms if Q>0", len(active),
          median((c.delta+c.m+6*c.r)/c.q for c in active),
          median((c.prime-32*c.m-14*c.r)/c.q for c in active))
    print("absolute cycle errors per row, median/max for delta, prime, jump-prime")
    for title, part in (("all", samples),
                        ("T<4m", [c for c in samples if c.t < 4*c.m]),
                        ("3m<=T<=6m", [c for c in samples if 3*c.m <= c.t <= 6*c.m])):
        print(title, len(part), *(f"{median(v):.4f}/{max(v):.4f}"
                                 for v in zip(*(c.errors() for c in part))))
    if detail:
        print("case m T Q R H score delta/m estimate/m prime/m decision")
        for c in samples:
            print(c.name, c.m, c.t, c.q, c.r, c.large, c.margin, f"{c.delta/c.m:.4f}",
                  f"{(15*c.q-6*c.r-c.m)/c.m:.4f}", f"{c.prime/c.m:.4f}", c.result)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true", help="require the local arbor PMM1 frames")
    cli.add_argument("--detail", action="store_true", help="print one line per known input")
    args = cli.parse_args()
    selftest()
    data = list(cases())
    report(data, args.detail)
    if args.fixtures:
        fixtures(data)
