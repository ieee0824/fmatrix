"""Materialize single-problem PMM1 files from the signed incidence study."""
import csv
from hashlib import sha256
from pathlib import Path
import struct

from armprobe import factors as f
from armprobe.report import require


ROOT = Path(__file__).resolve().parents[1]
DIRECTORY = ROOT/"build"/"factor-inputs"


def archive():
    with (ROOT/"results"/"chain-factors"/"controls.csv").open() as stream:
        rows = {r["case"]: r for r in csv.DictReader(stream)}
    require(len(rows) == sum(f.SUITES.values()), "repeated name")
    return rows


def check(frame, old):
    m, k, n = (int(old[v]) for v in ("m", "k", "n"))
    size = len(frame)
    require(struct.unpack_from("<4I", frame) == (f.prev.pc.MAGIC, size, 1, 0) and
            struct.unpack_from("<5I", frame, 32) == (size-32, m, k, n, 0), "unexpected PMM1 shape")
    b = 64+((m*k+31) & ~31)
    c = b+((k*n+31) & ~31)
    require(c+((4*m*n+31) & ~31) == size and
            sha256(frame[64:64+m*k]+frame[b:b+k*n]).hexdigest() == old["inputs"] and
            sha256(frame[c:c+4*m*n]).hexdigest() == old["answer"], "wrong PMM1 problem")


def write():
    refs = archive()
    DIRECTORY.mkdir(exist_ok=True, parents=True)
    for s in f.SUITES:
        data, rows = f.series(s)
        pos = 32
        for row in rows:
            ref = refs.pop(row["case"])
            require(all(ref[k] == str(v) for k, v in row.items()), "recomputed input differs")
            size, = struct.unpack_from("<I", data, pos)
            single = bytearray(32)+data[pos:pos+size]
            struct.pack_into("<3I", single, 0, f.prev.pc.MAGIC, len(single), 1)
            check(single, ref)
            (DIRECTORY/(row["case"]+".pmm1")).write_bytes(single)
            pos += size
        require(pos == len(data), "trailing data")
    require(not refs, "unwritten inputs")


if __name__ == "__main__":
    write()
