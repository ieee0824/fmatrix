"""Two lookups for four, five or six omitted columns. Cost the record list as well."""
from argparse import ArgumentParser
from array import array
from math import comb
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

ROOT = row_union.ROOT.parent/"holes"
SIZES = (127, 513, 2049, 8195, 32771, 131073, 262147)
FAMILIES = ("omit4", "omit5", "omit6")
SHORT = ("short2", "short3", "short4")
NEW = ("all8", "hole8", "all6", "hole6")
NAMES = ("dense", "direct16", "shape4", "slimdense", "skip", *SHORT, "unique", *NEW)
SETUP = (*NAMES[2:9], "all8", "hole8")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NAMES[4:] for b in NAMES[:i]]
ARM = ("shape4", "slimdense", "skip", *SHORT, *NEW, "direct16", "dense")


def seed(m, n):
    return 202701020000+10*m+n-20


def generate():
    row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
    for m in SIZES:
        for n, fam in enumerate(FAMILIES, 20):
            rng = Random(seed(m, n))
            a = array("b", [0])*(128*m)
            b = array("b", (rng.randrange(-128, 128) for _ in range(512)))
            image = rng.sample(range(128), n)
            seen = set()
            for off in range(0, 128*m, 128):
                row = rng.sample(image, 16)
                seen.add(bytes(sorted(row)))
                for j in row:
                    a[off+j] = 1
            p = Problem(f"{fam}-{m}", m, 128, 4, a, b)
            raw, inputs, answer = row_groups.raw_input(p)
            r = dict(suite=fam, case=p.case, seed=seed(m, n), m=m, k=128, n=4, degree=16,
                     inputs=inputs, answer=answer, distinct=len(seen), **row_union.properties(raw, m))
            require(r["live"] == n, "unexpected live columns")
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
    for (m, n, fam), r in zip(((m, n, f) for m in SIZES for n, f in enumerate(FAMILIES, 20)), rows, strict=True):
        name = f"{fam}-{m}"
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) == (name, fam, seed(m, n), m)
                and (r["k"], r["n"], r["degree"]) == ("128", "4", "16"), "bad metadata")
        require(int(r["live"]) == n and 0 < int(r["distinct"]) <= min(m, comb(n, 16)), "bad occupancy")
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    require(len({r["inputs"] for r in rows}) == len({r["seed"] for r in rows}) == 21, "roster")
    return refs


def sizes(n, plain):
    if plain:
        count = (comb(20, 2), comb(20, 2)+comb(20, 3), comb(22, 3))[n-20]
    else:
        count = (comb(20, 2)-20, 2*247-84, 460+5*4*9+8*27)[n-20]
    return count, (2 if n == 20 or (n == 21 and not plain) else 3)


def costs(r, arm=False):
    m, n, distinct = (int(r[x]) for x in ("m", "live", "distinct"))
    ref = row_union.costs(r, arm=arm)
    result = {k: ref[k] for k in NAMES[:4]}
    result["skip"] = m*(n-16)+n, 8*n
    for k in SHORT:
        result[k] = 3*m+n, 8*row_union.entries(n-1, int(k[-1]))
    for k in NEW:
        count, width = sizes(n, k.startswith("all"))
        result[k] = m*width+n+2*count, int(k[-1])*count
    count, width = sizes(n, False)
    result["unique"] = (m*(2 if distinct <= 65536 else 3)+width*distinct+n+2*count, 8*(distinct+count))
    return result


def guest_reads(method, r):
    n = int(r["live"])
    if method in SHORT:
        g = int(method[-1])
        return 8*(row_union.entries(n-1, g)-g), 8*g
    if method == "skip":
        return 0, 8*(n-16)
    require(method in NEW, "unexpected holes method")
    # 6-byte records also cost two word loads in portable Go on ARMv6.
    return 0, 16


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 21, "omitted-column roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+m: wanted[m] for m in SETUP}
        require(actual[name] == wanted, f"{name}: unexpected layout {actual[name]} vs {wanted}")


def cap(method, r):
    if method == "setup-unique":
        estimate = int(r["m"])*128+(256 << 10)
    elif method == "setup-slimdense":
        estimate = int(r["m"])*64+(128 << 10)
    else:
        return row_compact.cap(method, r)
    return max(1, min(2048, (24 << 20)//estimate))


def recipe(label):
    return {"all6": "all8", "hole6": "hole8"}.get(label, label)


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
        print("verified", len(archive(True)), "omitted-column inputs")
    else:
        pairs = [(a, b) for a, b in PAIRS if b not in NAMES[:2]]
        output(ROOT/"recovery.csv", row_recovery.recovery("row-holes", "row-holes-pack",
                                                         archive(), pairs, recipe), args.check)
