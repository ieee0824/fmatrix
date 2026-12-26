"""Frozen orders, independent panel sizes and native inputs for the UCI comparison."""
import argparse
import csv
import gzip
import json
import struct

from armprobe import probe
from armprobe.report import require
import factor_inputs
import row_categories as source
import row_categorical as study
import row_order

ROOT = study.REPORT
FIXTURES = probe.ROOT/"build"/"row-public-inputs"
SHARED = ("span", "natural", "tuned", "selected")
NAMES = (("dense", "csr", "ones-or-csr", "right-paired-8", "csr3", "direct8",
          "panel-longest", "panel-byte", "panel-four")+SHARED+tuple("restore-"+x for x in SHARED))
PAIRS = ([("selected", r) for r in ("span", "natural", "tuned", "csr", "csr3", "dense",
                                    "right-paired-8", "ones-or-csr", "direct8")]
         +[("restore-selected", "restore-"+r) for r in SHARED[:-1]]
         +[("panel-four", r) for r in ("panel-longest", "panel-byte", "selected", "span",
                                        "ones-or-csr", "direct8", "csr", "csr3", "dense", "right-paired-8")]
         +[("direct8", "ones-or-csr"), ("panel-byte", "direct8")])


def panels(p, longest=False):
    # Independent suffix-interval calculation. Keep one integer per row
    # and count the occupied bits in any candidate interval directly.
    masks = [int("".join(str(x) for x in p.a[i*p.k:(i+1)*p.k][::-1]), 2) for i in range(p.m)]
    unit = 16*((p.m+31)//32)

    def interval(i, j):
        mask = ((1 << j)-1)^((1 << i)-1)
        counts = [(v & mask).bit_count() for v in masks]
        high = max(counts)
        if j-i == 16 and min(counts) != high:
            return None
        return high

    if longest:
        groups = slots = i = 0
        while i < p.k:
            j = min(p.k, i+16)
            if interval(i, j) is None:
                j -= 1
            slots += interval(i, j)
            groups += 1
            i = j
        return groups, slots
    # A relation among the complete left+work size, count and total slots
    # fixes all three once cost and panel count are known.
    best = [(0, 0, 0)]
    for j in range(1, p.k+1):
        candidates = []
        for i in range(max(0, j-16), j):
            n = interval(i, j)
            if n is not None:
                cost, g, s = best[i]
                candidates.append((cost+66+unit*n, g+1, s+n))
        best.append(min(candidates))
    return best[-1][1:]


def freeze(check):
    jobs, saved = study.prepare()
    row_order.output(ROOT/"plans.csv", (v[0] for v in jobs), True)
    lines = []
    for p, _, plans in saved:
        records = [dict(Steps=steps, Reads=s[0], Starts=s[1], Bytes=s[2], Cost=s[3]) for steps, s in plans]
        lines.append(json.dumps(dict(Name=p["case"], Inputs=p["inputs"], Plans=records),
                                separators=(",", ":"))+"\n")
    path = ROOT/"orders.jsonl.gz"
    text = "".join(lines).encode()
    if check:
        require(gzip.decompress(path.read_bytes()) == text, "changed public row orders")
    else:
        path.write_bytes(gzip.compress(text, mtime=0))

    sizes = []
    for ds in source.DATA:
        for info, p, _ in source.matrices(ds):
            a, b = panels(p)
            x, y = panels(p, True)
            unit = 16*((p.m+31)//32)
            require(a >= x and 66*a+unit*b <= 66*x+unit*y, "incorrect panel costs")
            sizes.append(dict(case=p.case, m=p.m, k=p.k, features=info["features"],
                              groups=a, slots=b, long_groups=x, long_slots=y,
                              bytes=66*a+unit*b, long_bytes=66*x+unit*y, byte_bytes=66*a+2*unit*b))
    row_order.output(ROOT/"panels.csv", sizes, check)


def archive(write=False):
    with (ROOT/"plans.csv").open() as f:
        refs = {x["case"]: dict(x, n=4, suite=x["dataset"]) for x in csv.DictReader(f)}
    require(len(refs) == 24, "missing public inputs")
    if not write:
        return refs
    FIXTURES.mkdir(exist_ok=True, parents=True)
    with gzip.open(ROOT/"orders.jsonl.gz", "rt") as f:
        orders = {r["Name"]: r for r in map(json.loads, f)}
    require(orders.keys() == refs.keys(), "different public cases")
    for ds in source.DATA:
        for info, _, buf in source.matrices(ds):
            name = info["case"]
            r, plan, m = refs[name], orders.pop(name), info["m"]
            require(r["inputs"] == info["inputs"] == plan["Inputs"] and r["answer"] == info["answer"]
                    and len(plan["Plans"]) == 3, name+": changed fixture")
            for schedule in plan["Plans"]:
                steps = schedule["Steps"]
                require(len(steps) == m and sorted(x & 65535 for x in steps) == list(range(m))
                        and steps[0] >= 65536 and all(0 <= v < 131072 for v in steps), name+": visits")
            raw = bytearray(32)+buf
            struct.pack_into("<3I", raw, 0, 0x314d4d50, len(raw), 1)
            factor_inputs.check(raw, r)
            (FIXTURES/(name+".pmm1")).write_bytes(raw)
            (FIXTURES/(name+".json")).write_text(json.dumps(plan)+"\n")
    require(not orders, "missing native input")
    return refs


def check_plans(refs, plans):
    with (ROOT/"qemu.csv").open() as f:
        guest = {(p["case"], p["method"]): p for p in csv.DictReader(f) if p["phase"] == "full"}
    with (ROOT/"panels.csv").open() as f:
        cells = {p["case"]: p for p in csv.DictReader(f)}
    require(cells.keys() == plans.keys() == refs.keys(), "public case set")
    for name, plan in plans.items():
        r, c = refs[name], cells[name]
        m, k, z, groups = (int(r[v]) for v in ("m", "k", "nnz", "classes"))
        stride = (k+15) & ~15
        expected = {"dense": (m*stride, 4*stride), "csr": (4*z+4*m, 0), "csr3": (3*z+4*m, 0),
                    "ones-or-csr": (2*z+4*m, 0), "direct8": (z, 0),
                    "right-paired-8": (int(guest[name, "right-paired-8"]["bytes"]), 4*stride)}
        for method, prefix, factor in (("panel-longest", "long_", 16), ("panel-byte", "", 32),
                                       ("panel-four", "", 16)):
            g, s = int(c[prefix+"groups"]), int(c[prefix+"slots"])
            expected[method] = (2*g+factor*((m+31)//32)*s, 64*g)
            require(sum(expected[method]) == int(c[("byte_" if factor == 32 else prefix)+"bytes"]),
                    name+": wrong panel total")
        for method in SHARED:
            x = guest[name, method]
            expected[method] = (int(x["bytes"]), 4*stride+16*groups)
            expected["restore-"+method] = (int(x["ref_B"]), 16*groups)
        require(expected.keys() == plan.keys(), name+": methods")
        for k, v in expected.items():
            require(plan[k] == v, f"{name}: {k} expected {v} got {plan[k]}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    freeze(args.check)
    print("Frozen row orders and panel sizes:", len(archive(True)))
