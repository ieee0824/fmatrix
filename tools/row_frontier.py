"""Audit the Go forest certificates against all previous independent optima."""
import argparse
from collections import Counter
import csv
import json
import subprocess

from armprobe.report import require
import row_order as bench
from scan_bound_inputs import cases

DEST = bench.REPORT/"frontier.csv"
STAGES = ("Plain", "Integral", "Priced")
FIELDS = ("Reads", "Relaxed", "Joint", "Loop", "Bytes")


def read(path, cols=("case",)):
    with path.open() as stream:
        data = list(csv.DictReader(stream))
    out = {tuple(r[c] for c in cols): r for r in data}
    require(len(out) == len(data), "duplicate keys in "+str(path))
    return out


def covered(candidate, lower):
    return (8*candidate["Reads"] <= 9*lower["Reads"] and 8*candidate["Loop"] <= 9*lower["Loop"]
            and 20*candidate["Bytes"] <= 21*lower["Bytes"])


def choose(costs, bounds):
    possible = [method for method in ("tuned", "free") if covered(costs[method], bounds)]
    return min(possible, key=lambda key: tuple(costs[key][j] for j in ("Loop", "Reads", "Bytes")),
               default="unresolved")


def actual(name, method, guest):
    record = guest[name, method, "restore"]
    return dict(Reads=int(record["reads"]), Loop=int(record["insns"])-72, Bytes=int(record["ref_B"]))


def validate(rows, partial, answer, plan, expected):
    require(plan and plan["Visits"], "no chosen path")
    visits, (reads, _, size, insns) = bench.visits(list(map(set, rows)), plan)
    starts = sum(1 for code in visits if code >> 16 and rows[code & 65535])
    require(expected == dict(Reads=reads, Relaxed=reads-starts, Joint=3*reads-starts,
                             Loop=insns, Bytes=size), "plan does not meet quoted costs")
    total = [0]*4
    prior = set()
    for code in visits:
        i = code & 65535
        if code >> 16:
            total = [0]*4
            prior = set()
        current = set(rows[i])
        for sign, indices in ((-1, prior-current), (1, current-prior)):
            for index in indices:
                for lane in range(4):
                    total[lane] += sign*partial[4*index+lane]
        require(total == answer[4*i:4*i+4], "incorrect chosen output")
        prior = current


def report():
    # No lower bound, search log or matrix value is sent to the planner.
    data = list(cases())
    items = [json.dumps(dict(Name=r["case"], Rows=rows)) for r, rows, _, _ in data]
    output = subprocess.run(["go", "run", "./cmd/rowfrontier", "-visits"], check=True,
                            cwd=bench.REPORT.parents[1], input="\n".join(items), text=True,
                            stdout=subprocess.PIPE).stdout
    guest = read(bench.REPORT/"qemu.csv", ("case", "method", "phase"))
    exact = read(bench.REPORT/"balanced"/"plans.csv")
    original = read(bench.REPORT/"plans.csv")
    for (r, rows, partial, answer), line in zip(data, output.splitlines(), strict=True):
        x = json.loads(line)
        name = r["case"]
        require(name == x["Name"], "mismatched record")
        opt = exact.pop((name,))
        old = original.pop((name,))
        costs = {method: x[method.title()] for method in ("free", "tuned")}
        for method, cost in costs.items():
            require(all(cost[k] == v for k, v in actual(name, method, guest).items()),
                    name+": changed "+method+" schedule")
        lower = dict(Reads=int(opt["min_refs"]), Loop=int(opt["min_insns"]),
                     Bytes=int(opt["min_ref_B"]), Joint=int(opt["objective"]))
        bounds = x["Bounds"]
        require(1 <= bounds["Trees"] <= 97 and bounds["Plain"]["Reads"] == int(old["tree"]),
                name+": tree mismatch")
        # A lower bound on the relaxed minimum L must also be bounded
        # by the L of any feasible schedule, including the archived one.
        ceiling = int(opt["objective"])-2*int(opt["refs"])
        require(bounds["Priced"]["Relaxed"] <= ceiling, name+": relaxed lower bound")
        result = dict(suite=r["suite"], case=name, groups=old["unique"], edges=old["edges"],
                      trees=bounds["Trees"], max_arcs=bounds["MaxArcs"], probes=bounds["Probes"])
        for method, cost in costs.items():
            result[method+"_eligible"] = int(covered(cost, lower))
        result["eligible"] = choose(costs, lower)
        prev = dict.fromkeys(FIELDS, 0)
        for stage in STAGES:
            b = bounds[stage]
            require(all(prev[key] <= b[key] for key in FIELDS), name+": falling lower bound")
            require(all(b[key] <= value for key, value in lower.items()), name+": invalid bound "+stage)
            require(choose(costs, b) == x[stage], name+": selection mismatch")
            label = stage.lower()
            result.update({label+"_"+key.lower(): b[key] for key in FIELDS})
            for method, cost in costs.items():
                result[label+"_"+method] = int(covered(cost, b))
            result[label] = x[stage]
            prev = b
        result.update({"min_"+key.lower(): v for key, v in lower.items()})
        result["remaining"] = ("certified" if x["Priced"] != "unresolved" else
                               "weak-bound" if result["eligible"] != "unresolved" else "outside")
        if result["remaining"] == "certified":
            validate(rows, partial, answer, x.get("Plan"), costs[x["Priced"]])
        else:
            require("Plan" not in x, name+": unproven selection")
        assign = x["Assignment"]
        require(assign["Reads"] == int(old["assignment"]) <= lower["Reads"]
                and assign["Relaxed"] <= ceiling, "different assignment bound")
        require(assign["Bidirectional"] or not assign["Cycles"], "directed cycle on increasing sizes")
        result.update(mutual=assign["Bidirectional"], matched=assign["Arcs"], cycles=assign["Cycles"],
                      match_reads=assign["Reads"], match_relaxed=assign["Relaxed"],
                      match_loop="NA", match_bytes="NA", match_triple="NA")
        if not assign["Cycles"]:
            w = x["Acyclic"]
            validate(rows, partial, answer, assign["Plan"], w)
            require(w["Reads"] == lower["Reads"] == assign["Reads"]
                    and w["Relaxed"] == assign["Relaxed"] and w["Joint"] == lower["Joint"]
                    and w["Bytes"] >= lower["Bytes"] and w["Loop"] >= lower["Loop"],
                    "acyclic assignment mismatch")
            result.update(match_loop=w["Loop"], match_bytes=w["Bytes"],
                          match_triple=int(w["Loop"] == lower["Loop"] and w["Bytes"] == lower["Bytes"]))
        else:
            require("Acyclic" not in x and not assign["Plan"]["Visits"], "cyclic plan used")
        yield result
    require(not exact and not original, "incomplete comparison")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    rows = list(report())
    require(len(rows) == 90, "expected 90 inputs")
    bench.output(DEST, rows, args.check)
    for stage in ("plain", "integral", "priced"):
        print(stage, Counter(r[stage] for r in rows), "exact bounds",
              {k: sum(r[stage+"_"+k] == r["min_"+k] for r in rows)
               for k in ("reads", "loop", "bytes", "joint")})
    print("remaining", Counter(r["remaining"] for r in rows))
    print("one way", sum(not r["mutual"] for r in rows),
          "acyclic", sum(not r["cycles"] for r in rows),
          "triple", sum(r["match_triple"] == 1 for r in rows))
    for r in rows:
        if r["remaining"] != "certified":
            print(r["case"], r["remaining"])


if __name__ == "__main__":
    main()
