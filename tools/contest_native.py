"""Preflight or time the exact native contest. One process at a time."""
import argparse
import csv
import gzip
import hashlib
import io
import os
from pathlib import Path
import random
import subprocess
import sys

from armprobe.report import require
import chain_native as cn
import contest_common as cm
import factor_inputs
import single

PROGRAM = cm.ROOT/"build"/"contest"
DRAFT = cm.ROOT/"build"/"contest-native"
PAIRS, WINDOWS = 6, 4
HEADER = ("start pair pass position method reps wall_ns cpu_ns probe_reps pre_ns post_ns thread_ns "
          "case mode order_seed m k n products inputs answer left_B work_B groups cap goarch").split()


def schedule(refs):
    jobs = []
    for window in range(WINDOWS):
        rng = random.Random(26214401+window)
        cases = sorted(refs)
        rng.shuffle(cases)
        for name in cases:
            jobs.append(dict(window=window, case=name, order_seed=rng.getrandbits(63)))
    require(len({j["order_seed"] for j in jobs}) == len(jobs), "repeated seed")
    return jobs


def command(program, name):
    return [program, "-mode", "contest", "-input", cm.FIXTURES/(name+".pmm1")]


def preflight(program):
    refs = cm.archive(write_extra=True)
    expected = cm.expected(refs)
    plans = {}
    for name, r in sorted(refs.items()):
        raw = (cm.FIXTURES/(name+".pmm1")).read_bytes()
        factor_inputs.check(raw, r)
        text = subprocess.check_output(command(program, name)+["-check"], text=True)
        header, *detail = text.splitlines()
        require(header.split() == [name, "contest", str(r["m"]), str(r["k"]), "4",
                                   str(len(cm.NAMES)), r["inputs"], r["answer"]], "incorrect product")
        plan = {}
        for mode, line in zip(cm.NAMES, detail, strict=True):
            method, left, work, reserved, checksum = line.split()
            require(method == mode and reserved == checksum == "0", "wrong native methods")
            plan[method] = int(left), int(work)
        cm.check_sizes(plan, expected[name], name)
        require(plan["factor-paired"] == plan["gather-paired"], "different dictionary")
        plans[name] = plan
    print(f"checked {len(plans)} cases, {len(plans)*len(cm.NAMES)} products, "
          f"{len(cm.NAMES)*sum(4*int(r['m']) for r in refs.values())} outputs", file=sys.stderr, flush=True)
    return refs, plans


def validate(job, rows, r, plans=None):
    require(len(rows) == 2*PAIRS*len(cm.NAMES), "batch length")
    name = job["case"]
    for row in rows:
        require(list(row) == HEADER and all(row.values()) and row["case"] == name and
                row["mode"] == "contest" and row["goarch"] == "arm64" and
                int(row["order_seed"]) == job["order_seed"] and row["products"] == "1" and
                row["cap"] == row["groups"] == "0" and row["method"] in cm.NAMES and
                all(row[k] == str(r[k]) for k in ("m", "k", "n", "inputs", "answer")),
                "wrong trial: "+name)
        if plans is not None:
            require((int(row["left_B"]), int(row["work_B"])) == plans[name][row["method"]],
                    "plan differs from preflight")
    groups = single.collect(rows)
    key = (name, "", str(job["order_seed"]), "", "")
    require(set(groups) == {key} and set(groups[key][0, 0]) == set(cm.NAMES)
            and len(groups[key]) == 2*PAIRS, "missing group")
    return groups[key]


def run(program, folder):
    refs, plans = preflight(program)
    jobs = schedule(refs)
    folder.mkdir(parents=True, exist_ok=False)
    (folder/"plan.csv").write_text(cn.csv_text(jobs))
    sha = hashlib.sha256(program.read_bytes()).hexdigest()
    (folder/"program.sha256").write_text(sha+"  contest\n")
    print("executable", sha, file=sys.stderr, flush=True)
    with (folder/"raw.csv.gz").open("xb") as raw, gzip.GzipFile(
            filename="", fileobj=raw, mode="wb", mtime=0) as zipped, io.TextIOWrapper(
                zipped, encoding="utf-8", newline="") as stream:
        writer = csv.DictWriter(stream, ["window"]+HEADER, lineterminator="\n")
        writer.writeheader()
        for i, job in enumerate(jobs, 1):
            name = job["case"]
            args = command(program, name)+["-order", str(job["order_seed"]), "-pairs", str(PAIRS),
                                           "-target", "5ms", "-probe", "2ms"]
            text = subprocess.check_output(args, env=dict(os.environ, GOMAXPROCS="1"), text=True)
            rows = list(csv.DictReader(io.StringIO(text)))
            validate(job, rows, refs[name], plans)
            writer.writerows(dict(window=job["window"], **r) for r in rows)
            stream.flush()
            if i % 5 == 0:
                print(i, "/", len(jobs), name, file=sys.stderr, flush=True)
    require(hashlib.sha256(program.read_bytes()).hexdigest() == sha, "changed executable")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--program", type=Path, default=PROGRAM)
    p.add_argument("--dir", type=Path, default=DRAFT)
    p.add_argument("--prepare", action="store_true", help="also regenerate the 82 earlier fixtures")
    p.add_argument("--run", action="store_true", help="time all four windows in a new directory")
    args = p.parse_args()
    if args.prepare:
        factor_inputs.write()
    if args.run:
        run(args.program, args.dir)
    else:
        preflight(args.program)


if __name__ == "__main__":
    main()
