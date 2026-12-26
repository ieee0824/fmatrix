"""Round-trip both ARMv6 result tables before and after a Go metadata placement change."""
import argparse
import csv
from hashlib import sha256
import io
from pathlib import Path

from armprobe.report import require
import row_order as bench

# SHA-256 of each original file in c654e88, before the two rank-curve source files.
ORIGINAL = {
    "qemu.csv": "a5c62f59af6bd740b024fa172c45f61ac6c48507f689cc9a8cd991d9aeb40d08",
    "arm-optimum/qemu.csv": "d1aa5d6e3eaa67c89786915b45e650339a0f062e6c10f23c036dc000b2ab8cb6",
}
COUNTERS = ("l1_rmiss", "work_rmiss", "l1_dirty_evictions", "l1_dirty_end")
ID = ("case", "method", "phase")


def table(path):
    with path.open(newline="") as stream:
        return list(csv.DictReader(stream))


def key(row):
    return tuple(row[k] for k in ID)


def differences(file, before, now):
    require(sha256((before/file).read_bytes()).hexdigest() == ORIGINAL[file], "unknown baseline")
    for x, y in zip(table(before/file), table(now/file), strict=True):
        require(x.keys() == y.keys() and all(x[k] == y[k] for k in x if k not in COUNTERS),
                "non-cache difference at "+str(key(x)))
        if x != y:
            yield dict(file=file, **{k: x[k] for k in ID},
                       **{k: int(y[k])-int(x[k]) for k in COUNTERS})


def verify(now, rows):
    by_key = {(r["file"], key(r)): r for r in rows}
    require(len(by_key) == len(rows), "duplicate changes")
    for name, digest in ORIGINAL.items():
        current = table(now/name)
        original = io.StringIO()
        writer = csv.DictWriter(original, fieldnames=list(current[0]), lineterminator="\n")
        writer.writeheader()
        changes = []
        for v in current:
            diff = by_key.pop((name, key(v)), None)
            if diff is not None:
                a, b, c, d = [int(diff[k]) for k in COUNTERS]
                require(a == b and c == -d and max(abs(a), abs(c)) > 0, "inconsistent miss totals")
                changes.append(max(abs(a), abs(c)))
                for k in COUNTERS:
                    v[k] = int(v[k])-int(diff[k])
            writer.writerow(v)
        require(sha256(original.getvalue().encode()).hexdigest() == digest,
                "failed to reconstruct "+name)
        print(name, "changed rows", len(changes), "/", len(current), "max |delta|", max(changes, default=0))
    require(not by_key, "unknown change")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=bench.REPORT)
    mode = p.add_mutually_exclusive_group(required=True)
    mode.add_argument("--check", action="store_true")
    mode.add_argument("--before", type=Path, help="results/row-order from c654e88")
    args = p.parse_args()
    path = args.dir/"layout.csv"
    rows = (table(path) if args.check else
            [r for file in ORIGINAL for r in differences(file, args.before, args.dir)])
    verify(args.dir, rows)
    if not args.check:
        bench.output(path, rows, False)


if __name__ == "__main__":
    main()
