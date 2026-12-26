"""Measure a frozen plan selector on disjoint categorical row groups."""
import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path
from statistics import median
import struct
import subprocess

from armprobe import probe
from armprobe.factor_oracle import classify
from armprobe.report import require
from armprobe.rightmost import columns
import row_categories as src
import row_frontier as audit
import row_order as bench
from scan_oracle import partition

REPORT = bench.REPORT/"categorical"
LIMIT = 512


def inputs():
    for ds in src.DATA:
        for info, problem, data in src.matrices(ds):
            m, k = problem.m, problem.k
            groups = classify(data[32:32+m*k], m, k)
            rows = [[] for _ in range(m)]
            partial = []
            for group, (users, pairs) in enumerate(groups.items()):
                for i in users:
                    rows[i].append(group)
                for lane in range(4):
                    total = 0
                    for slot, weight in pairs:
                        require(weight in (1, 256, 257), "non-binary features")
                        u, v = columns(slot)
                        total += (weight & 255)*problem.b[4*u+lane]+(weight >> 8)*problem.b[4*v+lane]
                    partial.append(total)
            answer = list(struct.unpack_from(f"<{4*m}i", data, len(data)-16*m))
            require(all(sum(partial[4*j+l] for j in row) == answer[4*i+l]
                        for i, row in enumerate(rows) for l in range(4)), "incorrect factorization")
            info.update(classes=len(groups), refs=sum(map(len, rows)))
            yield info, data, rows, partial, answer


def go(items, command, *args):
    data = "\n".join(json.dumps(dict(Name=info["case"], Rows=rows)) for info, _, rows, _, _ in items)
    p = subprocess.run(["go", "run", "./cmd/"+command, *args], cwd=probe.ROOT, input=data, text=True,
                       check=True, stdout=subprocess.PIPE)
    return list(map(json.loads, p.stdout.splitlines()))


def choose(name, x, rows, partial, answer, result):
    base = {"tuned": x["Tuned"], "free": x["Free"]}
    for stage in audit.STAGES:
        lower = x["Bounds"][stage]
        require(x[stage] == audit.choose(base, lower), name+": wrong choice at "+stage)
    low = x["Bounds"]["Priced"]
    method = x["Priced"]
    result.update({k.lower(): x[k] for k in audit.STAGES})
    result.update(trees=x["Bounds"]["Trees"], mutual=x["Assignment"]["Bidirectional"],
                  cycles=x["Assignment"]["Cycles"])
    for key in ("Guided", "Random"):
        t = x[key]
        valid = 0
        require((t is None) == (method != "unresolved"), name+": unnecessary or missing search")
        if t:
            valid = int(audit.covered(t["Cost"], low))
            require(valid == t["Certified"] and (valid or t["Attempts"] == LIMIT)
                    and 0 <= t["Accepted"] <= t["Attempts"] <= LIMIT
                    and t["Cost"]["Reads"]+t["Accepted"] <= x["Free"]["Reads"], name+": search")
            audit.validate(rows, partial, answer, t["Plan"], t["Cost"])
        prefix = key.lower()+"_"
        result.update({prefix+"attempts": t["Attempts"] if t else 0,
                       prefix+"accepted": t["Accepted"] if t else 0, prefix+"certified": valid})
    if method == "unresolved" and x["Guided"]["Certified"]:
        method = "guided"
        require(x["Plan"] == x["Guided"]["Plan"], name+": wrong reconnection")
    ok = method != "unresolved"
    if ok:
        cost = x["Guided"]["Cost"] if method == "guided" else base[method]
        plan = x["Plan"]
        require(audit.covered(cost, low), name+": invalid certificate")
    else:
        require("Plan" not in x, name+": plan without proof")
        method, plan, cost = "tuned", None, x["Tuned"]
    result.update(certified=int(ok), method=method)
    for label, key in (("reads", "Reads"), ("loop", "Loop"), ("ref_B", "Bytes")):
        require(0 < low[key] <= min(cost[key], x["Tuned"][key], x["Free"][key]), name+": lower bound")
        result.update({label: cost[key], "lb_"+label: low[key],
                       label+"_bound": f"{cost[key]/low[key]:.8f}"})
    return plan, cost


def prepare():
    items = list(inputs())
    candidates = go(items, "rowstudy")
    decisions = go(items, "rowfrontier", "-reconnect", str(LIMIT), "-visits")
    jobs, saved = [], []
    for (p, data, rows, partial, answer), candidate, x in zip(items, candidates, decisions, strict=True):
        name, m = p["case"], p["m"]
        require(name == x["Name"] == candidate["Name"], "case mismatch")
        unique = set(map(tuple, rows))
        masks = [sum(1 << j for j in row) for row in sorted(unique, key=len)]
        sizes = [v.bit_count() for v in masks]
        edges = mutual = 0
        for i, a in enumerate(masks):
            for j in range(i+1, len(masks)):
                twice = 2*(a & masks[j]).bit_count()
                edges += twice > sizes[i]
                mutual += twice > sizes[j]
        require(candidate["Groups"] == len(masks) and candidate["Edges"] == edges
                and x["Assignment"]["Bidirectional"] == mutual, name+": changed graph")
        p.update(unique=len(masks), edges=edges)
        plan, cost = choose(name, x, rows, partial, answer, p)
        sets = list(map(set, rows))
        free = candidate["Study"]["Plan"]
        natural, ordered = candidate["Natural"], candidate["Ordered"]
        tuned = min((natural, ordered), key=lambda c: c["End"])
        if plan is None:
            plan = tuned["Plan"]
        audit.validate(rows, partial, answer, plan, cost)
        audit.validate(rows, partial, answer, free, x["Free"])
        audit.validate(rows, partial, answer, tuned["Plan"], x["Tuned"])
        if p["method"] != "guided":
            require(plan == (free if p["method"] == "free" else tuned["Plan"]), name+": plan changed")
        selected, sc = bench.visits(sets, plan)
        other, fc = bench.visits(sets, free)
        ns, nc = bench.visits(sets, natural["Plan"])
        ts, tc = bench.visits(sets, tuned["Plan"])
        for arm in (natural, ordered):
            require(3*arm["End"] <= 4*arm["Interior"] <= 4*arm["End"], name+": directed bound")
        span = partition(sets, True)
        source = 2*p["refs"]+4*m*int(len(set(map(len, rows))) != 1)
        checks = dict(fixed=sc, free=fc, natural=nc, tuned=tc,
                      gather=(p["refs"], m, source), span=(span["reads"], span["spans"], span["B"]))
        streams = struct.pack(f"<{2*m}I", *selected, *other)
        p.update(starts=sc[1], free_reads=fc[0], natural_loop=nc[3], tuned_loop=tc[3],
                 changed=int(ns != selected), plan_hash=hashlib.sha256(streams).hexdigest())
        saved.append((p, data.copy(), ((ns, nc), (ts, tc), (selected, sc))))
        data.extend(streams)
        data.extend(bytes(-len(data) % 32))
        struct.pack_into("<7I", data, 0, len(data)//4, m, p["k"], sc[0], fc[0], p["classes"], p["refs"])
        jobs.append((p, data, checks))
    require(len(jobs) == 24, "incomplete categorical suite")
    return jobs, saved


def measure(jobs):
    out, markers = probe.build()
    forward = bench.run(out, markers, jobs, False)
    reverse = bench.run(out, markers, jobs, True)
    require(forward == reverse, "different QEMU results")
    for p, _, _ in jobs:
        name = p["case"]
        fixed = forward[name, "fixed", "restore"]
        require(fixed["insns"] == 72+p["loop"], name+": measured instruction mismatch")
        overhead = forward[name, "fixed", "full"]["insns"]-fixed["insns"]
        for k in ("free", "natural", "tuned"):
            require(forward[name, k, "full"]["insns"]-forward[name, k, "restore"]["insns"] == overhead,
                    name+": common costs disagree")
    for r in forward.values():
        yield dict(r, method="selected" if r["method"] == "fixed" else r["method"],
                   total_B=r["bytes"]+r["work_B"])


def compare(plans, guest):
    table = {(v["case"], v["method"], v["phase"]): v for v in guest}
    require(len(table) == 16*len(plans), "incomplete guest data")
    cohorts = {"all": plans}
    for axis in ("dataset", "layout"):
        for key in sorted(set(p[axis] for p in plans)):
            cohorts[key] = [p for p in plans if p[axis] == key]
    for label, items in cohorts.items():
        for ref in bench.NAMES:
            if ref == "fixed":
                continue
            row = dict(group=label, baseline=ref, cases=len(items))
            for phase, field, key in (("restore", "insns", "restore"), ("full", "insns", "full"),
                                      ("full", "bytes", "left"), ("full", "total_B", "total")):
                values = [] if phase == "restore" and ref in bench.NAMES[:2] else [
                    int(table[p["case"], ref, phase][field])/int(table[p["case"], "selected", phase][field])
                    for p in items]
                row[key+"_ratio"] = f"{median(values):.6f}" if values else ""
                row[key+"_less"] = sum(r > 1 for r in values) if values else ""
                row[key+"_same"] = values.count(1) if values else ""
            yield row


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--plans-only", action="store_true")
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--dir", type=Path, default=REPORT)
    args = parser.parse_args()
    jobs, _ = prepare()
    plans = [p for p, _, _ in jobs]
    bench.output(args.dir/"plans.csv", plans, args.check)
    for k in ("plain", "integral", "priced", "method", "certified"):
        print(k, Counter(p[k] for p in plans), flush=True)
    if not args.plans_only:
        guest = list(measure(jobs))
        bench.output(args.dir/"qemu.csv", guest, args.check)
        bench.output(args.dir/"comparison.csv", compare(plans, guest), args.check)


if __name__ == "__main__":
    main()
