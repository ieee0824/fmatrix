"""Run a common preparation and fresh-right comparison on the original Pi Zero target."""
from pathlib import Path
import struct
import sys

if __package__:
    from . import factors as f
else:
    import factors as f

if "." in (__package__ or ""):
    from ..partialdict_cases import problems
else:
    if not __package__:
        sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
    from partialdict_cases import problems

o, pc = f.o, f.prev.pc
BASE = o.BASE
FLAG = 262144
NAMES = ("dense", "csr", "words-8", "right-paired-8", "gather-paired",
         "partial", "refpack", "route-star", "route-hamming", "route-bytes",
         "route-compact-hamming", "route-compact", "palette", "palette-direct",
         "spacing-control", "spacing-min")
PHASES = ("left", "fresh")
SUITES = f.SUITES | {"mixed": 3}
INFO = ("retained_B", "work_B", "arena_B")


def series(suite):
    if suite != "mixed":
        return f.series(suite)
    data, meta = bytearray(32), []
    for p in problems():
        frame, x, y = pc.frame(p)
        data.extend(frame)
        meta.append(dict(suite=suite, case=p.case, m=p.m, k=p.k, n=p.n,
                         nnz=len(p.a)-p.a.count(0), inputs=x, answer=y))
    o.require(len(meta) == SUITES[suite], "incorrect count")
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), len(meta), FLAG)
    return data, meta


def traffic(row, c):
    reads, writes = c["dst_read_B"], c["dst_write_B"]
    if row["phase"] == "left":
        o.require(not reads and not writes, "left touched output")
        return
    m = row["m"]
    if row["method"].startswith("palette"):
        # One clear plus a read/modify/write per contribution. A full
        # raw fallback overwrites each row once after the initial clear.
        o.require(writes == 16*m+reads or (not reads and writes == 32*m), "palette traffic")
    elif row["method"].startswith("route-") or row["method"] == "partial":
        o.require(writes >= 16*m and reads % 4 == writes % 4 == 0, "output traffic")
    else:
        o.require(writes == 16*m and not reads, f"unexpected output reuse in {row['case']} {row['method']}")


if __name__ == "__main__":
    o.main(SUITES, series, names=NAMES, info=INFO, flag=FLAG, phases=PHASES, traffic=traffic)
