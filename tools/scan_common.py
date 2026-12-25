"""Additional fixed PMM1 samples and controls, independent of the first contest."""
from collections import Counter
import csv
import struct

from armprobe import scans
from armprobe.report import require
import contest_common as cm
import factor_inputs


def archive(mode, write=False):
    rebase = mode == "rebase"
    require(mode in ("scans", "rebase"), "bad follow-up")
    refs = {} if rebase else cm.archive(write)
    data, meta = scans.series("rebase" if rebase else "scanedge")
    pos = 32
    for row in meta:
        n, = struct.unpack_from("<I", data, pos)
        raw = bytearray(32)+data[pos:pos+n]
        struct.pack_into("<3I", raw, 0, scans.pc.MAGIC, len(raw), 1)
        name = row["case"]
        require(name not in refs, "duplicate name")
        refs[name] = row
        factor_inputs.check(raw, row)
        if write:
            dest = cm.FIXTURES/(name+".pmm1")
            if name == "crossed-three-segments" and dest.exists():
                require(raw == dest.read_bytes(), "changed wide input")
            else:
                dest.write_bytes(raw)
        pos += n
    require(pos == len(data) and Counter(r["suite"] for r in refs.values()) ==
            ({"rebase": 4} if rebase else scans.SUITES), "wrong cases")
    if rebase:
        known = factor_inputs.archive()["crossed-three-segments"]
        require(all(str(v) == known[k] for k, v in meta[0].items() if k != "suite"),
                "different multi-slab control")
    return refs


def names(mode, native):
    require(mode in ("scans", "rebase"), "bad follow-up methods")
    return (scans.NAMES if mode == "scans" else scans.REBASE)+(("csr3",) if native else ())


def folder(mode, native=False):
    return cm.RESULTS/("chain-"+mode+("-native" if native else ""))


def cohort(s):
    if s in ("rebase", "scanedge"):
        return s
    return cm.cohort(s)


def comparisons(mode, native=False):
    require(mode in ("scans", "rebase"), "bad follow-up controls")
    old = ("right-paired-8", "dense", "csr") + (("csr3",) if native else ())
    if mode == "rebase":
        return [("route-rebase", "route-compact")]+[(a, b) for b in old
                for a in ("route-compact", "route-rebase")]
    out = [("scan-both", b) for b in ("scan-forward", "scan-go", "gather-paired", "partial", "refpack")+old]
    out += [("scan-forward", "gather-paired"), ("scan-go", "refpack"),
            ("inline-262", "spacing-control"), ("inline-1030", "inline-262"),
            ("inline-1030", "spacing-control"), ("inline-1030", "spacing-min")]
    out += [(a, b) for a in ("inline-1030", "gather-paired", "partial") for b in old]
    return out


def check_plan(mode, name, plan, r, oracle):
    k, m, nnz = (int(r[k]) for k in ("k", "m", "nnz"))
    pad = (k+15) & ~15
    ends = 4*m*((k+65535)//65536)
    require(plan["dense"][0] == m*pad and plan["csr"] == (4*nnz+ends, 0), "control bytes")
    if "csr3" in plan:
        require(plan["csr3"] == (3*nnz+ends, 0), "csr3 bytes")
    if mode == "rebase":
        require(plan["route-rebase"] == (plan["route-compact"][0], 0), "rebase plan")
        return
    q = oracle[name]
    full, w = plan["gather-paired"]
    t = full - int(q["source_index_B"])
    require(t > 0 and w == plan["dense"][1]+16*int(q["classes"]), "coefficient rows")
    for v in ("forward", "both"):
        require(plan["scan-"+v] == (t+int(q[v+"_B"]), w), f"{name}: {v} plan mismatch")
    require(plan["scan-both"] == plan["scan-go"], "different Go layout")
    regular, any_width = plan["inline-262"], plan["inline-1030"]
    require(regular[1] == any_width[1] == 4*k and any_width[0] <= regular[0], "width controls")
    if "inline_B" in q:
        require((regular[0], any_width[0]) == (int(q["regular_B"]), int(q["inline_B"])),
                "inline sizes")


def read_controls(path=None):
    with (path or folder("scans")/"controls.csv").open() as f:
        rows = list(csv.DictReader(f))
    table = {r["case"]: r for r in rows}
    require(len(rows) == len(table) == sum(scans.SUITES.values()), "incomplete scan controls")
    for r in cm.stored("spacingcode", "inline.csv"):
        table[r["case"]].update(regular_B=r["regular_B"], inline_B=r["inline_B"])
    return table
