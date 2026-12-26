"""Join distinct horizons, without pooling programs or selecting successful windows."""
import argparse
from collections import defaultdict
import csv
from datetime import datetime
from itertools import pairwise

from armprobe.report import require
from row_horizon import MODES
from row_order import output
from row_repeat import compare
from scan_common import folder


ALL = (*range(1, 13), 16, 24, 32, 64)
GROUPS = ("row-adj-short", "row-adj-long", "row-adj-gap", "row-adj-nine")
DEST = folder("row-adjacent", True)


def read(path):
    with path.open() as f:
        return list(csv.DictReader(f))


def series():
    last = None
    plans = {}
    data = defaultdict(dict)
    for mode in GROUPS:
        base = folder(mode, True)
        repeat = base/"repeat"
        for name, content in compare(base, repeat, mode).items():
            require((base/name).read_text() == content, mode+": changed "+name)
        start, = read(base/"start.csv")
        stamp = datetime.fromisoformat(start["utc"])
        require(0 <= float(start["load1"]) <= 6 and (last is None or last < stamp), "start load/order")
        digest = (base/"program.sha256").read_text().split()[0]
        require(len(digest) == 64 and int(digest, 16) > 0, "program hash")
        if mode == GROUPS[0]:
            original = digest
        if mode == GROUPS[1]:
            require(digest == original, "different original programs")
        times = []
        for source in (base, repeat):
            clock, = read(source/"clock.csv")
            require(stamp <= datetime.fromisoformat(clock["first_start"]), "start after timing")
            last = datetime.fromisoformat(clock["last_start"])
            by_case = {}
            for r in read(source/"timings.csv"):
                label, n = r["method"].rsplit("-", 1)
                key = (r["case"], label)
                shape = tuple(r[x] for x in ("left_B", "work_B", "total_B"))
                require(plans.setdefault(key, shape) == shape, "cost changed")
                require(int(n) in MODES[mode].HORIZONS, "wrong series")
                by_case[r["case"], r["method"]] = r["time_ns"]
            times.append(by_case)
        for r in read(base/"paired.csv"):
            case = r["case"]
            method, n = r["method"].rsplit("-", 1)
            ref, m = r["reference"].rsplit("-", 1)
            key = (case, method, ref)
            require(n == m and int(n) not in data[key], "mismatched or repeated horizon")
            row = dict(case=case, method=method, reference=ref, products=int(n), study=mode,
                       decision=r["decision"])
            for j, by_case in enumerate(times, 1):
                for field in ("speed", "passed", "windows", "decision"):
                    row[field+str(j)] = r[field+str(j)]
                row["total_ns"+str(j)] = by_case[case, r["method"]]
                row["ref_total_ns"+str(j)] = by_case[case, r["reference"]]
            data[key][int(n)] = row
    require(len(data) == 24, "wrong comparison inventory")
    for key, seq in sorted(data.items()):
        require(tuple(sorted(seq)) == ALL, "incomplete grid")
        yield key, [seq[n] for n in ALL]


def crossover(key, rows):
    require(all(a["products"] < b["products"] for a, b in pairwise(rows)), "horizon order")
    result = dict(zip(("case", "method", "reference"), key, strict=True))
    for field, predicate in (("both_over_one", lambda r: min(float(r["speed1"]), float(r["speed2"])) > 1),
                             ("faster", lambda r: r["decision"] == "faster")):
        wins = [r["products"] for r in rows if predicate(r)]
        first = wins[0] if wins else None
        later = [r["products"] for r in rows if first and r["products"] > first and not predicate(r)]
        result[field] = first or "NA"
        result[field+"_later_failures"] = " ".join(map(str, later)) if first else "NA"
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    grid = list(series())
    output(DEST/"series.csv", (r for _, rows in grid for r in rows), args.check)
    output(DEST/"crossovers.csv", (crossover(k, rows) for k, rows in grid), args.check)


if __name__ == "__main__":
    main()
