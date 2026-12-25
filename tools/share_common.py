"""Audit mixed direct positions and shared support sums on the same inputs."""
import argparse
from collections import Counter
import csv
import os
from pathlib import Path
import subprocess
import tempfile

from armprobe import share
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import cut_common as cc
import raw_common as rc


PATH = cm.RESULTS/"chain-share"/"controls.csv"
TRIALS = share.MIX[4:]
BILLS = ("pieces", "sets", "terms", "refs", "direct")
FIELDS = ["slots"] + [name+"_"+f for name in share.MIX for f in BILLS]


def controls(native=False):
    return share.NAMES[:-len(TRIALS)]+(rc.EXTRA if native else ())


def comparisons(native=False):
    out = [(a, b) for a in TRIALS for b in controls(native)]
    out += [("share-traffic", "share-256"), ("share-ordered-traffic", "share-sorted"),
            ("share-sorted", "share-256"), ("share-ordered-traffic", "share-traffic"),
            ("share-64", "share-after"), ("share-after", "cut-dp256")]
    out += [("share-direct", b) for b in ("scale-pos", "csr")]
    if native:
        out.append(("share-direct", "csr3"))
    return out


def fixtures():
    return cc.add_fixtures(cc.archive(True), share.series, ["shareedge"])


def bill(r, method):
    return tuple(int(r[method+"_"+f]) for f in BILLS)


def memory(r, method):
    _, d, t, v, u = bill(r, method)
    if d > 65536:
        return int(r["csr_B"]), 0
    return 4*int(r["slots"])+2*(d+t+v+u), 8*d


def costs(r, method):
    # Only the selected arrays, in halfwords. Headers are fixed across plans.
    _, d, t, v, u = bill(r, method)
    return 5*d+t+v+u, 5*(d+v)+3*(t+u)


def index(rows):
    refs = {r["case"]: r for r in rows}
    require(len(rows) == len(refs) and Counter(r["suite"] for r in rows) == share.SUITES, "bad case set")
    for name, parent in cc.archive().items():
        require(name in refs and all(str(refs[name][k]) == v for k, v in parent.items()),
                "prior operands or costs changed")
    cc.validate_costs(refs)
    for name, r in refs.items():
        k, z, g, h = (int(r[f]) for f in ("k", "nnz", "groups", "slots"))
        require(g <= h <= g+z//4094, "header count")
        require(bill(r, "share-direct") == (0, 0, 0, 0, z), "direct terms")
        cap, traffic = {}, {}
        for i, method in enumerate(share.MIX):
            p, d, t, v, u = bill(r, method)
            lim = (256, 4, 256, 64, 256, 256, 256, 256)[i]
            floor = 12 if i >= 6 else 15
            require(0 <= p <= k and 0 <= 2*d <= v <= g*p and 2*d <= t <= lim*d and
                    0 <= u <= z and max(floor*d, 2*t, 2*v) <= z-u <= lim*v and
                    v <= 2047*h and u <= 4094*h and (d > 0) == (v > 0), "support counts "+method)
            if i in (1, 2, 3, 4, 6):
                require(p*lim >= k, "short partition")
            if i == 1:
                require(p == k//4, "fixed partition")
            cap[method], traffic[method] = costs(r, method)
        p, d, t, v = cc.bill(r, "cut-dp256")
        require(bill(r, "share-after")[0] == p and cap["share-after"] <= 5*d+t+v,
                "post-hoc control")
        require(cap["share-256"] <= min(cap["share-after"], cap["share-64"]) and
                cap["share-64"] <= cap["share-4"] <= z, "width bound")
        for x, y in (("share-256", "share-traffic"), ("share-sorted", "share-ordered-traffic")):
            require(cap[x] <= min(z, cap[y]) and traffic[y] <= min(3*z, traffic[x]), "objective bound")
    return refs


def archive(write=False):
    with PATH.open() as f:
        refs = index(list(csv.DictReader(f)))
    if write and any(not (cm.FIXTURES/(name+".pmm1")).is_file() for name in refs):
        for name, r in fixtures().items():
            require(all(str(v) == refs[name][k] for k, v in r.items()), "fixtures")
    return refs


def check_plan(plan, r):
    cc.check_plan(plan, r)
    for method in share.MIX:
        require(plan[method] == memory(r, method), "mixed support storage "+r["case"]+" "+method)


def check_traffic(r, ref):
    _, d, t, v, u = bill(ref, r["method"])
    check_arrays(r, ref, d, t, v, u)


def check_arrays(r, ref, d, t, v, u):
    share.c.traffic(r, r)
    use = d <= 65536 and r["phase"] == "fresh"
    require(r["work_read_B"] == (8*v if use else 0), "mixed support table traffic")
    if use:
        require(r["read_B"] >= 6*(t+u)+2*d+10*v+4*int(ref["slots"]) and
                r["write_B"] >= r["dst_write_B"]+8*d, "missing array traffic")


def merge(refs, output):
    refs = refs.copy()
    rows = []
    for line in output.splitlines():
        if line.startswith(("cut,", "share,")):
            kind, name, *values = line.split(",")
            if kind == "cut":
                require(refs[name]["suite"] == "shareedge" and "groups" not in refs[name], "prior plan")
                refs[name] = refs[name] | dict(zip(cc.FIELDS, values, strict=True))
            else:
                rows.append(refs.pop(name) | dict(zip(FIELDS, values, strict=True)))
    require(not refs, "missing mixed cases")
    index(rows)
    return sorted(rows, key=lambda r: r["case"])


def run():
    refs = fixtures()
    with tempfile.TemporaryDirectory(dir=cm.ROOT/"build", prefix="share-inputs-") as work:
        path = Path(work)/"manifest.csv"
        path.write_text(csv_text([{k: r[k] for k in share.c.BASE} for r in refs.values()]))
        result = subprocess.run(["go", "test", "-tags", "chainbench purego", "-run", "^TestShareArchive$",
                                 "-count=1", "-v", "-timeout", "30m", "./internal/blockdot"],
                                cwd=cm.ROOT, text=True, stdout=subprocess.PIPE,
                                env=dict(os.environ, FMATRIX_SHARE_MANIFEST=str(path)))
    if result.returncode:
        raise RuntimeError(result.stdout[-1200:])
    return merge(refs, result.stdout)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    rows = run()
    text = csv_text(rows)
    if args.check:
        require(PATH.read_text() == text, "mixed support plans changed")
    else:
        PATH.parent.mkdir(parents=True, exist_ok=True)
        PATH.write_text(text)
    print(len(rows), "products,", sum(4*int(r["m"]) for r in rows), "outputs per method")


if __name__ == "__main__":
    main()
