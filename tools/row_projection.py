"""Compare learned affine coordinates with degree and zero-column controls."""
from argparse import ArgumentParser
from array import array
from fractions import Fraction
from itertools import combinations
from math import lcm
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_compact
import row_groups
import row_match
from row_order import output
import row_recovery
import row_union

ROOT = row_union.ROOT.parent/"projection"
SIZES = (257, 1537, 8193, 32769, 98321)
FAMILIES = {"free32": (32, 31), "four8": (32, 28), "eight4": (32, 24),
            "six6": (36, 30), "grid36": (36, 25), "mix34": (34, 29), "eight5": (40, 32)}
DEGREE = ("degree3", "degree4", "degree5")
BASIC = tuple(f"{style}{g}" for style in ("coeff", "tight") for g in range(2, 6))
FAST = tuple(f"{style}{g}" for style in ("pair", "fused") for g in range(3, 6))
NAMES = ("dense", "direct16", "shape4", "slimdense", *DEGREE, *BASIC, *FAST)
SETUP = NAMES[2:-len(FAST)]
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in DEGREE+BASIC+FAST for b in NAMES[:i]]
MIX = [a+c for a in combinations(range(4), 3) for c in combinations(range(10, 13), 2)]
MIX += list(combinations(range(4, 10), 5))
COUNTS = (3, 3, 3, 3, 2, 2)


def seed(m, fam):
    return 202612310000+10*m+tuple(FAMILIES).index(fam)


def select(rng, fam):
    if fam == "grid36":
        # One matching in the top-left 4x4, then two full matchings.
        used = {6*j+v for j, v in enumerate(rng.sample(range(4), 4))}
        for _ in range(2):
            while True:
                layer = {6*j+v for j, v in enumerate(rng.sample(range(6), 6))}
                if layer.isdisjoint(used):
                    used.update(layer)
                    break
        require(tuple(sum(6*r+c in used for r in range(6)) for c in range(6)) == COUNTS and
                tuple(sum(6*r+c in used for c in range(6)) for r in range(6)) == COUNTS, "margins")
        return used
    if fam == "mix34":
        return list(rng.choice(MIX))+[j+13 for j in rng.choice(MIX)]+rng.sample(range(26, 34), 6)
    width, counts = {"free32": (32, (16,)), "four8": (8, (4,)*4), "eight4": (4, (2,)*8),
                     "six6": (6, COUNTS), "eight5": (5, (2,)*8)}[fam]
    return [j+width*i for i, d in enumerate(counts) for j in rng.sample(range(width), d)]


def chart(a, m, n, expected):
    # Separate implementation using exact fractions. A full set of
    # independent witnesses proves the lower bound. Then verify every
    # dropped coordinate by its own integer equation on all rows.
    cols = sorted({j for i in range(m) for j, v in enumerate(a[i*128:(i+1)*128]) if v})
    require(len(cols) == n, "inactive column")
    first = [a[x] for x in cols]
    basis = {}
    for i in range(1, m):
        v = [Fraction(a[i*128+x]-f) for x, f in zip(cols, first)]
        for j, b in basis.items():
            if v[j]:
                v = [x-v[j]*y for x, y in zip(v, b)]
        z = [(int(x.numerator & -x.numerator), j) for j, x in enumerate(v) if x]
        if not z:
            continue
        _, p = min(z)
        v = [x/v[p] for x in v]
        for j, b in basis.items():
            if b[p]:
                basis[j] = [x-b[p]*y for x, y in zip(b, v)]
        basis[p] = v
        if len(basis) == expected:
            break
    require(len(basis) == expected, "missing rank witness")
    offset = [Fraction(f)-sum(b[t] for j, b in basis.items() if first[j]) for t, f in enumerate(first)]
    denominators = [x.denominator for row in [offset, *basis.values()] for x in row if x]
    require(all(d % 2 == 1 for d in denominators), "even denominator")
    for j in range(n):
        if j in basis:
            continue
        equation = [(cols[h], b[j]) for h, b in basis.items() if b[j]]+[(cols[j], Fraction(-1))]
        den = lcm(offset[j].denominator, *(x.denominator for _, x in equation))
        coefs = [(t, int(den*x)) for t, x in equation]
        const = int(den*offset[j])
        require(all(const+sum(w*a[i+t] for t, w in coefs) == 0 for i in range(0, 128*m, 128)),
                "false relation")
    return dict(q=len(basis), terms=len(denominators), max_den=max(denominators), witness_rows=i+1)


def generate():
    row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
    for m in SIZES:
        for fam, (n, rank) in FAMILIES.items():
            rng = Random(seed(m, fam))
            a = array("b", [0])*(128*m)
            b = array("b", (rng.randrange(-128, 128) for _ in range(512)))
            image = rng.sample(range(128), n)
            for off in range(0, 128*m, 128):
                for col in select(rng, fam):
                    a[off+image[col]] = 1
            p = Problem(f"{fam}-{m}", m, 128, 4, a, b)
            raw, inputs, answer = row_groups.raw_input(p)
            r = dict(suite=fam, case=p.case, seed=seed(m, fam), m=m, k=128, n=4, degree=16,
                     inputs=inputs, answer=answer, **row_union.properties(raw, m), **chart(a, m, n, rank))
            require((r["max_den"] > 1) == (fam == "mix34"), "unexpected denominator")
            factor_inputs.check(raw, r)
            path = row_match.FIXTURES/(p.case+".pmm1")
            if path.exists():
                require(path.read_bytes() == raw, "conflicting fixture "+p.case)
            else:
                path.write_bytes(raw)
            yield r


def archive(write=False):
    rows = row_compact.read(ROOT/"inputs.csv")
    if write and any(not (row_match.FIXTURES/(r["case"]+".pmm1")).exists() for r in rows):
        output(ROOT/"inputs.csv", generate(), True)
    refs = {}
    for (m, fam), r in zip(((m, f) for m in SIZES for f in FAMILIES), rows, strict=True):
        name = f"{fam}-{m}"
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) == (name, fam, seed(m, fam), m)
                and (r["k"], r["n"], r["degree"]) == ("128", "4", "16"), "bad metadata")
        require((int(r["live"]), int(r["q"])) == FAMILIES[fam] and
                (int(r["max_den"]) > 1) == (fam == "mix34"), "affine profile")
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    require(len({r["inputs"] for r in rows}) == len({r["seed"] for r in rows}) == 35, "roster")
    return refs


def costs(r):
    m, n, q, t = (int(r[x]) for x in ("m", "live", "q", "terms"))
    ref = row_union.costs(r)
    result = {k: ref[k] for k in NAMES[:3]}
    stride = 16*((n+15)//16)
    result["slimdense"] = m*stride+n, 4*(stride+n)
    for a in DEGREE:
        result[a] = (4 if n <= 32 else 5)*m+n, 8*row_union.entries(n-1, int(a[-1]))
    for a in BASIC+FAST:
        body = (m*q+7)//8 if a.startswith(("tight", "fused")) else 4*m
        result[a] = body+4*t+2*(q+2), 8*row_union.entries(q, int(a[-1]))
    return result


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 35, "projection roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+m: wanted[m] for m in SETUP}
        require(actual[name] == wanted, f"{name}: unexpected projection cost {actual[name]} vs {wanted}")


def cap(method, r):
    m = int(r["m"])
    if method == "setup-slimdense":
        estimate = m*96+(128 << 10)
    elif method.startswith(("setup-coeff", "setup-tight")):
        estimate = 4*m+(8 << 20)
    else:
        return row_compact.cap(method, r)
    return max(1, min(2048, (24 << 20)//estimate))


def recipe(label):
    return label.replace("pair", "coeff").replace("fused", "tight")


class Pack:
    NAMES = tuple("setup-"+m for m in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in SETUP and a in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--prepare", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.prepare:
        output(ROOT/"inputs.csv", generate(), args.check)
        print("verified", len(archive(True)), "fresh projections")
    else:
        pairs = [(a, b) for a, b in PAIRS if b in SETUP+FAST]
        output(ROOT/"recovery.csv", row_recovery.recovery("row-projection", "row-projection-pack",
                                                         archive(), pairs, recipe), args.check)
