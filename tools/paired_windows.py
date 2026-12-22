"""Run shuffled windows without ever pairing samples across invocations."""
import csv
import io
import subprocess

from residual_report import audit, save
from single import collect, ratio_stats


def run(folder, program, plan, case_args, *, pairs=6, probe="10ms", target="20ms", rights=2):
    plan = list(plan)
    raw = None
    with (folder/"raw.csv").open("x", encoding="utf8", newline="") as f:
        save(folder/"plan.csv", plan)
        for job in plan:
            cmd = [str(program.resolve()), "-seed", str(job["seed"]), "-order", str(job["order"]),
                   "-pairs", str(pairs), "-probe", probe, "-target", target, "-rights", str(rights),
                   *case_args(job), "-methods", job["methods"]]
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


def summaries(folder, study, schedule, check, references, fields, *, pairs=6, windows=4):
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
        if len(block) != 2*pairs or set(block[0, 0]) != set(job["methods"].split(",")):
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
        joint = {(i+pairs*w, d): v for w, b in enumerate(blocks) for (i,d), v in b.items()}
        key = case, plan[0]["seed"], "", "", ""
        if len(blocks) != windows or len(joint) != 2*pairs*windows:
            raise ValueError("incomplete windows")
        weights = check(key, joint)
        combined.append(audit(study, key, joint))
        methods = joint[0, 0]
        for method, refs in references.items():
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
                                   **{f: r[f] for f in fields if f in r}))
    save(folder/"window-audit.csv", audits)
    save(folder/"windows.csv", grouped)
    save(folder/"audit.csv", combined)
    save(folder/"paired.csv", ratios)
