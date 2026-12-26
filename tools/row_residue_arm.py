"""ARM1176 matched exception plans, including read-modify-write traffic."""
from argparse import ArgumentParser

from armprobe.report import require
import row_compact
import row_match
from row_order import output
import row_residue
import row_union

ROOT = row_residue.ROOT
ARM = ("shape4", "slimdense", "degree3", "rewrite", "repair", "repairbits", "writevec",
       "vector", "vecbits", "residual", "resvec", "resbits", "direct16", "dense")
PAIRS = [(a, b) for i, a in enumerate(ARM[2:-2], 2)
         for b in (*ARM[:i], "direct16", "dense")]


def subset(write):
    return [r for r in row_residue.archive(write).values() if int(r["m"]) in (1027, 8193)]


def generate():
    for r in subset(True):
        raw = (row_match.FIXTURES/(r["case"]+".pmm1")).read_bytes()
        props = row_union.properties(raw, int(r["m"]))
        require(props["live"] == int(r["live"]), "active support")
        yield dict(case=r["case"], **props)


def archive(write=False):
    jobs = {}
    for r, props in zip(subset(write), row_compact.read(ROOT/"arm-inputs.csv"), strict=True):
        require(props["case"] == r["case"] and props["live"] == r["live"], "wrong shape")
        jobs[r["case"]] = (None, dict(r, **props))
    return jobs


def costs(r):
    c = row_residue.costs(r)
    for name in ("shape4", "dense"):
        c[name] = row_union.costs(r, arm=True)[name]
    n = int(r["live"])
    c["slimdense"] = c["slimdense"][0], 8*(16*((n+15)//16))+4*n
    return c


def destination(method, r):
    base = 16*int(r["m"])
    if r["common_status"] != "ok" or method not in ARM[3:-2]:
        return 0, base
    if method in ("residual", "resvec", "resbits"):
        patches = int(r["issues"])+int(r["gaps"])
        return 16*patches, base+16*patches
    # The scalar swap stream skips no-op markers. There are no gaps
    # in these two sizes, but the fast path would write them back.
    markers = int(r["common_gaps"]) if method in ("vector", "vecbits") else 0
    full = int(r["common_rewrites"])
    swaps = int(r["common_swaps"])
    reads = 0 if method in ("rewrite", "writevec") else 16*(markers+swaps)
    return reads, base+16*(markers+swaps+full)


def guest_reads(method, r):
    require(method in ARM[2:-2], "unexpected repair method")
    base = method == "degree3" or r["common_status"] != "ok"
    q = int(r["live"])-1 if base else int(r["common_q"])
    extra = 0
    if not base and method in ("residual", "resvec", "resbits"):
        extra = 8*(int(r["issues"])+int(r["gaps"]))
    return 8*(row_union.entries(q, 3)-3)+extra, 24


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    output(ROOT/"arm-inputs.csv", generate(), args.check)
    print("verified", len(archive()), "ARM repair cases")
