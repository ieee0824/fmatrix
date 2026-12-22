"""Audit adaptive interval products and fixed-memory or fixed-error controls."""
import argparse
import math
from pathlib import Path
import random
import re

import paired_windows


METHODS = ("std32,std512,best32,best512,fixed32,fixed512,peak32,peak512,fit32,fit512,"
           "peak,fit,explicit,half,double,match32,match512,tight32,tight512,blas")
REFS = {
    "match32": ("std32", "fixed32", "peak32", "best32", "blas"),
    "match512": ("std512", "fixed512", "peak512", "best512", "blas"),
    "tight32": ("best32", "fit32", "std32", "blas"),
    "tight512": ("best512", "fit512", "std512", "blas"),
    "fit": ("best512", "std512", "fixed512", "fit512", "peak", "explicit", "blas"),
    "peak": ("peak512", "std512", "fixed512", "blas"),
    "half": ("fit", "fixed512", "std512", "best512", "blas"),
    "double": ("fit", "fixed512", "std512", "best512", "blas"),
    "peak32": ("fixed32", "std32", "blas"),
    "peak512": ("fixed512", "std512", "blas"),
    "fit32": ("peak32", "best32", "blas"),
    "fit512": ("peak512", "best512", "blas"),
    "fixed32": ("std32", "blas"),
    "fixed512": ("std512", "blas"),
    "best32": ("std32", "blas"),
    "best512": ("std512", "blas"),
    "std32": ("blas",),
    "std512": ("blas",),
    "explicit": ("std512", "blas"),
}
QUALITY = ("plan", "budget", "segments", "shortest", "longest", "widths", "relative_w",
           "relative_y", "population_rms", "zero_fraction")
ALIASES = {"fixed32": "peak32", "fixed512": "peak512", "std32": "peak32",
           "std512": "peak512", "best32": "fit32", "best512": "fit512", "explicit": "fit"}


def schedule(study):
    cases = [(label, 1280) for label in ("q0", "q11", "q23", "head")]
    cases += [(label, k) for label in ("down0", "down11", "down23") for k in (4096, 4480)]
    cases.append(("mnist", 784))
    if study not in ("allocation","allocation-repeat"):
        raise ValueError("unknown study")
    seed = 20270110 if study == "allocation" else 20270111
    shuffle = 20272110 if study == "allocation" else 20274111
    for w in range(4):
        copy = list(cases)
        random.Random(shuffle+w).shuffle(copy)
        for pos, (label, k) in enumerate(copy):
            m = 1024 if label == "mnist" else 384
            yield dict(window=w, position=pos, case=f"{label}-{m}x{k}@4",
                       spec=f"{label}:{k}", seed=seed, order=shuffle+(w+1)*100+pos,
                       methods=METHODS)


def storage(r, m, k):
    name = r["method"]
    n = int(r["segments"])
    kernel, _, cutoff = name.partition("-low")
    plan = ALIASES.get(kernel, kernel)
    if cutoff and (int(cutoff) % 16 or not 0<=int(cutoff)<=131072):
        raise ValueError("invalid crossover")
    if r["plan"] != plan or kernel not in METHODS.split(","):
        raise ValueError("unexpected cut")
    frequencies = list(map(int, r["widths"].removeprefix("[").removesuffix("]").split()))
    if len(frequencies) != 16 or sum(frequencies) != n or min(frequencies) < 0:
        raise ValueError("invalid width histogram")
    if name == "blas":
        if n or any(float(r[k]) for k in QUALITY[1:5]+QUALITY[6:9]):
            raise ValueError("quantized BLAS input")
        return 4*m*k, 4*k
    strips = m//8
    a = strips*((k+511)//512)
    b = strips*((k+31)//32)
    budget = b if plan.endswith("32") else {"double": 2*a, "half": max(strips, a//2)}.get(plan, a)
    if not (strips <= n <= budget and int(r["budget"]) == budget):
        raise ValueError("budget mismatch")
    if not (16 <= int(r["shortest"]) <= int(r["longest"]) <= k):
        raise ValueError("invalid effective widths")
    if sum((16 << i)*q for i, q in enumerate(frequencies)) < k*strips:
        raise ValueError("not enough intervals")
    g = {"peak32": 1, "peak512": 5, "fit32": 1, "fit512": 5}.get(plan)
    if g is not None and frequencies[g] != budget:
        raise ValueError("uniform cut not uniform")
    return m*k//2 + n*(33 if name == "explicit" else 32), k


def check(key, blocks):
    spec = re.fullmatch(r"[a-z0-9]+-(\d+)x(\d+)@(\d+)", key[0])
    m, k, count = map(int, spec.groups())
    first = blocks[0, 0]
    states = {}
    for batch in blocks.values():
        for name, r in batch.items():
            if int(r["rights"]) != count or int(r["reps"]) != count*int(r["cycles"]):
                raise ValueError("incomplete input cycle")
            if int(r["macs"]) != m*k or int(r["scratch_bytes"]) != 0:
                raise ValueError("unexpected work")
            if any(r[f] != first[name][f] for f in QUALITY+("dot_available", "max_abs", "max_scaled")):
                raise ValueError("cut changed")
            if r["dot_available"] != first["fit"]["dot_available"]:
                raise ValueError("changed CPU features")
            if not all(0 <= float(r[f]) < math.inf for f in QUALITY[6:]+("max_abs", "max_scaled")):
                raise ValueError("invalid quality metric")
            if float(r["zero_fraction"]) > 1:
                raise ValueError("invalid sparsity")
            nu = (2*k+2)/(1 << 24)
            if name == "blas":
                if float(r["max_scaled"]) > nu/(1-nu):
                    raise ValueError("dense product outside bound")
            elif float(r["max_abs"]) or float(r["max_scaled"]):
                raise ValueError("product disagrees with integer reference")
            layout = tuple(r[f] for f in QUALITY)
            if states.setdefault(r["plan"], layout) != layout:
                raise ValueError("implementations disagree on one plan")
            a, b = storage(r, m, k)
            fields = ("left_bytes", "right_bytes", "input_bytes", "retained_bytes")
            if tuple(int(r[f]) for f in fields) != (a, b, a+b, a+count*b):
                raise ValueError("storage mismatch")
    for plan, ref in (("match32", "peak32"), ("match512", "peak512"),
                      ("tight32", "fit32"), ("tight512", "fit512"),
                      ("fit", "fit512"), ("peak", "peak512"),
                      ("fit32", "peak32"), ("fit512", "peak512")):
        if plan not in first or ref not in first:
            continue
        a, b = first[plan], first[ref]
        if int(a["left_bytes"]) > int(b["left_bytes"]) or float(a["relative_w"]) > 1.000000000001*float(b["relative_w"]):
            raise ValueError("fixed candidate should dominate this selection")
    for plan, ref in (("fit", "peak"), ("double", "fit"), ("fit", "half")):
        if plan in first and ref in first and float(first[plan]["relative_w"]) > 1.000000000001*float(first[ref]["relative_w"]):
            raise ValueError("monotonicity")
    return m*k


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--study", default="allocation")
    ap.add_argument("--run", type=Path)
    args = ap.parse_args()
    if args.run:
        paired_windows.run(args.directory, args.run, schedule(args.study),
                           lambda j: ["-cases", j["spec"]], rights=4)
    paired_windows.summaries(args.directory, args.study, schedule, check, REFS, QUALITY)
