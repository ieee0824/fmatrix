"""A new matched prefix sweep. Reuse the exact row-triples executable."""
from argparse import ArgumentParser
from array import array
from collections import defaultdict
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_compact
import row_groups
import row_intervals as ri
import row_match
from row_order import output
import row_triples
import scan_common

ROOT = row_triples.ROOT/"scales"
SIZES = (4096, 6656, 6848, 8192, 10240, 12288, 14336, 16384, 20480, 24576, 32768, 65536)
SEEDS = (20261227071, 20261227072, 20261227073)
NAMES, PAIRS = row_triples.NAMES, row_triples.PAIRS


def generate():
    row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
    for i, seed in enumerate(SEEDS, 1):
        rng, suite = Random(seed), f"scale{i}"
        b = array("b", (rng.randrange(-128, 128) for _ in range(512)))
        a = array("b", [0])*(128*max(SIZES))
        for off in range(0, len(a), 128):
            for j in rng.sample(range(128), 16):
                a[off+j] = 1
        used, prev = defaultdict(set), 0
        for m in SIZES:
            name = f"{suite}-{m}"
            raw, inputs, answer = row_groups.raw_input(Problem(name, m, 128, 4, a[:128*m], b))
            for row in ri.selected(memoryview(raw)[128*prev:], m-prev):
                for d, x in row:
                    used[d].add(x)
            prev = m
            ordinary = [x for d, x in used.items() if d < 57]
            u, k = sum(map(len, ordinary)), sum(len(ri.fixed(sorted(x))) for x in ordinary)
            r = dict(suite=suite, case=name, seed=seed, m=m, k=128, n=4, degree=16,
                     inputs=inputs, answer=answer, last=int(57 in used), U=u, Kmin=k)
            factor_inputs.check(raw, r)
            (row_match.FIXTURES/(name+".pmm1")).write_bytes(raw)
            yield r


def archive(write=False):
    rows = row_compact.read(ROOT/"inputs.csv")
    if write and any(not (row_match.FIXTURES/(r["case"]+".pmm1")).exists() for r in rows):
        output(ROOT/"inputs.csv", generate(), True)
    refs = {}
    roster = [(f"scale{i}", seed, m) for i, seed in enumerate(SEEDS, 1) for m in SIZES]
    for (s, seed, m), r in zip(roster, rows, strict=True):
        name = f"{s}-{m}"
        require(m%32 == 0 and (r["suite"], r["case"], int(r["seed"]), int(r["m"])) == (s, name, seed, m)
                and (r["k"], r["n"], r["degree"]) == ("128", "4", "16"), "incorrect scale metadata")
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    return refs


def check_plans(refs, actual):
    require(len(refs) == 36 and refs.keys() == actual.keys(), "scale roster")
    for name, r in refs.items():
        m, k, u, h = (int(r[v]) for v in ("m", "Kmin", "U", "last"))
        require(0 < k <= u <= 4*k <= 7168 and h in (0, 1), "interval sizes")
        regions = 1+int(u > 2048)+int(u > 4096)
        costs = dict(dense=(128*m, 512), direct16=(16*m, 0), local6=(12*m, 12600),
                     circle2=(12*m, 57856), free4=(12*m+2*k+1, 8*(4*k+64*h)),
                     shape4=(12*m+2*k+1+16*regions, 8*(u+64*h)))
        costs.update({t: row_triples.size(t, m) for t in row_triples.NEW})
        require(costs == actual[name], name+": scale layout")


def report():
    base = scan_common.folder("row-triple-grid", True)
    require((base/"program.sha256").read_bytes() == (scan_common.folder("row-triples", True)/"program.sha256").read_bytes(),
            "scale sweep used a different binary")
    rows = row_compact.read(base/"paired.csv")
    data = {(r["case"], r["method"], r["reference"]): r for r in rows}
    require(len(data) == len(rows) == len(archive())*len(PAIRS), "incomplete comparisons")
    bounds, details = [], []
    for a, b in PAIRS:
        strict, point = [], []
        for m in SIZES:
            samples = [data[f"scale{i}-{m}", a, b] for i in range(1, 4)]
            ratios = [float(r[k]) for r in samples for k in ("speed1", "speed2")]
            counts = [sum(r["decision"] == d for r in samples) for d in ("faster", "slower", "unresolved")]
            require(sum(counts) == 3, "missing decision")
            strict.append(counts[0] == 3)
            point.append(min(ratios) > 1)
            details.append(dict(method=a, reference=b, m=m, min6=f"{min(ratios):.8f}", max6=f"{max(ratios):.8f}",
                                faster=counts[0], slower=counts[1], unresolved=counts[2]))
        def suffix(ok):
            return next((m for j, m in enumerate(SIZES) if all(ok[j:])), "")
        bounds.append(dict(method=a, reference=b, strict_from=suffix(strict), point_from=suffix(point),
                           strict_sizes=sum(strict), point_sizes=sum(point)))
    return bounds, details


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--report", action="store_true")
    args = parser.parse_args()
    if args.report:
        bounds, rows = report()
        output(ROOT/"threshold.csv", bounds, args.check)
        output(ROOT/"sizes.csv", rows, args.check)
    else:
        output(ROOT/"inputs.csv", generate(), args.check)
        print("verified", len(archive(True)), "matched prefixes")
