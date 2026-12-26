"""ARM1176 comparison of direct binary loads and packed pair accumulators."""
import argparse
from array import array
import csv
import gzip
import json
from pathlib import Path
from statistics import median
import struct

from armprobe import probe
from armprobe.product_cases import Problem, frame
from armprobe.report import require
import row_categories as source
import row_public as public
import row_order as bench

ROOT = public.ROOT/"armv6"
NAMES = ("ones-or-csr", "direct8", "panel-longest", "panel-byte", "panel-four", "selected")


def limits():
    for m, k, d in ((32, 16, 0), (32, 16, 1), (33, 16, 2), (63, 17, 3), (64, 16, 4),
                    (96, 31, 5), (32, 256, 255), (32, 256, 256), (32, 257, 257)):
        name = f"degree-{m}-{k}-{d}"
        a = array("b", [0])*(m*k)
        for i in range(m):
            for j in range(d):
                a[k*i+(i+j) % k] = 1
        b = array("b", [-128, 127, 0, 0])*k
        for j in range(k):
            b[4*j+2] = (71*j+11) % 256-128
            b[4*j+3] = (3*j+15) % 256-128
        yield Problem(name, m, k, 4, a, b)
    m, k = 32, 893
    a = array("b", [0])*(m*k)
    for i in range(m):
        j = 7
        for v in range(30):
            for x in range(8):
                a[i*k+j+8*(i % 2)+x] = 1
            j += 16
            if v == 29:
                break
            if i//2 == v % 16:
                for x in range(7):
                    a[i*k+j+7*(1-i % 2)+x] = 1
            j += 14
        require(j == k, "bad sharp example")
    yield Problem("sharp-32", m, k, 4, a, array("b", [(i*47) % 256-128 for i in range(k*4)]))


def payload():
    with gzip.open(public.ROOT/"orders.jsonl.gz", "rt") as f:
        orders = {r["Name"]: r for r in map(json.loads, f)}
    with (public.ROOT/"qemu.csv").open() as f:
        selected = {r["case"]: r for r in csv.DictReader(f) if r["method"] == "selected" and r["phase"] == "full"}
    problems = []
    for ds in source.DATA:
        for info, p, buf in source.matrices(ds):
            require(info["inputs"] == orders[p.case]["Inputs"], "different UCI input")
            problems.append((p, buf, orders.pop(p.case)["Plans"][-1]))
    require(not orders and len(problems) == 24, "incomplete original orders")
    problems.extend((p, frame(p)[0], None) for p in limits())
    jobs = []
    for p, data, schedule in problems:
        labels = dict(suite="categorical" if schedule else "limit", case=p.case, m=p.m, k=p.k)
        nnz = sum(p.a)
        sizes = {"ones-or-csr": (2*nnz+4*p.m, 0)}
        if p.k <= 256:
            sizes["direct8"] = (nnz, 0)
        for key in NAMES[2:5]:
            g, s = public.panels(p, key == "panel-longest")
            cost = 32 if key == "panel-byte" else 16
            sizes[key] = (2*g+cost*((p.m+31)//32)*s, 64*g)
        if p.case == "sharp-32":
            require(sum(sizes["panel-longest"]) == 18136 and sum(sizes["panel-four"]) == 11048,
                    "changed sharp example")
        if schedule:
            data.extend(struct.pack(f"<{p.m}I", *schedule["Steps"]))
            data.extend(bytes(-len(data) % 32))
            row = selected[p.case]
            sizes["selected"] = (int(row["bytes"]), int(row["work_B"]))
        struct.pack_into("<6I", data, 0, len(data), p.m, p.k, 4, schedule["Reads"] if schedule else 0,
                         int("direct8" in sizes))
        jobs.append((labels, data, sizes))
    return jobs


def evaluate(out, markers, jobs, reverse, names=NAMES):
    body = bytearray(32)
    for _, buf, _ in jobs:
        body.extend(buf)
    require(len(body) <= 96 << 20, "too many test inputs")
    struct.pack_into("<4I", body, 0, 0x31584449, len(body), len(jobs), reverse)
    path = out/"panels.bin"
    path.write_bytes(body)
    direction = -1 if reverse else 1
    measured = {}

    def receive(words):
        for p, _, sizes in jobs[::direction]:
            for method in list(sizes)[::direction]:
                name = p["case"]
                idx, left, work = words(3)
                require(idx == names.index(method) and (left, work) == sizes[method],
                        f"{name}: {method} got {idx}/{left}/{work}, expected {sizes[method]}")
                bad, = words(1)
                if bad:
                    raise ValueError(f"{name}: {method} output {bad-1} got/want {words(2)}")
                measured[name, method] = dict(p, method=method, left_B=left, work_B=work, total_B=left+work)
    label = "reverse" if reverse else "forward"
    stats = probe.boot(out, markers, label, path, receive, shift=1 if reverse else 3, detail=True)
    for r, counts in zip(measured.values(), stats[3:], strict=True):
        require(counts["dst_read_B"] == 0 and counts["dst_write_B"] == r["m"]*16, "output stores")
        r.update(counts)
    print(label, len(measured), "verified products,", sum(4*r["m"] for r in measured.values()), "outputs")
    return measured


def summary(data):
    public = {k: v for k, v in data.items() if v["suite"] == "categorical"}
    names = sorted({k[0] for k in public})
    require(len(names) == 24 and len(public) == 24*len(NAMES), "nonpublic ARM cases")
    for method in ("selected", "panel-four", "direct8"):
        for ref in NAMES:
            if method == ref:
                continue
            r = dict(method=method, baseline=ref, cases=len(names))
            for k in ("insns", "read_B", "left_B", "total_B"):
                values = [int(public[name, ref][k])/int(public[name, method][k]) for name in names]
                r[k+"_ratio"] = f"{median(values):.6f}"
                r[k+"_less"] = sum(x > 1 for x in values)
                r[k+"_same"] = values.count(1)
            yield r


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", type=Path, default=ROOT)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--offline", action="store_true")
    args = parser.parse_args()
    if args.offline:
        with (args.dir/"qemu.csv").open() as f:
            data = {(r["case"], r["method"]): r for r in csv.DictReader(f)}
        require(len(data) == 192, "different input roster")
    else:
        jobs = payload()
        out, markers = probe.build(index=True)
        data = evaluate(out, markers, jobs, False)
        require(data == evaluate(out, markers, jobs, True), "order-dependent counters")
        bench.output(args.dir/"qemu.csv", data.values(), args.check)
    bench.output(args.dir/"comparison.csv", summary(data), args.check or args.offline)


if __name__ == "__main__":
    main()
