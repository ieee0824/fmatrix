"""Compare the same ARM reduction and addresses with different pair choices."""
import argparse
from array import array
from statistics import median
import subprocess
import sys

from armprobe import probe
from armprobe.report import require
import row_alignment
import row_compact
import row_compact_arm
import row_match
import row_order
from row_quota_bound import ROOT

FOLDER = ROOT/"locality"
NAMES = ("quota6", "local6")
COUNTERS = FOLDER/"armv6.csv"
SHIFTS = FOLDER/"offsets.csv"
SUMMARY = FOLDER/"summary.csv"


def cases(write):
    refs = row_match.archive(write, include_worst=True)
    jobs = {k: (None, r) for k, r in refs.items() if int(r["m"]) in (256, 4096)
            or (r["suite"] == "random" and int(r["m"]) in (1024, 16384))}
    require(len(jobs) == 9, "locality inventory")
    return jobs


def shape(method, items):
    return 12*int(items[1]["m"]), 12600, 0, 0, 0


def capture(out, markers, jobs, method, reverse, verify):
    path = out/(method+("-rev" if reverse else "")+".lines")
    rows = row_compact_arm.evaluate(out, markers, jobs, reverse, names=(method,), layout=shape,
                                    fixtures=row_match.FIXTURES, variant=NAMES.index(method), lines=path)
    data = array("I")
    with path.open("rb") as f:
        data.fromfile(f, path.stat().st_size//4)
    if sys.byteorder != "little":
        data.byteswap()
    pos, sentinel = 0, 0xffffffff
    payload, streams, cases = array("I"), {}, []
    for key in [None]*3+list(rows):
        end = data.index(sentinel, pos)
        if key and key[1] == "full":
            chunk = data[pos:end]
            # Arena, stack and destination use identical cache lines. The
            # selected indices into the work table and original B may vary.
            streams[key[0]] = array("I", (x for x in chunk if
                (x & 0x7fffffff) < 0x06000000//32 or
                0x0c000000//32 <= (x & 0x7fffffff) < 0x0e000000//32))
            payload.extend(chunk)
            payload.append(sentinel)
            cases.append(key[0])
        pos = end+1
    require(pos == len(data), "incomplete line capture")
    if sys.byteorder != "little":
        payload.byteswap()
    cmd = [out/"worksweep"]+(["-verify"] if verify else [])
    result = subprocess.check_output(cmd, input=payload.tobytes()).decode().splitlines()
    offsets = {}
    for i, (key, line) in enumerate(zip(cases, result, strict=True)):
        idx, *values = map(int, line.split(","))
        require(idx == i and len(values) == len(row_alignment.COLUMNS), "missing shifts")
        offsets[key, method] = dict(case=key, method=method, **dict(zip(row_alignment.COLUMNS, values, strict=True)))
    return rows, offsets, streams


def measure(jobs, verify):
    out, markers = probe.build(locality=True)
    subprocess.run(["go", "build", "-o", out/"worksweep", "./cmd/worksweep"], cwd=probe.ROOT, check=True)
    counts, shifts, first = {}, {}, None
    for method in NAMES:
        group, offsets, addresses = capture(out, markers, jobs, method, False, verify)
        require((group, offsets, addresses) == capture(out, markers, jobs, method, True, False),
                "order dependent counters, addresses or shifts")
        if first is not None:
            require(first == addresses, "different plan, stack or destination addresses")
        first = addresses
        counts.update(group)
        shifts.update(offsets)
    return counts, shifts


def summarize(jobs, counts, shifts):
    require(len(counts) == 4*len(jobs) and len(shifts) == 2*len(jobs), "missing rows")
    for name, items in jobs.items():
        m = int(items[1]["m"])
        base, local = [counts[name, "full", method] for method in NAMES]
        for k in ("insns", "loads", "stores", "read_B", "write_B", "work_read_B", "bcc", "taken",
                  "stack_read_B", "stack_write_B", "arena_read_B", "dst_read_B", "dst_write_B"):
            require(base[k] == local[k], name+": changed "+k)
        samples = []
        for method in NAMES:
            r = counts[name, "full", method]
            prep = counts[name, "setup", method]
            require((int(r["left_B"]), int(r["work_B"]), int(r["dst_read_B"]), int(r["dst_write_B"]),
                     int(r["work_read_B"])) == (12*m, 12600, 0, 16*m, 48*m), "layout or traffic")
            require(int(r["allocated_B"]) == 0 and int(prep["allocated_B"]) >= 12*m, "allocation")
            a = shifts[name, method]
            require((int(a["r0"]), int(a["w0"])) == (int(r["l1_rmiss"]), int(r["l1_wmiss"])), "plugin misses")
            samples.append([(int(a[f"r{i}"]), int(a[f"w{i}"])) for i in range(128)])
        old, new = samples
        delta = [u[0]-v[0] for u, v in zip(old, new)]
        total = [sum(u)-sum(v) for u, v in zip(old, new)]
        yield dict(case=name, m=m, base_read=median(x[0] for x in old), local_read=median(x[0] for x in new),
                   read_min=min(delta), read_med=median(delta), read_max=max(delta),
                   read_wins=sum(x > 0 for x in delta), read_losses=sum(x < 0 for x in delta),
                   total_min=min(total), total_med=median(total), total_max=max(total),
                   total_wins=sum(x > 0 for x in total), total_losses=sum(x < 0 for x in total))


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--verify", action="store_true", help="also replay each address shift separately")
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    jobs = cases(not args.offline)
    if args.offline:
        raw, shifts = row_compact.read(COUNTERS), row_compact.read(SHIFTS)
        require(len(raw) == 4*len(jobs) and len(shifts) == 2*len(jobs), "wrong record count")
        counters = {(r["case"], r["phase"], r["method"]): r for r in raw}
        offsets = {(r["case"], r["method"]): r for r in shifts}
    else:
        counters, offsets = measure(jobs, args.verify)
    report = list(summarize(jobs, counters, offsets))
    if not args.offline:
        row_order.output(COUNTERS, counters.values(), args.check)
        row_order.output(SHIFTS, offsets.values(), args.check)
    row_order.output(SUMMARY, report, args.check)


if __name__ == "__main__":
    main()
