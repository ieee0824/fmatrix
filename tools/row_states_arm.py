"""ARM1176 two-boot checks on public state tables and replay of complete product traces."""
from argparse import ArgumentParser
from array import array
import csv
import gzip
from hashlib import sha256
import io
from pathlib import Path
from statistics import median
import struct
import subprocess
import sys
from tempfile import TemporaryDirectory

from armprobe import probe
from armprobe.report import require
from exploration.rivals.sixteenth.codec import expand
import row_compact
import row_compact_arm
import row_match
from row_order import output
import row_states

ROOT = row_states.ROOT/"arm"
METHODS = ("dense", "direct8", "panel-four", "panel-byte", "three", "sparse3", "bytes3",
           "few", "sparsefew", "bytesfew")
METRICS = ("read", "write", "work")
MODES = {"write-lru": 1, "read-lru": 1, "round-victim": 4, "round-fill": 4, "random": 8}
PAIRS = ("sparse3/three bytes3/sparse3 sparsefew/few bytesfew/sparsefew sparse3/panel-four"
         " bytes3/panel-four bytes3/panel-byte sparse3/dense bytes3/dense bytes3/direct8"
         " sparsefew/sparse3 few/three").split()


def jobs(write):
    return {k: (None, dict(r, degree=int(r["nnz"])//int(r["m"]))) for k, r in row_states.archive(write).items()}


def shape(method, items):
    left, work = row_states.costs(items[1])[method]
    return left, 2*work if method == "dense" else work, 0, 0, 0


def trace_digest(data):
    if sys.byteorder == "little":
        return sha256(data.tobytes()).hexdigest()
    little = data[:]
    little.byteswap()
    return sha256(little.tobytes()).hexdigest()


def recipes(inputs):
    cache, result = {}, {}
    for name, (_, r) in inputs.items():
        m, k = int(r["m"]), int(r["k"])
        source = row_match.FIXTURES/(name+".pmm1")
        data = source.read_bytes()[64:64+m*k]
        key = k, tuple(sorted(data[i*k:(i+1)*k] for i in range(m)))
        sig = expand.signatures(data, m, k)
        if key not in cache:
            cache[key] = expand.solve(sig, m)
        for group, mode in (("three", "short3"), ("few", "short")):
            parts = cache[key][mode][-1]
            require(sha256(expand.pack(sig, m, parts)).hexdigest() == r[group+"_sha256"], "wrong partition")
            code = bytes([len(parts), *map(len, parts)])+bytes(j for part in parts for j in part)
            require(len(code) <= min(137, 4*m), "column schedule size")
            result[name, group] = code
    return result


def attach(out, name, r, code):
    path = name+".pmm1"
    raw = bytearray((row_match.FIXTURES/path).read_bytes())
    # Reuse the guest's optional row-order space. Only prescribed column
    # IDs and group lengths go there. A, B and the expected C stay intact.
    raw.extend(code)
    raw.extend(bytes(4*int(r["m"])-len(code)))
    struct.pack_into("<I", raw, 4, len(raw))
    struct.pack_into("<I", raw, 32, len(raw)-32)
    struct.pack_into("<I", raw, 48, len(code))
    (out/path).write_bytes(raw)


def slices(path, order):
    # Keep only products. Some setup intervals are much larger because
    # they include transposition and temporary class labels.
    with path.open("rb") as f:
        traces = {}
        keys = [None]*3+list(order)
        step = 0
        while buf := f.read(4 << 20):
            a = array("I")
            a.frombytes(buf)
            if sys.byteorder != "little":
                a.byteswap()
            pos = 0
            while pos < len(a):
                try:
                    end = a.index(0xffffffff, pos)
                except ValueError:
                    end = len(a)
                require(step < len(keys), "too many traces")
                key = keys[step]
                if key and key[1] == "full":
                    traces.setdefault(key[0], array("I")).extend(a[pos:end])
                if end < len(a):
                    step += 1
                pos = end+1
        require(step == len(keys), "ARM missing trace delimiter")
    return traces


class Samples:
    """Three uint32 values per shift. No million-row list of Python dicts."""

    def __init__(self, inputs, methods=METHODS):
        self.methods = methods
        self.inputs = list(inputs)
        self.groups = {}
        self.count = 0

    def add(self, name, method, policy, seed, shift, read, write, work):
        seed, shift = int(seed), int(shift)
        key = name, method, policy
        require(0 <= shift < 128 and 0 <= seed < MODES[policy], "bad cache replay coordinate")
        if key not in self.groups:
            self.groups[key] = array("I")
        buf = self.groups[key]
        require(len(buf) == (128*seed+shift)*3, "missing or duplicate sample")
        buf.extend((int(read), int(write), int(work)))
        self.count += 1

    def rows(self):
        yield ("case", "method", "policy", "seed", "shift", *METRICS)
        for method in self.methods:
            for name in self.inputs:
                for policy, n in MODES.items():
                    buf = self.groups[name, method, policy]
                    for i in range(128*n):
                        yield (name, method, policy, i//128, i % 128, *buf[3*i:3*i+3])

    def load(self, path):
        with gzip.open(path, "rt") as f:
            rows = csv.reader(f)
            require(tuple(next(rows)) == next(self.rows()), "sample columns")
            for r in rows:
                self.add(*r)

    def save(self, path, check):
        if check:
            with gzip.open(path, "rt") as f:
                for old, row in zip(csv.reader(f), self.rows(), strict=True):
                    require(old == list(map(str, row)), "cache sample changed")
        else:
            with gzip.GzipFile(filename=str(path), mode="wb", mtime=0, compresslevel=5) as raw:
                with io.TextIOWrapper(raw, newline="") as stream:
                    csv.writer(stream, lineterminator="\n").writerows(self.rows())


def measure(inputs, methods=METHODS, replay=True, *, experiment="states", roster=METHODS, layout=shape, borrowed=(),
            on_trace=None):
    out, markers = probe.build(experiment=experiment)
    plans = recipes(inputs) if experiment == "states" else None
    exe = out/"readcache"
    if replay:
        subprocess.run(["go", "build", "-o", exe, "./cmd/readcache"], cwd=probe.ROOT, check=True)
    counts, lines, seen = {}, Samples(inputs, methods), []
    for label in methods:
        variant = roster.index(label)
        source = row_match.FIXTURES
        if plans is not None and variant >= 4:
            source = out
            for name, (_, r) in inputs.items():
                attach(out, name, r, plans[name, "three" if variant < 7 else "few"])
        both = []
        for rev in (False, True):
            with TemporaryDirectory(dir=out) as folder:
                path = Path(folder)/"memory.trace" if replay else None
                rows = row_compact_arm.evaluate(out, markers, inputs, rev, names=(label,), layout=layout,
                                                fixtures=source, variant=variant, lines=path, every_access=replay,
                                                borrowed=label in borrowed)
                traces = slices(path, rows) if replay else {}
                both.append((rows, traces))
        require(both[0] == both[1], "ARM boot order sensitivity: "+label)
        rows, traces = both[0]
        counts.update(rows)
        if not replay:
            continue
        merged = array("I")
        for name in inputs:
            raw = traces[name]
            r = rows[name, "full", label]
            if on_trace is not None:
                on_trace(name, label, r, raw)
            require(len(raw) >= r["loads"]+r["stores"], "incomplete memory events")
            seen.append(dict(case=name, method=label, lines=len(raw), sha256=trace_digest(raw)))
            merged.extend(raw)
            merged.append(0xffffffff)
        if sys.byteorder != "little":
            merged.byteswap()
        raw_csv = subprocess.check_output([exe], input=merged.tobytes()).decode()
        for record in csv.reader(io.StringIO(raw_csv)):
            lines.add(lines.inputs[int(record[0])], label, *record[1:])
        print("replayed", label, flush=True)
    return counts, seen, lines


def verify(inputs, counts, methods=METHODS):
    require(len(counts) == len(inputs)*len(methods)*2, "ARM roster")
    for case, items in inputs.items():
        r = items[1]
        m = int(r["m"])
        for label in methods:
            left, work = shape(label, items)[:2]
            for phase in ("setup", "full"):
                sample = counts[case, phase, label]
                for k, v in (("m", m), ("k", int(r["k"])), ("left_B", left), ("work_B", work),
                             ("dst_read_B", 0), ("dst_write_B", 16*m if phase == "full" else 0)):
                    require(int(sample[k]) == v, f"{case} {phase} {label} {k}: {sample[k]} != {v}")
                require(int(sample["insns"]) > 0 and (int(sample["allocated_B"]) >= left if phase == "setup"
                        else int(sample["allocated_B"]) == 0), "ARM allocation")
            if label in ("sparse3", "bytes3", "sparsefew", "bytesfew"):
                prefix = "few_" if label.endswith("few") else "three_"
                reads = int(r[prefix+"adds"])-int(r[prefix+"flips"])+m*int(r[prefix+"groups"])
                actual = int(sample["work_read_B"])
                require(actual == 8*reads, f"{case} {label} work reads {actual} != {8*reads}")


def summarize(inputs, counts, seen, lines, pairs=PAIRS):
    total = len(inputs)*len(lines.methods)
    require(len(seen) == total and lines.count == total*sum(MODES.values())*128, "ARM cache roster")
    stamp = {(x["case"], x["method"]): x for x in seen}
    grid = lines.groups
    summary, ratios = [], []
    for name in inputs:
        for method in lines.methods:
            r = counts[name, "full", method]
            x = stamp[name, method]
            require(len(x["sha256"]) == 64 and int(x["lines"]) >= int(r["loads"])+int(r["stores"]), "trace")
            for policy, n in MODES.items():
                a = grid[name, method, policy]
                require(len(a) == 3*128*n, "cache policy roster")
                initial = tuple(a[:3])
                if policy == "write-lru":
                    expect = tuple(int(r[k]) for k in ("l1_rmiss", "l1_wmiss", "work_rmiss"))
                    require(initial == expect, "trace differs from online LRU")
                record = dict(case=name, method=method, policy=policy)
                for j, key in enumerate(METRICS):
                    values = a[j::3]
                    record.update({key+"_min": min(values), key+"_med": median(values), key+"_max": max(values)})
                summary.append(record)
        for pair in pairs:
            method, ref = pair.split("/")
            a, b = (counts[name, "full", key] for key in (method, ref))
            row = dict(case=name, method=method, reference=ref, insns=int(a["insns"]), versus=int(b["insns"]),
                       ratio=f'{int(a["insns"])/int(b["insns"]):.7f}')
            for policy, n in MODES.items():
                x, y = grid[name, method, policy], grid[name, ref, policy]
                delta = [x[i]-y[i] for i in range(0, 3*n*128, 3)]
                row.update({policy+"_min": min(delta), policy+"_med": median(delta), policy+"_max": max(delta)})
            ratios.append(row)
    return summary, ratios


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--smoke", action="store_true", help="short boot check, no tracked outputs")
    ap.add_argument("--no-replay", action="store_true", help="two-boot correctness check only")
    args = ap.parse_args()
    inputs = jobs(not args.offline)
    if args.smoke:
        require(not args.offline, "smoke uses QEMU")
        names = list(inputs)
        inputs = {names[i]: inputs[names[i]] for i in (0, 9, 14, 21, 26, 31, 36, 45)}
    archive = ROOT/"samples.csv.gz"
    if args.offline:
        counts = {(r["case"], r["phase"], r["method"]): r for r in row_compact.read(ROOT/"counts.csv")}
        seen = row_compact.read(ROOT/"traces.csv")
        lines = Samples(inputs)
        lines.load(archive)
    else:
        counts, seen, lines = measure(inputs, replay=not args.no_replay)
    verify(inputs, counts)
    if args.no_replay:
        print("verified counters", len(counts))
        return
    summary, ratios = summarize(inputs, counts, seen, lines)
    if not args.smoke:
        output(ROOT/"counts.csv", counts.values(), args.check)
        output(ROOT/"traces.csv", seen, args.check)
        if not args.offline:
            lines.save(archive, args.check)
        output(ROOT/"policies.csv", summary, args.check)
        output(ROOT/"differences.csv", ratios, args.check)
    print("verified", len(inputs), "inputs,", len(counts)//2, "products per boot,", lines.count, "cache replays")


if __name__ == "__main__":
    main()
