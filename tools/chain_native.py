"""Verify and run the pre-registered M2 studies on 24, 38 or 50 PMM1 inputs."""
import argparse
import csv
import hashlib
import io
from pathlib import Path
import random
import subprocess
import sys

from armprobe import chain_inputs as ci, cover_cases
from armprobe.report import require
import chain_opcodes


ROOT = Path(__file__).resolve().parents[1]
FIXTURES = ROOT/"build"/"chain-native-inputs"
PROGRAM = ROOT/"build"/"chainbench"
OUT = ROOT/"results"/"chain-native"
MODES = ("core", "fresh", "first", "rotate", "issue")
ALL_MODES = MODES+("confirm","zip")
LONG = ("issue","confirm","zip")
ZIP = ("dense","csr","local-chain","local-cover","csr3","zip-words","zip-four","zip-eight")
CONFIRM = ("dense","csr","local-two","local-chain","local-cover",
           "serial-two","serial-chain","cover-generic","sgemm")
PAIRS, WINDOWS = 6, 4
CORE = ("serial", "renamed", "staged", "paired", "ahead")
METHODS = ("dense", "csr", "local-ops", "local-patch", "local-two", "local-chain",
           "local-two-bytes", "local-chain-bytes")


def methods(mode):
    if mode == "zip":
        return ZIP
    if mode == "confirm":
        return CONFIRM
    if mode == "issue":
        return CORE+("stride","scaled","split","extract")
    return CORE if mode == "core" else METHODS if mode == "first" else METHODS+("sgemm",)


def pairs(mode):
    return 18 if mode in LONG else PAIRS


def suites(mode):
    out = ("chain","shuffle")
    if mode in ("confirm","zip"):
        out += ("public","coverwide")
    if mode == "zip":
        out += ("zipcase",)
    return out


def archive(mode=None):
    out = {}
    confirm = mode in ("confirm","zip")
    folders = ["chain-cover" if confirm else "chain-stream"]
    if mode=="zip":
        folders.append("chain-slots")
    wanted = suites(mode)
    for folder in folders:
        with (ROOT/"results"/folder/"summary.csv").open() as stream:
            for r in csv.DictReader(stream):
                if r["suite"] in wanted:
                    group = out.setdefault(r["case"], {})
                    require(r["method"] not in group, "repeated method in archive")
                    group[r["method"]] = r
    count = {"confirm":38, "zip":50}.get(mode,24)
    require(len(out)==count and all(len(g)==25+confirm for g in out.values()), "archived controls")
    return out


def schedule(mode):
    idx = ALL_MODES.index(mode)
    cases = sorted(archive(mode))
    out = []
    for window in range(WINDOWS):
        order = list(cases)
        random.Random(251225+103*idx+window).shuffle(order)
        for j, name in enumerate(order):
            seed = 49170000+10000*idx+100*window+j
            out.append(dict(window=window, case=name, mode=mode, order_seed=seed))
    return out


def command(program, name, mode, seed):
    return [str(program.resolve()), "-input", str(FIXTURES/(name+".pmm1")), "-mode", mode,
            "-pairs", str(pairs(mode)), "-order", str(seed), "-target", "8ms",
            "-probe", "5ms" if mode in LONG else "3ms", "-blas"]


def prepare(program,study=None):
    chain_opcodes.audit(program, extended=True)
    if study=="zip":
        chain_opcodes.audit_zip(program)
    known, seen = archive(study), set()
    FIXTURES.mkdir(parents=True, exist_ok=True)
    for suite in suites(study):
        for p in cover_cases.problems(suite):
            (FIXTURES/(p.case+".pmm1")).write_bytes(ci.pack([p]))
            ref = known[p.case]["dense"]
            for mode in ((study,) if study else MODES):
                row = subprocess.check_output(command(program, p.case, mode, 0)+["-check"], text=True)
                require(row.split() == [p.case, mode, ref["m"], ref["k"], ref["n"],
                                        str(len(methods(mode))), ref["inputs"], ref["answer"]],
                        f"incorrect operand or result {mode} {p.case}")
            seen.add(p.case)
    require(seen == set(known), "missing preflight")
    print(f"Verified {len(seen)} inputs and every expected answer.")


def csv_text(rows):
    buf = io.StringIO()
    writer = csv.DictWriter(buf, fieldnames=list(rows[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
    return buf.getvalue()


def run(program, out, mode):
    folder = out/mode
    jobs = schedule(mode)
    folder.mkdir(parents=True, exist_ok=False)
    (folder/"plan.csv").write_text(csv_text(jobs))
    print(mode, "program SHA256", hashlib.sha256(program.read_bytes()).hexdigest(), file=sys.stderr, flush=True)
    with (folder/"raw.csv").open("x", newline="") as stream:
        writer = None
        for i, job in enumerate(jobs):
            text = subprocess.check_output(command(program, job["case"], mode, job["order_seed"]), text=True)
            reader = csv.DictReader(io.StringIO(text))
            if writer is None:
                writer = csv.DictWriter(stream, ["window"]+reader.fieldnames, lineterminator="\n")
                writer.writeheader()
            rows = list(reader)
            require(len(rows)==2*pairs(mode)*len(methods(mode)) and all(
                row["case"]==job["case"] and row["mode"]==mode and
                int(row["order_seed"])==job["order_seed"] for row in rows), "wrong batch")
            writer.writerows(dict(window=job["window"], **r) for r in rows)
            stream.flush()
            if (i+1)%6==0:
                print(mode, i+1, "/", len(jobs), file=sys.stderr, flush=True)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--program", type=Path, default=PROGRAM)
    p.add_argument("--dir", type=Path, default=ROOT/"build"/"chain-native")
    p.add_argument("--prepare", action="store_true")
    p.add_argument("--prepare-confirm", action="store_true")
    p.add_argument("--prepare-zip", action="store_true")
    p.add_argument("--run", choices=ALL_MODES, nargs="+", default=[])
    args = p.parse_args()
    if args.prepare:
        prepare(args.program)
    if args.prepare_confirm:
        prepare(args.program, "confirm")
    if args.prepare_zip:
        prepare(args.program, "zip")
    if args.run:
        chain_opcodes.audit(args.program, extended=any(x in LONG for x in args.run))
        if "zip" in args.run:
            chain_opcodes.audit_zip(args.program)
    for mode in args.run:
        run(args.program, args.dir, mode)


if __name__ == "__main__":
    main()
