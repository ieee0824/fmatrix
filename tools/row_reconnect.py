"""Verify certified plans, test additional seeds, and replay each selected order on ARMv6."""
import argparse
from collections import Counter
import json
from pathlib import Path
import struct
import subprocess

from armprobe import probe
from armprobe.report import require
import row_order as bench
import row_frontier as audit
from scan_bound_inputs import cases

DEST = bench.REPORT/"reconnect"
SEEDS = 32
LIMIT = 512


def check_trials(x, name, rows, partial, answer):
    records = []
    require(len(x["Repeat"]) == SEEDS, name+": sensitivity count")
    for p, v in enumerate([x]+x["Repeat"]):
        seed = 80 if p == 0 else p-1
        require(p == 0 or v["Seed"] == seed, name+": wrong seed")
        for method in ("Guided", "Random"):
            trial = v[method]
            c = trial["Cost"]
            ok = audit.covered(c, x["Bounds"]["Priced"])
            require(ok == trial["Certified"] and 0 <= trial["Accepted"] <= trial["Attempts"] <= LIMIT
                    and (ok or trial["Attempts"] == LIMIT), name+": stopping rule")
            require(c["Reads"] <= x["Free"]["Reads"]-trial["Accepted"], name+": rising cost")
            audit.validate(rows, partial, answer, trial["Plan"], c)
            records.append(dict(case=name, primary=int(p == 0), seed=seed, cuts=method.lower(),
                                attempts=trial["Attempts"], accepted=trial["Accepted"],
                                certified=int(ok), reads=c["Reads"], loop=c["Loop"], ref_B=c["Bytes"]))
    return records


def prepare():
    base = audit.read(bench.REPORT/"frontier.csv")
    data = list(cases())
    items = [json.dumps(dict(Name=r["case"], Rows=rows)) for r, rows, _, _ in data]
    lines = subprocess.run(["go", "run", "./cmd/rowfrontier", "-reconnect", str(LIMIT),
                            "-seeds", str(SEEDS), "-visits"], check=True, cwd=probe.ROOT,
                           input="\n".join(items), text=True, stdout=subprocess.PIPE).stdout.splitlines()
    trials, jobs = [], []
    for (r, rows, partial, answer), line, (initial, frame, check) in zip(data, lines, bench.prepare(), strict=True):
        x = json.loads(line)
        name, m = r["case"], len(rows)
        require(name == x["Name"] == initial["case"], "different inputs")
        old, b = base.pop((name,)), x["Bounds"]["Priced"]
        require(x["Priced"] == old["priced"] and all(b[key] == int(old["priced_"+key.lower()])
                for key in audit.FIELDS), name+": altered benchmark or lower bound")
        source = x["Priced"]
        if source == "unresolved":
            trials.extend(check_trials(x, name, rows, partial, answer))
            require(x["Guided"]["Certified"] and x["Plan"] == x["Guided"]["Plan"],
                    name+": no certificate for the primary order")
            c = x["Guided"]["Cost"]
            source = "guided"
        else:
            require(x["Guided"] is None and x["Random"] is None and "Repeat" not in x,
                    name+": unnecessary search")
            c = x[source.title()]
        require(audit.covered(c, b), name+": invalid bound")
        plan = x["Plan"]
        audit.validate(rows, partial, answer, plan, c)
        stream, stats = bench.visits(list(map(set, rows)), plan)
        # Change only the first order slot. The second still drives the
        # original TuneARM choice. No solver or certificate goes to QEMU.
        offset = len(frame)-((8*m+31) & ~31)
        struct.pack_into("<I", frame, 12, stats[0])
        struct.pack_into(f"<{m}I", frame, offset, *stream)
        info = dict(suite=r["suite"], case=name, method=source, reads=stats[0], starts=stats[1],
                    ref_B=stats[2], loop=stats[3], lb_reads=b["Reads"], lb_ref_B=b["Bytes"], lb_loop=b["Loop"])
        for field, key in (("reads", "reads"), ("loop", "loop"), ("ref_B", "bytes")):
            low, opt, cost = info["lb_"+field], int(old["min_"+key]), info[field]
            require(low <= opt <= cost, name+": inconsistent optimum")
            info["min_"+field] = opt
            info[field+"_bound"] = f"{cost/low:.8f}"
            info[field+"_ratio"] = f"{cost/opt:.8f}"
        jobs.append((info, frame, dict(check, fixed=stats)))
    require(len(jobs) == 90 and not base, "incomplete plans")
    return jobs, trials


def replay(jobs):
    original = audit.read(bench.REPORT/"qemu.csv", ("case", "method", "phase"))
    folder, markers = probe.build()
    a = bench.run(folder, markers, jobs, False)
    b = bench.run(folder, markers, jobs, True)
    require(a == b, "order-dependent guest output")
    for plan, _, _ in jobs:
        name, method = plan["case"], plan["method"]
        for phase in ("restore", "full"):
            result = a[name, "fixed", phase]
            base = original[name, "tuned", phase]
            cost = int(base["insns"])-int(original[name, "tuned", "restore"]["insns"])+72+plan["loop"]
            require(result["insns"] == cost and result["dst_write_B"] % 16 == 0
                    and str(result["dst_write_B"]) == base["dst_write_B"], name+": measured cost or stores")
            if method != "guided":
                prior = original[name, method, phase]
                fields = ("bytes", "work_B", "reads", "starts", "ref_B", "insns", "loads", "stores",
                          "read_B", "write_B", "bcc", "taken", "flips")
                require(all(str(result[k]) == prior[k] for k in fields), name+": different execution")
            yield dict(result, method="certified")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--plans-only", action="store_true")
    p.add_argument("--dir", type=Path, default=DEST)
    args = p.parse_args()
    if not args.check:
        args.dir.mkdir(parents=True, exist_ok=True)
    jobs, trials = prepare()
    print("plans", Counter(p["method"] for p, _, _ in jobs), flush=True)
    print("extra seeds", Counter((r["cuts"], r["certified"]) for r in trials if not r["primary"]), flush=True)
    bench.output(args.dir/"plans.csv", [p for p, _, _ in jobs], args.check)
    bench.output(args.dir/"trials.csv", trials, args.check)
    if not args.plans_only:
        bench.output(args.dir/"qemu.csv", list(replay(jobs)), args.check)


if __name__ == "__main__":
    main()
