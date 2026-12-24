"""Measure integer products on periodic run descriptors in the ARM guest."""
import argparse
from array import array
import csv
import hashlib
from math import gcd
import struct
import sys

if __package__:
    from . import periodic_cases as cases, probe, report
else:
    import periodic_cases as cases
    import probe
    import report

MAGIC = 0x31445250
COUNTERS = ("insns", "loads", "stores", "read_B", "write_B", "stack_read_B", "stack_write_B",
            "dst_read_B", "dst_write_B", "l1_rmiss", "l1_wmiss", "l1_dirty_evictions", "l1_dirty_end",
            *probe.DETAIL)
META = "suite case m k n runs_left runs_right max_left max_right min_d max_d inputs answers".split()
DETAIL = ["method", "retained_B", "arena_B", "work_B",
          *(f"prep_{k}" for k in COUNTERS), *COUNTERS]


def answer(p):
    if "wide" in p.methods or "rle" in p.methods:
        x, y = [v.expand(p.k) for v in p.x], [v.expand(p.k) for v in p.y]
        want = [sum(i*j for i, j in zip(a, b, strict=True)) for a in x for b in y]
        dense = array("i")
        for row in x+y:
            dense.extend(row)
        if dense.itemsize != 4:
            raise ValueError("32-bit integers required")
        if sys.byteorder == "big":
            dense.byteswap()
        return dense.tobytes(), want
    return b"", [cases.reference(a, b, p.k) for a in p.x for b in p.y]


def encode(suite, p):
    m, n = len(p.x), len(p.y)
    dense, want = answer(p)
    patterns = b"".join(t.encode() for t in p.x+p.y)
    raw = struct.pack(f"<{m*n}q", *want)
    left, right = ([len(t.runs) for t in seq] for seq in (p.x, p.y))
    size = 32+len(dense)+len(patterns)+len(raw)
    mask = sum(1 << cases.METHODS.index(name) for name in p.methods)
    header = struct.pack("<8I", size, m, p.k, n, mask, sum(left+right), 0, 0)
    ds = [gcd(a.p//gcd(a.p, a.step), b.p//gcd(b.p, b.step)) for a in p.x for b in p.y]
    meta = dict(suite=suite, case=p.name, m=m, k=p.k, n=n, runs_left=sum(left), runs_right=sum(right),
                max_left=max(left), max_right=max(right), min_d=min(ds), max_d=max(ds),
                inputs=hashlib.sha256(struct.pack("<3I", m, p.k, n)+patterns).hexdigest(),
                answers=hashlib.sha256(raw).hexdigest())
    return header+dense+patterns+raw, meta


def series(suite, walk=False, select=False, budget=False):
    packet, tests = bytearray(32), []
    examples = (cases.budget_examples if budget else cases.selection_examples if select else
                cases.walk_examples if walk else cases.examples)
    for p in examples(suite):
        body, meta = encode(suite, p)
        packet += body
        tests.append((meta, p.methods))
    if not tests or len(packet) > 96 << 20:
        raise ValueError("unknown or overlong suite")
    struct.pack_into("<4I", packet, 0, MAGIC, len(packet), len(tests), 0)
    return packet, tests


def run(directory, markers, title, packet, tests, reverse, timeout):
    f = directory / f"{title}.bin"
    struct.pack_into("<I", packet, 12, int(reverse))
    f.write_bytes(packet)
    rows = []

    def receive(read):
        for num, (meta, methods) in enumerate(tests, 1):
            if read(1) != (num,):
                raise ValueError(f"case {num} did not start, last {rows[-1:]}")
            for name in reversed(methods) if reverse else methods:
                if read(1) != (cases.METHODS.index(name)+1,):
                    raise ValueError(f"{meta['case']}: missing {name}, last {rows[-1:]}")
                size, allocated, work = read(3)
                rows.append(dict(meta, method=name, retained_B=size, arena_B=allocated, work_B=work))

    trace = probe.boot(directory, markers, title, f, receive, timeout,
                       shift=7 if reverse else 3, detail=True)
    probe.validate_branches(trace[3])
    stats = iter(trace[4:])
    for row in rows:
        prep = next(stats) if row["method"] != "wide" else {k: 0 for k in COUNTERS}
        if prep["insns"]:
            report.counts(prep)
        row.update({f"prep_{key}": v for key, v in prep.items()})
        mul = next(stats)
        report.counts(mul)
        row.update(mul)
    if next(stats, None) is not None:
        raise ValueError("trailing measurements")
    return sorted(rows, key=lambda r: (r["case"], r["method"]))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("suites", nargs="*")
    p.add_argument("--timeout", type=float, default=1800)
    mode = p.add_mutually_exclusive_group()
    mode.add_argument("--walk", action="store_true")
    mode.add_argument("--select", action="store_true")
    mode.add_argument("--budget", action="store_true")
    args = p.parse_args()
    directory, markers = probe.build()
    writer = csv.DictWriter(sys.stdout, META+DETAIL, lineterminator="\n")
    writer.writeheader()
    suites = (cases.BUDGET_SUITES if args.budget else cases.SELECT_SUITES if args.select else
              cases.WALK_SUITES if args.walk else cases.SUITES)
    for suite in args.suites or suites:
        packet, tests = series(suite, args.walk, args.select, args.budget)
        first, second = (run(directory, markers, f"{suite}-{int(rev)}", packet,
                             tests, rev, args.timeout) for rev in (False, True))
        if first != second:
            raise ValueError(f"order-dependent counts in {suite}")
        writer.writerows(first)
        sys.stdout.flush()
        print(f"{suite}: {len(tests)} inputs, {len(first)} products, "
              f"{sum(r['m']*r['n'] for r in first)} outputs/boot, identical traces",
              file=sys.stderr, flush=True)


if __name__ == "__main__":
    main()
