"""Compare the direction of guest instruction changes with paired host timings."""
import argparse
from collections import Counter
import csv

from armprobe.report import require
import chain_native as cn
import chain_native_report as paired
import contest_budget as budget
import contest_common as cm
import contest_native as bench
import contest_native_report as host
import repeat_controls as repeat
import scan_common as sc


FOLDER = cm.RESULTS/"chain-portability"
PAIRS = {
    "contest": (("right-paired-8", "csr"), ("right-paired-8", "dense"),
                ("palette", "csr"), ("gather-paired", "csr"),
                ("partial", "gather-paired"), ("refpack", "gather-paired"),
                ("spacing-min", "spacing-control"), ("route-compact", "csr")),
    "scans": (("scan-both", "gather-paired"),),
    "rebase": (("route-rebase", "route-compact"),),
    "raw": (("modal-min", "modal-direct"), ("flex-run", "flex-four")),
    "joint": (("joint-exact", "modal-min"), ("joint-exact", "flex-run")),
    "scale": (("scale-gpr", "scale-lut"), ("scale-lut", "scale-pos"),
              ("scale-pos", "ones-or-csr")),
    "cut": (("cut-dp256", "cut-256"), ("cut-sorted", "cut-dp256")),
    "share": (("share-256", "cut-dp256"), ("share-traffic", "share-256"),
              ("share-ordered-traffic", "share-traffic")),
    "price": (("share-choice", "share-a32"), ("share-a32", "share-traffic")),
    "offers": (("row-choice", "prune-choice"), ("cap-near", "row-choice")),
    "bag": (("bag-sorted", "bag-sequence"), ("bag-runs", "bag-sorted")),
    "mixbag": (("mix-split", "mix-steps"), ("mix-split", "bag-runs"),
               ("mix-bytes", "mix-split"), ("mix-split", "dense")),
}


def inventory():
    totals = []
    require(set(PAIRS) == set(bench.SEEDS)-{"guard", "cursor"} and sum(map(len, PAIRS.values())) == 32, "comparison count")
    for study, pairs in PAIRS.items():
        shared = set(bench.names(study, False)) & set(bench.names(study))
        require(len(set(pairs)) == len(pairs) and all(a != b and {a, b} <= shared for a, b in pairs),
                "bad pair in "+study)
        refs = bench.archive(study)
        problems = len(list(repeat.unique(refs)))
        for a, b in pairs:
            totals.append(dict(study=study, method=a, reference=b, inputs=len(refs), problems=problems,
                               prior=int(study in ("contest", "scans", "rebase"))))
    return cn.csv_text(totals)


def guest(folder, study, refs):
    names = set(bench.names(study, False))
    cases = {name: {} for name in refs}
    with (folder/"summary.csv").open() as stream:
        for row in csv.DictReader(stream):
            name, method = row["case"], row["method"]
            require(name in refs and method in names and method not in cases[name], "unexpected guest row")
            require(all(row[k] == str(refs[name][k]) for k in repeat.DATA), "different operands")
            cases[name][method] = row
    require(all(set(r) == names for r in cases.values()), "missing guest row")
    return cases


def direction(cost, reference):
    require(cost > 0 and reference > 0, "expected positive instruction counts")
    if 20*reference >= 21*cost:
        return "method"
    if 20*cost >= 21*reference:
        return "reference"
    return "close"


def winner(a, b):
    require((a["passed"], a["enough"]) == (b["passed"], b["enough"]), "asymmetric load filter")
    if not a["enough"]:
        return "low"
    first, second = budget.strong(a), budget.strong(b)
    require(not (first and second), "two stable winners")
    return "method" if first else "reference" if second else "weak"


def compare(case, study, name, a, b, rows, blocks):
    x, y = rows[a], rows[b]
    p = paired.measure(blocks, a, b, include_thread=True)
    q = paired.measure(blocks, b, a, include_thread=True)
    cost, base = int(x["fresh_insns"]), int(y["fresh_insns"])
    return dict(study=study, suite=case["suite"], case=name, method=a, reference=b,
                insns=cost, ref_insns=base, insns_ratio=f"{base/cost:.8f}",
                a32_B=x["left_work_B"], ref_a32_B=y["left_work_B"],
                host_B=int(p["left_B"])+int(p["work_B"]), ref_host_B=int(q["left_B"])+int(q["work_B"]),
                **{k: p[k] for k in ("speed", "thread_speed", "stable", "min_window", "passed", "enough")},
                reverse_speed=q["speed"], reverse_stable=q["stable"], reverse_min_window=q["min_window"],
                guest=direction(cost, base), host=winner(p, q))


def summarize(rows):
    decided, close = Counter(), Counter()
    for r in rows:
        x, y = r["guest"], r["host"]
        if x == "close":
            close[y] += 1
        else:
            decided[y if y in ("weak", "low") else ("agree" if x == y else "opposite")] += 1
    require(decided.total()+close.total() == len(rows), "missing direction")
    return dict(**{k: rows[0][k] for k in ("study", "method", "reference")}, problems=len(rows),
                guest_gap=decided.total(), **{k: decided[k] for k in ("agree", "opposite", "weak", "low")},
                guest_close=close.total(),
                **{"close_"+k: close[k] for k in ("method", "reference", "weak", "low")})


def render(studies=tuple(PAIRS)):
    records, groups = [], []
    for study in studies:
        refs = bench.archive(study)
        cases = guest(sc.folder(study), study, refs)
        timings = host.load(sc.folder(study, True), refs, study)
        unique = [name for _, name in repeat.unique(refs)]
        for a, b in PAIRS[study]:
            rows = [compare(refs[k], study, k, a, b, cases[k], timings[k]) for k in unique]
            records.extend(rows)
            groups.append(summarize(rows))
    return {"paired.csv": cn.csv_text(records), "totals.csv": cn.csv_text(groups)}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--plan", action="store_true")
    args = p.parse_args()
    files = {"plan.csv": inventory()}
    if not args.plan:
        files.update(render())
    if not args.check:
        FOLDER.mkdir(parents=True, exist_ok=True)
    for file, data in files.items():
        path = FOLDER/file
        if args.check:
            require(path.read_text() == data, "different cross-CPU comparison "+file)
        else:
            path.write_text(data)


if __name__ == "__main__":
    main()
