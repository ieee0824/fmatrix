"""Connect certified optima, measured ARM counts, L1 placements and paired M2 timings.

Works entirely from archived files. Do not infer time from instructions or fold
the two independent M2 observations into a single pass/fail selection.
"""
import argparse
from collections import Counter, deque
import csv
from datetime import datetime, timedelta
import gzip
import json

from armprobe.report import require
from chain_native import csv_text
from row_order import NAMES, REPORT
from row_shared import ORDERS

BASE = REPORT.parent
OUTPUT = REPORT/"overview.csv"


def clock_boundaries():
    """Within each run row_repeat checks every interval. Also check the gaps between runs."""
    end = None
    for study in ("row-order", "row-shared"):
        folder = BASE/("chain-"+study+"-native")
        for location in (folder, folder/"repeat"):
            with gzip.open(location/"raw.csv.gz", "rt", newline="") as f:
                fields = next(csv.reader(f))
                first, = csv.DictReader([next(f)], fieldnames=fields)
                last, = csv.DictReader(deque(f, maxlen=1), fieldnames=fields)
            start = datetime.fromisoformat(first["start"])
            require(end is None or end < start, "overlapping native runs")
            # Parsing truncates to microseconds. Round the end up with a
            # further microsecond of margin, even for sub-microsecond starts.
            end = datetime.fromisoformat(last["start"])+timedelta(
                microseconds=1+(int(last["wall_ns"])+999)//1000)


def table(file, *fields, select=None):
    out = {}
    with file.open(newline="") as f:
        for r in csv.DictReader(f):
            if select and not select(r):
                continue
            key = tuple(r[k] for k in ("case",)+fields)
            require(key not in out, f"duplicate {key} in {file}")
            out[key] = r
    return out


def plans():
    with gzip.open(REPORT/"shared-plans.jsonl.gz", "rt") as stream:
        for line in stream:
            rec = json.loads(line)
            yield rec["Name"], rec["Inputs"], dict(zip(ORDERS, rec["Plans"], strict=True))


def observed(rows, name, method, reference, label):
    r = rows[name, method, reference]
    return {label+"_"+k: r[k] for k in ("speed1", "speed2", "decision")}


def check_case(name, p, opt, arm, both, bal, q, layout, control, schedules):
    def cost(method, stat="insns", phase="full"):
        return int(q[name, method, phase][stat])

    def loop(method):
        return cost(method, phase="restore")-72

    def verify(test, field):
        require(test, name+": "+field)

    verify(all(control[k] == p[k] for k in ("suite", "case", "m", "k", "classes"))
           and control["references"] == p["refs"], "input")
    verify(all(int(control["both_"+key]) == cost("span", col) for key, col in
               (("B", "ref_B"), ("reads", "reads"), ("spans", "starts"))), "old span")
    verify(cost("gather", "reads") == int(p["refs"]), "independent gather")
    verify(all(cost(k, "reads") == int(p[k]) for k in ("fixed", "free")), "Go reference plans")
    verify(int(opt["lower"]) == int(opt["upper"]) == cost("min-refs", "reads")
           and opt["go_upper"] == p["free"] and opt["go_lower"] == p["lower"], "reference proof")
    verify(all(v["min_refs"] == opt["lower"] and v["min_insns"] == arm["min_insns"]
               for v in (arm, both, bal)), "independent optima")
    verify(loop("min-a32") == int(arm["min_insns"]) and loop("min-refs") == int(arm["ref_insns"])
           and loop("balanced") == int(bal["insns"]), "measured loop")
    verify(loop("tuned") == int(p["tuned"]) == min(int(p["natural"]), int(p["ordered"]))
           and loop("natural") == int(p["natural"]), "tuned choice")
    verify(int(both["joint"]) == int(both["witness_refs"] == both["min_refs"]
                                    and both["witness_insns"] == both["min_insns"]), "joint witness")

    ordered = ("fixed", "free", "natural", "tuned", "min-refs", "min-a32", "balanced")
    for method in NAMES+("min-refs", "min-a32", "balanced"):
        for phase in (("full",) if method in NAMES[:2] else ("full", "restore")):
            r = q[name, method, phase]
            verify(r["suite"] == p["suite"] and r["dst_read_B"] == "0"
                   and int(r["dst_write_B"]) == 16*int(p["m"]), "output traffic")
            verify(all(r[k] == q[name, method, "full"][k] for k in
                       ("bytes", "work_B", "ref_B", "reads", "starts")), "representation")
        if method in ordered:
            verify(cost(method, "bytes")-cost(method, "ref_B") ==
                   cost("span", "bytes")-cost("span", "ref_B")
                   and cost(method, "work_B") == cost("span", "work_B"), "fixed tables")
            verify(cost(method)-loop(method) == cost("tuned")-loop("tuned"), "fixed A32 cost")
            verify(cost(method, "reads") >= int(opt["lower"]) and loop(method) >= loop("min-a32")
                   and cost(method, "ref_B") >= int(bal["min_ref_B"]), "violated lower bound")
        if method in schedules:
            v = schedules[method]
            verify(v["Cost"] == loop(method) and (v["Reads"], v["Starts"], v["Bytes"]) ==
                   tuple(cost(method, k) for k in ("reads", "starts", "ref_B")), "native schedule")
    verify(int(bal["refs"]) == cost("balanced", "reads") and int(bal["ref_B"]) == cost("balanced", "ref_B"),
           "balanced stream")
    verify(8*int(bal["refs"]) <= 9*int(bal["min_refs"]) and 8*loop("balanced") <= 9*loop("min-a32")
           and 20*int(bal["ref_B"]) <= 21*int(bal["min_ref_B"]), "simultaneous bound")
    changed = int(schedules["tuned"]["Steps"] != schedules["natural"]["Steps"])
    verify(changed == int(loop("tuned") < loop("natural")), "negative control")
    verify(changed or layout["outcome"] == "equal", "identical schedules changed L1 misses")
    return dict(suite=p["suite"], case=name, m=p["m"], k=p["k"], classes=p["classes"],
                changed=changed, balanced_changed=int(schedules["balanced"]["Steps"] != schedules["tuned"]["Steps"]),
                fixed_refs=p["fixed"], free_refs=p["free"], min_refs=opt["lower"],
                tuned_refs=cost("tuned", "reads"), balanced_refs=bal["refs"], joint=both["joint"],
                min_plan_B=bal["min_ref_B"], tuned_plan_B=cost("tuned", "ref_B"), balanced_plan_B=bal["ref_B"],
                csr_left_B=cost("csr", "bytes"), csr_work_B=cost("csr", "work_B"),
                paired_left_B=cost("right-paired-8", "bytes"), paired_work_B=cost("right-paired-8", "work_B"),
                span_left_B=cost("span", "bytes"), tuned_left_B=cost("tuned", "bytes"),
                balanced_left_B=cost("balanced", "bytes"), common_work_B=cost("tuned", "work_B"),
                csr_full=cost("csr"), paired_full=cost("right-paired-8"), span_full=cost("span"),
                natural_full=cost("natural"), tuned_full=cost("tuned"), balanced_full=cost("balanced"),
                min_a32_full=cost("min-a32"), tuned_loop=loop("tuned"), balanced_loop=loop("balanced"),
                min_loop=loop("min-a32"), l1=layout["outcome"], l1_least_saved=layout["min_saved"],
                l1_most_saved=layout["max_saved"])


def overview():
    key_files = ("plans.csv", "bounds.csv", "arm-optimum/plans.csv", "joint-optimum/plans.csv",
                 "balanced/plans.csv")
    tables = [table(REPORT/file) for file in key_files]
    inputs = table(BASE/"chain-scans"/"controls.csv")
    layouts = table(REPORT/"alignment"/"matched"/"paired.csv", select=lambda r: r["phase"] == "full")
    require(len(inputs) == 90 and all(t.keys() == inputs.keys() for t in tables+[layouts]), "case sets")
    q = {}
    for file in ("qemu.csv", "arm-optimum/qemu.csv", "balanced/qemu.csv"):
        extra = table(REPORT/file, "method", "phase")
        require(q.keys().isdisjoint(extra), "duplicate guest run")
        q.update(extra)
    require(len(q) == 90*22, "guest count")
    original = table(BASE/"chain-row-order-native"/"paired.csv", "method", "reference")
    folder = BASE/"chain-row-shared-native"
    shared = table(folder/"paired.csv", "method", "reference")
    replication = table(folder/"replication"/"paired.csv", "method", "reference")
    for name, digest, schedules in plans():
        key = (name,)
        control = inputs.pop(key)
        require(digest == control["inputs"], "schedule hash")
        case = check_case(name, *(t[key] for t in tables), q, layouts[key], control, schedules)
        for r, meth, ref, label in (
            (original, "tuned", "span", "original_span"),
            (original, "tuned", "csr", "original_csr"),
            (original, "tuned", "right-paired-8", "original_paired"),
            (shared, "tuned", "span", "shared_span"),
            (shared, "tuned", "natural", "shared_natural"),
            (shared, "balanced", "tuned", "shared_balanced"),
            (replication, "tuned", "span", "replication_span"),
            (replication, "tuned", "natural", "replication_natural"),
            (replication, "balanced", "tuned", "replication_balanced"),
        ):
            case.update(observed(r, name, meth, ref, label))
        yield case
    require(not inputs, "missing plans")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    clock_boundaries()
    rows = list(overview())
    text = csv_text(rows)
    if args.check:
        require(OUTPUT.read_text() == text, "overview changed")
    else:
        OUTPUT.write_text(text)
    for a, b in (("free_refs", "min_refs"), ("tuned_loop", "min_loop"), ("balanced_refs", "min_refs"),
                 ("balanced_loop", "min_loop"), ("balanced_plan_B", "min_plan_B")):
        print(a, "optimal", sum(int(r[a]) == int(r[b]) for r in rows), "/", len(rows))
    print("joint", sum(int(r["joint"]) for r in rows), "of", len(rows))
    print("matched L1 when order changes", Counter(r["l1"] for r in rows if r["changed"]))


if __name__ == "__main__":
    main()
