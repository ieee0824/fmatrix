"""Independent validation of the M2 experiments with distinct right operands."""
import argparse
import csv
from collections import defaultdict
from math import isfinite, sqrt
from pathlib import Path
import re
from statistics import median
import sys

from candidates import CASES, read_checks
from controls import records

N = (512,1024,2048)
METHODS = ("accelerate","patch","patch-cold")
COUNTS = (1,4,8)


def check_log(text, count, reference, seed=2011, shapes=N):
    lines = iter(text.splitlines())
    sizes = {}
    for n in shapes[::-1] if count == 4 else shapes:
        header = next(lines, "")
        m = re.fullmatch(fr"diagonal {n} seed={seed} rhs={count} left_bytes=(\d+) groups={n//64} representatives=(\d+)", header)
        if not m or not 0 < int(m[1]) < 4*n*n or not n//64 <= int(m[2]) <= n*n//64:
            raise ValueError(f"wrong batch metadata: {header}")
        # Eight source patterns do not imply exactly eight inferred
        # representatives. A prototype may itself contain an exception.
        residual = int(m[1]) - (4*(n+1) + 8*n*(n//64) + 4*64*int(m[2]))
        if residual % 8 or not 0 <= residual <= n*n:
            raise ValueError("inconsistent dictionary byte count")
        sizes[n] = int(m[1])
        seen = set()
        for index in range(count):
            line = next(lines, "")
            r = re.fullmatch(fr"int32 shape={n}x{n}x{n} rhs={index} exact={n*n} sha256=([0-9a-f]{{64}})", line)
            if not r or r[1] in seen or reference.setdefault((n,index),r[1]) != r[1]:
                raise ValueError("missing, duplicated or inconsistent reference product")
            seen.add(r[1])
        for name in METHODS:
            if next(lines, "") != f"verified {name} outputs={n*n*count}":
                raise ValueError(f"incomplete verification for {name}")
    if next(lines,None) is not None:
        raise ValueError("unexpected log records")
    return sizes


def stable(a,b):
    probes = [float(x[k]) for x in (a,b) for k in ("pre","post")]
    return (max(probes) <= min(probes)*1.1 and
            all(.90 <= float(x["cpu"]) <= 1.10 for x in (a,b)))


def table(rows,count,sizes):
    by = defaultdict(dict)
    for row in rows:
        n, j = int(row["n"]), int(row["round"])
        group, method = by[n,j], row["method"]
        if (n not in N or int(row["m"]) != n or int(row["k"]) != n or
                int(row["order"]) != len(group) or method not in METHODS or method in group or
                j not in range(24) or row["kind"] != f"diagonal-rhs{count}" or
                any(not isfinite(float(row[k])) or float(row[k])<=0 for k in ("pre","post","cpu","reps","ns"))):
            raise ValueError("bad sample")
        group[method]=row
    if {n for n,j in by} != set(sizes):
        raise ValueError("measurement and verification shapes differ")
    for n in sorted(sizes):
        for j in range(24):
            order = list(by[n,j])
            if set(order)!=set(METHODS) or j%2 and order != list(reversed(by[n,j-1])):
                raise ValueError("missing trial or order not reversed")
        for name in METHODS[1:]:
            pairs = [(by[n,j]["accelerate"],by[n,j][name]) for j in range(24)]
            ratios = [float(a["ns"])/float(b["ns"]) for a,b in pairs]
            kept = [r for r,(a,b) in zip(ratios,pairs) if stable(a,b)]
            cpu = [r*float(a["cpu"])/float(b["cpu"]) for r,(a,b) in zip(ratios,pairs)]
            balanced = [sqrt(ratios[i]*ratios[i+1]) for i in range(0,24,2)]
            base = median(float(a["ns"]) for a,b in pairs)
            trial = median(float(b["ns"]) for a,b in pairs)
            yield (n,count,name,sizes[n],f"{base/1e6:.5f}",f"{trial/1e6:.5f}",
                   *(f"{x:.5f}" for x in (median(ratios),min(ratios),max(ratios),median(balanced),median(cpu))),
                   sum(r>1 for r in ratios),len(kept),f"{median(kept):.5f}" if kept else "")


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("prefix")
    p.add_argument("--compare",type=Path,help="v27 diagonal bench log for the same 512-square inputs")
    extra=p.add_mutually_exclusive_group()
    extra.add_argument("--confirm",action="store_true",help="two other seeds of the 1024-square trial")
    extra.add_argument("--repeat",action="store_true",help="interleaved repeat of all three seeds at 1024")
    args=p.parse_args()
    grouped = args.confirm or args.repeat
    if grouped and args.compare:
        p.error("use --compare on the first trial only")
    writer=csv.writer(sys.stdout,lineterminator="\n")
    columns = ("n","right_operands","method","left_bytes","accelerate_batch_ms","batch_ms",
               "paired_ratio","min_ratio","max_ratio","balanced_ratio","cpu_ratio","wins",
               "stable_pairs","stable_ratio")
    writer.writerow(("seed", *columns) if grouped else columns)
    seeds=(2011,2113,2203) if args.repeat else ((2113,2203) if args.confirm else (2011,))
    for seed in seeds:
        ref, sizes = {}, None
        shapes=(1024,) if grouped else N
        prefix=f"{args.prefix}{seed}-" if grouped else args.prefix
        if args.repeat:
            # Compare identical products, including the exact integer
            # reference for every previously measured right operand.
            old = "results/m2-rhs-8" if seed==2011 else f"results/m2-amortize-{seed}-16"
            previous = check_log(Path(old+".log").read_text(),8 if seed==2011 else 16,
                                 ref,seed,N if seed==2011 else shapes)
            sizes = {1024:previous[1024]}
        for count in ((*COUNTS,16) if grouped else COUNTS):
            stem=f"{prefix}{count}"
            measured=check_log(Path(stem+".log").read_text(),count,ref,seed,shapes)
            if sizes and measured!=sizes:
                raise ValueError("dictionary changed across batches")
            sizes=measured
            for row in table(records(Path(stem+".csv")),count,sizes):
                writer.writerow((seed,*row) if grouped else row)
    if args.compare:
        kind,seed,_,methods=CASES["diagonal"]
        pi=read_checks(args.compare.read_text(),kind,seed)
        for name in methods:
            if pi[(512,512,512),name]["sha256"] != ref[512,0]:
                raise ValueError(f"{name}: Pi and M2 int32 check disagree")


if __name__=="__main__":
    main()
