"""Split each problem across four shuffled passes, retaining every raw batch."""
import argparse
import csv
import io
from pathlib import Path
import random
import subprocess

from entropy_report import check, REFS, FIELDS, INDEX_FIELDS
from residual_report import audit, save
from single import collect, ratio_stats


def experiment(study):
    if study in ("lanes", "index", "index-check"):
        cases = [(d, s) for d in ("uniform", "bell", "narrow", "coupled", "adjacent")
                 for s in ("384x1280x1", "384x4096x1")]
        cases += [("bell", s) for s in ("64x256x1", "1024x1024x3",
                                        "1024x1024x16", "4096x4096x1")]
        if study in ("index", "index-check"):
            methods = "idx,idxrows,idx3,idx4,idx5,idx6,idx7,idxgo,ans4sixteen,ans8sixteen,prefix,bytes"
            if study == "index-check":
                cases = [("uniform", "384x1280x1"), ("bell", "384x1280x1"),
                         ("narrow", "384x4096x1"), ("bell", "4096x4096x1"),
                         ("bell", "64x256x1"), ("adjacent", "384x4096x1"),
                         ("bell", "384x4096x1"), ("bell", "1024x1024x16")]
                return 20270107, cases, methods
            return 20270106, cases, methods
        methods = "ans4,ans8,ans4wide,ans8wide,ans4sixteen,ans8sixteen,prefix,bytes"
        return 20270105, cases, methods
    raise ValueError("unknown study")


def name(dist, shape):
    return shape+"-w4a8@2"+("-"+dist if dist != "uniform" else "")


def schedule(study):
    seed, cases, methods = experiment(study)
    for window in range(4):
        order = list(cases)
        random.Random(seed+window).shuffle(order)
        for pos, (dist, shape) in enumerate(order):
            yield dict(window=window, position=pos, case=name(dist, shape), dist=dist,
                       shape=shape, seed=seed, order=seed+100*(window+1)+pos, methods=methods)


def run(folder, program, study):
    plan = list(schedule(study))
    save(folder/"plan.csv", plan)
    raw = None
    with (folder/"raw.csv").open("x", encoding="utf8", newline="") as f:
        for job in plan:
            cmd = [str(program.resolve()), "-seed", str(job["seed"]), "-order", str(job["order"]),
                   "-pairs", "6", "-probe", "10ms", "-target", "20ms", "-rights", "2",
                   "-dist", job["dist"], "-cases", job["shape"], "-methods", job["methods"]]
            buf = subprocess.run(cmd, check=True, stdout=subprocess.PIPE, text=True).stdout
            records = csv.DictReader(io.StringIO(buf))
            if raw is None:
                raw = csv.DictWriter(f, ["window"]+records.fieldnames, lineterminator="\n")
                raw.writeheader()
            for r in records:
                if r["case"] != job["case"]:
                    raise ValueError("fixture differs from plan")
                raw.writerow(dict(window=job["window"], **r))
            f.flush()


def summaries(folder, study):
    with (folder/"plan.csv").open(newline="", encoding="utf8") as f:
        plan = list(csv.DictReader(f))
    expected = [{k: str(v) for k, v in j.items()} for j in schedule(study)]
    if plan != expected:
        raise ValueError("schedule changed")
    with (folder/"raw.csv").open(newline="", encoding="utf8") as f:
        groups = collect(csv.DictReader(f))
    if len(groups) != len(plan):
        raise ValueError("wrong number of experiments")
    cases, audits, grouped = {}, [], []
    for job in plan:
        key = job["case"], job["seed"], job["order"], "", ""
        block = groups[key]
        if len(block) != 12 or set(block[0, 0]) != set(job["methods"].split(",")):
            raise ValueError("incomplete pass")
        if any(r["window"] != job["window"] for v in block.values() for r in v.values()):
            raise ValueError("wrong window")
        check(key, block)
        audits.append(audit("window"+job["window"], key, block))
        cases.setdefault(key[0], []).append(block)
    combined, ratios = [], []
    for case, blocks in cases.items():
        # Each invocation calibrates independently. Pair ratios use durations
        # per product and never combine members from different invocations.
        joint = {(i+6*w, d): v for w, b in enumerate(blocks) for (i,d), v in b.items()}
        key = case, plan[0]["seed"], "", "", ""
        if len(joint) != 48:
            raise ValueError("incomplete windows")
        weights = check(key,joint)
        combined.append(audit(study, key, joint))
        methods = joint[0, 0]
        for method, refs in REFS.items():
            for ref in refs:
                if method not in methods or ref not in methods:
                    continue
                speeds = []
                for w, block in enumerate(blocks):
                    z = ratio_stats(block, method, ref)
                    grouped.append(dict(window=w, case=case, **z))
                    speeds.append(z["speed"])
                z = ratio_stats(joint, method, ref)
                r = methods[method]
                a = int(r["left_bytes"])
                work = int(r["scratch_bytes"])
                ratios.append(dict(suite=study, case=case, **z,
                                   min_window=min(speeds), max_window=max(speeds),
                                   left_bytes=a, right_bytes=r["right_bytes"],
                                   base_left_bytes=methods[ref]["left_bytes"],
                                   stored_bits=8*a/weights, working_bits=8*(a+work)/weights,
                                   ns_per_weight=z["time_ms"]*1e6/weights,
                                   **{f: r[f] for f in FIELDS+INDEX_FIELDS if f in r}))
    save(folder/"window-audit.csv", audits)
    save(folder/"windows.csv", grouped)
    save(folder/"audit.csv", combined)
    save(folder/"paired.csv", ratios)


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory", type=Path)
    ap.add_argument("--study", default="lanes")
    ap.add_argument("--run", type=Path, help="bitbench executable (omit to audit existing files)")
    args = ap.parse_args()
    if args.run:
        run(args.directory, args.run, args.study)
    summaries(args.directory, args.study)
