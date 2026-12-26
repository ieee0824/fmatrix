"""Materialize only arc-supported rows and price the same inputs in all ten plans."""
from argparse import ArgumentParser
from array import array
from collections import defaultdict
from math import floor
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
import factor_inputs
import row_compact
import row_grid
import row_groups
import row_holdout
import row_intervals
import row_match
from row_order import output
import row_triples
import scan_common

ROOT = row_triples.ROOT.parent/"windows"
SIZES = (64, 256, 1024, 4096, 16384, 65536)
SEEDS = (20261227101, 20261227102, 20261227103)
NEW = ("win8", "win6", "win4")
NAMES = ("dense", "direct16", "local6", "circle2", "radius", "shape4", "triple7", *NEW)
SETUP = ("circle2", "radius", "shape4", *NEW)
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]
ARM = ("local6", "circle", "radius", "shape4", "triple7", *NEW, "direct16", "dense")


def support(raw, m):
    used = defaultdict(set)
    moved, longest, long_pairs = 0, 0, 0
    for off in range(64, 64+128*m, 128):
        xs = [i for i, x in enumerate(raw[off:off+128]) if x]
        require(len(xs) == 16, "degree")
        # Find the end of the empty gap, then lift to one contiguous interval.
        idx = max(range(16), key=lambda t: (xs[t]-xs[t-1]) % 128)
        ys = xs[idx:]+[x+128 for x in xs[:idx]]
        require(ys[-1]-ys[0] <= 23, "nonlocal support")
        for x, y in zip(ys[::2], ys[1::2], strict=True):
            used[y-x].add(x%128)
        for trial, start in enumerate((ys[0], ys[-1]-23)):
            holes = sorted(set(range(start, start+24)).difference(ys))
            gaps = [y-x for x, y in zip(holes[::2], holes[1::2], strict=True)]
            if max(gaps) <= 15:
                require(sum(gaps) <= 19 and sorted(gaps)[-2] <= 8, "48-bit ranks")
                moved += trial
                longest = max(longest, max(gaps))
                long_pairs += int(max(gaps) > 8)
                break
        else:
            raise AssertionError("both anchors failed")
    u = sum(map(len, used.values()))
    k = sum(len(row_intervals.fixed(sorted(x))) for x in used.values())
    require(max(used) <= 9 and k <= u <= 4*k <= 1152, "arc pair bound")
    return dict(bands=len(used), U=u, Kmin=k, moved=moved, longest=longest, long_pairs=long_pairs)


def known(write):
    rows = {**row_grid.archive(write), **row_holdout.archive(write)}
    return {k: r for k, r in rows.items() if r["suite"] == "arc"}


def generate():
    for name, r in known(True).items():
        raw = (row_match.FIXTURES/(name+".pmm1")).read_bytes()
        factor_inputs.check(raw, r)
        yield {**{k: r[k] for k in ("suite", "case", "seed", "m", "k", "n", "degree", "inputs", "answer")},
               **support(raw, int(r["m"]))}
    for i, seed in enumerate(SEEDS, 1):
        rng, suite = Random(seed), f"near{i}"
        b = array("b", (rng.randrange(-128, 128) for _ in range(512)))
        a = array("b", [0])*(128*max(SIZES))
        for off in range(0, len(a), 128):
            start = rng.randrange(128)
            for j in rng.sample(range(24), 16):
                a[off+(start+j)%128] = 1
        for m in SIZES:
            name = f"{suite}-{m}"
            raw, inputs, answer = row_groups.raw_input(Problem(name, m, 128, 4, a[:128*m], b))
            r = dict(suite=suite, case=name, seed=seed, m=m, k=128, n=4, degree=16, inputs=inputs, answer=answer,
                     **support(raw, m))
            factor_inputs.check(raw, r)
            (row_match.FIXTURES/(name+".pmm1")).write_bytes(raw)
            yield r


def archive(write=False):
    rows = row_compact.read(ROOT/"inputs.csv")
    old = known(False)
    roster = [("arc", int(r["seed"]), int(r["m"])) for r in old.values()]
    roster += [(f"near{i}", seed, m) for i, seed in enumerate(SEEDS, 1) for m in SIZES]
    if write and any(not (row_match.FIXTURES/(r["case"]+".pmm1")).exists() for r in rows):
        output(ROOT/"inputs.csv", generate(), True)
    refs = {}
    for (s, seed, m), r in zip(roster, rows, strict=True):
        name = f"{s}-{m}"
        require((r["case"], r["suite"], int(r["seed"]), int(r["m"])) == (name, s, seed, m)
                and (r["k"], r["n"], r["degree"]) == ("128", "4", "16"), "window input metadata")
        if name in old:
            require(all(r[k] == old[name][k] for k in ("inputs", "answer")), "changed original")
        if write:
            factor_inputs.check((row_match.FIXTURES/(name+".pmm1")).read_bytes(), r)
        refs[name] = r
    require(len(refs) == 27, "wrong cohort")
    return refs


def costs(r):
    m, u, k, bands = (int(r[t]) for t in ("m", "U", "Kmin", "bands"))
    require(1 <= bands <= 9 and 0 < k <= u <= 4*k <= bands*128, "invalid sizes")
    return dict(dense=(128*m, 512), direct16=(16*m, 0), local6=(12*m, 12600), circle2=(12*m, 57856),
                radius=(12*m+bands, 1024*bands), shape4=(12*m+2*k+17, 8*u), triple7=row_triples.size("triple7", m),
                **{t: (int(t[-1])*m, 16384) for t in NEW})


def check_plans(refs, actual):
    require(refs.keys() == actual.keys() and len(actual) == 27, "window roster")
    for name, r in refs.items():
        require(costs(r) == actual[name], name+": mismatched size")


class Pack:
    NAMES = tuple("setup-"+a for a in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        require(refs.keys() == actual.keys() and len(actual) == 27, "window conversion roster")
        for name, r in refs.items():
            size = costs(r)
            require({"setup-"+a: size[a] for a in SETUP} == actual[name], name+": wrong conversion plan")


def recovery():
    run = scan_common.folder("row-windows", True)
    pack = scan_common.folder("row-window-pack", True)
    require((run/"program.sha256").read_bytes() == (pack/"program.sha256").read_bytes(), "different executables")
    def times(root, prefix):
        data = {}
        for i, folder in enumerate((root, root/"repeat"), 1):
            for r in row_compact.read(folder/"timings.csv"):
                data[r["case"], r["method"].removeprefix(prefix), i] = float(r["time_ns"])
        return data
    use, prepare = times(run, ""), times(pack, "setup-")
    def decisions(root, prefix):
        return {(r["case"], r["method"].removeprefix(prefix), r["reference"].removeprefix(prefix)): r["decision"]
                for r in row_compact.read(root/"paired.csv")}
    ud, pd = decisions(run, ""), decisions(pack, "setup-")
    for name, r in archive().items():
        for a in NEW:
            for b in SETUP[:3]:
                key = (name, a, b)
                result = dict(suite=r["suite"], case=name, m=r["m"], method=a, reference=b,
                              product=ud[key], conversion=pd[key])
                for i in (1, 2):
                    extra = prepare[name, a, i]-prepare[name, b, i]
                    saving = use[name, b, i]-use[name, a, i]
                    result[f"setup_extra_ns{i}"] = f"{extra:.3f}"
                    result[f"saved_ns{i}"] = f"{saving:.3f}"
                    result[f"strict_from{i}"] = max(1, floor(extra/saving)+1) if saving > 0 else ""
                yield result


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--report", action="store_true")
    args = parser.parse_args()
    if args.report:
        output(ROOT/"recovery.csv", recovery(), args.check)
    else:
        output(ROOT/"inputs.csv", generate(), args.check)
        print("verified", len(archive(True)), "collections of local supports")
