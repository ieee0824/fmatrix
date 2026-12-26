"""Time proposal and verification alongside exact rational elimination."""
from argparse import ArgumentParser
from fractions import Fraction
from math import lcm

from armprobe.report import require
import row_compact
import row_match
from row_order import output
import row_projection
import row_recovery
import row_union

ROOT = row_projection.ROOT.parent/"verified"
NAMES = ("dense", "direct16", "slimdense", "degree3", "pair3", "fused3", "quick3", "quickbits3")
SETUP = NAMES[2:]
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NAMES[3:] for b in NAMES[:i]]
P = 8191


def profile(raw, r):
    # Reach the entire rational rank. A pivot is the first nonzero
    # column over the small field. Check small rational expressions
    # independently of the Go packing of the equations into a word.
    end = int(r["witness_rows"])
    samples = [raw[64+128*i:64+128*(i+1)] for i in range(end)]
    live = [j for j in range(128) if any(s[j] for s in samples)]
    require(len(live) == int(r["live"]), "missing live position")
    rows = [[s[j] for j in live] for s in samples]
    basis = []

    def step(j, col, row):
        inv = pow(row[col], -1, P)
        row = [x*inv % P for x in row]
        for t, (idx, prior) in enumerate(basis):
            if t != j and prior[col]:
                basis[t] = (idx, [(x-prior[col]*y) % P for x, y in zip(prior, row)])
        basis[j] = (col, row)

    for sample in rows[1:]:
        v = [(a-b) % P for a, b in zip(sample, rows[0])]
        for j, prior in basis:
            if v[j]:
                v = [(x-v[j]*y) % P for x, y in zip(v, prior)]
        if any(v):
            basis.append((0, v))
            step(len(basis)-1, next(i for i, x in enumerate(v) if x), v)
    q = int(r["q"])
    if len(basis) != q:
        return 0, 0, 0
    # All small fractions indexed by their residue, unlike trial
    # division in the Go implementation.
    small = {a*pow(b, -1, P) % P: Fraction(a, b) for b in range(1, 32) for a in range(-127, 128)}
    for _ in range(65):
        swap = None
        for i, (_, b) in enumerate(basis):
            for j, x in enumerate(b):
                if x not in small:
                    return 0, 0, 0
                if small[x].denominator % 2 == 0:
                    swap = i, j, b
                    break
            if swap:
                break
        if not swap:
            break
        step(*swap)
    else:
        return 0, 0, 0
    retained = [j for j, _ in basis]
    width, terms = 0, q
    for j in range(len(live)):
        if j in retained:
            continue
        coefs = [small[b[j]] for _, b in basis]
        offset = rows[0][j]-sum(rows[0][k]*x for k, x in zip(retained, coefs))
        common = lcm(*(x.denominator for x in coefs))
        if common > 65536:
            return 0, 0, 0
        bound = common*(1+abs(offset)+sum(map(abs, coefs)))
        require(bound == int(bound), "nonintegral bound")
        width += int(bound).bit_length()
        terms += sum(bool(x) for x in coefs)+int(bool(offset))
        # The witness prefix spans all differences by the independently
        # checked rational rank. A relation valid here holds on all rows.
        for sample in rows:
            require(sample[j] == offset+sum(sample[k]*x for k, x in zip(retained, coefs)),
                    "invalid proposed relation")
    return int(width <= 64), width, terms


def generate():
    for name, r in row_projection.archive(True).items():
        raw = (row_match.FIXTURES/(name+".pmm1")).read_bytes()
        accepted, width, terms = profile(raw, r)
        yield dict(case=name, proposed=accepted, check_bits=width, exact_terms=r["terms"],
                   quick_terms=terms if accepted else r["terms"])


def archive(write=False):
    refs = row_projection.archive(write)
    profile_rows = row_compact.read(ROOT/"profiles.csv")
    for (name, r), result in zip(refs.items(), profile_rows, strict=True):
        require(name == result["case"] and r["terms"] == result["exact_terms"], "invalid profile")
        r.update(result)
    return refs


def cap(method, r):
    if method == "setup-slimdense" or method == "setup-degree3":
        return row_projection.cap(method, r)
    return row_projection.cap("setup-coeff3", r)


def costs(r):
    result = row_projection.costs(r)
    size = 4*(int(r["quick_terms"])-int(r["terms"]))
    for new, ref in (("quick3", "pair3"), ("quickbits3", "fused3")):
        left, work = result[ref]
        result[new] = left+size, work
    return {m: result[m] for m in NAMES}


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 35, "verified roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+m: wanted[m] for m in SETUP}
        require(actual[name] == wanted, f"{name}: different reconstruction size {actual[name]} vs {wanted}")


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
        output(ROOT/"profiles.csv", generate(), args.check)
        print("verified", len(archive(True)), "reconstruction profiles")
    else:
        pairs = [(a, b) for a, b in PAIRS if b in SETUP]
        output(ROOT/"recovery.csv", row_recovery.recovery("row-verified", "row-verified-pack",
                                                         archive(), pairs), args.check)
