"""Compare like-for-like work-array placements on the captured ARM line streams."""
import argparse
from collections import Counter
import csv
import gzip
import io
from pathlib import Path
from statistics import median
import subprocess

from armprobe import probe
from armprobe.report import require
from chain_native import csv_text
import row_order as bench

REPORT = bench.REPORT/"alignment"
META = ("suite", "case", "method", "phase")
COLUMNS = ("runs", "floor_r", "floor_w")+tuple(rw+str(i) for i in range(128) for rw in "rw")


def table(path):
    with path.open(newline="") as stream:
        return list(csv.DictReader(stream))


def sweep(folder, source, verify):
    exe = bench.BUILD/"worksweep"
    subprocess.run(["go", "build", "-o", exe, "./cmd/worksweep"], cwd=probe.ROOT, check=True)
    captured = []
    for tag in ("forward", "reverse"):
        order = table(folder/(tag+".csv"))
        require(order == (source if tag == "forward" else source[::-1]), "source order")
        cmd = [exe]+(["-verify"] if verify and tag == "forward" else [])
        with (folder/(tag+".lines")).open("rb") as f:
            text = subprocess.run(cmd, text=True, stdin=f, stdout=subprocess.PIPE, check=True).stdout
        data = list(csv.reader(io.StringIO(text)))
        require(len(data) == len(source)+3, "missing intervals")
        for i, r in enumerate(data):
            require(r[0] == str(i) and len(r) == 1+len(COLUMNS), "incomplete interval")
        require(all(int(x) == 0 for x in data[0][1:]), "bad empty interval")
        require(list(map(int, data[1][2:])) == [4, 1]*129, "calibration misses")
        current = []
        for v, values in zip(order, data[3:], strict=True):
            current.append(dict(**{k: v[k] for k in META}, **dict(zip(COLUMNS, values[1:], strict=True))))
        captured.append(current)
    require(captured[0] == captured[1][::-1], "order-dependent offsets")
    return csv_text(captured[0])


def matched_traces(folders, verify):
    source, raw = [], []
    for name, folder in zip(("natural", "tuned"), folders, strict=True):
        steps = table(folder/"forward.csv")
        text = sweep(folder, steps, verify)
        for step, row in zip(steps, csv.DictReader(io.StringIO(text)), strict=True):
            if step["method"] == "fixed":
                source.append(dict(step, method=name))
                raw.append(dict(row, method=name))
    return source, csv_text(raw)


def check_matched(source, text, original):
    stable = [k for k in original[0] if not k.startswith("l1_") and not k.endswith("_rmiss")]
    expected = {(v["case"], v["method"], v["phase"]): v for v in original}
    seen, identical = {}, set()
    for v, r in zip(source, csv.DictReader(io.StringIO(text)), strict=True):
        case, method, phase = v["case"], v["method"], v["phase"]
        key = case, phase
        old = expected[case, method, phase]
        require(all(old[k] == v[k] for k in stable), "different execution at "+str(key))
        if method == "natural":
            seen[key] = (v, r)
        else:
            require(method == "tuned", "unexpected control")
            other, row = seen.pop(key)
            if v["insns"] == other["insns"]:
                identical.add(key)
                require(v == dict(other, method="tuned") and r == dict(row, method="tuned"),
                        "identical plans disagree at "+str(key))
    require(not seen and len(identical) == 2*77, "broken placement control")


def summarize(source, text, matched=False):
    data = csv.DictReader(io.StringIO(text))
    require(data.fieldnames == list(META+COLUMNS), "trace columns")
    seen, curves, summary = set(), {}, []
    for v, meta in zip(data, source, strict=True):
        require(all(v[t] == meta[t] for t in META), "wrong measurement")
        key = tuple(v[k] for k in META)
        require(key not in seen, "duplicate interval")
        seen.add(key)
        runs, low_r, low_w = [int(v[k]) for k in COLUMNS[:3]]
        reads = [int(v["r"+str(i)]) for i in range(128)]
        writes = [int(v["w"+str(i)]) for i in range(128)]
        require((reads[0], writes[0]) == (int(meta["l1_rmiss"]), int(meta["l1_wmiss"])),
                "base placement mismatch "+str(key))
        require(0 <= low_r <= min(reads) and 0 <= low_w <= min(writes), "bad floor")
        fills = [a+b for a, b in zip(reads, writes)]
        require(0 < min(fills) <= max(fills) <= runs, "invalid number of fills")
        if meta["work_B"] == "0":
            require(set(fills) == {low_r+low_w}, "stationary stream moved")
        curves[key] = fills
        summary.append(dict(zip(META, key), runs=runs, floor=low_r+low_w, original=fills[0],
                            least=min(fills), middle=median(fills), most=max(fills),
                            spread=f"{max(fills)/min(fills):.8f}", best_first_B=32*fills.index(min(fills)),
                            worst_first_B=32*fills.index(max(fills))))
    pairs = []
    for (suite, name, method, phase), x in curves.items():
        if method != "tuned":
            continue
        refs = ["natural"] if matched else ["span", "natural", "gather"]
        if phase == "full" and not matched:
            refs.extend(["csr", "right-paired-8"])
        for ref in refs:
            y = curves[suite, name, ref, phase]
            gain = [b-a for a, b in zip(x, y)]
            wins = sum(t > 0 for t in gain)
            losses = sum(t < 0 for t in gain)
            if wins and losses:
                outcome = "reversal"
            elif wins == 128:
                outcome = "lower"
            elif losses == 128:
                outcome = "higher"
            elif not (wins or losses):
                outcome = "equal"
            else:
                outcome = "lower-or-equal" if wins else "higher-or-equal"
            ratios = [b/a for a, b in zip(x, y)]
            pairs.append(dict(suite=suite, case=name, phase=phase, reference=ref, outcome=outcome,
                              wins=wins, ties=128-wins-losses, losses=losses, original_saved=gain[0],
                              min_saved=min(gain), median_saved=median(gain), max_saved=max(gain),
                              min_ratio=f"{min(ratios):.8f}", median_ratio=f"{median(ratios):.8f}",
                              max_ratio=f"{max(ratios):.8f}"))
    totals = []
    for phase, ref in sorted({(r["phase"], r["reference"]) for r in pairs}):
        rows = [v for v in pairs if (v["phase"], v["reference"]) == (phase, ref)]
        require(len(rows) == 90, "comparison count")
        for cohort, subset in (("all90", rows), ("public10", [v for v in rows if v["suite"] in ("heldout", "public")])):
            c = Counter(v["outcome"] for v in subset)
            totals.append(dict(suite=cohort, phase=phase, reference=ref, cases=len(subset),
                               lower=c["lower"], higher=c["higher"], reversal=c["reversal"], equal=c["equal"],
                               lower_or_equal=c["lower-or-equal"], higher_or_equal=c["higher-or-equal"],
                               median_ratio=f'{median(float(r["median_ratio"]) for r in subset):.8f}'))
    require((len(summary), len(pairs)) == ((360, 180) if matched else (1440, 720)), "incomplete study")
    print("intervals", len(summary), "line runs", sum(r["runs"] for r in summary))
    return {"summary.csv": csv_text(summary), "paired.csv": csv_text(pairs), "totals.csv": csv_text(totals)}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--dir", type=Path, default=REPORT)
    p.add_argument("--matched", action="store_true", help="use the same descriptor addresses")
    p.add_argument("--traces", type=Path, nargs="+", help="trace folder or the two matched folders")
    p.add_argument("--verify", action="store_true", help="also simulate all placements independently")
    args = p.parse_args()
    if not args.traces and (args.verify or not args.check):
        p.error("use --check for an offline audit or supply --traces")
    if args.traces and len(args.traces) != (2 if args.matched else 1):
        p.error("matched placement needs natural and tuned traces, regular placement needs one folder")
    source = original = table(bench.REPORT/"qemu.csv")
    if args.matched:
        args.dir = args.dir/"matched"
    path = args.dir/"sweep.csv.gz"
    if args.traces:
        if args.matched:
            source, text = matched_traces(args.traces, args.verify)
        else:
            text = sweep(args.traces[0], source, args.verify)
    else:
        text = gzip.decompress(path.read_bytes()).decode()
        if args.matched:
            source = table(args.dir/"qemu.csv")
    files = summarize(source, text, args.matched)
    if args.matched:
        check_matched(source, text, original)
        files["qemu.csv"] = csv_text(source)
    if args.check:
        require(gzip.decompress(path.read_bytes()).decode() == text, "different raw sweep")
        for name, body in files.items():
            require((args.dir/name).read_text() == body, "different "+name)
    else:
        args.dir.mkdir(exist_ok=True, parents=True)
        path.write_bytes(gzip.compress(text.encode(), compresslevel=9, mtime=0))
        for name, body in files.items():
            (args.dir/name).write_text(body)


if __name__ == "__main__":
    main()
