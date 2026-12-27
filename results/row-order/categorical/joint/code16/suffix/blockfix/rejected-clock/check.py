"""Retain and verify both starts of an invalid conversion pair."""
import csv
from datetime import datetime, timedelta
import gzip
from hashlib import sha256
from pathlib import Path

DIR = Path(__file__).resolve().parent
HASHES = ("031fa0517080ba8b254fe28563bf8590e67b5b0fe6bf6599d719273b8dc118cd",
          "743cc8a7a6031088e02e84fd10b6f9217f038eac8630c99097624377c8b7a789")
BINARY = "a3f3b87f267510d4c919eb507811a4263cbfab2726cd20a33b2bfe7d95a6ba40"


def verify():
    for i, d in enumerate((DIR, DIR/"repeat")):
        raw = d/"raw.csv.gz"
        if sha256(raw.read_bytes()).hexdigest() != HASHES[i] or \
                (d/"program.sha256").read_text().split()[0] != BINARY or \
                (DIR/"plan.csv").read_bytes() != (d/"plan.csv").read_bytes():
            raise ValueError("different rejected pair")
        flags = 0
        prev = end = None
        overlaps = []
        with gzip.open(raw, "rt", newline="") as stream:
            for n, r in enumerate(csv.DictReader(stream), 1):
                start = datetime.fromisoformat(r["start"])
                if end is not None and start < end:
                    overlaps.append((n, prev, r["start"], (end-start)//timedelta(microseconds=1)))
                w, c, t, u, v = (int(r[k]) for k in ("wall_ns", "cpu_ns", "thread_ns", "pre_ns", "post_ns"))
                if min(w, c, t, u, v) <= 0:
                    raise ValueError("missing timing")
                prev = r["start"]
                end = start+timedelta(microseconds=w//1000)
                flags += 20*abs(c-w)>w or 20*abs(t-w)>w or 10*max(u,v)>11*min(u,v)
        expected = [(14993, "2026-12-27T02:47:11.53401Z", "2026-12-27T02:47:11.52649Z", 60200)] if i else []
        if (n, flags, overlaps) != (32256, (400, 1913)[i], expected):
            raise ValueError((n, flags, overlaps))
        print(i+1, n, flags, overlaps)


if __name__ == "__main__":
    verify()
