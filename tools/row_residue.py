"""Recheck the repeated-discrepancy dictionary independently, then price identical data and SIMD views."""
from argparse import ArgumentParser

from armprobe.report import require
import row_compact
import row_match
from row_order import output
import row_recovery
import row_repair
import row_repair_cases as cases
import row_union

ROOT = row_repair.ROOT.parent/"residue"
NAMES = ("dense", "direct16", "slimdense", "degree3", "rewrite", "repair", "repairbits",
         "writevec", "vector", "vecbits", "residual", "resvec", "resbits")
SETUP = ("slimdense", "degree3", "rewrite", "repair", "repairbits", "residual", "resbits")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 3 for b in NAMES[:i]]


def recipe(name):
    return {"writevec": "rewrite", "vector": "repair", "vecbits": "repairbits", "resvec": "residual"}.get(name, name)


def positions(r):
    buf = (row_match.FIXTURES/(r["case"]+".pmm1")).read_bytes()
    rows = []
    active = set()
    for i in range(64, 64+128*int(r["m"]), 128):
        row = tuple(j for j, x in enumerate(buf[i:i+128]) if x)
        require(len(row) == 16, "degree")
        active.update(row)
        rows.append(row)
    index = {x: j for j, x in enumerate(sorted(active))}
    require(len(active) == int(r["live"]), "support")
    return [tuple(index[j] for j in row) for row in rows]


def describe(r):
    n = int(r["live"])
    rows = positions(r)
    constraints = [v for f in cases.samples(rows, n) for v in f]
    bounds = []
    data, status, q = cases.chart(rows, constraints, n, bounds)
    require(q == int(r["common_q"]), "rank drift")
    out = dict(case=r["case"], issues=0, gaps=0, distinct=0, terms=0)
    if r["common_status"] != "ok":
        require(status == r["common_status"] or r["common_status"] == "budget", "different rejection")
        return out
    require(status == "ok" and len(bounds) == n-q, "cannot reproduce chart")
    weights, const, _, _ = data
    seen = set()
    last = 0
    for i, row in enumerate(rows):
        z = const+sum(weights[j] for j in row)
        if not z:
            continue
        out["issues"] += 1
        out["gaps"] += (i-last)//65536
        last = i+1
        if z in seen:
            continue
        seen.add(z)
        # Signed digits of the arbitrary-precision check. Each denominator
        # is an odd unit, so dividing leaves nonzeros mod 2**16 nonzero.
        for b in bounds:
            a = (z+b) % (2*b+1)-b
            z = (z-a)//(2*b+1)
            out["terms"] += int(a % 65536 != 0)
        require(z == 0, "out of range")
    out["distinct"] = len(seen)
    require(out["issues"] == int(r["common_swaps"])+int(r["common_rewrites"]), "exception count")
    return out


def archive(write=False):
    refs = row_repair.archive(write)
    for r, extra in zip(refs.values(), row_compact.read(ROOT/"profiles.csv"), strict=True):
        require(r["case"] == extra["case"] and
                0 <= int(extra["distinct"]) <= int(extra["issues"]) <= int(r["m"])//4, "residue roster")
        r.update(extra)
    return refs


def cap(method, r):
    if method not in ("setup-residual", "setup-resbits"):
        return row_repair.cap(method, r)
    return max(1, min(2048, (24 << 20)//(128*int(r["m"])+(512 << 10))))


def residual_price(r, compact):
    if r["common_status"] != "ok" or int(r["distinct"]) > 65535:
        return row_repair.controls(r)["degree3"]
    m, q, t = (int(r[k]) for k in ("m", "common_q", "common_terms"))
    count, gaps, distinct, terms = (int(r[k]) for k in ("issues", "gaps", "distinct", "terms"))
    left = ((m*q+7)//8 if compact else 4*m)+4*t+2*(q+2)
    left += 4*(count+gaps+distinct+1+terms)
    return left, 8*max(row_union.entries(q, 3), distinct+1 if count else 0)


def costs(r):
    base = row_repair.costs(r)
    base.update(residual=residual_price(r, False), resbits=residual_price(r, True))
    return {m: base[recipe(m)] for m in NAMES}


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 64, "residue roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+m: wanted[m] for m in SETUP}
        require(actual[name] == wanted, f"{name}: unexpected discrepancy cost {actual[name]} vs {wanted}")


class Pack:
    NAMES = tuple("setup-"+m for m in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if a in SETUP and b in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--prepare", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.prepare:
        output(ROOT/"profiles.csv", map(describe, row_repair.archive(True).values()), args.check)
        print("verified", len(archive()), "discrepancy profiles")
    else:
        pairs = [(a, b) for a, b in PAIRS if recipe(b) in SETUP]
        output(ROOT/"recovery.csv", row_recovery.recovery("row-residue", "row-residue-pack",
                                                         archive(), pairs, recipe), args.check)
