"""Exercise one-way row assignments on multiscale circular intervals."""
import argparse
from array import array
import hashlib
import json
from pathlib import Path
from random import Random
from statistics import median
import struct
import subprocess

from armprobe import probe, rightmost
from armprobe.factor_oracle import classify
from armprobe.product_cases import Problem, frame
from armprobe.report import require
import row_order as bench
from scan_oracle import partition


REPORT = bench.REPORT/"levels"
SIZES = (64, 256, 1024)


def layouts(n):
    levels = [2**i for i in range(1, min(256, n//2).bit_length())]
    by_size = [(d, j) for d in levels for j in range(0, n, d//2)]
    shuffled = by_size[:]
    Random(1226+n).shuffle(shuffled)
    chains = sorted(by_size, key=lambda x: (x[1], x[0]))
    for layout, order in (("layers", by_size), ("shuffle", shuffled), ("chains", chains)):
        rows = [sorted((j+i) % n for i in range(d)) for d, j in order]
        yield layout, levels, order, rows


def plan(tool, n, layout, levels, rows):
    """Only incidence is visible to the Go optimizer. Check all four optima."""
    name = f"n{n}-{layout}"
    request = json.dumps(dict(Name=name, Rows=rows))
    result = json.loads(subprocess.run([tool], input=request, stdout=subprocess.PIPE,
                                       text=True, check=True).stdout)
    m = len(rows)
    sets = list(map(set, rows))
    # Each larger interval of length t contains 2*t/d-1 shorter intervals
    # of length d. Any partial intersection is at most half of d.
    edges = sum(2*n//t*(2*t//d-1) for t in levels for d in levels if d < t)
    raw, opt = 2*n*len(levels), n*(len(levels)+1)
    require(result["Name"] == name and result["Edges"] == edges > 0 and
            sum(map(len, rows)) == raw, name+": graph")
    a = result["Assignment"]
    fixed, fc = bench.visits(sets, result["Fixed"])
    free, ac = bench.visits(sets, a["Plan"])
    require(a["Bidirectional"] == a["Cycles"] == 0 and a["Arcs"] == m-n and
            a["Reads"] == opt and a["Relaxed"] == opt-n, name+": assignment")
    require(ac == (opt, n, 4*m+2*opt, 15*m+9*(opt-n)), name+": tight bound")
    require(fc[0] == bench.optimum(sets, False, -1), name+": fixed references")
    span = partition(sets, True)
    checks = dict(fixed=fc, free=ac, span=(span["reads"], span["spans"], span["B"]),
                  gather=(raw, m, 2*raw+4*m))
    for key in ("Natural", "Tuned"):
        _, c = bench.visits(sets, result[key]["Plan"])
        require(result[key]["End"] == c[3] >= ac[3], name+": ARM price")
        checks[key.lower()] = c
    require(checks["tuned"][3] == ac[3], name+": lost optimum on retuning")
    if layout == "chains":
        require(fc[0] == opt and checks["natural"] == ac, name+": analytic order")
    plans = struct.pack(f"<{2*m}I", *fixed, *free)
    info = dict(suite="levels", layout=layout, m=m, classes=n, levels=len(levels),
                refs=raw, candidates=result["Candidates"], probes=result["Probes"],
                edges=edges, selected=a["Arcs"], starts=n, min_R=opt, min_L=opt-n,
                min_J=3*opt-n, min_loop=ac[3], min_ref_B=ac[2],
                fixed_R=fc[0], natural_loop=checks["natural"][3],
                plan_hash=hashlib.sha256(plans).hexdigest())
    return info, plans, checks


def operands(n, copies, case, order, rows):
    """Make a signed A whose nonzero pairs in each class have identical users."""
    m, k = len(rows), 2*copies*n
    a = array("b", [0])*(m*k)
    for i, row in enumerate(rows):
        target = memoryview(a)[i*k:(i+1)*k]
        for j in row:
            for u in range(copies*j, copies*(j+1)):
                rightmost.write(target, u)
    b = array("b", Random(3325+k).randbytes(4*k))
    data, inputs, answer = frame(Problem(case, m, k, 4, a, b))
    # Reconstruct P from raw unsigned coefficient bytes, independently of
    # the intended interval layout and of the guest's factorization.
    groups = classify(data[32:32+m*k], m, k)
    got = [[] for _ in rows]
    for j, (users, pairs) in enumerate(groups.items()):
        require([u for u, _ in pairs] == list(range(copies*j, copies*(j+1))), case+": pairs")
        for i in users:
            got[i].append(j)
    require(len(groups) == n and got == rows, case+": row supports")
    # All operands and outputs of these cases are multiples of 32 bytes.
    values = memoryview(data)[-16*m:]
    digest = hashlib.sha256()
    for i in sorted(range(m), key=order.__getitem__):
        digest.update(values[16*i:16*(i+1)])
    del values
    return data, dict(k=k, pairs_per_class=copies, nnz=len(a)-a.count(0), inputs=inputs,
                      answer=answer, layer_answer=digest.hexdigest())


def prepare():
    bench.BUILD.mkdir(exist_ok=True)
    tool = bench.BUILD/"rowlevels"
    subprocess.run(["go", "build", "-o", tool, "./cmd/rowlevels"], cwd=probe.ROOT, check=True)
    for n in SIZES:
        hashes = {}
        for layout, levels, order, rows in layouts(n):
            info, plans, checks = plan(tool, n, layout, levels, rows)
            for copies in (1, 4):
                case = f"n{n}-{layout}-p{copies}"
                data, meta = operands(n, copies, case, order, rows)
                require(hashes.setdefault(copies, meta["layer_answer"]) == meta["layer_answer"],
                        case+": permutation changed outputs")
                data.extend(plans)
                data.extend(bytes(-len(data) % 32))
                struct.pack_into("<7I", data, 0, len(data)//4, len(rows), meta["k"],
                                 info["fixed_R"], info["min_R"], n, info["refs"])
                yield dict(case=case, **info, **meta), data, checks


def measure(jobs):
    out, markers = probe.build()
    forward = bench.run(out, markers, jobs, False)
    reverse = bench.run(out, markers, jobs, True)
    require(forward == reverse, "order dependence in QEMU")
    for info, _, _ in jobs:
        name = info["case"]
        r = forward[name, "free", "restore"]
        require(r["insns"] == info["min_loop"]+72, name+": unexpected wrapper")
        for method in ("fixed", "natural", "tuned"):
            delta = forward[name, method, "restore"]["insns"]-r["insns"]
            require(delta == forward[name, method, "full"]["insns"] -
                    forward[name, "free", "full"]["insns"], name+": different common work")
    for row in forward.values():
        method = "assignment" if row["method"] == "free" else row["method"]
        yield dict(row, method=method, total_B=row["bytes"]+row["work_B"])


def comparisons(measured, plans):
    """Pair each baseline with the same operand and phase before aggregating."""
    table = {(v["case"], v["method"], v["phase"]): v for v in measured}
    require(len(table) == len(plans)*16, "missing products")
    groups = {
        "all": plans,
        "layers-shuffle": [p for p in plans if p["layout"] != "chains"],
        "chains": [p for p in plans if p["layout"] == "chains"],
        "p1": [p for p in plans if p["pairs_per_class"] == 1],
        "p4": [p for p in plans if p["pairs_per_class"] == 4],
    }
    for group, selected in groups.items():
        for method in bench.NAMES:
            if method == "free":
                continue
            result = dict(group=group, baseline=method, cases=len(selected))
            for phase, field, key in (("restore", "insns", "restore"), ("full", "insns", "full"),
                                      ("full", "bytes", "left"), ("full", "total_B", "total")):
                if phase == "restore" and method in ("csr", "right-paired-8"):
                    result.update(restore_ratio="", restore_less="", restore_same="")
                    continue
                ratios = [table[p["case"], method, phase][field] /
                          table[p["case"], "assignment", phase][field] for p in selected]
                result[key+"_ratio"] = f"{median(ratios):.6f}"
                result[key+"_less"] = sum(x > 1 for x in ratios)
                result[key+"_same"] = ratios.count(1)
            yield result


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--plans-only", action="store_true")
    p.add_argument("--check", action="store_true")
    p.add_argument("--dir", type=Path, default=REPORT)
    args = p.parse_args()
    jobs = list(prepare())
    require(len(jobs) == 18, "incomplete study")
    print(len(jobs), "inputs verified,", 32+sum(len(x[1]) for x in jobs), "guest input bytes",
          flush=True)
    plans = [x[0] for x in jobs]
    bench.output(args.dir/"plans.csv", plans, args.check)
    if not args.plans_only:
        measured = list(measure(jobs))
        bench.output(args.dir/"qemu.csv", measured, args.check)
        bench.output(args.dir/"comparison.csv", comparisons(measured, plans), args.check)


if __name__ == "__main__":
    main()
