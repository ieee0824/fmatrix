"""Reproduce or audit the comparisons with explicit per-group scales."""
import argparse
import math
from pathlib import Path
import random
import re

from entropy_report import indexed
import paired_windows

METHODS = "balanced,prefix,quad,bquad,scaled,scvt,qscaled,split,bytes,bidx,bidxrows,bans4,ans8,blas"
REFS = {
    "balanced": ("scaled", "scvt", "qscaled", "prefix", "bytes", "blas", "split"),
    "bquad": ("qscaled", "scvt", "scaled", "balanced", "quad", "bytes", "blas"),
    "quad": ("prefix", "qscaled"),
    "prefix": ("scaled", "scvt", "split", "bytes", "blas"),
    "scvt": ("scaled", "qscaled", "bytes", "blas"),
    "qscaled": ("scaled", "bytes", "blas"),
    "bidx": ("bans4", "ans8", "balanced", "blas"),
    "bidxword": ("bidx", "bidxrows", "bidxlocal", "bidxshared", "balanced", "bquad"),
    "bidxlocal": ("bidx","bidxrows","bans4","balanced","bquad","blas"),
    "bidxshared": ("bidxlocal","bidx","bidxrows","bans4","balanced","bquad","blas"),
    "bidxrows": ("bidx", "bans4", "balanced", "blas"),
    "bans4": ("ans8", "balanced", "blas"),
    "bytes": ("blas",),
}
PROBLEM = ("relative_w", "relative_y", "zero_fraction", "rights", "dot_available")
LAYOUT = ("scale_bytes", "packed_work", "sum_work", "states", "index_bits",
          "exceptions", "row_order", "mismatches")


def schedule(study):
    cases = [(name, 1280) for name in ("q0", "q11", "q23", "head")]
    cases += [(name, k) for name in ("down0", "down11", "down23") for k in (4096, 4480)]
    cases.append(("mnist", 784))
    cases = [(name, k, g) for name, k in cases for g in (32, 512, k)]
    if study not in ("scales", "scales-repeat", "tables", "tables-repeat", "word", "word-repeat"):
        raise ValueError("unknown study")
    seed = 20270108 if study == "scales" else 20270109
    shuffle = seed if study == "scales" else seed + 1000
    methods = METHODS
    if study.startswith("tables"):
        seed = 20270122 if study == "tables" else 20270123
        shuffle = seed + 14000
        methods = "balanced,bidx,bidxrows,bidxlocal,bidxshared,bans4,bquad,qscaled,bytes,blas"
    elif study.startswith("word"):
        seed = 20270128 if study == "word" else 20270129
        shuffle = seed + 19000
        methods = "balanced,bidx,bidxword,bidxrows,bidxlocal,bidxshared,bquad"
    for w in range(4):
        copy = list(cases)
        random.Random(shuffle+w).shuffle(copy)
        for pos, (label, k, g) in enumerate(copy):
            m = 1024 if label == "mnist" else 384
            yield dict(window=w, position=pos, case=f"{label}-{m}x{k}-g{g}@4",
                       spec=f"{label}:{k}:{g}", seed=seed, order=shuffle+(w+1)*100+pos,
                       methods=methods)


def base_storage(name, r, m, k, ng):
    units = m*k
    sc = 4*m*ng
    sums = 4*ng if name in ("prefix", "quad", "split") else 0
    work = 0
    states = int(r["states"])
    bits = int(r["index_bits"])
    left, right = units//2, k
    if name == "blas":
        left, right, sc = 4*units, 4*k, 0
    elif name == "bytes":
        left = units
    elif name in ("bidx", "bidxword", "bidxrows", "bidxlocal", "bidxshared"):
        left, work = indexed(name[1:], r, m, k)
        left -= 4*m  # Scaled operators release the unneeded left row sums.
    elif name in ("bans4", "ans8"):
        width = 4 if name == "bans4" else 8
        strip = width*k
        total = m//8*strip
        work = min(total, max(1, 32768//strip)*strip)
        left = int(r["left_bytes"])-sc
        stream = left-16386-4*states
        if not (states in (4, 8, 16) and stream % 2 == 0 and 0 <= stream <= 2*total):
            raise ValueError("invalid entropy state or length")
    elif name not in ("prefix", "quad", "balanced", "bquad", "split",
                      "scaled", "scvt", "qscaled"):
        raise ValueError("unknown method "+name)
    if name not in ("bans4", "ans8") and states:
        raise ValueError("unexpected entropy coding")
    if name not in ("bidx", "bidxword", "bidxrows", "bidxlocal", "bidxshared") and (bits or r["row_order"] or int(r["exceptions"])):
        raise ValueError("unexpected table or row permutation")
    return left+sc, right, work, sums, sc


def check(key, group):
    spec = re.fullmatch(r"[a-z0-9]+-(\d+)x(\d+)-g(\d+)@(\d+)", key[0])
    m, k, g, count = map(int, spec.groups())
    ng = (k+g-1)//g
    nu = (2*k+4)/(1<<24)
    expected = group[0, 0]
    first = expected["balanced"]
    if not (0 <= float(first["zero_fraction"]) <= 1 and
            all(0 <= float(first[f]) < math.inf for f in ("relative_w", "relative_y"))):
        raise ValueError("invalid quantization metrics")
    for batch in group.values():
        for name, r in batch.items():
            if any(r[f] != first[f] for f in PROBLEM):
                raise ValueError("changed problem or coefficient statistics")
            if int(r["rights"]) != count or int(r["reps"]) != count*int(r["cycles"]):
                raise ValueError("incomplete cycle")
            if int(r["macs"]) != m*k or not (0 <= float(r["max_abs"]) < math.inf and
                                             0 <= float(r["max_scaled"]) <= nu/(1-nu)):
                raise ValueError("invalid size or numerical result")
            if name == "blas":
                if not 0 <= int(r["mismatches"]) <= m*count:
                    raise ValueError("invalid mismatch count")
            elif int(r["mismatches"]) or any(r[f] != first[f] for f in ("max_abs", "max_scaled")):
                raise ValueError("packed outputs disagree")
            if r.get("local_slots") != expected[name].get("local_slots"):
                raise ValueError("changed local table")
            if any(r[f] != expected[name][f] for f in LAYOUT+("max_abs", "max_scaled", "left_bytes")):
                raise ValueError("changed encoding or numerical result")
            a, b, packed, sums, scales = base_storage(name, r, m, k, ng)
            keys = ("left_bytes", "right_bytes", "packed_work", "sum_work",
                    "scale_bytes", "scratch_bytes", "input_bytes", "retained_bytes")
            if tuple(int(r[f]) for f in keys) != (a, b, packed, sums, scales, packed+sums, a+b, a+count*b):
                raise ValueError("wrong size for "+name)
    if int(expected["bidxrows"]["left_bytes"]) > int(expected["bidx"]["left_bytes"]):
        raise ValueError("larger after row search")
    if "bidxshared" in expected and int(expected["bidxshared"]["left_bytes"]) > int(expected["bidxlocal"]["left_bytes"]):
        raise ValueError("larger after sharing slots")
    if "bidxword" in expected and any(expected["bidxword"][f]!=expected["bidx"][f]
                                     for f in LAYOUT+("left_bytes","local_slots","scratch_bytes")):
        raise ValueError("different layout for the rank algorithm")
    return m*k


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--study", default="scales")
    ap.add_argument("--run", type=Path)
    args = ap.parse_args()
    if args.run:
        paired_windows.run(args.directory, args.run, schedule(args.study),
                           lambda j: ["-cases", j["spec"]], rights=4)
    paired_windows.summaries(args.directory, args.study, schedule, check, REFS, PROBLEM+LAYOUT+("local_slots",))
