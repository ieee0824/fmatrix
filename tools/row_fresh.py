"""Test a frozen row-count decision on new supports with known block widths."""
from argparse import ArgumentParser
from array import array
from decimal import Decimal
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_compact
import row_groups
import row_match
from row_order import output
import row_recovery
import row_used
import row_windows
import scan_common

ROOT = row_used.ROOT.parent/"fresh"
SIZES = (97, 487, 1535, 4097, 6401, 10009, 24577, 98303)
ARM_SIZES = (97, 487, 1535, 6401)
FAMILIES = ("free", "tight", "edge24", "edge25", "edge26")
NAMES = row_used.NAMES
SETUP = row_used.SETUP
CHOICES = ("shape4", "win6", "rank6", "rank5")
PAIRS = row_used.PAIRS + [(a, b) for i, a in enumerate(CHOICES) for b in (*NAMES[:2], *CHOICES[:i])]


def select(m):
    require(m > 0, "empty input")
    return CHOICES[sum(m > t for t in (448, 4608, 10944))]


def seed(suite, m):
    return 202612280000 + 10*m + min(2, FAMILIES.index(suite))


def problem(suite, m):
    rng = Random(seed(suite, m))
    b = array("b", (rng.randrange(-128, 128) for _ in range(512)))
    if suite == "free":
        starts = [rng.randrange(128) for _ in range(m)]
    elif suite == "tight":
        starts = [rng.randrange(123, 128) for _ in range(m)]
    else:
        starts = []
        while len(starts) < m:
            origin = rng.randrange(128) if starts else 120
            starts.extend(origin+j for j in (0, *rng.sample(range(1, 23), 14), int(suite[-2:])-1))
    a = array("b", [0])*(128*m)
    for i, x in enumerate(starts[:m]):
        for j in (0, *rng.sample(range(1, 24), 15)):
            a[128*i+(x+j)%128] = 1
    return Problem(f"{suite}-{m}", m, 128, 4, a, b)


def adjacent(p, q):
    require(p.m == q.m and p.b == q.b, "unpaired right")
    for i in range(0, len(p.a), 16*128):
        at = i + 15*128
        require(p.a[i:at] == q.a[i:at], "changed a shared row")
        if at < len(p.a):
            require(p.a[at:at+128] == q.a[at+1:at+128]+q.a[at:at+1], "wrong displacement")


def verify_blocks(r):
    suite, blocks = r["suite"], int(r["m"])//16
    if suite != "free":
        expected = (blocks if suite in ("tight", "edge24") else 0, 0 if suite == "edge26" else blocks)
        require((int(r["short24"]), int(r["short25"])) == expected, "invalid span pair")


def generate():
    row_match.FIXTURES.mkdir(exist_ok=True, parents=True)
    for m in SIZES:
        prior = None
        for suite in FAMILIES:
            p = problem(suite, m)
            if suite.startswith("edge"):
                if prior is not None:
                    adjacent(prior, p)
                prior = p
            raw, inputs, answer = row_groups.raw_input(p)
            r = dict(suite=suite, case=p.case, seed=seed(suite, m), m=m, k=128, n=4, degree=16,
                     inputs=inputs, answer=answer, **row_windows.support(raw, m), **row_used.properties(raw, m))
            verify_blocks(r)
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
    old = row_used.archive(False)
    seen, refs = {r["inputs"] for r in old.values()}, {}
    roster = ((s, m) for m in SIZES for s in FAMILIES)
    for (s, m), r in zip(roster, rows, strict=True):
        name = f"{s}-{m}"
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) == (name, s, seed(s, m), m)
                and (r["k"], r["n"], r["degree"]) == ("128", "4", "16"), "bad metadata")
        require(r["inputs"] not in seen and name not in old, "repeated input")
        verify_blocks(r)
        seen.add(r["inputs"])
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    require(len(refs) == 40 and len({r["seed"] for r in rows}) == 24, "bad roster")
    return refs


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 40, "fresh roster")
    for name, r in refs.items():
        wanted = row_used.costs(r)
        if setup:
            wanted = {"setup-"+k: wanted[k] for k in SETUP}
        require(actual[name] == wanted, name+": wrong plan")


class Pack:
    NAMES = row_used.Pack.NAMES
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


def evaluate(refs, folder):
    times = row_recovery.times(folder, "")
    paired = {(r["case"], r["method"], r["reference"]): r for r in row_compact.read(folder/"paired.csv")}
    for name, r in refs.items():
        m = int(r["m"])
        a = select(m)
        left, work = row_used.costs(r)[a]
        result = dict(suite=r["suite"], case=name, m=m, chosen=a, left_B=left, work_B=work)
        for i in (1, 2):
            best = min(NAMES, key=lambda b: times[name, b, i])
            t = times[name, a, i]
            result[f"best{i}"] = best
            result[f"ns{i}"] = f"{Decimal(t)/1000:.3f}"
            result[f"vs_min{i}"] = f"{Decimal(t)/times[name, best, i]:.8f}"
        for b in NAMES[:2]:
            comparison = paired[name, a, b]
            result[b+"_decision"] = comparison["decision"]
            for i in (1, 2):
                result[b+"_speed"+str(i)] = comparison["speed"+str(i)]
        yield result


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--prepare", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.prepare:
        output(ROOT/"inputs.csv", generate(), args.check)
        print("verified", len(archive(True)), "new inputs")
    else:
        refs = archive()
        folder = scan_common.folder("row-fresh", True)
        require((folder/"program.sha256").read_bytes() ==
                (scan_common.folder("row-used", True)/"program.sha256").read_bytes(), "different program")
        output(ROOT/"choice.csv", evaluate(refs, folder), args.check)
        if (folder/"replication").exists():
            output(ROOT/"replication.csv", evaluate(refs, folder/"replication"), args.check)
        pairs = [(a, b) for a, b in PAIRS if b in SETUP]
        rows = row_recovery.recovery("row-fresh", "row-fresh-pack", refs, pairs)
        output(ROOT/"recovery.csv", rows, args.check)
