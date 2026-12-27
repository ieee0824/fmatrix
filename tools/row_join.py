"""Compare shared address bits, a smaller selector and duplicated numerical entries."""
from argparse import ArgumentParser
from array import array
from itertools import combinations
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_compact
import row_groups
import row_holes
import row_match
from row_order import output
import row_recovery
import row_width

ROOT = row_width.ROOT.parent/"join"
SIZES = (127, 2049, 32771, 131073, 1048583)
FAMILIES = ("diffuse", "pool", "walk")
BASE = ("dense", "direct16", "slimdense", "short2", "hole8", "wide24", "fixed18",
        "orbit17", "block17", "lookup17")
FRESH = {"join8": (17, 2560, 0), "join16": (17, 3072, 0), "expand17": (17, 8338, 0),
         "compact17": (17, 836, 1005), "join18": (18, 826, 0),
         "overlay17": (17, 2048, 0)}
NAMES = (*BASE, *FRESH)
CACHED = tuple(k+"cached" for k in FRESH if k != "expand17")
SETUP = NAMES[2:]+CACHED
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 3 for b in NAMES[:i]]


def roster():
    for m in SIZES:
        for i, kind in enumerate(FAMILIES):
            yield m, kind, 202701060000+8*m+i
    # Same input columns and right side, only the row permutation changes.
    for kind in ("lex", "shuffled"):
        yield 74613, kind, 202701060007


def holes(rng, m, kind):
    if kind in ("lex", "shuffled"):
        rows = list(combinations(range(22), 6))
        if kind == "shuffled":
            rng.shuffle(rows)
        yield from rows
    elif kind == "walk":
        active = list(range(22))
        rng.shuffle(active)
        for _ in range(m):
            yield tuple(sorted(active[:6]))
            i, j = rng.randrange(6), rng.randrange(6, 22)
            active[i], active[j] = active[j], active[i]
    elif kind == "pool":
        pool = []
        while len(pool) < 64:
            row = tuple(sorted(rng.sample(range(22), 6)))
            if row not in pool:
                pool.append(row)
        for _ in range(m):
            yield rng.choice(pool)
    else:
        for _ in range(m):
            yield tuple(sorted(rng.sample(range(22), 6)))


def generate(order=roster, prefix="join"):
    row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
    reference = None
    for m, kind, seed in order():
        rng = Random(seed)
        b = array("b", (rng.randrange(-128, 128) for _ in range(512)))
        image = sorted(rng.sample(range(128), 22))
        a = array("b")
        table = {}
        live = set()
        for h in holes(rng, m, kind):
            if h not in table:
                row = bytearray(128)
                for j, col in enumerate(image):
                    if j not in h:
                        live.add(col)
                        row[col] = 1
                require(sum(row) == 16, "invalid mask")
                table[h] = bytes(row)
            a.frombytes(table[h])
        require(len(live) == 22 and len(a) == 128*m, "unexpected join domain")
        if kind == "lex":
            reference = table, b
        if kind == "shuffled":
            require(reference == (table, b), "permutation changed operands")
        name = f"{prefix}-{kind}-{m}"
        raw, inputs, answer = row_groups.raw_input(Problem(name, m, 128, 4, a, b))
        r = dict(suite=kind, case=name, seed=seed, m=m, k=128, n=4, degree=16, live=22,
                 distinct=len(table), inputs=inputs, answer=answer)
        factor_inputs.check(raw, r)
        path = row_match.FIXTURES/(name+".pmm1")
        if path.exists():
            require(path.read_bytes() == raw, "conflicting fixture "+name)
        else:
            path.write_bytes(raw)
        print(name, len(table), flush=True)
        yield r


def archive(write=False):
    refs = row_width.archive(write)
    records = row_compact.read(ROOT/"inputs.csv")
    if write and any(not (row_match.FIXTURES/(r["case"]+".pmm1")).is_file() for r in records):
        output(ROOT/"inputs.csv", generate(), True)
    for (m, kind, seed), r in zip(roster(), records, strict=True):
        name = f"join-{kind}-{m}"
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) == (name, kind, seed, m)
                and (r["k"], r["n"], r["degree"], r["live"]) == ("128", "4", "16", "22"), "bad metadata")
        count = int(r["distinct"])
        require(0 < count <= min(m, 74613) and (kind != "pool" or count <= 64)
                and (kind not in ("lex", "shuffled") or count == 74613), "bad occupancy")
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    require(len(refs) == len({r["inputs"] for r in refs.values()}) == 24, "join roster")
    return refs


def cap(method, r):
    if method.removeprefix("setup-") in FRESH:
        return max(1, min(2048, (24 << 20)//(16*int(r["m"])+(512 << 10))))
    return row_holes.cap(method, r)


def costs(r, arm=False):
    m = int(r["m"])
    scale = 8 if arm else 4
    result = dict(dense=(m*128, 128*scale), direct16=(16*m, 0), slimdense=(32*m+22, 32*scale+88),
                  short2=(3*m+22, 24576), hole8=(3*m+22+2*856, 6848))
    for label in BASE[5:]:
        width, n, aux, _ = row_width.LAYOUTS[label]
        result[label] = (m*width+7)//8+22+2*n+aux, 8*n
    for label, (width, n, aux) in FRESH.items():
        result[label] = (m*width+7)//8+22+2*n+aux, 8*n
    return result


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 24, "join roster")
    for name, r in refs.items():
        want = costs(r)
        if setup:
            # Cached controls retain an extra 310,740 B for the next
            # conversion, never required by the resulting product plan.
            want = {"setup-"+k: want[k.removesuffix("cached")] for k in SETUP}
        require(actual[name] == want, f"{name}: join layout {actual[name]} vs {want}")


class Pack:
    NAMES = tuple("setup-"+m for m in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for i, a in enumerate(SETUP) for b in SETUP[:i]]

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
        print("verified", len(archive(True)), "cases")
    else:
        pairs = [(a, b) for a, b in PAIRS if b in SETUP]
        output(ROOT/"recovery.csv", row_recovery.recovery("row-join", "row-join-pack",
                                                         archive(), pairs), args.check)
