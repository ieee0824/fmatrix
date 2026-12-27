"""Hold products constant while changing spatial locality of the live columns."""
from argparse import ArgumentParser
from array import array
from collections import defaultdict
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_compact
import row_fresh
import row_groups
import row_intervals
import row_match
from row_order import output
import row_recovery

ROOT = row_fresh.ROOT.parent/"union"
SIZES = (113, 521, 2051, 8203, 32771, 98317)
FAMILIES = ("local28", "full28", "full32")
SUITES = tuple(f+suffix for f in FAMILIES for suffix in ("", "gap"))
NEW = ("slimdense", "union3", "union4", "union5")
NAMES = ("dense", "direct16", "shape4", *NEW)
ARM = (*NAMES[2:], "direct16", "dense")
SETUP = NAMES[2:]
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]


def seed(m, q):
    return 202612290000+10*m+q


def generate_pair(m, q):
    rng, n = Random(seed(m, q)), (28, 28, 32)[q]
    # Both operands, including the right rows that contribute nothing,
    # are permuted. The two problems use the same row and output order.
    image = [i*128//n for i in range(n)]
    image += sorted(set(range(128)).difference(image))
    require(sorted(image) == list(range(128)), "not a permutation")
    a = array("b", [0])*(m*128)
    b = array("b", (rng.randrange(-128, 128) for _ in range(512)))
    c, e = array("b", a), array("b", [0])*512
    for i, v in enumerate(image):
        e[4*v:4*v+4] = b[4*i:4*i+4]
    for i in range(0, 128*m, 128):
        if q == 0:
            j = rng.randrange(5)
            columns = [j]+rng.sample(range(j+1, j+24), 15)
        else:
            columns = rng.sample(range(n), 16)
        for j in columns:
            a[i+j] = c[i+image[j]] = 1
    return (Problem(f"{FAMILIES[q]}-{m}", m, 128, 4, a, b),
            Problem(f"{FAMILIES[q]}gap-{m}", m, 128, 4, c, e))


def properties(raw, m):
    active, starts, short, used = set(), set(), 0, defaultdict(set)
    for off in range(64, 64+128*m, 128):
        xs = [i for i, v in enumerate(raw[off:off+128]) if v]
        active.update(xs)
        for i, x in enumerate(xs):
            if (x-xs[i-1]) % 128 >= 105:
                short += 1
                starts.add(x)
    for row in row_intervals.selected(raw, m):
        for d, x in row:
            used[d].add(x)
    last = int(57 in used)
    used.pop(57, None)
    u = sum(map(len, used.values()))
    h = sum(len(row_intervals.fixed(sorted(xs))) for xs in used.values())
    require(0 < h <= u <= 4*h and u <= len(active)*(len(active)-1)//2, "shape ranks")
    return dict(live=len(active), local_rows=short, starts=len(starts), bands=len(used),
                U=u, Kmin=h, last=last)


def generate():
    row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
    for m in SIZES:
        for q in range(3):
            prior = None
            for i, p in enumerate(generate_pair(m, q)):
                suite = SUITES[2*q+i]
                raw, inputs, answer = row_groups.raw_input(p)
                r = dict(suite=suite, case=p.case, seed=seed(m, q), m=m, k=128, n=4, degree=16,
                         inputs=inputs, answer=answer, **properties(raw, m))
                require(r["live"] == (28, 28, 32)[q], "inactive column")
                if i:
                    require(prior == answer and not r["local_rows"], "permutation control")
                elif q:
                    require(r["local_rows"] < m, "missing nonlocal row")
                else:
                    require(r["local_rows"] == m and r["starts"] == 5, "local reference")
                prior = answer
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
    roster = ((i, s, m) for m in SIZES for i, s in enumerate(SUITES))
    for (i, s, m), r in zip(roster, rows, strict=True):
        name = f"{s}-{m}"
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) == (name, s, seed(m, i//2), m)
                and (r["k"], r["n"], r["degree"]) == ("128", "4", "16"), "bad metadata")
        require(int(r["live"]) == (28, 28, 32)[i//2], "wrong active count")
        if i % 2:
            other = refs[f"{SUITES[i-1]}-{m}"]
            require(other["answer"] == r["answer"] and other["inputs"] != r["inputs"], "not a matched pair")
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    require(len({r["inputs"] for r in rows}) == 36 and len({r["seed"] for r in rows}) == 18, "roster")
    return refs


def entries(n, g):
    return sum(1 << ((j+1)*n//g-j*n//g) for j in range(g))


def costs(r, arm=False):
    m, n, h, u, k = (int(r[x]) for x in ("m", "live", "last", "U", "Kmin"))
    scale = 8 if arm else 4
    return dict(dense=(128*m, scale*128), direct16=(16*m, 0), shape4=(12*m+2*k+17, 8*(u+64*h)),
                slimdense=(32*m+n, scale*32+4*n),
                **{f"union{g}": (4*m+n, 8*entries(n, g)+4*n) for g in (3, 4, 5)})


def guest_reads(method, r):
    n = int(r["live"])
    if method == "slimdense":
        # A final incomplete group in denseRight4 updates four
        # existing words per leftover column (read-modify-write).
        return 4*n+16*(n % 4), 8*16*((n+15)//16)
    require(method in NEW, "unknown union method")
    g = int(method[-1])
    # n gathered RHS rows, then one complete atom per non-singleton
    # nonempty subset, then g aligned 8-byte loads per result.
    return 4*n+8*(entries(n, g)-n-g), 8*g


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 36, "union roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+k: wanted[k] for k in SETUP}
        require(actual[name] == wanted, f"{name}: {actual[name]} vs {wanted}")


class Pack:
    NAMES = tuple("setup-"+a for a in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in SETUP]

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
        print("verified", len(archive(True)), "sets in 18 equal-output pairs")
    else:
        pairs = [(a, b) for a, b in PAIRS if b in SETUP]
        output(ROOT/"recovery.csv", row_recovery.recovery("row-union", "row-union-pack", archive(), pairs), args.check)
