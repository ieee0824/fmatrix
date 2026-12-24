"""Count all allowable distances and compare repeated scans in an ARM guest."""
import argparse
import csv
import hashlib
import random
import struct
import sys

if __package__:
    from . import band_cases, layout_cases, probe, report
else:
    import band_cases
    import layout_cases
    import probe
    import report

MAGIC = 0x31465050
METHODS = ("repeat-dense", "sweep-dense", "repeat-sparse", "sweep-sparse")
EXTENDED = METHODS + ("stack-dense", "stack-sparse")
SUITES = ("boundary", "images", "density", "pieces", "distance", "radii")
EXTRA = ("scales",)
RADII = (1, 2, 4, 8, 16, 32, 64, 128, 256, 512)
COUNTERS = ("insns", "loads", "stores", "read_B", "write_B", "stack_read_B", "stack_write_B",
            "dst_read_B", "dst_write_B", "l1_rmiss", "l1_wmiss", "l1_dirty_evictions", "l1_dirty_end")
META = "suite case m k nnz span max_radius segments occupied inputs counts".split()
DETAIL = ["layout", "input_B", "arena_B", *COUNTERS, *probe.DETAIL]


def random_row(name, m, k, num, den, span, limit):
    rng = random.Random(34773+k*m+num)
    a = bytes(1 if rng.randrange(den) < num else 0 for _ in range(m*k))
    return name, m, k, a, span, limit


def examples(suite):
    if suite == "scales":
        for k in (512, 1024, 2048, 4096, 8192, 16384, 32768, 65536, 131071):
            yield random_row(f"width-{k:06}", 2, k, 1, 8, k, 16)
    elif suite == "boundary":
        for k in (1, 7, 32, 65, 179, 4097, 131071):
            yield random_row(f"tail-{k}", 3, k, 1, 4, min(k, 127), 17)
        yield random_row("single-segment", 3, 13, 1, 2, 13, 0)
        yield random_row("only-one", 7, 33, 1, 7, 1, 13)
    elif suite == "images":
        for p in layout_cases.problems("images"):
            yield p.name, p.m, p.k, bytes(v & 255 for v in p.left), p.k, 16
    elif suite == "density":
        for num in (0, 1, 8, 64, 128, 256, 512, 1024):
            yield random_row(f"frac-{num:04}", 128, 2048, num, 1024, 2048, 8)
    elif suite == "pieces":
        for span in (8, 16, 32, 64, 256, 1024, 4096, 8192):
            yield random_row(f"part-{span:04}", 24, 8192, 1, 8, span, 16)
    elif suite == "distance":
        for d in (1, 3, 7, 12, 16):
            p = band_cases.distance(64, d)
            yield p.name, p.m, p.k, bytes(v & 255 for v in p.left), p.k, 16
    elif suite == "radii":
        for n in RADII:
            yield random_row(f"radii-{n:03}", 32, 1024, 1, 8, 1024, n)
    else:
        raise ValueError(suite)


def oracle(m, k, a, span, limit):
    """Reference uses a left-to-right greedy scan for each distance."""
    rows = []
    for i in range(m):
        for j in range(0, k, span):
            positions = [col for col, v in enumerate(a[i*k+j:i*k+min(k, j+span)]) if v]
            if positions:
                rows.append(positions)
    out = []
    for r in range(limit+1):
        total, groups, tails = 0, 0, 0
        for js in rows:
            count, at = 0, 0
            while at < len(js):
                count += 1
                at += 2 if at+1 < len(js) and js[at+1]-js[at] <= r else 1
            total += count
            groups += count//8
            tails += count % 8
        out.extend((total, groups, tails))
    return len(rows), tuple(out)


def series(suite):
    packet, tests = bytearray(32), []
    for name, m, k, a, span, limit in examples(suite):
        if len(a) != m*k:
            raise ValueError("bad matrix")
        live, counts = oracle(m, k, a, span, limit)
        nnz = len(a)-a.count(0)
        if counts[0] != nnz or 4*(nnz+m) > 32 << 20:
            raise ValueError("bad sparse input")
        size = 32 + len(a) + (-len(a) % 32)
        packet += struct.pack("<8I", size, m, k, nnz, span, limit, 0, 0) + a + bytes(-len(a) % 32)
        raw = struct.pack(f"<{len(counts)}I", *counts)
        meta = dict(suite=suite, case=name, m=m, k=k, nnz=nnz, span=span, max_radius=limit,
                    segments=m*((k+span-1)//span), occupied=live,
                    inputs=hashlib.sha256(a).hexdigest(), counts=hashlib.sha256(raw).hexdigest())
        tests.append((meta, counts))
    if len(packet) > 96 << 20:
        raise ValueError("packet too large")
    struct.pack_into("<4I", packet, 0, MAGIC, len(packet), len(tests), 0)
    return packet, tests


def run(directory, markers, title, packet, tests, reverse, timeout, compact=False):
    methods = EXTENDED if compact else METHODS
    f = directory / f"{title}.bin"
    struct.pack_into("<I", packet, 12, int(reverse)+2*int(compact))
    f.write_bytes(packet)
    rows = []

    def receive(read):
        for num, (meta, expected) in enumerate(tests, 1):
            if read(1) != (num,):
                raise ValueError(f"case {num} did not start")
            for j in range(len(methods)):
                i = len(methods)-1-j if reverse else j
                if read(1) != (i,):
                    raise ValueError(f"{meta['case']} did not start {methods[i]}")
                allocated, segments, occupied = read(3)
                got = read(len(expected))
                if (segments, occupied) != (meta["segments"], meta["occupied"]) or got != expected:
                    raise ValueError(f"profile mismatch {meta['case']} {methods[i]} "
                                     f"{(segments, occupied)} {got[:30]} vs {expected[:30]}")
                size = meta["m"]*meta["k"] if methods[i].endswith("dense") else 4*(meta["m"]+meta["nnz"])
                rows.append(dict(meta, layout=methods[i], input_B=size, arena_B=allocated))

    trace = probe.boot(directory, markers, title, f, receive, timeout,
                       shift=7 if reverse else 3, detail=True)
    probe.validate_branches(trace[3])
    for row, counter in zip(rows, trace[4:], strict=True):
        report.counts(counter)
        row.update(counter)
    return sorted(rows, key=lambda r: (r["case"], r["layout"]))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("suites", nargs="*")
    p.add_argument("--timeout", type=float, default=1800)
    p.add_argument("--compact", action="store_true")
    args = p.parse_args()
    directory, markers = probe.build()
    writer = csv.DictWriter(sys.stdout, META+DETAIL, lineterminator="\n")
    writer.writeheader()
    for suite in args.suites or (SUITES+EXTRA if args.compact else SUITES):
        packet, tests = series(suite)
        a, b = (run(directory, markers, f"{suite}-{int(rev)}", packet, tests, rev, args.timeout, args.compact)
                for rev in (False, True))
        if a != b:
            raise ValueError(f"order-dependent counts in {suite}")
        writer.writerows(a)
        sys.stdout.flush()
        print(f"{suite}: {len(tests)} inputs, {len(a)} profiles, "
              f"{sum(r['max_radius']+1 for r in a)} triples/boot, identical traces",
              file=sys.stderr, flush=True)


if __name__ == "__main__":
    main()
