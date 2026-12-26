"""Cross-check archived forest bounds, extra search trials and synthetic assignments.

This audit needs neither the original matrices nor QEMU. Use row_check.sh
--verify-inputs to rebuild the plans independently from their input rows.
"""
from collections import Counter
from itertools import product

from armprobe.report import require
from row_order import NAMES, REPORT, output
import row_frontier as forest
import row_levels as levels
import row_reconnect as search


def table(path, *keys):
    return forest.read(REPORT/path, ("case",)+keys)


def check_frontier():
    plans = table("plans.csv")
    originals = table("qemu.csv", "method", "phase")
    optima = table("balanced/plans.csv")
    bounds = table("frontier.csv")
    selected = table("reconnect/plans.csv")
    trials = table("reconnect/trials.csv", "seed", "cuts")
    guest = table("reconnect/qemu.csv", "phase")
    require(len(plans) == 90 and all(plans.keys() == t.keys() for t in (optima, bounds, selected)),
            "changed inputs in the forest comparison")
    counts = Counter()
    for (name,), p in plans.items():
        exact, b, choice = (t[name,] for t in (optima, bounds, selected))
        require(b["groups"] == p["unique"] and b["edges"] == p["edges"] and
                b["plain_reads"] == p["tree"] and b["match_reads"] == p["assignment"],
                name+": graph mismatch")
        costs = {k: forest.actual(name, k, originals) for k in ("tuned", "free")}
        opt = dict(Reads=int(exact["min_refs"]), Loop=int(exact["min_insns"]),
                   Bytes=int(exact["min_ref_B"]), Joint=int(exact["objective"]))
        require(all(int(b["min_"+k.lower()]) == v for k, v in opt.items())
                and b["eligible"] == forest.choose(costs, opt), name+": independent optimum")
        prev = dict.fromkeys(forest.FIELDS, 0)
        for stage in ("plain", "integral", "priced"):
            low = {k: int(b[stage+"_"+k.lower()]) for k in forest.FIELDS}
            require(all(prev[k] <= low[k] for k in low) and all(low[k] <= opt[k] for k in opt)
                    and b[stage] == forest.choose(costs, low)
                    and all(int(b[stage+"_"+k]) == forest.covered(v, low) for k, v in costs.items()),
                    name+": invalid "+stage+" bounds")
            prev = low
        source = b["priced"]
        columns = {"Reads": "reads", "Loop": "loop", "Bytes": "ref_B"}
        cost = {k: int(choice[v]) for k, v in columns.items()}
        require(forest.covered(cost, low), name+": uncertified result")
        for k, v in columns.items():
            require(low[k] == int(choice["lb_"+v]) and opt[k] == int(choice["min_"+v]) <= cost[k]
                    and choice[v+"_bound"] == f"{cost[k]/low[k]:.8f}"
                    and choice[v+"_ratio"] == f"{cost[k]/opt[k]:.8f}", name+": inconsistent "+v)
        if source == "unresolved":
            source = "guided"
            for seed, method in product([80, *range(search.SEEDS)], ("guided", "random")):
                t = trials.pop((name, str(seed), method))
                c = {k: int(t[v]) for k, v in columns.items()}
                passed = forest.covered(c, low)
                taken, tried = int(t["accepted"]), int(t["attempts"])
                require(int(t["primary"]) == (seed == 80) and int(t["certified"]) == passed
                        and 0 <= taken <= tried <= search.LIMIT and (passed or tried == search.LIMIT)
                        and all(c[k] >= opt[k] for k in c) and c["Reads"]+taken <= costs["free"]["Reads"]
                        and (taken or c == costs["free"]), name+": invalid search history")
                if seed == 80 and method == "guided":
                    require(c == cost, name+": primary result replaced")
        else:
            require(cost == costs[source], name+": changed initial plan")
        require(choice["method"] == source, name+": method")
        counts[source] += 1
        for phase in ("full", "restore"):
            row = guest.pop((name, phase))
            base = originals[name, "tuned", phase]
            require(row["method"] == "certified" and int(row["dst_write_B"]) == 16*int(p["m"])
                    and row["dst_read_B"] == "0" and row["work_B"] == base["work_B"]
                    and int(row["bytes"])-cost["Bytes"] == int(base["bytes"])-int(base["ref_B"])
                    and int(row["insns"])-cost["Loop"] == int(base["insns"])-costs["tuned"]["Loop"]
                    and all(row[k] == choice[k] for k in ("suite", "reads", "starts", "ref_B")),
                    name+": different guest result")
    require(not guest and not trials, "unexpected guest or sensitivity rows")
    print("forest selections", counts)


def numbers(row):
    return {k: int(v) if v.isdecimal() else v for k, v in row.items()}


def check_levels():
    plans = [numbers(p) for p in table("levels/plans.csv").values()]
    guest = {key: numbers(row) for key, row in table("levels/qemu.csv", "method", "phase").items()}
    signatures = {}
    expected = set(product(levels.SIZES, ("layers", "shuffle", "chains"), (1, 4)))
    for p in plans:
        name, n, layout, copies = (p[k] for k in ("case", "classes", "layout", "pairs_per_class"))
        expected.remove((n, layout, copies))
        heights = [2**i for i in range(1, min(256, n//2).bit_length())]
        depth = len(heights)
        m = sum(2*n//d for d in heights)
        refs = n*(depth+1)
        edges = sum(2*n//t*(2*t//d-1) for t in heights for d in heights if d < t)
        require((p["m"], p["levels"], p["refs"], p["edges"], p["selected"], p["starts"]) ==
                (m, depth, 2*n*depth, edges, m-n, n), name+": graph")
        require((p["min_R"], p["min_L"], p["min_J"], p["min_loop"], p["min_ref_B"]) ==
                (refs, refs-n, 3*refs-n, 15*m+9*(refs-n), 4*m+2*refs), name+": analytic bounds")
        require(signatures.setdefault((n, copies), p["layer_answer"]) == p["layer_answer"]
                and signatures.setdefault((n, layout), p["plan_hash"]) == p["plan_hash"],
                name+": mismatched operands or plan")
        for method in NAMES:
            label = "assignment" if method == "free" else method
            for phase in (("full",) if method in NAMES[:2] else ("full", "restore")):
                r = guest[name, label, phase]
                require(r["total_B"] == r["bytes"]+r["work_B"] and r["dst_read_B"] == 0
                        and r["dst_write_B"] == 16*m, name+": memory accounting")
        a = guest[name, "assignment", "restore"]
        require((a["reads"], a["starts"], a["ref_B"], a["insns"]) ==
                (refs, n, p["min_ref_B"], p["min_loop"]+72) and
                guest[name, "natural", "restore"]["insns"] == p["natural_loop"]+72 and
                guest[name, "fixed", "restore"]["reads"] == p["fixed_R"], name+": guest plan")
        overhead = guest[name, "assignment", "full"]["insns"]-a["insns"]
        for method in ("natural", "fixed", "tuned"):
            loop = guest[name, method, "restore"]["insns"]
            require(loop >= a["insns"] and guest[name, method, "full"]["insns"]-loop == overhead,
                    name+": inconsistent common work")
    require(not expected and len(guest) == 16*len(plans), "incomplete level study")
    output(levels.REPORT/"comparison.csv", levels.comparisons(guest.values(), plans), True)
    print("level assignments", len(plans), "guest records", len(guest))


if __name__ == "__main__":
    check_frontier()
    check_levels()
