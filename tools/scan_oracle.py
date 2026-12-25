"""Independent incidence sets and all interval starts for the signed scan study."""
import argparse
from pathlib import Path

from armprobe.factor_oracle import classify
from armprobe.report import require
from chain_native import csv_text
import contest_common as cm
import factor_inputs
import scan_common as sc


def partition(rows, reverse):
    # Quadratic oracle: no cached best forward or reverse start.
    # Cover the first r+1 rows by taking a minimum over all l <= r.
    m = len(rows)
    degree = [len(r) for r in rows]
    delta, wide = [0], [0]
    for a, b in zip(rows, rows[1:]):
        d, e = len(a-b), len(b-a)
        delta.append(delta[-1]+d+e)
        wide.append(wide[-1]+int(max(d, e) >= 256 or d == e == 255))
    best, trace = [(0, 0, 0)], []
    for i, row in enumerate(rows):
        here = None
        for j in range(i+1):
            # Cost is measured in bytes, reads, then intervals.
            backward = reverse and len(row) < degree[j]
            extra = delta[i]-delta[j]+(len(row) if backward else degree[j])
            words = i-j+1+2+extra+2*(wide[i]-wide[j])
            before = best[j]
            key = (before[0]+2*words, before[1]+extra, before[2]+1, int(backward), j)
            if here is None or key < here:
                here = key
        best.append(here[:3])
        trace.append(here[3:])
    end, opposite, extended = m, 0, 0
    while end:
        right, start = trace[end-1]
        extended += wide[end-1]-wide[start]
        opposite += right
        end = start
    size, reads, count = best[-1]
    require(size == 2*(m+reads+2*count+2*extended), "header accounting")
    return dict(B=size, reads=reads, spans=count, reversed=opposite, wide=extended)


def measure(raw, r):
    factor_inputs.check(raw, r)
    m, k = int(r["m"]), int(r["k"])
    terms = classify(raw[64:64+m*k], m, k)
    rows = [set() for _ in range(m)]
    for j, indices in enumerate(terms):
        for i in indices:
            rows[i].add(j)
    d = list(map(len, rows))
    total = sum(d)
    records = sum(len(z) for z in terms.values())
    for key, actual in (("classes", len(terms)), ("records", records), ("references", total)):
        if key in r:
            require(int(r[key]) == actual, "different incidence count")
    idx = 2*total+(4*m if min(d) != max(d) else 0)
    result = {k: r[k] for k in sc.scans.BASE}
    result.update(records=records, classes=len(terms), references=total, source_index_B=idx)
    for which, reverse in (("forward", False), ("both", True)):
        result.update({which+"_"+k: v for k, v in partition(rows, reverse).items()})
    require(result["both_B"] <= result["forward_B"], "extra direction")
    return result


def controls(write=False):
    refs = sc.archive("scans", write)
    rows = [measure((cm.FIXTURES/(name+".pmm1")).read_bytes(), r) for name, r in sorted(refs.items())]
    return csv_text(rows)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--out", type=Path, default=sc.folder("scans")/"controls.csv")
    args = p.parse_args()
    text = controls(write=True)
    if args.check:
        require(args.out.read_text() == text, "scan control mismatch")
    else:
        args.out.parent.mkdir(parents=True, exist_ok=True)
        args.out.write_text(text)


if __name__ == "__main__":
    main()
