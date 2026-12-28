"""Check the Go interval search against the previous Python LUT planner.

The --fixtures option is restricted to the 26 development cases. No target,
network, holdout, unrelated data or timing API is used.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from hashlib import sha256
from pathlib import Path
from struct import pack
from subprocess import run
from tempfile import TemporaryDirectory, TemporaryFile
import os

from trit_book_lut import NAMES, plans, tiny
from trit_book_review import grouped, tables
from trit_codec import MAX_WIDTH, neighbors, packed_columns
from trit_joint_codec import analyze, partition
from trit_pilot import cases, make, require

ROOT = Path(__file__).resolve().parents[1]
COUNTERS = ("digits", "window_keys", "projections", "intervals", "split_pruned",
            "root_pruned", "candidates", "frontier", "attempts", "retries", "fallbacks",
            "scalar", "passes", "unconstrained", "exact", "restricted")


def examples():
    yield from tiny()
    # The 127 nonconstant Walsh sign patterns plus a constant column.
    yield make("separable", "unit",
               [tuple(1-2*((i & j).bit_count() & 1) for j in range(128))
                for i in range(128)], 1804)


def reference(c, data, previous, totals):
    columns = tuple(zip(*c.rows, strict=True))
    order = neighbors(columns)
    stats = analyze(packed_columns(columns), order, c.m)
    dp = partition(stats, 128)
    data.write(pack("<I", c.m))
    data.write(bytes(v & 255 for row in c.rows for v in row))
    data.write(bytes(order))
    skipped = 0
    for i in range(128):
        for size in range(1, MAX_WIDTH+1):
            if (i, i+size) in stats:
                r, t, d, cut = stats[i, i+size]
                data.write(pack("<4H", r, t, d, (cut-i) if cut else 0))
            else:
                if i+size <= 128 and (i, i+size-1) in stats:
                    skipped += 1    # the overfull histogram was still visited
                data.write(pack("<4H", 65535, 0, 0, 0))
    for limit in (256,512):
        hist = totals[limit]
        hist.update(old_digits=c.m*(len(stats)+skipped),
                    old_frontier=sum(sum(r<=limit for r in f) for f in dp[:128]))
        hist["old_candidates"] += sum(sum(r+s <= limit for s in dp[j])
                                        for (_, j), (r, _, _, _) in stats.items())
    if previous is not None:
        for name in NAMES:
            p = previous[name]
            data.write(pack("<4I", *(int(p[k]) for k in ("slots", "terms", "updates", "left_B"))))
            data.write(bytes.fromhex(p["program_sha"]+p["hint_sha"]))
    else:
        result = plans(c)
        for name in NAMES:
            dual, slots, program, hints, body = result[name]
            terms = (len(body)-(2-dual)*c.m)//2
            data.write(pack("<4I", slots, terms, len(program)//4, len(program)+len(body)))
            data.write(sha256(program).digest()+sha256(hints).digest())


def check(fixtures, detail=False):
    totals = defaultdict(Counter)
    source = cases() if fixtures else examples()
    if fixtures:
        panels, rows = tables()
        require(len(panels)==26 and len(rows)==520, "development roster")
        prior = grouped(rows)
    names = []
    with TemporaryDirectory() as folder, TemporaryFile() as data:
        exe = str(Path(folder)/"lut.test")
        run(["go", "test", "-c", "-o", exe, "./internal/booklut"], cwd=ROOT, check=True)
        for c in source:
            names.append(c.name)
            expected = prior["book-"+c.name[5:]] if fixtures else None
            reference(c, data, expected, totals)
        data.seek(0)
        result = run([exe, "-test.run", "^TestVerifySearch$", "-test.v"],
                     stdin=data, cwd=ROOT, capture_output=True, text=True,
                     env=dict(os.environ, FMATRIX_BOOKLUT_VERIFY=str(len(names))))
        if result.returncode != 0:
            print(result.stdout, result.stderr)
            result.check_returncode()
    seen = set()
    for line in result.stdout.splitlines():
        if line.startswith("workspace "):
            print(line)
        if not line.startswith("counts "):
            continue
        i, limit, *values = map(int, line.split()[1:])
        require((i,limit) not in seen, "duplicate search")
        seen.add((i,limit))
        counts = dict(zip(COUNTERS, values, strict=True))
        totals[limit].update(counts)
        if detail:
            print(names[i], limit, counts)
    require(len(seen)==2*len(names), "checked both capacities")
    print("panels", len(names), "plans", 3*len(names))
    for limit in (256,512):
        print(limit, dict(totals[limit]))
    return totals


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures", action="store_true", help="only the 26 development cases")
    parser.add_argument("--detail", action="store_true", help="include each input separately")
    args = parser.parse_args()
    check(args.fixtures, args.detail)
