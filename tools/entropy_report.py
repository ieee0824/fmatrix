"""Validate lossless matrix coding experiments and compare paired times."""
import argparse
import csv
import math
from pathlib import Path
import re

from residual_report import audit, save
from single import collect, ratio_stats

REFS = {
    "idxshared": ("idxlocal", "idx", "idxword", "ans4sixteen", "prefix", "bytes", "idxsharedgo"),
    "idxlocal": ("idx", "idxearly", "idxword", "ans4sixteen", "prefix", "bytes", "idxlocalgo", "idxlocal4", "idxlocal5", "idxlocal6", "idxlocal7"),
    "idxword": ("idx", "idxearly", "ans4sixteen", "prefix", "bytes"),
    "idxearly": ("idx", "ans4sixteen", "prefix", "bytes"),
    "idxrows": ("idx", "ans4sixteen", "ans8sixteen", "prefix", "bytes"),
    "idx": ("ans4sixteen", "ans8sixteen", "idxgo", "prefix", "bytes", "idxall", "idxstrip",
            "idx3", "idx4", "idx5", "idx6", "idx7"),
    "idx3": ("ans4sixteen", "prefix"),
    "idx4": ("ans4sixteen", "prefix"),
    "idx5": ("ans4sixteen", "prefix"),
    "idx6": ("ans4sixteen", "prefix"),
    "idx7": ("ans4sixteen", "prefix"),
    "ans4sixteen": ("ans4wide","ans8sixteen","ans4","prefix"),
    "ans8sixteen": ("ans8wide","ans8"),
    "ans4wide": ("ans4","ans8wide","ans4go","prefix"),
    "ans8wide": ("ans8","ans8go"),
    "ans4": ("ans8", "ans4all", "ans4strip", "ans4go", "prefix", "bytes", "blas"),
    "ans8": ("ans8all", "ans8strip", "ans8go", "prefix", "bytes"),
    "ans4go": ("ans8go",),
    "ans4all": ("ans8all",),
    "ans4strip": ("ans8strip",),
    "prefix": ("bytes", "blas"),
}
FIELDS = ("single_bits", "pair_bits", "mutual_bits")
INDEX_FIELDS = ("index_bits", "exceptions", "row_order")


def indexed(name, r, m, k):
    bits = int(r["index_bits"])
    count = int(r["exceptions"])
    total = m*k//2
    shared = name.startswith("idxshared")
    local = name.startswith("idxlocal") or shared
    slots = int(r.get("local_slots", 16 if local and count else 0))
    if shared and count:
        if not (4 <= bits <= 7 and 1 <= slots <= 16 and count <= slots*(total//16)):
            raise ValueError("invalid local suffix")
    elif slots != (16 if local and count else 0):
        raise ValueError("unexpected local table")
    if not (1 <= bits <= 8 and 0 <= count <= total and (local or count < total)):
        raise ValueError("bad table width or literal count")
    if sorted(r["row_order"]) != list("01234567"):
        raise ValueError("invalid row order")
    if name != "idxrows" and r["row_order"] != "01234567":
        raise ValueError("unexpected row permutation")
    forced = re.fullmatch(r"idx(?:local|shared)?([1-7])", name)
    if forced and bits != int(forced[1]):
        raise ValueError("wrong forced width")
    if bits == 8:
        if count:
            raise ValueError("literals for raw data")
        return total+4*m, 0
    size = (total//8)*bits + (1 << bits) + (count+16-slots if count else 0)
    if r["row_order"] != "01234567":
        size += 8
    if not forced and size >= total:
        raise ValueError("automatic index expanded data")
    one = min(total, math.lcm(4*k, 128))
    scratch = min(total, max(1,32768//one)*one)
    if name == "idxall":
        scratch = total
    if name == "idxstrip":
        scratch = one
    return size+4*m, scratch


def check(key, group, simd=None):
    pattern = r"(\d+)x(\d+)x(\d+)-w4a8@(\d+)(?:-(bell|narrow|coupled|adjacent))?"
    match = re.fullmatch(pattern, key[0])
    m, k, n, count = map(int, match.groups()[:4])
    if m % 8 or k % 16 or k > 16384:
        raise ValueError("need complete tiles and exact FP32 products")
    lengths = {}
    first = next(iter(group[0, 0].values()))
    entropy = tuple(first[f] for f in FIELDS)
    single, pair, mutual = map(float, entropy)
    if not (0 <= single <= 4.0000001 and 0 <= pair <= 2*single+1e-8
            and -1e-8 <= mutual <= 2*single-pair+1e-8):
        raise ValueError("invalid empirical entropy")
    for v in group.values():
        for name, r in v.items():
            if simd and r["dot_available"] != simd:
                raise ValueError("unexpected processor features")
            if tuple(r[f] for f in FIELDS) != entropy or r["dot_available"] != first["dot_available"]:
                raise ValueError("problem changed between batches")
            if (r["left_width"], r["right_width"]) != ("4", "8"):
                raise ValueError("wrong input width")
            if int(r["rights"]) != count or int(r["reps"]) != count * int(r["cycles"]):
                raise ValueError("incomplete right cycle")
            if int(r["macs"]) != m*k*n or float(r["max_abs"]) or float(r["max_scaled"]):
                raise ValueError("incorrect result")
            a, b, scratch = m*k//2+4*m, k*n+4*n, 0
            ans = re.fullmatch(r"ans([48])(all|strip|go|wide|sixteen)?", name)
            if ans:
                w = int(ans[1])
                one = w*k
                total = m//8*one
                scratch = min(total, max(1,32768//one)*one)
                if ans[2] == "strip":
                    scratch = one
                if ans[2] == "all":
                    scratch = total
                states = {"wide": 8, "sixteen": 16}.get(ans[2], int(r.get("ans_default", 4)))
                if states not in (4, 8, 16):
                    raise ValueError("invalid lane count")
                a = lengths.setdefault((w,states),int(r["left_bytes"]))
                size = a-16386-4*states-4*m
                if size % 2 or not 0 <= size <= total*2:
                    raise ValueError("impossible rANS stream")
                # Cross entropy >= empirical entropy, independent of the
                # integer model. Each terminal state hides <16 bits.
                ideal = total*(pair if w==4 else single)
                if size*8 < ideal-total*math.log2(17/16)-16*states-1e-6:
                    raise ValueError("stream shorter than its coding lower bound")
            elif name == "bytes":
                a = m*k+4*m
            elif name == "blas":
                a, b = 4*m*k, 4*k*n
            elif re.fullmatch(r"idx(?:[1-7]|go|strip|all|rows|early|word|(?:local|shared)(?:go|[4-7])?)?",name):
                a, scratch = indexed(name, r, m, k)
                info = tuple(r[k] for k in INDEX_FIELDS) + (r.get("local_slots", ""),)
                base = "idx" if name in ("idxgo", "idxstrip", "idxall", "idxword", "idxearly") else name
                if name == "idxsharedgo":
                    base = "idxshared"
                if name == "idxlocalgo":
                    base = "idxlocal"
                if lengths.setdefault(base,info) != info:
                    raise ValueError("table metadata changed")
            elif name != "prefix":
                raise ValueError("unexpected method "+name)
            fields = ("left_bytes","right_bytes","scratch_bytes","input_bytes","retained_bytes")
            if tuple(int(r[f]) for f in fields) != (a,b,scratch,a+b,a+b*count):
                raise ValueError("wrong byte accounting for "+name)
    if "idx" in lengths:
        first = group[0,0]
        if ("idxrows" in first and "idx" in first
                and int(first["idxrows"]["left_bytes"]) > int(first["idx"]["left_bytes"])):
            raise ValueError("pairing grew data")
        if ("idxshared" in first and "idxlocal" in first
                and int(first["idxshared"]["left_bytes"]) > int(first["idxlocal"]["left_bytes"])):
            raise ValueError("shared suffix grew data")
        chosen = lengths["idx"][0]
        if "idx"+chosen in lengths and lengths["idx"+chosen] != lengths["idx"]:
            raise ValueError("forced table does not match automatic choice")
    return m*k


def summarize(folder,suites,seed,pairs,simd):
    ratios, health = [], []
    for suite in suites:
        with (folder/(suite+".csv")).open(newline="",encoding="utf8") as f:
            groups=collect(csv.DictReader(f))
        for key,group in groups.items():
            if key[1] != seed or len(group)!=2*pairs:
                raise ValueError("unexpected seed or pair count")
            weights=check(key,group,simd)
            health.append(audit(suite,key,group))
            methods=group[0,0]
            for name,refs in REFS.items():
                for reference in refs:
                    if name not in methods or reference not in methods:
                        continue
                    z=ratio_stats(group,name,reference)
                    r=methods[name]
                    a=int(r["left_bytes"])
                    work=int(r["scratch_bytes"])
                    ratios.append(dict(suite=suite,case=key[0],**z,
                        left_bytes=a,right_bytes=r["right_bytes"],
                        base_left_bytes=methods[reference]["left_bytes"],
                        stored_bits=8*a/weights,working_bits=8*(a+work)/weights,
                        ns_per_weight=z["time_ms"]*1e6/weights,
                        **{f:r[f] for f in FIELDS+INDEX_FIELDS if f in r}))
    save(folder/"paired.csv",ratios)
    save(folder/"audit.csv",health)


if __name__=="__main__":
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory",type=Path)
    ap.add_argument("--suites",default="uniform,bell,narrow,coupled,adjacent")
    ap.add_argument("--seed",required=True)
    ap.add_argument("--pairs",type=int,required=True)
    ap.add_argument("--native-dot",choices=("true","false"))
    args=ap.parse_args()
    summarize(args.directory,args.suites.split(","),args.seed,args.pairs,args.native_dot)
