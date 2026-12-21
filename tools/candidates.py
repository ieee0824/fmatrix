"""Fixed v27 workloads. Only 'run' opens a USB port. Run in the repository root."""
import argparse
from collections import defaultdict
import csv
from pathlib import Path
import re
from statistics import median
import subprocess
import sys

from controls import at, control, records

VFP = "vector4-w32h128"
CODED = "vector4-w32h128-24"
FP = ("packed", VFP, "adaptive24", "vector4-w32-24", CODED, "panel4", "panel4-24")
PAIRS = ("pair8", "pair8-match", "pair8-2x2", "pair8-match-2x2")
IMAGES = (VFP, "affine8-slab", *PAIRS)
REF = ("random", 2111, "128", ("packed",))
CASES = {
    "before": REF,
    "diagonal": ("diagonal", 2011, "128,255x257x259,512,768",
                 ("packed", VFP, "dsp-slab", "row16", "row16-combined", "patch",
                  "patch16", "patch16-combined")),
    "noisy": ("noisy", 2017, "512",
              ("packed", VFP, CODED, "patch", "patch16", "patch16-combined")),
    "normal": ("normal", 2047, "255x257x259,512", FP),
    "random": ("random", 2053, "512", FP),
    "spread": ("spread", 2059, "512", FP),
    "mnist": ("mnist", 701, "1024x784x1024", IMAGES),
    "cross": ("mnist-cross", 701, "1024x784x1024", IMAGES),
    "tail": ("mnist-tail", 701, "512x784x512", IMAGES),
    "u8-15": ("u8-15", 2099, "256", (*IMAGES, "csr8")),
    "u8-55": ("u8-55", 2099, "256", (*IMAGES, "csr8")),
    "after": REF,
}
INPUT_FAMILIES = (("packed", VFP), ("adaptive24", "vector4-w32-24", CODED),
                  ("pair8", "pair8-2x2"), ("pair8-match", "pair8-match-2x2"))
INTEGER = {*PAIRS, "csr8", "affine8-slab", "dsp-slab"}


def paths(prefix, name):
    return [Path(f"{prefix}-{name}.{ext}") for ext in ("csv", "log")]


def command(client, name):
    kind, seed, shapes, methods = CASES[name]
    return [client, "-pmu", "-verify-log", "-kind", kind, "-seed", str(seed), "-span", "64",
            "-width", "32", "-shapes", shapes, "-only", ",".join(methods), "-rounds", "6", "bench"]


def shapes_of(spec):
    for part in spec.split(","):
        dims = tuple(map(int, part.split("x")))
        yield dims*3 if len(dims) == 1 else dims


def read_checks(log, kind, seed):
    checked = {}
    for line in log.splitlines():
        if not line.startswith("verified "):
            continue
        fields = dict(part.split("=", 1) for part in line.split()[1:])
        m, k, n = map(int, fields["shape"].split("x"))
        key = (m, k, n), fields["method"]
        if (key in checked or fields["kind"] != kind or int(fields["seed"]) != seed or
                int(fields["count"]) != m*n or not 0 <= int(fields["different"]) <= m*n or
                not re.fullmatch("[a-f0-9]{8}", fields["checksum"]) or
                not re.fullmatch("[a-f0-9]{64}", fields["sha256"])):
            raise ValueError("inconsistent verification record")
        checked[key] = fields
    return checked


def check(name, rows, log, *, cases=CASES, version=27, families=INPUT_FAMILIES):
    kind, seed, shapes, methods = cases[name]
    checked = read_checks(log, kind, seed)
    expected = list(shapes_of(shapes))
    if set(checked) != {(s, v) for s in expected for v in methods}:
        raise ValueError("missing or unexpected verified outputs")
    trials, inputs = defaultdict(dict), {}
    previous = None
    for r in rows:
        shape = tuple(int(r[k]) for k in ("m", "k", "n"))
        m, k, n = shape
        method, j, us = r["method"], int(r["round"]), int(r["device_us"])
        if (shape not in expected or method not in methods or j not in range(-1, 6)
                or r["kind"] != kind or r["version"] != str(version) or int(r["reps"]) != 1
                or not 0 <= float(r["max_error"]) <= 2e-5 or us <= 0
                or previous and at(previous) >= at(r)):
            raise ValueError(f"unexpected trial {name}, {shape}, {method}")
        previous = r
        group = trials[shape, j]
        if method in group or len(group) != int(r["order"]):
            raise ValueError("bad order")
        group[method] = r
        size, left = int(r["request_bytes"])-24, int(r["left_bytes"])
        descriptor = size, left, r["crc"], r["max_error"]
        if (not 0 < left <= size <= 0x7ffff8-24 or
                inputs.setdefault((shape, method), descriptor) != descriptor):
            raise ValueError("changed input or verification")
        if method in ("packed", VFP) and (size != 4*(m+n)*k or left != 4*m*k):
            raise ValueError("invalid dense payload")
        if j >= 0:
            cycles = int(r["cycles"])
            if (int(r["overflow"]) or r["midr"] != "410fb767" or r["cache_type"] != "1d152152"
                    or not 690 <= cycles/us <= 710 or
                    not 0 <= int(r["l1d_miss"]) <= int(r["l1d_access"])):
                raise ValueError("check PMU or clock")
    if list(trials) != [(s,j) for s in expected for j in range(-1, 6)]:
        raise ValueError("missing or reordered round")
    for s in expected:
        for j in range(-1, 6):
            group = trials[s,j]
            if set(group) != set(methods) or j > 0 and j%2 and list(group) != list(reversed(trials[s,j-1])):
                raise ValueError("missing method or order not reversed")
        for family in families:
            if len({inputs[s,v][:3] for v in family if v in methods}) > 1:
                raise ValueError("control and candidate do not consume identical input")
        for v in methods:
            if (v in INTEGER or kind == "diagonal") and int(checked[s,v]["different"]):
                raise ValueError("integer product differs from correctly rounded reference")
        if kind == "noisy" and version == 27:
            classes = [("packed", VFP, CODED), ("patch16", "patch16-combined")]
        elif set(methods) & set(PAIRS):
            classes = [INTEGER]
        else:
            classes = [methods]
        for family in classes:
            if len({(checked[s,v]["sha256"],checked[s,v]["checksum"]) for v in family if v in methods}) != 1:
                raise ValueError(f"output mismatch for {s} in {family}")
        base = VFP if VFP in methods else methods[0]
        for v in methods:
            before = [trials[s,j][base] for j in range(6)]
            times = [trials[s,j][v] for j in range(6)]
            def series(key):
                return [int(r[key]) for r in times]
            def ratios(key):
                return [int(a[key])/int(b[key]) for a,b in zip(before,times)]
            t,c = ratios("device_us"),ratios("cycles")
            if any(abs(x/y-1) > .02 for x,y in zip(t,c)):
                raise ValueError("paired clock drift")
            yield (name,*s,v,base,*inputs[s,v][:2],median(series("device_us")),
                   *(f"{x:.6f}" for x in (median(t),min(t),max(t),median(c))),
                   median(series("l1d_access")),median(series("l1d_miss")),inputs[s,v][3],
                   checked[s,v]["different"],checked[s,v]["sha256"])


def offline(client, name):
    cmd = command(client, name)
    cmd[-1] = "bench-plan"
    out = subprocess.run(cmd, capture_output=True, check=True, text=True)
    data = list(csv.DictReader(out.stdout.splitlines()))
    kind, seed, shapes, methods = CASES[name]
    expected = {(s,m) for s in shapes_of(shapes) for m in methods}
    for r in data:
        item = tuple(int(r[k]) for k in ("m","k","n")), r["method"]
        if item not in expected or r["kind"] != kind or int(r["seed"]) != seed:
            raise ValueError(f"{name} unexpected request {item}")
        expected.remove(item)
    if expected:
        raise ValueError(f"{name} missing {expected}: {out.stderr}")
    return data


def match_plan(name, rows, plan):
    keys = ("kind","m","k","n","method","reps","request_bytes","left_bytes","crc")
    want = [tuple(r[k] for k in keys) for r in plan if r["case"] == name]
    got = [tuple(r[k] for k in keys) for r in rows if r["round"] == "-1"]
    if not want or want != got:
        raise ValueError(f"{name}: recorded request differs from the pre-registered input")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("op", choices=("plan", "freeze", "run", "audit"))
    parser.add_argument("prefix")
    parser.add_argument("--client", default="build/fmctl-v27")
    parser.add_argument("--cases", nargs="+", choices=list(CASES))
    args = parser.parse_args()
    cases = args.cases or list(CASES)
    if len(cases) != len(set(cases)):
        parser.error("repeated cases")
    if args.op == "plan":
        for name in cases:
            print(name, *command(args.client, name))
        return
    if args.op == "freeze":
        data = [dict(case=name, **r) for name in cases for r in offline(args.client,name)]
        w = csv.DictWriter(sys.stdout,fieldnames=list(data[0]),lineterminator="\n")
        w.writeheader()
        w.writerows(data)
        return
    plan = records(Path("results/v27-inputs.csv"))
    if args.op == "run":
        if Path(args.prefix).parent not in (Path("build"), Path("results")):
            parser.error("use build/NAME or results/NAME")
        if any(path.exists() for name in cases for path in paths(args.prefix,name)):
            parser.error("refusing to overwrite previous results")
        for name in cases:
            if offline(args.client,name) != [{k:v for k,v in r.items() if k != "case"}
                                            for r in plan if r["case"] == name]:
                raise ValueError(f"{name}: plan differs, USB has not been opened")
    w = csv.writer(sys.stdout, lineterminator="\n")
    w.writerow(("case","m","k","n","method","base","payload_bytes","left_bytes","median_us",
                "paired_ratio","min_ratio","max_ratio","cycle_ratio","l1d_access","l1d_miss",
                "max_error","different_from_rounded_fp64","output_sha256"))
    control_rows = []
    for name in cases:
        path, log = paths(args.prefix,name)
        if args.op == "run":
            print(f"Starting {name}", file=sys.stderr, flush=True)
            with path.open("x") as out, log.open("x") as err:
                subprocess.run(command(args.client,name), check=True, stdout=out, stderr=err)
        rows = records(path)
        match_plan(name,rows,plan)
        w.writerows(check(name,rows,log.read_text()))
        sys.stdout.flush()
        if name in ("before", "after"):
            control_rows.append(control(rows))
    if len(control_rows) == 2:
        (key,x),(other,y) = control_rows
        if key != other:
            raise ValueError("reference CPU or payload changed")
        print("128 packed reference, endpoint medians", file=sys.stderr)
        for label,u,v in zip(("us","cycles","L1D misses","cycles/us"),x,y):
            print(f"{label} {u:.3f} -> {v:.3f} ({100*(v/u-1):+.4f}%)", file=sys.stderr)


if __name__ == "__main__":
    main()
