"""Distance inventories and an independent exact oracle by branching on uncovered edges."""
import argparse
from functools import cache

from armprobe.report import require
import factor_inputs
import row_circle
import row_compact
import row_holdout
import row_match
import row_order
import row_quota_bound

ROOT = row_quota_bound.ROOT/"circle"/"bands"
NAMES = ("dense", "direct16", "local6", "circle2", "trim", "radius", "cover")
PAIRS = [(new, ref) for i, new in enumerate(NAMES) if i >= 4 for ref in NAMES[:i]]
PLANS = NAMES[4:]


def weight(bands):
    return 2*len(bands)-int(57 in bands)


def optimum(fixed, edges):
    # Always branch on both endpoints of the first remaining edge.
    # No node cap. Skip an entire suffix when its incident edges disappear.
    @cache
    def cover(rest):
        if not rest:
            return frozenset()
        i, j = min(rest)
        choices = (cover(frozenset(e for e in rest if x not in e)) | {x} for x in (i, j))
        return min(choices, key=lambda s: (weight(s), tuple(sorted(s))))

    result = fixed | cover(frozenset((i, j) for i, j in edges if i not in fixed and j not in fixed))
    require(all(i in result or j in result for i, j in edges), "uncovered distance")
    cover.cache_clear()
    return result


def plans(raw, m):
    base, radius, fixed, edges = set(), set(), set(), set()
    counts = [0, 0, 0]
    for off in range(64, 64+128*m, 128):
        x = [j for j, a in enumerate(raw[off:off+128]) if a]
        require(len(x) == 16, "wrong degree")
        gaps = [(y-z) % 128 for z, y in zip(x, x[1:]+x[:1])]
        allowed = []
        for s in (0, 1):
            d = gaps[s::2]
            if (sum(v > 32 for v in d) <= 1 and min(d) <= 16 and
                    all(v <= 56 or (v == 57 and j % 2 == 0) for v, j in zip(d, x[s::2]))):
                allowed.append((sum(d), s, set(d)))
        require(allowed, "unencodable row")
        counts[len(allowed)-1] += 1
        total, _, a = min(allowed)
        require(total <= 64, "lost original phase")
        base |= a
        b = max(allowed)[2]
        if max(b) < max(a):
            counts[2] += 1
            radius |= b
        else:
            radius |= a
        fixed |= a & b
        edges.update((min(i, j), max(i, j)) for i in a-b for j in b-a)
    exact = optimum(fixed, edges)
    require(weight(exact) <= min(weight(radius), weight(base)), "suboptimal cover")
    return dict(single=counts[0], double=counts[1], switched=counts[2], forced=len(fixed),
                constraints=sum(i not in fixed and j not in fixed for i, j in edges),
                trim=1024*len(base)-512*int(57 in base),
                radius=512*weight(radius), cover=512*weight(exact),
                original=" ".join(map(str, sorted(base))), short=" ".join(map(str, sorted(radius))),
                witness=" ".join(map(str, sorted(exact))))


def references(write):
    old = row_match.archive(write, include_worst=True)
    refs = {name: r for name, r in old.items() if int(r["m"]) in (256, 4096)
            or r["case"] in ("random-1024", "random-16384")}
    require(len(refs) == 9, "ARM inputs")
    refs.update(row_holdout.archive(write))
    return refs


def generate():
    for name, r in references(True).items():
        raw = (row_match.FIXTURES/(name+".pmm1")).read_bytes()
        factor_inputs.check(raw, r)
        yield dict(case=name, m=r["m"], inputs=r["inputs"], **plans(raw, int(r["m"])))


def ledger():
    rows = row_compact.read(ROOT/"plans.csv")
    refs = references(False)
    require([r["case"] for r in rows] == list(refs), "band inventory")
    for r in rows:
        ref = refs[r["case"]]
        require(r["inputs"] == ref["inputs"] and int(r["m"]) == int(ref["m"]), "changed operands")
    return {r["case"]: r for r in rows}


def sizes(ref, r):
    base = row_circle.sizes(ref)
    for method in PLANS:
        count = int(r[method])
        base[method] = (12*int(r["m"])+(count+1023)//1024, count)
    return base


def check_plans(refs, actual):
    rows = ledger()
    require(actual.keys() == refs.keys() and len(actual) == 15, "band comparisons")
    for key, plan in actual.items():
        expected = sizes(refs[key], rows[key])
        require(plan == {name: expected[name] for name in NAMES}, f"{key}: {plan} vs {expected}")


class Pack:
    NAMES = tuple("setup-"+s for s in ("circle", *PLANS))
    PAIRS = [("setup-"+name, "setup-"+ref) for i, name in enumerate(PLANS)
             for ref in ("circle", *PLANS[:i])]

    @staticmethod
    def check_plans(refs, actual):
        rows = ledger()
        require(actual.keys() == refs.keys() and len(actual) == 15, "band setup roster")
        for key, plan in actual.items():
            expected = sizes(refs[key], rows[key])
            require(plan == {name: expected[name.removeprefix("setup-")] for name in Pack.NAMES},
                    key+": band setup")


class Fast:
    def __init__(self, build):
        self.NAMES = (("setup-circle", "setup-radius", "setup-radius-neon") if build else
                      ("dense", "direct16", "local6", "circle2", "radius", "wide"))
        self.PAIRS = [(new, ref) for i, new in enumerate(self.NAMES)
                      if i >= (1 if build else 4) for ref in self.NAMES[:i]]

    def check_plans(self, refs, actual):
        rows = ledger()
        require(actual.keys() == refs.keys() and len(actual) == 15, "radius inventory")
        for key, plan in actual.items():
            expected = sizes(refs[key], rows[key])
            expected["wide"] = expected["radius-neon"] = expected["radius"]
            require(plan == {name: expected[name.removeprefix("setup-")] for name in self.NAMES},
                    key+": vector radius storage")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    row_order.output(ROOT/"plans.csv", generate(), args.check)
    print("verified", len(ledger()), "weighted distance covers")
