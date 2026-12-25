"""Cross-check the ARM row stream directly, independently of the row selector."""
import argparse
from collections import Counter
import os
from pathlib import Path
import random
import shutil
from struct import pack
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(ROOT / "tools/armprobe"))
import probe


def build(out, kernel, segments):
    probe.compile_plugin(out)
    (out / "main.go").write_text("package main\nfunc main() {}\n")
    shutil.copy(probe.HERE / "guest/boot_arm.s", out)
    shutil.copy(HERE / "driver_arm.s", out)
    shutil.copy(kernel, out / "panel_arm.s")
    if 'include "stream_rows_arm.h"' in kernel.read_text():
        shutil.copy(kernel.with_name("stream_rows_arm.h"), out)
    elf = out / "bench.elf"
    env = dict(os.environ, GO111MODULE="off", GOOS="linux", GOARCH="arm",
               GOARM="6", CGO_ENABLED="0")
    extra = [f"-asmflags=-D GROUPS={segments} -D TABLE_WORDS={segments*16384}"] if segments > 1 else []
    subprocess.run(["go", "build", "-trimpath", "-tags=armprobe", *extra,
                    "-ldflags=-E main.boot -T 0x101000", "-o", elf, "."],
                   cwd=out, env=env, check=True)
    syms = {f[2]: int(f[0], 16) for line in probe.command("go", "tool", "nm", elf).splitlines()
            if len(f := line.split()) == 3 and f[2] in ("main.start", "main.end", "runtime.end")}
    if syms["runtime.end"] >= 0x00800000:
        raise ValueError("guest overlaps stack")
    return syms["main.start"], syms["main.end"]


def cases(single, chains, segments):
    # Each interval is (start, number of slots), with 16 bytes per right slot.
    rows = [((), 0), ((), 4096), (((0, 4096),), 0), (((4088, 8),), 4088),
            (((0, 8), (4088, 8)), 4080), (((0, 8), (8, 4088)), 0),
            (((0, 4088), (4088, 8)), 0), (((0, 8), (4088, 8)), 0)]
    for e in range(9):
        rows.extend([((), e), (((17, 24),), e), (((1, 8), (48, 32)), e),
                     (((6, 16), (65, 8)), e)])
    if single:
        rows = [(spans, e) for spans, e in rows if len(spans) < 2]
    if chains:
        rows.extend([(tuple((16*j, 8) for j in range(h)), e)
                     for h in (3, 4, 7, 16, 51, 255, 256) for e in (0, 1, 7)])
        rows.extend([(tuple((8*j, 8) for j in range(512)), 0),
                     (((0, 8), (4064, 16), (4088, 8)), 3)])
    rows.extend([((), 0)]*(-len(rows) % segments))
    return [rows[i:i+segments] for i in range(0, len(rows), segments)] + [rows, rows[::-1]]


def row_cost(spans, e, single):
    d = sum(n // 8 for _, n in spans)
    k, h, s = max(0, len(spans)-1), int(d > 0), int(e > 0)
    j = h * s
    common = (16 if not (s or h) else 27 - h + 13*j) + 7*k
    stack = 4 + 2*s + h + j + k
    stores = 2 + s + h + j + k
    loads = stack + 1 + s + j + k + 36*d + 5*e
    branches = {(0, 0): 2, (0, 1): 6, (1, 0): 5, (1, 1): 8}[h, s]
    if single:
        branches -= h  # The earlier kernel never branches to a second interval.
    return Counter(insns=common + 54*d + 38*(e//4) + 11*(e%4),
                   loads=loads, read_B=4*loads, stack_read_B=4*stack,
                   stores=stores+4, write_B=4*stores+16, stack_write_B=4*stores,
                   dst_read_B=0, dst_write_B=16, work_read_B=16*(8*d+e),
                   bcc=branches + k + d + e//4 + e%4)


def segment_adjustment(g):
    # Compare one g-segment row with g separate calls to the original
    # per-row body. Only the first initializes, only the last stores.
    skipped = g-1
    loads = 1 + g + skipped - 3*skipped
    stack_stores = 2 + 2*skipped - skipped
    stores = stack_stores - 4*skipped
    return Counter(insns=3+3*g+5*skipped-11*skipped, bcc=g-skipped,
                   loads=loads, read_B=4*loads, stack_read_B=4*loads,
                   stores=stores, write_B=4*stores, stack_write_B=4*stack_stores,
                   dst_write_B=-16*skipped)


def inputs(path, single, chains, segments):
    rng = random.Random(4096)

    def pair():
        return rng.randrange(-128, 128), rng.randrange(-128, 128)

    table = [[pair() for _ in range(4)] for _ in range(4096*segments)]
    payload = bytearray(b"".join(pack("<hh", *p) for slot in table for p in slot))
    jobs = cases(single, chains, segments)
    payload += pack("<I", len(jobs))
    directory = len(payload)
    payload += bytes(20 * len(jobs))
    expected, metrics = [], []
    for rows in jobs:
        desc, items, dense, extras = (bytearray() for _ in range(4))
        # Two calls inside the measurement window and 15 setup/return instructions.
        costs = Counter(insns=17, loads=7, stores=7, read_B=28, write_B=28,
                        stack_read_B=28, stack_write_B=28)
        for index, (spans, e) in enumerate(rows):
            base = (index % segments)*4096
            if not base:
                sums = [0]*4
                if segments > 1:
                    costs.update(segment_adjustment(segments))
            costs.update(row_cost(spans, e, single))
            occupied = {p for start, n in spans for p in range(start, start+n)}
            outside = sorted(rng.sample([p for p in range(4096) if p not in occupied], e))
            weights = {p: pair() for p in sorted(occupied.union(outside))}
            for lane in range(4):
                sums[lane] += sum(a*table[base+p][lane][0] + b*table[base+p][lane][1]
                                  for p, (a, b) in weights.items())
            if (index+1) % segments == 0:
                expected.extend(v & 0xffffffff for v in sums)
            for p in outside:
                a, b = weights[p]
                items += pack("<bbH", a, b, p*16)
            if not spans:
                desc += pack("<I", e)
                continue
            first, n = spans[0]
            desc += pack("<I", 1<<31 | (e > 0)<<30 | first<<16 | (n - (len(spans) > 1)))
            if e:
                extras += pack("<I", e)
            prev = first+n
            for i, (start, length) in enumerate(spans[1:], 2):
                extras += pack("<HH", length-(i<len(spans)), 16*(start-prev))
                prev = start+length
            for start, n in spans:
                for p in range(start, start+n, 2):
                    a, b = weights[p]
                    c, d = weights[p+1]
                    dense += pack("<bbbb", a, c, b, d)
        for block in (desc, items, dense, extras):
            payload[directory:directory+4] = pack("<I", 0x06000000+len(payload) if block else 0)
            directory += 4
            payload += block
        payload[directory:directory+4] = pack("<I", len(rows)//segments)
        directory += 4
        metrics.append(costs)
    path.write_bytes(payload)
    return expected, metrics


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("kernel", type=Path, nargs="?", default=ROOT / "internal/blockdot/panel_arm.s")
    parser.add_argument("--single", action="store_true", help="verify the earlier one-range kernel")
    parser.add_argument("--chains", action="store_true", help="also exercise up to 512 consecutive ranges")
    parser.add_argument("--segments", type=int, choices=range(1, 17), default=1)
    args = parser.parse_args()
    if args.single and (args.chains or args.segments != 1):
        parser.error("--single requires a single table with no chained intervals")
    stream = args.kernel.read_text().split("TEXT ·streamRows4(SB)")[1].split("\nTEXT ")[0]
    if "MOVW R2>>19, R2" in stream and not args.single:
        parser.error("the old kernel cannot read two intervals. Pass --single or a two-range kernel")
    with tempfile.TemporaryDirectory(prefix="twoarmcheck-") as folder:
        out = Path(folder)
        markers = build(out, args.kernel, args.segments)
        path = out / "data.bin"
        expected, metrics = inputs(path, args.single, args.chains, args.segments)

        def receive(words):
            for i, (got, want) in enumerate(zip(words(len(expected)), expected, strict=True)):
                if got != want:
                    raise ValueError(f"result {i}: got {got}, want {want}")

        runs = [probe.boot(out, markers, f"shift{shift}", path, receive,
                           timeout=30, shift=shift, detail=True)[2:] for shift in (3, 7)]
        if runs[0] != runs[1]:
            raise ValueError("counters changed between boots")
        for i, (actual, expected_cost) in enumerate(zip(runs[0], metrics, strict=True)):
            for key, value in expected_cost.items():
                if actual[key] != value:
                    raise ValueError(f"case {i}, {key}: got {actual[key]}, want {value}")
        print(f"{len(metrics)} matrices, {len(expected)//4} rows, {len(expected)} lanes, 2 boots OK")


if __name__ == "__main__":
    main()
