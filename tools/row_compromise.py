"""Prove the 2R+L choice for all 90 inputs and execute the plans on ARMv6."""
import argparse
from collections import Counter
import csv
import json
from pathlib import Path
import struct
import subprocess

from armprobe import probe
from armprobe.report import require
import row_arm as arm
import row_certify as cert
import row_joint_order as joint
import row_order as bench

REPORT = cert.REPORT/"balanced"


def short_dp(begin, cost):
    # Independent of the positive-edge graph. Each step can restart.
    n = len(begin)
    require(1 <= n <= 16, "subset size")
    dp = [{} for _ in range(1 << n)]
    for i in range(n):
        dp[1 << i][i] = begin[i]
    for mask in range(1, len(dp)):
        for last, value in dp[mask].items():
            for j in range(n):
                if mask >> j & 1:
                    continue
                tail = dp[mask | (1 << j)]
                tail[j] = min(tail.get(j, 1 << 60), value+min(begin[j], cost[last][j]))
    return min(dp[-1].values())


def wide_optima(rows):
    sets = list(map(set, rows))
    joint_begin = [max(0, 3*len(v)-1) for v in rows]
    joint_step = [[3*len(a ^ b) for b in sets] for a in sets]
    # Count in 16-bit words. The descriptor always costs two words.
    def words(a, b):
        x, y = len(a-b), len(b-a)
        wide = x >= 128 or y >= 256 or (x == 127 and y >= 254)
        return 2+x+y+2*wide
    word_begin = [2+len(v)+(len(v) >= 32768) for v in rows]
    word_step = [[words(a, b) for b in sets] for a in sets]
    return short_dp(joint_begin, joint_step), 2*short_dp(word_begin, word_step)


def go_plans(inputs):
    bench.BUILD.mkdir(exist_ok=True)
    exe = bench.BUILD/"rowstudy-balance"
    subprocess.run(["go", "build", "-o", exe, "./cmd/rowstudy"], check=True, cwd=probe.ROOT)
    batch = "\n".join(json.dumps(dict(Name=r["case"], Rows=rows)) for r, rows in inputs)
    data = subprocess.run([exe, "-balance=18"], check=True, input=batch,
                          stdout=subprocess.PIPE, text=True).stdout
    return map(json.loads, data.splitlines())


def indexed(path):
    with path.open(newline="") as f:
        return {r["case"]: r for r in csv.DictReader(f)}


def prepare():
    plans = indexed(cert.REPORT/"plans.csv")
    both = indexed(joint.REPORT/"plans.csv")
    inputs = [(r, rows) for r, rows, _, _ in cert.cases()]
    jobs = arm.prepare(arm.REPORT/"certificates")
    for (r, rows), result, (old, frame, check) in zip(inputs, go_plans(inputs), jobs, strict=True):
        name = r["case"]
        require(name == result["Name"] == old["case"], "input order")
        p, m = plans.pop(name), len(rows)
        advice = both.pop(name)
        ref, cmd = old["min_refs"], old["min_insns"]
        require((ref, cmd) == (int(advice["min_refs"]), int(advice["min_insns"])), "unequal optima")
        require(result["Exact"] == (int(p["largest"]) <= 18), "wrong component limit")
        how = "go-dp"
        if result["Exact"]:
            stream, stats = bench.visits(list(map(set, rows)), result["Plan"])
        else:
            how = advice["how"]
            require(how in ("mixed", "reference-witness", "arm-witness"), "missing schedule")
            if how == "arm-witness":
                stream, stats, *_ = arm.exact(r, rows, arm.REPORT/"certificates")
            else:
                folder = joint.REPORT/"certificates" if how == "mixed" else cert.PROOFS
                seq = arm.record_for(r, folder, int(p["edges"]), int(p["unique"]))["seq"]
                stream, stats = arm.evaluate(rows, arm.expand(rows, seq), reads=True)
        # R-L counts nonempty starts. A useful edge always has 3w-1 > 0.
        reads, starts, size, cost = stats
        nonempty = sum(1 for h in stream if h >> 16 and rows[h & 65535])
        value = 3*reads-nonempty
        singles = len({tuple(row) for row in rows if len(row) == 1})
        extra = cost-(15*m+singles+9*(reads-nonempty))
        require(extra >= 0, name+": negative surcharge")
        if max(map(len, rows)) > 256:
            proof = "subset"
            lower, least = wide_optima(rows)
        else:
            # If min R and min L are incompatible, 2R+L loses at least
            # one integer unit. Equality at that bound certifies our plan.
            proof = "joint" if int(advice["joint"]) else "joint+1"
            base, rem = divmod(cmd-15*m-singles, 9)
            require(rem == extra == 0, name+": not a short count")
            lower = 2*ref+base+int(not int(advice["joint"]))
            least = 4*m+2*ref
        require(value == lower, f"{name}: 2R+L={value}, lower={lower}")
        require(ref <= reads and cmd <= cost and 8*reads <= 9*ref and 8*cost <= 9*cmd,
                name+": cost bound")
        require(4*m+2*ref <= least <= size and 20*size <= 21*(4*m+2*ref), name+": storage")
        info = dict(suite=r["suite"], case=name, method=how, proof=proof, objective=value,
                    refs=reads, min_refs=ref, insns=cost, min_insns=cmd, surcharge=extra,
                    extra_refs=reads-ref, extra_insns=cost-cmd, starts=starts, ref_B=size,
                    min_ref_B=least, extra_B=size-least)
        # Keep the independently optimal A32 schedule in the second guest slot.
        at = len(frame)-((8*m+31) & ~31)
        struct.pack_into("<I", frame, 12, reads)
        struct.pack_into(f"<{m}I", frame, at, *stream)
        yield info, frame, dict(check, fixed=stats)
    require(not plans and not both, "missing case")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--plans-only", action="store_true")
    p.add_argument("--dir", type=Path, default=REPORT)
    args = p.parse_args()
    jobs = list(prepare())
    require(len(jobs) == 90, "missing jobs")
    print(Counter(v["method"] for v, _, _ in jobs), flush=True)
    print(Counter((v["extra_refs"], v["extra_insns"], v["extra_B"]) for v, _, _ in jobs), flush=True)
    if not args.plans_only:
        out, markers = probe.build()
        a = bench.run(out, markers, jobs, False)
        b = bench.run(out, markers, jobs, True)
        require(a == b, "execution order changed the results")
        results = []
        for v, _, _ in jobs:
            name = v["case"]
            require(a[name, "fixed", "restore"]["insns"] == 72+v["insns"], "restore overhead")
            for phase in ("restore", "full"):
                x, y = a[name, "fixed", phase], a[name, "free", phase]
                require(x["insns"]-y["insns"] == v["extra_insns"], name+": cost delta")
                results.append(dict(x, method="balanced"))
        bench.output(args.dir/"qemu.csv", results, args.check)
    bench.output(args.dir/"plans.csv", [v for v, _, _ in jobs], args.check)


if __name__ == "__main__":
    main()
