"""Validate support dictionaries using a reverse sweep of explicit 256-bit masks."""
import argparse
from collections import Counter
import csv
import os
from pathlib import Path
import subprocess
import tempfile

from armprobe import cut
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import factor_inputs
import raw_common as rc
import scale_common as sg


PATH = cm.RESULTS/"chain-cut"/"controls.csv"
TRIALS = cut.CUT[5:]
BILLS = ("pieces", "sets", "terms", "refs")
FIELDS = ["mode_B", "exact_B", "groups"] + [name+"_"+f for name in cut.CUT for f in BILLS]


def controls(native=False):
    return cut.NAMES[:-len(TRIALS)]+(rc.EXTRA if native else ())


def comparisons(native=False):
    out = [(a, b) for a in TRIALS for b in controls(native)]
    out += [("cut-sorted", "cut-dp256"), ("cut-dp256", "cut-dp64")]
    out += [("cut-inc", b) for b in ("csr", "scale-pos", "scan-both", "gather-paired", "right-paired-8")]
    return out


def fixtures():
    return add_fixtures(sg.archive(True), cut.series, [s for s in cut.SUITES if s not in sg.scale.SUITES])


def add_fixtures(refs, generate, suites):
    for r in rc.fixtures(True, generate, suites):
        name = r["case"]
        require(name not in refs, "duplicate case")
        m, k, z = r["m"], r["k"], r["nnz"]
        a = (cm.FIXTURES/(name+".pmm1")).read_bytes()[64:64+m*k]
        g = sum(a[i:i+4] != bytes(4) for i in range(0, m*k, 4))
        ok = int(k <= 16384 and r["common"] == z)
        refs[name] = r | dict(eligible=ok, cells=g, pos_B=4*m+2*z if ok else r["csr_B"],
                              mask_B=4*m+2*g if ok else r["csr_B"])
    for name, ref in refs.items():
        factor_inputs.check((cm.FIXTURES/(name+".pmm1")).read_bytes(), ref)
    return refs


def bill(r, method):
    return tuple(int(r[method+"_"+f]) for f in BILLS)


def memory(r, method):
    _, d, t, v = bill(r, method)
    if d > 65536:
        return int(r["csr_B"]), 0
    return 4*int(r["groups"])+2*(d+t+v), 8*d


def index(rows):
    refs = {r["case"]: r for r in rows}
    require(len(rows) == len(refs) and Counter(r["suite"] for r in rows) == cut.SUITES, "bad case set")
    for name, parent in sg.archive().items():
        require(name in refs and all(str(refs[name][k]) == v for k, v in parent.items()),
                "prior operands or costs changed")
    validate_costs(refs)
    for kind in ("row", "two", "random"):
        a, b = (refs["width-"+kind+suffix] for suffix in ("", "-shuffle"))
        require(a["answer"] == b["answer"] and a["inputs"] != b["inputs"] and
                a["nnz"] == b["nnz"], "different permuted result")
    for name in cut.cut_sources.FILES:
        a, b = (refs[name.replace("_", "-")+label] for label in ("-binary", "-sign"))
        require(int(a["nnz"]) == int(b["nnz"]) == cut.cut_sources.FILES[name][1]
                and int(a["binary"]) == 1 and int(b["binary"]) == 0, "bad projections")
    return refs


def validate_costs(refs):
    for name, r in refs.items():
        m, k, n, z, h = (int(r[f]) for f in ("m", "k", "n", "nnz", "groups"))
        require(m > 0 and m <= h <= min(m+z, 255*m) and 0 < k <= 65536 and k % 4 == 0 and n == 4 and
                int(r["csr_B"]) == 4*(m+z) and
                4*m <= int(r["exact_B"]) <= int(r["mode_B"]) <= int(r["bound_B"]), "matrix size")
        ok = k <= 16384 and int(r["common"]) == z
        cells = int(r["cells"])
        require(int(r["eligible"]) == int(ok) and cells <= z <= 4*cells <= m*k and
                int(r["mask_B"]) == (4*m+2*cells if ok else 4*(m+z)) and
                int(r["pos_B"]) == (4*m+2*z if ok else 4*(m+z)), "fallback")
        prices = {}
        for i, method in enumerate(cut.CUT):
            p, d, t, v = bill(r, method)
            lim = (256, 4, 16, 64, 256, 64, 256, 256)[i]
            require(0 <= p <= k and 0 <= d <= v <= min(z, h*p) and d <= t <= min(lim*d, z) and
                    z <= v*lim and (d > 0) == (z > 0), "bad support counts "+method)
            if 1 <= i <= 4:
                require(p == (k+lim-1)//lim, "fixed width")
            if i in (5, 6):
                require(p*lim >= k, "insufficient coverage")
            prices[method] = v + 5*d + t
        p, d, active, _ = bill(r, "cut-inc")
        require(p == d and active <= min(z, k) and
                all(bill(r, method)[2] >= active for method in cut.CUT) and
                prices["cut-sorted"] <= prices["cut-inc"] and
                prices["cut-dp64"] <= min(prices[method] for method in cut.CUT[1:4]) and
                prices["cut-dp256"] <= min(prices["cut-dp64"], prices["cut-256"]), "partition bound")


def archive(write=False):
    with PATH.open() as f:
        refs = index(list(csv.DictReader(f)))
    if write and any(not (cm.FIXTURES/(name+".pmm1")).is_file() for name in refs):
        for name, r in fixtures().items():
            require(all(str(v) == refs[name][k] for k, v in r.items()), "fixtures")
    return refs


def check_plan(plan, r):
    sg.check_plan(plan, r)
    for method in cut.CUT:
        require(plan[method] == memory(r, method), "support storage "+r["case"]+" "+method)


def check_traffic(r, ref):
    cut.c.traffic(r, r)
    _, d, _, v = bill(ref, r["method"])
    target = 8*v if d <= 65536 and r["phase"] == "fresh" else 0
    require(r["work_read_B"] == target and
            (r["phase"] == "left" or r["write_B"] >= r["dst_write_B"]+r["work_B"]),
            "support table traffic")


def merge(refs, output):
    refs = refs.copy()
    rows = []
    for line in output.splitlines():
        if line.startswith("cut,"):
            _, name, *values = line.split(",")
            r = refs.pop(name)
            extra = dict(zip(FIELDS, values, strict=True))
            require(all(str(r[k]) == v for k, v in extra.items() if k in r), "prior costs")
            rows.append(r | extra)
    require(not refs, "missing support cases")
    index(rows)
    return sorted(rows, key=lambda r: r["case"])


def run():
    refs = fixtures()
    with tempfile.TemporaryDirectory(dir=cm.ROOT/"build", prefix="cut-inputs-") as work:
        path = Path(work)/"manifest.csv"
        path.write_text(csv_text([{k: r[k] for k in cut.c.BASE} for r in refs.values()]))
        result = subprocess.run(["go", "test", "-tags", "chainbench purego", "-run", "^TestCutArchive$",
                                 "-count=1", "-v", "-timeout", "30m", "./internal/blockdot"],
                                cwd=cm.ROOT, text=True, stdout=subprocess.PIPE,
                                env=dict(os.environ, FMATRIX_CUT_MANIFEST=str(path)))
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
        require(PATH.read_text() == text, "support plans changed")
    else:
        PATH.parent.mkdir(parents=True, exist_ok=True)
        PATH.write_text(text)
    print(len(rows), "products,", sum(4*int(r["m"]) for r in rows), "outputs per method")


if __name__ == "__main__":
    main()
