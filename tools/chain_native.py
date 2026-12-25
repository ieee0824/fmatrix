"""Verify and run the pre-registered M2 studies on up to 66 PMM1 inputs."""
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
ALL_MODES = MODES+("confirm","zip","cells","pairs","octets","frames","base8")
LONG = ("issue","confirm","zip","cells","pairs","octets","frames","base8")
BASE8 = ("index-12","frame-8","split-12","base-8")
FRAMES = ("words-8","index-12","frame-4","frame-8")
OCTETS = ("words-4","words-8","index-16","index-12")
PANEL = ("dense","csr","local-chain","local-pairs")
PUBLIC = PANEL+tuple("first-"+t for t in PANEL)+("csr3","zip-words8")
CELLS = ("dense","local-chain","csr3","zip-words","zip-four","zip-eight","zip-words8","vote-one","vote-16","vote-4")
ZIP = ("dense","csr","local-chain","local-cover","csr3","zip-words","zip-four","zip-eight")
CONFIRM = ("dense","csr","local-two","local-chain","local-cover",
           "serial-two","serial-chain","cover-generic","sgemm")
PAIRS, WINDOWS = 6, 4
CORE = ("serial", "renamed", "staged", "paired", "ahead")
METHODS = ("dense", "csr", "local-ops", "local-patch", "local-two", "local-chain",
           "local-two-bytes", "local-chain-bytes")


def methods(mode):
    if mode=="base8":
        return BASE8
    if mode=="frames":
        return FRAMES
    if mode=="octets":
        return OCTETS
    if mode=="pairs":
        return PUBLIC
    if mode=="cells":
        return CELLS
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
    if mode in ("pairs","octets","frames","base8"):
        return suites("cells")
    out = ("chain","shuffle")
    if mode in ("confirm","zip","cells"):
        out += ("public","coverwide")
    if mode in ("zip","cells"):
        out += ("zipcase",)
    if mode=="cells":
        out += tuple(cover_cases.VOTES)
    return out


def archive(mode=None):
    if mode in ("octets","frames","base8"):
        names = methods(mode)
        controls = archive("cells")
        data = {name:{"dense":g["dense"]} for name,g in controls.items()}
        with (ROOT/"results"/("chain-"+mode)/"summary.csv").open() as f:
            for r in csv.DictReader(f):
                if r["suite"] in ("octetedge","frameedge","baseedge"):
                    continue
                g = data[r["case"]]
                require(r["method"] not in g and r["method"] in names and
                        all(r[t]==g["dense"][t] for t in ("inputs","answer","suite")),"octet baseline")
                g[r["method"]]=r
        require(all(set(g)==set(names+("dense",)) for g in data.values()),"missing octet trials")
        return data
    if mode=="pairs":
        controls = archive("cells")
        with (ROOT/"results"/"chain-pairs-aligned"/"summary.csv").open() as stream:
            for r in csv.DictReader(stream):
                case = r["case"]
                if case not in controls:
                    continue
                group = controls[case]
                if r["method"]=="local-pairs":
                    require("local-pairs" not in group,"duplicate QEMU pair plan")
                    group["local-pairs"] = r
                else:
                    base = group[r["method"]]
                    require(all(r[k]==base[k] for k in ("suite","inputs","answer","retained_B","work_B")),
                            "QEMU control changed")
        require(all("local-pairs" in g and g["local-pairs"]["inputs"]==g["dense"]["inputs"] and
                    g["local-pairs"]["answer"]==g["dense"]["answer"] for g in controls.values()),
                "incomplete pair reference")
        return controls
    out = {}
    confirm = mode in ("confirm","zip","cells")
    folders = ["chain-cover" if confirm else "chain-stream"]
    if mode in ("zip","cells"):
        folders.append("chain-slots")
    if mode=="cells":
        folders.append("chain-votes")
    wanted = suites(mode)
    for folder in folders:
        with (ROOT/"results"/folder/"summary.csv").open() as stream:
            for r in csv.DictReader(stream):
                if r["suite"] in wanted:
                    group = out.setdefault(r["case"], {})
                    require(r["method"] not in group, "repeated method in archive")
                    group[r["method"]] = r
    count = {"confirm":38, "zip":50,"cells":66}.get(mode,24)
    require(len(out)==count and all(len(g)==25+confirm for g in out.values()), "archived controls")
    return out


def cell_reference():
    """Exact per-case geometry and every matching used by the ARMv6 guest."""
    data = {}
    with (ROOT/"results"/"chain-cells"/"summary.csv").open() as f:
        for r in csv.DictReader(f):
            k = r["case"],r["method"]
            require(k not in data,"duplicate choice reference")
            data[k] = r
    expected = {(case,method) for case in archive("cells")
                for method in ("natural","vote-one","vote-16","vote-4")}
    require(data.keys()==expected,"missing ARMv6 cell choices")
    return data


def cell_record(data,name,method):
    return data[name,"natural" if method.startswith("zip-") else method]


def check_cells(lines,data,name):
    require(len(lines)==len(CELLS[3:]),"wrong number of matchings")
    for line,method in zip(lines,CELLS[3:],strict=True):
        r = cell_record(data,name,method)
        require(line.split()==[method,r["groups"],r["retained_B"],str(int(r["work_B"])//2),
                               r["codes"]],f"{name}: {method} differs from ARMv6")


def panel_reference(group,method):
    name = method.removeprefix("first-")
    base = group[{"zip-words8":"local-chain","csr3":"csr"}.get(name,name)]
    left = int(base["retained_B"])-(int(base["nnz"]) if name=="csr3" else 0)
    return left,int(base["work_B"])//2,int(base.get("tag_B",0))


def check_public(lines,group):
    require(len(lines)==len(PUBLIC),"wrong number of public plans")
    for line,method in zip(lines,PUBLIC,strict=True):
        info = panel_reference(group,method)
        require(line.split()==[method,*map(str,info)],"different ARMv6 plan: "+method)


def check_octets(lines,group,mode="octets"):
    names = methods(mode)
    field = "groups" if mode in ("frames","base8") else "groups8"
    require(len(lines)==len(names),"missing octet result")
    for line,method in zip(lines,names,strict=True):
        r = group[method]
        require(line.split()==[method,r["retained_B"],str(int(r["work_B"])//2),r[field],r["checksum"]],
                "different ARMv6 compressed stream "+method)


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
    if study in ("zip","cells","pairs"):
        chain_opcodes.audit_zip(program,study in ("cells","pairs"))
    if study in ("octets","frames","base8"):
        chain_opcodes.audit_octets(program)
    if study=="base8":
        chain_opcodes.audit_base8(program)
    if study in ("frames","base8"):
        chain_opcodes.audit_frames(program)
    choices = cell_reference() if study=="cells" else None
    known, seen = archive(study), set()
    FIXTURES.mkdir(parents=True, exist_ok=True)
    for suite in suites(study):
        for p in cover_cases.problems(suite):
            (FIXTURES/(p.case+".pmm1")).write_bytes(ci.pack([p]))
            ref = known[p.case]["dense"]
            for mode in ((study,) if study else MODES):
                row = subprocess.check_output(command(program, p.case, mode, 0)+["-check"], text=True)
                first,*details = row.splitlines()
                require(first.split() == [p.case, mode, ref["m"], ref["k"], ref["n"],
                                        str(len(methods(mode))), ref["inputs"], ref["answer"]],
                        f"incorrect operand or result {mode} {p.case}")
                if mode=="cells":
                    check_cells(details,choices,p.case)
                elif mode=="pairs":
                    check_public(details,known[p.case])
                elif mode in ("octets","frames","base8"):
                    check_octets(details,known[p.case],mode)
                else:
                    require(not details,"unexpected preflight details")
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
    p.add_argument("--prepare-cells", action="store_true")
    p.add_argument("--prepare-pairs", action="store_true")
    p.add_argument("--prepare-base8",action="store_true")
    p.add_argument("--prepare-frames",action="store_true")
    p.add_argument("--prepare-octets", action="store_true")
    p.add_argument("--run", choices=ALL_MODES, nargs="+", default=[])
    args = p.parse_args()
    if args.prepare:
        prepare(args.program)
    if args.prepare_confirm:
        prepare(args.program, "confirm")
    if args.prepare_zip:
        prepare(args.program, "zip")
    if args.prepare_cells:
        prepare(args.program, "cells")
    if args.prepare_pairs:
        prepare(args.program,"pairs")
    if args.prepare_base8:
        prepare(args.program,"base8")
    if args.prepare_frames:
        prepare(args.program,"frames")
    if args.prepare_octets:
        prepare(args.program,"octets")
    if args.run:
        if "base8" in args.run:
            chain_opcodes.audit_base8(args.program)
        if "frames" in args.run or "base8" in args.run:
            chain_opcodes.audit_frames(args.program)
        if set(args.run)&{"octets","frames","base8"}:
            chain_opcodes.audit_octets(args.program)
        chain_opcodes.audit(args.program, extended=any(x in LONG for x in args.run))
        if set(args.run)&{"zip","cells","pairs"}:
            chain_opcodes.audit_zip(args.program,bool(set(args.run)&{"cells","pairs"}))
    for mode in args.run:
        run(args.program, args.dir, mode)


if __name__ == "__main__":
    main()
