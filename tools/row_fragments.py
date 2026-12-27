"""Independently reconstruct intervals of diagonal starts from the permitted orientations."""
from argparse import ArgumentParser
from functools import cache

from armprobe.report import require
import factor_inputs
import row_bands
import row_circle
import row_compact
import row_holdout
import row_horizon
import row_match
import row_order

ROOT = row_bands.ROOT/"fragments"
WIDTHS = (4, 8, 16)
PLANS = tuple("part"+str(i) for i in WIDTHS)
NAMES = ("dense", "direct16", "local6", "circle2", "radius", *PLANS)
PAIRS = [(name, ref) for i, name in enumerate(NAMES) if i >= 5 for ref in NAMES[:i]]


def intervals(raw, ref):
    used = set()
    m = int(ref["m"])
    for off in range(64, 64+128*m, 128):
        x = [j for j, v in enumerate(raw[off:off+128]) if v]
        require(len(x) == 16, "degree")
        choices = []
        for s in range(2):
            y = x[s:]+x[:s]
            pairs = [((j-i) % 128, i) for i, j in zip(y[::2], y[1::2])]
            d = sorted(k for k, _ in pairs)
            if d[-2] <= 32 and all(k < 57 or (k == 57 and i%2 == 0) for k, i in pairs):
                choices.append((d[-1], sum(d), s, pairs))
        used.update(min(choices)[-1])
    last = any(d == 57 for d, i in used)
    row = dict(case=ref["case"], m=m, inputs=ref["inputs"], pairs=len(used), last=int(last),
               bands=len({d for d, x in used}))
    for n in WIDTHS:
        parts = {(d, i//n) for d, i in used if d < 57}
        row["part"+str(n)] = len(parts)
    return row


def generate(refs):
    for r in refs.values():
        raw = (row_match.FIXTURES/(r["case"]+".pmm1")).read_bytes()
        factor_inputs.check(raw, r)
        yield intervals(raw, r)


@cache
def ledger():
    rows = row_compact.read(ROOT/"plans.csv")
    bands = row_bands.ledger()
    require([r["case"] for r in rows] == list(bands), "fragment inventory")
    for r in rows:
        b = bands[r["case"]]
        require((r["inputs"], r["m"]) == (b["inputs"], b["m"]) and
                1024*int(r["bands"])-512*int(r["last"]) == int(b["radius"]), "radius intervals")
    return {r["case"]: r for r in rows}


def sizes(ref, r):
    sizes = row_circle.sizes(ref)
    m, flag = int(r["m"]), int(r["last"])
    sizes["radius"] = (12*m+int(r["bands"]), 1024*int(r["bands"])-512*flag)
    previous = 8*int(r["pairs"])
    for name, n in zip(PLANS, WIDTHS, strict=True):
        count = int(r[name])
        work = 8*n*count+512*flag
        require(0 < previous <= work <= sizes["radius"][1], "interval containment")
        sizes[name] = (12*m+2*count+1, work)
        previous = work
    return sizes


def check(refs, actual, names):
    rows = ledger()
    require(refs.keys() == actual.keys() and len(refs) == 15, "fragment roster")
    for name, plan in actual.items():
        expected = sizes(refs[name], rows[name])
        require(plan == {x: expected[x.removeprefix("setup-")] for x in names}, name+": fragment size")


def check_plans(refs, actual):
    check(refs, actual, NAMES)


class Pack:
    NAMES = tuple("setup-"+s for s in ("radius", *PLANS))
    PAIRS = [("setup-"+name, "setup-"+ref) for i, name in enumerate(PLANS)
             for ref in ("radius", *PLANS[:i])]

    @staticmethod
    def check_plans(refs, actual):
        check(refs, actual, Pack.NAMES)


class Series:
    CORE = ("local6", "radius", "part4", "dense-ready", "direct16-ready", "match-one-ready", "part4-ready")
    HORIZONS = (1, 16, 32, 64, 128, 256)
    meta = staticmethod(row_horizon.Horizon.meta)

    def __init__(self):
        self.NAMES = tuple(f"{name}-{n:02d}" for n in self.HORIZONS for name in self.CORE)
        self.PAIRS = [(f"{new}-{n:02d}", f"{ref}-{n:02d}") for n in self.HORIZONS
                      for new in (*self.CORE[:3], "part4-ready") for ref in self.CORE
                      if ref in self.CORE[3:6] or (new == "part4" and ref in ("local6", "radius"))
                      or (new == "part4-ready" and ref == "part4")]

    @staticmethod
    def archive(write):
        return {k: v for k,v in row_holdout.archive(write).items()
                if k in ("uniform2-257", "arc-257", "forced-257")}

    def check_plans(self, refs, actual):
        rows = ledger()
        require(refs.keys() == actual.keys() and len(refs) == 3, "fragment series")
        for name, plan in actual.items():
            expected = sizes(refs[name], rows[name])
            require(plan == {k: expected[k.rsplit("-", 1)[0].removesuffix("-ready")] for k in self.NAMES},
                    name+": interval horizon")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    row_order.output(ROOT/"plans.csv", generate(row_bands.references(True)), args.check)
    print("verified", len(ledger()), "fragment inventories")
