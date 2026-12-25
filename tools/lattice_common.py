"""Rebuild candidate boundary counts and require byte-identical packing on every input."""
import argparse
import csv
import os
from pathlib import Path
import subprocess
import tempfile

from armprobe import lattice as lat
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import factor_inputs
import share_common as sh

PATH = cm.RESULTS/"chain-lattice"/"controls.csv"
REFERENCE = dict(lat.PAIRS)
ARRANGEMENTS = ("original", "ordered")
MEASURES = ("width", "runs", "residues", "candidates", "full_edges", "edges")


def arrangement(method):
    old = REFERENCE.get(method, method)
    return "ordered" if "sorted" in old or "ordered" in old else "original"


def columns(m, k, data):
    # Assign each (row, value) a unique number, in order of first occurrence.
    # Groups enter each column in reverse order in the Go encoder.
    cols = [[] for _ in range(k)]
    count = 0
    for i in range(m):
        ids = {}
        for j, v in enumerate(data[i*k:(i+1)*k]):
            if v:
                g = ids.setdefault(v, count+len(ids))
                cols[j].append(g)
        count += max(1, len(ids))
    return [tuple(reversed(c)) for c in cols]


def transitions(n, step):
    return n*step-step*(step-1)//2


def geometry(cols):
    k = len(cols)
    if not k:
        return (0,)*len(MEASURES)
    limit = min(k, 256)
    events = [0]+[j for j in range(1, k) if cols[j] != cols[j-1]]+[k]
    offsets = {x % limit for x in events}
    n = sum(x % limit in offsets for x in range(1, k+1))
    h = len(offsets)
    return (k, len(events)-1, h, n, transitions(k, limit), transitions(n, h))


def index(rows):
    refs = sh.archive()
    seen = set()
    for r in rows:
        name = r["case"]
        require(name in refs and name not in seen, "unexpected case")
        seen.add(name)
        old = refs[name]
        require(all(str(old[k]) == str(r[k]) for k in lat.c.BASE), "different operands")
        for prefix in ARRANGEMENTS:
            k, runs, h, n, full, edges = (int(r[prefix+"_"+f]) for f in MEASURES)
            if prefix == "original":
                require(k == int(r["k"]), "input width")
            else:
                require(k == sh.cc.bill(old, "cut-inc")[2], "nonempty columns")
            if not k:
                require(runs == h == n == full == edges == 0, "empty grid")
                continue
            width = min(k, 256)
            require(1 <= runs <= n <= k and 1 <= h <= min(runs+1, width, n)
                    and n//h == k//width and (n % h == 0) == (k % width == 0)
                    and (n < k) == (h < width) and full == transitions(k, width)
                    and edges == transitions(n, h) <= full, "bad boundary count")
        refs[name] = old | r
    require(seen == refs.keys(), "missing geometry")
    return refs


def archive():
    with PATH.open() as f:
        return index(list(csv.DictReader(f)))


def build():
    rows = []
    for name, old in sorted(sh.archive(True).items()):
        frame = (cm.FIXTURES/(name+".pmm1")).read_bytes()
        factor_inputs.check(frame, old)
        m, k = int(old["m"]), int(old["k"])
        cols = columns(m, k, frame[64:64+m*k])
        r = {k: old[k] for k in lat.c.BASE}
        for prefix, seq in zip(ARRANGEMENTS, (cols, sorted(c for c in cols if c)), strict=True):
            r.update({prefix+"_"+f: v for f, v in zip(MEASURES, geometry(seq), strict=True)})
        rows.append(r)
    index(rows)
    with tempfile.TemporaryDirectory(dir=cm.ROOT/"build", prefix="lattice-inputs-") as work:
        path = Path(work)/"cases.csv"
        path.write_text(csv_text(rows))
        subprocess.run(["go", "test", "-tags", "chainbench purego", "-run", "^TestLatticeArchive$",
                        "-count=1", "-timeout", "30m", "./internal/blockdot"], check=True, cwd=cm.ROOT,
                       env=dict(os.environ, FMATRIX_LATTICE_MANIFEST=str(path)))
    return csv_text(rows)


def check_plan(plan, ref):
    for new, old in lat.PAIRS:
        bill = sh.cc.memory if old.startswith("cut-") else sh.memory
        require(plan[new] == plan[old] == bill(ref, old), "different packing "+old)


def check_traffic(r, ref):
    method = REFERENCE.get(r["method"], r["method"])
    audit = sh.cc.check_traffic if method.startswith("cut-") else sh.check_traffic
    audit(r | dict(method=method), ref)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    text = build()
    if args.check:
        require(text == PATH.read_text(), "different endpoint counts")
    else:
        PATH.parent.mkdir(parents=True, exist_ok=True)
        PATH.write_text(text)


if __name__ == "__main__":
    main()
