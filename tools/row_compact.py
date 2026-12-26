"""Compressed-input planning checks and the nineteen setup/reuse controls."""
import argparse
import csv
import json
import os
import struct
import subprocess
from statistics import median

from armprobe.report import require
import factor_inputs
import hidden_attributes as hidden
import row_categories
import row_groups
import row_order

ROOT = row_groups.ROOT/"compact"
FIXTURES = row_order.BUILD/"row-compact-inputs"
NAMES = ("dense", "direct8", "panel-four", "group-four", "group-byte", "compact",
         "setup-dense", "setup-direct8", "setup-compact")
PAIRS = ([("compact", x) for x in NAMES[:5]]
         +[("group-four", "panel-four"), ("group-four", "dense"), ("group-byte", "dense")]
         +[("setup-compact", "setup-direct8"), ("setup-compact", "setup-dense")])
SPREAD_NAMES = ("dense", "direct8", "compact", "spread", "overlap", "transposed", "narrow",
                "setup-dense", "setup-direct8", "setup-compact", "setup-spread", "setup-overlap")
SPREAD_PAIRS = ([("setup-spread", "setup-compact"), ("setup-overlap", "setup-spread"),
                 ("spread", "compact"), ("overlap", "spread"), ("transposed", "overlap"),
                 ("narrow", "transposed"), ("narrow", "compact"), ("narrow", "overlap")]
                +[(x, y) for x in ("compact", "spread", "overlap", "transposed", "narrow")
                  for y in ("direct8", "dense")])


def read(path):
    with path.open() as f:
        return list(csv.DictReader(f))


def fixtures(include_short):
    # The control sizes come from the frozen earlier experiments.
    for name, r in row_groups.archive(True).items():
        raw = (row_groups.FIXTURES/(name+".pmm1")).read_bytes()
        base = dict(suite=r["suite"], case=name, m=int(r["m"]), k=128, n=4, degree=16,
                    inputs=r["inputs"], answer=r["answer"], panels=int(r["panels"]), slots=int(r["slots"]),
                    group_panels=8 if int(r["apply"]) else int(r["panels"]),
                    group_slots=16 if int(r["apply"]) else int(r["slots"]), apply=int(r["apply"]))
        yield base, raw, True
    frozen = {x["case"]:x for x in read(hidden.ROOT/"color"/"cases.csv")}
    for ds in row_categories.DATA:
        for info, p, buf in hidden.inputs(ds, full_only=not include_short):
            r = frozen[p.case]
            require(all(str(v) == r[k] for k, v in info.items()), "different UCI data")
            base = dict(suite="uci" if info["full"] else "small", case=p.case, m=p.m, k=p.k, n=4, degree=ds.features,
                        inputs=r["inputs"], answer=r["answer"], panels=int(r["Panels"]), slots=int(r["Slots"]),
                        group_panels=int(r["GroupPanels"]), group_slots=int(r["GroupSlots"]), apply=int(r["Applied"]))
            raw = bytearray(32)+buf
            struct.pack_into("<3I", raw, 0, 0x314d4d50, len(raw), 1)
            yield base, raw, bool(info["full"])


def expected(r):
    m, k, d, g, s, x, y, c = (int(r[f]) for f in ("m", "k", "degree", "panels", "slots",
                                                   "group_panels", "group_slots", "apply"))
    stride = (k+15)&~15
    unit = 16*((m+31)//32)
    extra = k*c
    sizes = {"dense": (m*stride, 4*stride), "direct8": (m*d, 0),
             "panel-four": (unit*s+2*g, 64*g),
             "group-four": (unit*y+2*x+extra, 64*x+4*extra),
             "group-byte": (2*unit*y+2*x+extra, 64*x+4*extra)}
    p = int(r["Panels"])
    sizes["compact"] = ((unit*d+2*p+k*(r["Kind"] == "reordered"), 64*p)
                        if r["Kind"] != "direct" else sizes["direct8"])
    for label in ("dense", "direct8", "compact"):
        sizes["setup-"+label] = sizes[label]
    return sizes


def verify(r):
    m, k = int(r["m"]), int(r["k"])
    sample, added, tries = (int(r[x]) for x in ("Sample", "Added", "Attempts"))
    require(sample+added <= m and sample in (0, min(m, 2*k)) and added < k
            and (tries == added+1 or tries == sample == added == 0), "refinement bound")
    require(r["Kind"] in ("natural", "reordered", "direct") and
            (int(r["Panels"]) == 0) == (r["Kind"] == "direct"), "invalid representation")
    sizes = expected(r)
    require(sizes["compact"] == (int(r["LeftB"]), int(r["WorkB"]))
            and sum(sizes["compact"]) <= sum(sizes["direct8"]), "invalid compact cost")


def inspect(check, heap, spread=False):
    folder = ROOT/"spread" if spread else ROOT
    FIXTURES.mkdir(exist_ok=True, parents=True)
    subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-o", hidden.PROGRAM,
                    "./cmd/columngroups"], check=True)
    rows, memory = [], []
    args = [hidden.PROGRAM, "-positions"]+(["-heap"] if heap else [])+(["-spread"] if spread else [])
    with subprocess.Popen(args,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          env=dict(os.environ, GOMAXPROCS="1")) as proc:
        for base, raw, timed in fixtures(not heap):
            factor_inputs.check(raw, base)
            if timed:
                (FIXTURES/(base["case"]+".pmm1")).write_bytes(raw)
            proc.stdin.write(raw[32:])
            proc.stdin.flush()
            result = json.loads(proc.stdout.readline())
            for order, plan in zip(("original", "reverse"), result, strict=True):
                allocated = plan.pop("HeapB", None)
                r = dict(base, order=order, **plan)
                verify(r)
                rows.append(r)
                if allocated:
                    require(len(allocated) == 5 and min(allocated) >= r["LeftB"], "invalid heap sample")
                    memory.append(dict(case=r["case"], kept_B=r["LeftB"], median_B=median(allocated),
                                       **{f"run{i}":n for i, n in enumerate(allocated,1)}))
        proc.stdin.close()
        require(proc.wait() == 0, "compressed input verifier")
    if heap:
        ref = [r for r in read(folder/"plans.csv") if r["suite"] != "small"]
        require(len(memory) == 19 and all(all(str(v) == old[k] for k, v in r.items())
                for old, r in zip(ref, rows, strict=True)), "missing heap case or changed conversion")
        row_order.output(folder/"heap.csv", memory, False)
    else:
        row_order.output(folder/"plans.csv", rows, check)


def archive(write=False, spread=False):
    folder = ROOT/"spread" if spread else ROOT
    rows = read(folder/"plans.csv")
    if spread:
        for original, new in zip(read(ROOT/"plans.csv"), rows, strict=True):
            require(all(original[k] == new[k] for k in ("case", "inputs", "answer", "order", "Sample")),
                    "changed sampling control")
    require(len(rows) == 2*(772+15), "compact count")
    refs = {}
    for direct, other in zip(rows[::2], rows[1::2], strict=True):
        for r in (direct, other):
            verify(r)
        require(direct["case"] == other["case"] and direct["order"] == "original"
                and other["order"] == "reverse" and direct["inputs"] == other["inputs"], "direction")
        if direct["suite"] != "small":
            refs[direct["case"]] = direct
    require(len(refs) == 19, "compact timed count")
    if write:
        if any(not (FIXTURES/(name+".pmm1")).exists() for name in refs):
            for base, raw, _ in fixtures(False):
                FIXTURES.mkdir(exist_ok=True, parents=True)
                (FIXTURES/(base["case"]+".pmm1")).write_bytes(raw)
        for name, r in refs.items():
            factor_inputs.check((FIXTURES/(name+".pmm1")).read_bytes(), r)
    return refs


def check_plans(refs, plans, spread=False):
    require(refs.keys() == plans.keys(), "compact inputs")
    original = archive() if spread else None
    for name, plan in plans.items():
        want = expected(refs[name])
        if spread:
            old = expected(original[name])
            want = {key:old[key] if key in old else want["compact"] for key in SPREAD_NAMES}
        require(plan == want, f"{name}: expected {want} got {plan}")


def verify_heap(spread):
    folder = ROOT/"spread" if spread else ROOT
    refs = archive(spread=spread)
    rows = read(folder/"heap.csv")
    require(len(rows) == 19 and {r["case"] for r in rows} == refs.keys(), "heap input set")
    for r in rows:
        values = [int(r[f"run{i}"]) for i in range(1,6)]
        require(r["kept_B"] == refs[r["case"]]["LeftB"] and min(values) >= int(r["kept_B"])
                and int(r["median_B"]) == median(values), "heap sample")


def cap(method, r):
    if not method.startswith("setup-"):
        return 0
    m, k, d = (int(r[x]) for x in ("m", "k", "degree"))
    est = 3*m*k if method == "setup-dense" else m*d if method == "setup-direct8" else m*d+(128 << 10)
    return max(1, min(2048, (24 << 20)//est))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--check", action="store_true")
    group.add_argument("--heap", action="store_true", help="new allocation measurement")
    group.add_argument("--offline", action="store_true")
    parser.add_argument("--spread", action="store_true")
    args = parser.parse_args()
    if not args.offline:
        inspect(args.check, args.heap, args.spread)
    if args.offline or args.check or args.heap:
        verify_heap(args.spread)
    print("Compact plans in both row orders, timed set:", len(archive(spread=args.spread)))
