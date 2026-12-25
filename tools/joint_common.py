"""Rebuild mixed plans, including an independent unpruned prefix optimum."""
import argparse
from collections import Counter
import csv
import os
from pathlib import Path
import subprocess
import tempfile

from armprobe import joint
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import factor_inputs
import raw_common as rc

PATH = cm.RESULTS/"chain-joint"/"controls.csv"
TRIALS = ("joint-exact", "joint-mode", "joint-rest")
FIELDS = ("windows_B mode_B rest_B exact_B values tested active mixed triple folded "
          "common_terms explicit spans quads peak_nnz").split()


def controls(native=False):
    return joint.NAMES[:12]+(rc.EXTRA if native else ())


def comparisons(native=False):
    pairs = [(a, b) for a in TRIALS for b in controls(native)]
    pairs += [("joint-exact", ref) for ref in
              ("joint-mode", "joint-rest", "joint-windows", "joint-go")]
    pairs += [("joint-windows", "flex-run"), ("joint-rest", "joint-mode")]
    return pairs


def fixtures(write=True):
    refs = rc.archive(write)
    extra = [s for s in joint.SUITES if s not in rc.raw.SUITES]
    for r in rc.fixtures(write, joint.series, extra):
        require(r["case"] not in refs, "duplicate mixed case")
        refs[r["case"]] = r
    for name, r in refs.items():
        factor_inputs.check((cm.FIXTURES/(name+".pmm1")).read_bytes(), r)
    return refs


def index(rows):
    refs = {r["case"]: r for r in rows}
    require(len(rows) == len(refs) and Counter(r["suite"] for r in rows) == joint.SUITES,
            "mixed case count")
    for name, old in rc.archive().items():
        require(name in refs and all(str(refs[name][k]) == v for k, v in old.items()),
                "changed direct input or costs")
    for r in refs.values():
        q = {k: int(v) for k, v in r.items() if k not in ("suite", "case", "inputs", "answer")}
        h = q["m"]*((q["k"]+65535)//65536)
        require(0 <= q["triple"] <= q["mixed"] <= q["active"] <= h and
                0 <= q["folded"] <= q["active"] <= q["values"] <= 255*q["active"] and
                0 <= q["tested"] <= q["values"] and 0 <= q["peak_nnz"] <= min(65536, q["k"]),
                "mixed statistics")
        require(q["windows_B"] == q["run_B"] and
                4*h <= q["exact_B"] <= q["mode_B"] <= q["bound_B"] and
                q["exact_B"] <= q["rest_B"] <= q["run_B"], "mixed bound")
        require(q["exact_B"] == 4*(h+q["spans"]+q["quads"])+2*q["common_terms"]+3*q["explicit"]
                and q["quads"] >= q["spans"] >= q["mixed"] and
                q["common_terms"]+q["explicit"] <= q["nnz"] <=
                q["common_terms"]+q["explicit"]+4*q["quads"], "mixed streams")
    return refs


def archive(write=False):
    with PATH.open() as f:
        refs = index(list(csv.DictReader(f)))
    if write and any(not (cm.FIXTURES/(name+".pmm1")).is_file() for name in refs):
        regenerated = fixtures()
        for name, r in regenerated.items():
            require(all(str(v) == refs[name][k] for k, v in r.items()), "mixed fixtures")
    return refs


def run():
    refs = fixtures()
    with tempfile.TemporaryDirectory(dir=cm.ROOT/"build", prefix="joint-inputs-") as work:
        path = Path(work)/"manifest.csv"
        path.write_text(csv_text(list(refs.values())))
        result = subprocess.run(["go", "test", "-tags", "chainbench purego", "-run",
                                 "^TestJointArchive$", "-count=1", "-v", "./internal/blockdot"],
                                cwd=cm.ROOT, text=True, stdout=subprocess.PIPE,
                                env=dict(os.environ, FMATRIX_JOINT_MANIFEST=str(path)))
    if result.returncode:
        raise RuntimeError(result.stdout[-1200:])
    rows = []
    for line in result.stdout.splitlines():
        if line.startswith("joint,"):
            _, name, *fields = line.split(",")
            rows.append(refs.pop(name) | dict(zip(FIELDS, fields, strict=True)))
    require(not refs, "missing go products")
    index(rows)
    return sorted(rows, key=lambda r: r["case"])


def check_plan(plan, r):
    rc.check_plan(plan, r, mixed=True)
    for method, key in (("joint-windows", "windows_B"), ("joint-mode", "mode_B"),
                        ("joint-rest", "rest_B"), ("joint-exact", "exact_B"), ("joint-go", "exact_B")):
        require(plan[method] == (int(r[key]), 0), "mixed layout "+method)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    rows = run()
    text = csv_text(rows)
    if args.check:
        require(PATH.read_text() == text, "mixed evidence changed")
    else:
        PATH.parent.mkdir(parents=True, exist_ok=True)
        PATH.write_text(text)
    print(len(rows), "products,", sum(4*int(r["m"]) for r in rows), "outputs per method")


if __name__ == "__main__":
    main()
