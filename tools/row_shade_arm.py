"""Measure equal-size table permutations and verify independent reconstruction."""
from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
import row_gap_arm as gap
import row_peel_arm as peel
import row_relay_arm as relay
import row_shade_inputs as screen
import row_votes_arm as votes


ROOT = screen.ROOT
NAMES = tuple("direct-or-csr wide-dag profit auto front middle rank top1 top2 top3 top4 raw2 cycle rank-cycle twice copy2".split())
ORDERED = NAMES[3:]
SMOKE = {"corpus-mnist-2", "nine-fixed-258", "gap-inverse-1021", "gap-clash-1021"}
SAME = ("insns", "loads", "stores", "read_B", "write_B", "left_B", "work_B",
        "work_read_B", "work_write_B", "dst_read_B", "dst_write_B", "bcc", "taken")


def band(case):
    return case.split("-")[1] if case.startswith("shade-") else gap.band(case)


def inputs(args, picked):
    for r, words in gap.inputs(args):
        if not args.smoke or r["case"] in SMOKE:
            yield r, words
    if args.offline or args.saved:
        for r in read(ROOT/"cases.csv"):
            if r["case"] in picked:
                yield r, None
    else:
        for r, words in screen.fixtures():
            if not args.smoke or int(picked[r["case"]]["tile"]) == 0:
                yield r, words


def jobs_for(args):
    picked = screen.select(read(screen.DEST))
    plan_ref = {(p["case"], p["method"]): p for p in read(gap.ROOT/"plans.csv")}
    prior = {p["case"]: p for p in read(gap.ROOT/"assign.csv")}
    if args.offline or args.saved:
        plan_ref.update({(p["case"], p["method"]): p for p in read(ROOT/"plans.csv")})
        prior.update({p["case"]: p for p in read(ROOT/"assign.csv")})
    jobs, plans, assignments = {}, [], []
    for r, words in inputs(args, picked):
        c, m = r["case"], int(r["m"])
        plan, short = peel.prepare(r, "prefix16", words, plan_ref)
        if words is None:
            a = prior[c]
        else:
            a = relay.assign(c, words, *relay.classify(words, plan), "profit")
        if c in picked:
            rule = picked[c]
            require(plan["sizes"] == rule["sizes"] and int(a["drop"]) == int(rule["drop"]), "screen drift "+c)
        else:
            require(all(str(v) == plan_ref[c, "prefix16"][k] for k, v in plan.items()), "changed plan "+c)
            require(all(str(v) == prior[c][k] for k, v in a.items()), "changed assignment "+c)
        require(r["band"] == band(c), "case group "+c)
        plans.append(plan)
        assignments.append(a)
        base = short["left_B"]
        groups = short["groups"]
        left = base+(m*groups-base)%4+(2*m if groups == 10 else 0)
        profit = relay.work(r, plan, a)
        require(profit["groups"] == 9, "table count "+c)
        tasks = {"wide-dag": dict(short, method="wide-dag", left_B=left, positive=0, negative=0), "profit": profit}
        size = profit["left_B"]+3*m-(m%2 if profit["positive"] else 0)
        tasks.update({name: dict(profit, method=name, left_B=size) for name in ORDERED})
        jobs[c] = None, r, tasks
        print(c, "checked", flush=True)
    expected = (SMOKE | {c for c, r in picked.items() if int(r["tile"]) == 0} if args.smoke else
                gap.nine.PUBLIC | set(gap.nine.EXTRA) | set(gap.EXTRA) | set(picked))
    require(set(jobs) == expected and len(plans) == len(expected), "shade roster")
    if not args.smoke:
        for file, rows in (("cases", (r for _, r, _ in jobs.values())), ("plans", plans), ("assign", assignments),
                           ("arm/work", (p for _, _, w in jobs.values() for p in w.values()))):
            output(ROOT/(file+".csv"), rows, args.check)
    return jobs


def controls(jobs, counts, names=NAMES, orders=ORDERED):
    votes.verify(jobs, counts, names)
    for c in jobs:
        for phase in ("setup", "full"):
            for k in (*SAME, "allocated_B"):
                require(counts[c, phase, "top2"][k] == counts[c, phase, "copy2"][k], f"duplicate {c} {phase} {k}")
        for key in SAME:
            require(len({counts[c, "full", x][key] for x in orders}) == 1, f"product changed {c} {key}")


def test(args, experiment, folder, jobs, names=NAMES, orders=ORDERED):
    if args.plan:
        return
    dest = folder/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"], r["phase"], r["method"]): r for r in rows}
        require(len(counts) == len(rows), "duplicate interval")
    else:
        counts, _, _ = measure(jobs, methods=names, replay=False, experiment=experiment, roster=names,
                               layout=peel.sf.corpus.signed.shape)
    controls(jobs, counts, names, orders)
    if not args.smoke:
        output(dest, counts.values(), args.check)
    print("checked", len(counts)//2, "products per direction")


if __name__ == "__main__":
    opts = peel.options(__doc__, "shade", NAMES)
    test(opts, "shade", ROOT, jobs_for(opts))
