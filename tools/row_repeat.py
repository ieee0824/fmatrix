"""Keep every case in both independently timed runs, with no pooling or substitution."""
import argparse
from collections import defaultdict
import csv
from datetime import datetime
import io
from pathlib import Path
from statistics import median

from armprobe.report import require
import chain_native as cn
import contest_native_report as native
import row_order
import scan_common as sc


def load(folder, mode):
    files = native.render(folder, mode)
    for name, text in files.items():
        require((folder/name).read_text() == text, "different native report "+name)
    clock, = csv.DictReader(io.StringIO(files["clock.csv"]))
    by_key = {}
    for r in csv.DictReader(io.StringIO(files["comparisons.csv"])):
        key = (r["case"], r["method"], r["reference"])
        require(key not in by_key, "duplicate comparison")
        by_key[key] = r
    return clock, by_key


def compare(primary, repeat, mode="row-order"):
    for name in ("program.sha256", "plan.csv"):
        require((primary/name).read_bytes() == (repeat/name).read_bytes(), "different "+name)
    first, a = load(primary, mode)
    last, b = load(repeat, mode)
    if mode == "row-shared":
        with (row_order.REPORT/"plans.csv").open() as f:
            switched = {row["case"]: row["natural"] != row["tuned"] for row in csv.DictReader(f)}
        require(len(switched) == 90 and sum(switched.values()) == 13, "changed order roster")
    require(datetime.fromisoformat(first["last_start"]) < datetime.fromisoformat(last["first_start"]),
            "overlap between repetitions")
    require(a.keys() == b.keys(), "comparison set changed")
    result = []
    groups = defaultdict(list)
    for key, x in a.items():
        name, method, ref = key
        y = b[key]
        require(all(x[t] == y[t] for t in ("suite", "left_B", "ref_left_B", "work_B", "ref_work_B")),
                "different representation")
        d1, d2 = x["decision"], y["decision"]
        d = "unresolved"
        if d1 == d2 and d1 in ("faster", "slower"):
            d = d1
        elif {d1, d2} == {"faster", "slower"}:
            d = "reversal"
        r = dict(suite=x["suite"], case=name, method=method, reference=ref, decision=d,
                 speed1=x["speed"], speed2=y["speed"], minimum=min(x["speed"], y["speed"], key=float),
                 maximum=max(x["speed"], y["speed"], key=float),
                 passed1=x["passed"], passed2=y["passed"], windows1=x["windows"], windows2=y["windows"],
                 decision1=d1, decision2=d2)
        result.append(r)
        cohorts = [{"row-public": "all24", "row-groups": "all15", "row-compact": "all19", "row-spread": "all19", "row-match": "all15", "row-quota": "all15", "row-series": "all2"}.get(mode, "all90"), x["suite"]]
        if mode == "row-shared":
            cohorts.append("changed13" if switched[name] else "identical77")
        if x["suite"] in ("public", "heldout"):
            cohorts.append("public10")
        for cohort in cohorts:
            groups[cohort, method, ref].append((r, x, y))
    aggregate = []
    for (cohort, method, ref), rows in sorted(groups.items()):
        totals = dict(suite=cohort, method=method, reference=ref, cases=len(rows))
        for i in (1, 2):
            for stat in ("speed", "thread_speed", "stable", "strict", "forward", "reverse"):
                values = [float(v[i][stat]) for v in rows if v[i][stat] != "NA"
                          and (stat != "stable" or v[i]["enough"] == "1")]
                totals[stat+str(i)] = f"{median(values):.8f}" if values else "NA"
            totals["supported"+str(i)] = sum(int(v[i]["enough"]) for v in rows)
            totals["passed"+str(i)] = sum(int(v[i]["passed"]) for v in rows)
            for tag in ("faster", "slower"):
                totals[tag+str(i)] = sum(v[i]["decision"] == tag for v in rows)
        totals["both_supported"] = sum(x["enough"] == y["enough"] == "1" for _, x, y in rows)
        for tag in ("faster", "slower", "unresolved", "reversal"):
            totals[tag] = sum(v[0]["decision"] == tag for v in rows)
        aggregate.append(totals)
    return {"paired.csv": cn.csv_text(result), "repeated.csv": cn.csv_text(aggregate)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", type=Path)
    parser.add_argument("--mode", choices=("row-order", "row-shared", "row-public", "row-groups", "row-compact", "row-spread", "row-match", "row-quota", "row-series"), default="row-order")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    args.dir = args.dir or sc.folder(args.mode, True)
    for name, text in compare(args.dir, args.dir/"repeat", args.mode).items():
        path = args.dir/name
        if args.check:
            require(path.read_text() == text, "different "+name)
        else:
            path.write_text(text)


if __name__ == "__main__":
    main()
