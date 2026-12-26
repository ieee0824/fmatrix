"""Replay every ARM access under read allocation, RR and random victims."""
import argparse
from array import array
import csv
import gzip
import io
from statistics import median
import subprocess
import sys
from pathlib import Path
from tempfile import TemporaryDirectory

from armprobe import probe
from armprobe.report import require
from chain_native import csv_text
import row_bands
import row_fragments
import row_grid
import row_intervals
import row_shapes
import row_triples
import row_windows
import row_rivals
import row_offsets
import row_used
import row_fresh
import row_phases
import row_union
import row_few
import row_pivot
import row_bitstream
import row_holes
import row_width_arm
import row_join_arm
import row_quick
import row_residue_arm
import row_split
import row_compact
import row_compact_arm
import row_locality_arm as local
import row_match
import row_order

ROOT = local.FOLDER/"policy"
NAMES = ("quota6", "local6", "eleven", "direct16", "quota5")
ORDER = ("order11", "local6", "eleven")
NESTED = ("local6", "seven", "seven11", "eight", "eight11")
ADJACENT = ("local6", "eight", "adjacent", "direct16")
CIRCLE = ("local6", "eight", "adjacent", "circle")
CIRCLE_TEN = ("local6", "circle", "circle10")
QUARTET = CIRCLE_TEN+("quartet",)
BANDS = ("local6", "circle", *row_bands.PLANS)
PARTS = ("local6", "circle", "radius", *row_fragments.PLANS)
CONTROLS = (*PARTS, "direct16", "dense")
INTERVALS = ("local6", "circle", "part4", *row_intervals.NEW, "direct16", "dense")
SHAPES = ("local6", "part4", *row_intervals.NEW, "shape4", "direct16", "dense")
TRIPLES = ("local6", "circle", "free4", "shape4", *row_triples.NEW, "direct16", "dense")
STATIC_LEFT = {"quartet": 4*336, **row_width_arm.STATIC, **row_join_arm.STATIC}
TEN = ORDER+("ten", "direct16", "dense")
MODES = {"write-lru": 1, "read-lru": 1, "round-victim": 4, "round-fill": 4, "random": 8}
METRICS = ("read", "write", "work")


def shape(method, items):
    m = int(items[1]["m"])
    if "joined" in items[1]:
        return (*row_join_arm.sizes(items[1])[method], 0, 0, 0)
    if "narrow" in items[1]:
        return (*row_width_arm.sizes(items[1])[method], 0, 0, 0)
    if "common_status" in items[1]:
        return (*row_residue_arm.costs(items[1])[method], 0, 0, 0)
    if "quick_terms" in items[1]:
        return (*row_quick.costs(items[1])[method], 0, 0, 0)
    if "distinct" in items[1] and method in row_holes.ARM and "live" in items[1]:
        return (*row_holes.costs(items[1], arm=True)[method], 0, 0, 0)
    if method in row_bitstream.NEW:
        return (*row_bitstream.footprint(items[1], method), 0, 0, 0)
    if method in row_pivot.NEW:
        return (*row_pivot.costs(items[1])[method], 0, 0, 0)
    if "live" in items[1] and method in row_union.NAMES:
        return (*row_union.costs(items[1], arm=True)[method], 0, 0, 0)
    if "live" in items[1] and method in (*row_few.PREVIOUS, *row_few.NEW):
        return (*row_few.costs(items[1])[method], 0, 0, 0)
    if method in row_phases.NEW:
        return (*row_phases.costs(items[1])[method], 0, 0, 0)
    if method in row_used.NEW:
        return (*row_used.costs(items[1])[method], 0, 0, 0)
    if method in row_offsets.NEW:
        return (*row_offsets.costs(items[1])[method], 0, 0, 0)
    if method in row_rivals.NEW:
        return (*row_rivals.costs(items[1])[method], 0, 0, 0)
    if "long_pairs" in items[1] and method in ("radius", "shape4", *row_windows.NEW):
        return (*row_windows.costs(items[1])[method], 0, 0, 0)
    if method in row_split.NEW:
        return (*row_split.size(method, m), 0, 0, 0)
    if method in row_triples.NEW:
        return (*row_triples.size(method, m), 0, 0, 0)
    if method in (*row_intervals.NEW, "shape4"):
        left, work = row_intervals.sizes(items[1], row_intervals.ledger()[items[1]["case"]])[method]
        return left, work, 0, 0, 0
    if method in ("radius", *row_fragments.PLANS) and "bands" in items[1]:
        left, work = row_fragments.sizes(items[1], items[1])[method]
        return left, work, 0, 0, 0
    if method in row_fragments.PLANS:
        left, work = row_fragments.sizes(items[1], row_fragments.ledger()[items[1]["case"]])[method]
        return left, work, 0, 0, 0
    if method in row_bands.PLANS:
        left, work = row_bands.sizes(items[1], items[2])[method]
        return left, work, 0, 0, 0
    if method == "ten":
        return 10*m+3722, 12600, 0, 0, 0
    if method == "dense":
        return 128*m, 1024, 0, 0, 0
    if method == "circle":
        return 12*m, 57856, 0, 0, 0
    if method == "quartet":
        return 10*m+STATIC_LEFT[method], 57856, 0, 0, 0
    if method == "circle10":
        return 10*m+1852, 57856, 0, 0, 0
    if method in NESTED[1:] or method == "adjacent":
        return (11 if method.endswith("11") else 12)*m, (21336 if method.startswith("seven") else 65024), 0, 0, 0
    left = {"quota6": 12*m, "local6": 12*m, "eleven": 11*m+1320, "direct16": 16*m, "quota5": 12*m, "order11": 11*m}
    return left[method], {"direct16": 0, "quota5": 8856}.get(method, 12600), 0, 0, 0


def boot(out, markers, jobs, method, reverse, names):
    filename = method+("-rev" if reverse else "")+".access"
    if names == row_residue_arm.ARM:
        # These conversions have a large trace. Keep one copy in memory
        # until the forward/reverse check, not all setup traces on disk.
        with TemporaryDirectory(dir=out) as tmp:
            return read_trace(out, markers, jobs, method, reverse, names, Path(tmp)/filename)
    return read_trace(out, markers, jobs, method, reverse, names, out/filename)


def read_trace(out, markers, jobs, method, reverse, names, path):
    rows = row_compact_arm.evaluate(out, markers, jobs, reverse, names=(method,), layout=shape,
                                    fixtures=row_match.FIXTURES, variant=names.index(method), lines=path,
                                    every_access=True, static_left=STATIC_LEFT.get(method, 0))
    with path.open("rb") as f:
        data = array("I")
        data.fromfile(f, path.stat().st_size//4)
    if sys.byteorder != "little":
        data.byteswap()
    pos, sentinel = 0, 0xffffffff
    blocks = {}
    for key in [None]*3+list(rows):
        end = data.index(sentinel, pos)
        if key and key[1] == "full":
            r = rows[key]
            chunk = data[pos:end]
            require(len(chunk) >= r["loads"]+r["stores"], "missing individual accesses")
            blocks[key[0]] = chunk
        pos = end+1
    require(pos == len(data), "interval order")
    return rows, blocks


def measure(jobs, names):
    out, markers = probe.build(policy=True, order="order11" in names, nested="seven" in names,
                               ten="ten" in names, adjacent="adjacent" in names, circle="circle" in names,
                               circle_ten="circle10" in names, four="quartet" in names, bands="cover" in names,
                               fragments="part4" in names, controls=names == CONTROLS, intervals=names == INTERVALS,
                               experiment={SHAPES: "shape", TRIPLES: "triple", row_windows.ARM: "window",
                                           row_rivals.ARM: "rival", row_split.ARM: "split",
                                           row_offsets.ARM: "offset", row_used.ARM: "used",
                                           row_phases.ARM: "phase", row_union.ARM: "union",
                                           row_few.ARM: "few", row_pivot.ARM: "pivot",
                                           row_bitstream.ARM: "maskstream", row_holes.ARM: "holes",
                                           row_quick.ARM: "quick", row_width_arm.ARM: "width",
                                           row_join_arm.ARM: "join", row_residue_arm.ARM: "residue"}.get(names))
    exe = out/"readcache"
    subprocess.run(["go", "build", "-o", exe, "./cmd/readcache"], cwd=probe.ROOT, check=True)
    counts, full, samples = {}, {}, []
    for method in names:
        rows, blocks = boot(out, markers, jobs, method, False, names)
        require((rows, blocks) == boot(out, markers, jobs, method, True, names), "unstable counts or addresses")
        counts.update(rows)
        full[method] = blocks
    for name in jobs:
        def fixed(m):
            return array("I", (x for x in full[m][name] if (x & 0x7fffffff) < 0x06000000//32
                               or 0x0c000000//32 <= (x & 0x7fffffff) < 0x0e000000//32))
        if "quota6" in names:
            require(fixed("quota6") == fixed("local6"), "not the same addresses")
        def pair_loads(m):
            return array("I", (x for x in full[m][name] if 0x0e000000//32 <= x < 0x10000000//32))
        if names in (row_union.ARM, row_few.ARM, row_pivot.ARM, row_bitstream.ARM, row_holes.ARM, row_quick.ARM, row_width_arm.ARM, row_join_arm.ARM, row_residue_arm.ARM):
            info = jobs[name][1]
            m = int(info["m"])
            require(len(pair_loads("shape4")) == 8*m, "shape work reads")
            if names in (row_width_arm.ARM, row_join_arm.ARM):
                # Each hand-written LDRD fetches one 8-byte entry. The
                # portable tail reads two consecutive 32-bit halves on
                # the same line. Check both, then compare logical reads.
                def entries(label):
                    block = {"wide24": 8, "wide20": 8, "fixed18": 16, "join18": 16}.get(label, 32)
                    native = 0 if label in ("class17", "first17", "go17") else m//block*block
                    raw = pair_loads(label)
                    tail = raw[2*native:]
                    require(len(raw) == 2*native+4*(m-native) and tail[::2] == tail[1::2],
                            f"{name} {label}: invalid table access or split read")
                    return raw[:2*native]+tail[::2]
                logical = {key: entries(key) for key in names[4:-2]}
                if names == row_join_arm.ARM:
                    require(logical["lookup17"][::2] == logical["expand17"][::2],
                            name+": materialization changed the first address stream")
                else:
                    require(logical["wide24"] == logical["wide20"] == logical["wide19"],
                            name+": changing the bit width changed the lookup lines")
                    require(logical["scale7"] == logical["scale6"] and logical["go17"] == logical["orbit17"],
                            name+": different scaled or orbit table lines")
            if names == row_residue_arm.ARM:
                for old, new in (("rewrite", "writevec"), ("repair", "vector"),
                                 ("repairbits", "vecbits"), ("residual", "resvec")):
                    require(pair_loads(old) == pair_loads(new),
                            f"{name}: accelerated correction changed table lines for {old}")
            if names == row_quick.ARM:
                for g in "34":
                    require(pair_loads("quick"+g) == pair_loads("quickbits"+g) == pair_loads("stream"+g),
                            name+" group "+g+": packed stream changed tables")
            if names == row_bitstream.ARM:
                for g in "345":
                    require(pair_loads("bits"+g) == pair_loads("word"+g) == pair_loads("pivot"+g),
                            name+" group "+g+": different table lines")
            for method in names[1:-2]:
                if method in row_union.NEW:
                    init, scan = row_union.guest_reads(method, info)
                elif names == row_residue_arm.ARM:
                    init, scan = row_residue_arm.guest_reads(method, info)
                elif names == row_quick.ARM:
                    init, scan = row_quick.guest_reads(method, info)
                elif names == row_join_arm.ARM:
                    init, scan = row_join_arm.guest_reads(method, info)
                elif names == row_width_arm.ARM:
                    init, scan = row_width_arm.guest_reads(method, info)
                elif names == row_holes.ARM:
                    init, scan = row_holes.guest_reads(method, info)
                elif method in (*row_pivot.NEW, *row_bitstream.NEW):
                    init, scan = row_pivot.guest_reads(row_bitstream.source(method), info)
                elif method in row_few.NEW:
                    init, scan = int(info[method+"_init"]), 24
                elif method == "active6":
                    init, scan = row_phases.initial_reads(method, info), 24
                else:
                    _, init, count = row_used.reads(method, info)
                    scan = 8*count
                actual = counts[name, "full", method]["work_read_B"]
                require(actual == init+scan*m, f"{name} {method}: {actual} vs {init+scan*m} bytes")
            continue
        if names == row_phases.ARM:
            info = jobs[name][1]
            m = int(info["m"])
            for method in names[:-2]:
                if method in row_phases.NEW:
                    initial = row_phases.initial_reads(method, info)
                    expected = initial+24*m
                    got = counts[name, "full", method]["work_read_B"]
                    require(got == expected, f"{name} {method}: {got} vs {expected} bytes of reads")
                    continue
                initial, _, q = row_used.reads(method, info)
                require(len(pair_loads(method)) == initial+q*m, method+": work trace")
            # Labels, placement of ranks and visit method may change. These
            # four versions must still request the same cache lines in order.
            base = pair_loads("stream6")
            for label in ("plane6", "five6", "queue6"):
                require(pair_loads(label) == base, name+" "+label+": changed right reads")
            continue
        if names == row_used.ARM:
            info = jobs[name][1]
            for method in names[:-2]:
                initial, _, q = row_used.reads(method, info)
                lines = pair_loads(method)
                expected = initial+q*int(info["m"])
                require(len(lines) == expected, f"{name} {method}: {len(lines)} vs {expected} work accesses")
            require(pair_loads("arc24") == pair_loads("arc25") == pair_loads("stride7"),
                    "block format changed the table requests")
            continue
        if names in (row_rivals.ARM, row_offsets.ARM):
            scans = {}
            for method in names[:-2]:
                before, q = row_offsets.guest_reads(method)
                lines = pair_loads(method)
                expected = 2*before+q*int(jobs[name][1]["m"])
                require(len(lines) == expected, f"{name} {method}: {len(lines)} vs {expected} work accesses")
                scans[method] = lines[2*before:]
            if names == row_rivals.ARM:
                require(scans["win4"] == scans["zip4"] == scans["carry4"], "hole scan changed")
                require(scans["win6"] == scans["win8"], "window scan changed")
            else:
                require(pair_loads("rank5") == pair_loads("rank5pad"), "padded table reads changed")
            for i in range(0, len(scans["fold4"]), 4):
                require(sorted(scans["fold4"][i:i+4]) == sorted(scans["rank6"][i:i+4]), "fold lines changed")
            continue
        if names == row_split.ARM:
            for method in names[:-2]:
                m = int(jobs[name][1]["m"])
                triples, reads = 0, (6 if method == "local6" else 8)
                if method in row_triples.NEW:
                    triples, reads = row_triples.components(method)[1], int(method[-1])
                if method in row_split.NEW:
                    triples, reads = row_split.components(method)[1], 7
                require(len(pair_loads(method)) == 2*triples+reads*m, f"{name} {method}: wrong work accesses")
            for a, b in (("triple7", "line11"), ("split7", "split11")):
                u, v = pair_loads(a), pair_loads(b)
                require(u[:16800] == v[:16800], "construction order")
                for i in range(16800, len(u), 7):
                    require(sorted(u[i:i+7]) == sorted(v[i:i+7]), "different seven-read rows")
            continue
        if names in (TRIPLES, row_windows.ARM):
            for method in names[1:-2]:
                # QEMU reports one LDRD per final rank and both word
                # loads of each LDM when expanding the pair triangle.
                m = int(jobs[name][1]["m"])
                expected = 8*m
                if method in row_triples.NEW:
                    expected = int(method[-1])*m+2*row_triples.components(method)[1]
                if method in row_windows.NEW:
                    # One LDRD per final rank. 24 pairs at the start, then four for
                    # each of the 63 advances, read with multi-register loads.
                    expected = 5*m+2*(24+4*63)
                actual = len(pair_loads(method))
                require(actual == expected, f"{name} {method}: work accesses {actual} vs {expected}")
            if names == row_windows.ARM:
                def scans(label):
                    return pair_loads(label)[2*(24+4*63):]
                require(scans("win6") == scans("win8"), "different ranks in padded layout")
            continue
        if "cover" in names or "part4" in names:
            for method in names[1:]:
                if method in ("direct16", "dense"):
                    continue
                require(len(pair_loads(method)) == 8*int(jobs[name][1]["m"]), "band lookup count")
            continue
        if "circle10" in names:
            wide = pair_loads("circle")
            for short_name in names[2:]:
                short = pair_loads(short_name)
                require(len(wide) == len(short) == 8*int(jobs[name][1]["m"]), "circle loads")
                for i in range(0, len(wide), 8):
                    require(sorted(wide[i:i+8]) == sorted(short[i:i+8]), "different cyclic cache lines")
            continue
        if "adjacent" in names:
            for method in ("eight", "adjacent", "circle"):
                if method not in names:
                    continue
                require(len(pair_loads(method)) == 8*int(jobs[name][1]["m"]), "eight lookups per row")
            continue
        if "seven" in names:
            for method, depth in (("seven", 7), ("eight", 8)):
                lines = pair_loads(method)
                require(lines == pair_loads(method+"11") and len(lines) == depth*int(jobs[name][1]["m"]),
                        "row packing changed pair loads")
            continue
        original = pair_loads("local6")
        require(original == pair_loads("eleven"), "pair stream changed")
        for alternative in ("order11", "ten"):
            if alternative not in names:
                continue
            other = pair_loads(alternative)
            require(len(original) == len(other) == 6*int(jobs[name][1]["m"]), "pair loads")
            for i in range(0, len(other), 6):
                require(sorted(original[i:i+6]) == sorted(other[i:i+6]), "different pair cache lines")
    for method in names:
        stream = array("I")
        for name in jobs:
            stream.extend(full[method][name])
            stream.append(0xffffffff)
        if sys.byteorder != "little":
            stream.byteswap()
        output = subprocess.check_output([exe], input=stream.tobytes()).decode()
        for line in csv.reader(io.StringIO(output)):
            i, policy, seed, shift, *stats = line
            samples.append(dict(case=list(jobs)[int(i)], method=method, policy=policy,
                                seed=seed, shift=shift, **dict(zip(METRICS, stats, strict=True))))
        print("replayed", method, flush=True)
    return counts, samples


def reports(jobs, counts, rows, names):
    comparisons = ([("order11", "local6"), ("order11", "eleven"), ("eleven", "local6")]
                   if "order11" in names else [("local6", "quota6"), ("eleven", "local6"),
                                               ("local6", "direct16"), ("quota5", "direct16")])
    if "seven" in names:
        comparisons = [(a, b) for i, a in enumerate(names) for b in names[:i]]
    if "ten" in names:
        comparisons = [("ten", ref) for ref in names if ref != "ten"]
    if "adjacent" in names:
        new = "circle" if "circle" in names else "adjacent"
        comparisons = [(new, ref) for ref in names if ref != new]
    if "circle10" in names:
        comparisons = [("circle10", "circle"), ("circle10", "local6")]
    if "quartet" in names:
        comparisons = [("quartet", ref) for ref in names[:-1]]
    if "part4" in names:
        comparisons = [(a, b) for i, a in enumerate(names) if i >= 3 for b in names[:i]]
    if names == CONTROLS:
        comparisons = [(a, b) for b in ("direct16", "dense") for a in names if a != b]
    if names == INTERVALS:
        comparisons = [(a, b) for i, a in enumerate(names) if a in row_intervals.NEW
                       for b in (*names[:i], "direct16", "dense")]
    if names == SHAPES:
        comparisons = [("shape4", ref) for ref in names if ref != "shape4"]
    if names == TRIPLES:
        comparisons = [(a, b) for i, a in enumerate(names) if a in row_triples.NEW
                       for b in (*names[:i], "direct16", "dense")]
    if names == row_split.ARM:
        comparisons = [(a, "circle" if b == "circle2" else b) for a, b in row_split.PAIRS]
    if names == row_rivals.ARM:
        comparisons = row_rivals.PAIRS
    if names == row_offsets.ARM:
        comparisons = row_offsets.PAIRS
    if names == row_used.ARM:
        comparisons = row_used.PAIRS
    if names == row_phases.ARM:
        comparisons = row_phases.PAIRS
    if names == row_union.ARM:
        comparisons = row_union.PAIRS
    if names == row_few.ARM:
        comparisons = row_few.PAIRS
    if names == row_pivot.ARM:
        comparisons = row_pivot.PAIRS
    if names == row_bitstream.ARM:
        comparisons = row_bitstream.PAIRS
    if names == row_width_arm.ARM:
        comparisons = row_width_arm.PAIRS
    if names == row_join_arm.ARM:
        comparisons = row_join_arm.PAIRS
    if names == row_residue_arm.ARM:
        comparisons = row_residue_arm.PAIRS
    if names == row_quick.ARM:
        comparisons = row_quick.PAIRS
    if names == row_holes.ARM:
        comparisons = [(a, b) for a, b in row_holes.PAIRS if a in names and b in names]
    if names == row_windows.ARM:
        comparisons = [(a, b) for i, a in enumerate(names) if a in row_windows.NEW
                       for b in (*names[:i], "direct16", "dense")]
    if "cover" in names:
        comparisons = [(a, b) for i, a in enumerate(names) if i >= 2 for b in names[:i]]
    require(len(counts) == 2*len(jobs)*len(names), "ARM roster")
    require(len(rows) == len(jobs)*len(names)*sum(MODES.values())*128, "replay roster")
    data = {(r["case"], r["method"], r["policy"], int(r["seed"]), int(r["shift"])):
            tuple(int(r[k]) for k in METRICS) for r in rows}
    require(len(data) == len(rows), "duplicate replay")
    summary, differences = [], []
    for name, items in jobs.items():
        m = int(items[1]["m"])
        for method in names:
            r = counts[name, "full", method]
            prep = counts[name, "setup", method]
            left, work = shape(method, items)[:2]
            require(int(prep["allocated_B"])+STATIC_LEFT.get(method, 0) >= left and int(r["allocated_B"]) == 0, "wrong allocation")
            triple_reads = 8*row_triples.components(method)[1] if method in row_triples.NEW else 0
            extra = 8*(24+4*63) if method in row_windows.NEW else triple_reads
            scan_size = 48
            if method in row_split.NEW:
                extra, scan_size = 8*row_split.components(method)[1], 56
            if method in (*row_rivals.NEW, *row_offsets.NEW):
                before, q = row_offsets.guest_reads(method)
                extra, scan_size = 8*before, 8*q
            if method in row_used.NEW:
                _, extra, q = row_used.reads(method, items[1])
                scan_size = 8*q
            if method in (*row_pivot.NEW, *row_bitstream.NEW):
                extra, scan_size = row_pivot.guest_reads(row_bitstream.source(method), items[1])
            dst_read, dst_write = 0, 16*m
            if names == row_residue_arm.ARM:
                dst_read, dst_write = row_residue_arm.destination(method, items[1])
                if method in row_residue_arm.ARM[2:-2]:
                    extra, scan_size = row_residue_arm.guest_reads(method, items[1])
            if names == row_quick.ARM and method in row_quick.ARM[2:-2]:
                extra, scan_size = row_quick.guest_reads(method, items[1])
            if names == row_width_arm.ARM and method in row_width_arm.ARM[2:-2]:
                extra, scan_size = row_width_arm.guest_reads(method, items[1])
            if names == row_join_arm.ARM and method in row_join_arm.ARM[2:-2]:
                extra, scan_size = row_join_arm.guest_reads(method, items[1])
            if names == row_holes.ARM and method in ("skip", *row_holes.SHORT, *row_holes.NEW):
                extra, scan_size = row_holes.guest_reads(method, items[1])
            if method in row_few.NEW:
                extra, scan_size = int(items[1][method+"_init"]), 24
            if method in row_union.NEW:
                extra, scan_size = row_union.guest_reads(method, items[1])
            if method in row_phases.NEW:
                extra, scan_size = row_phases.initial_reads(method, items[1]), 24
            require(tuple(int(r[k]) for k in ("left_B", "work_B", "dst_read_B", "dst_write_B",
                                                "work_read_B")) == (left, work, dst_read, dst_write,
                                                {"direct16": 0, "quota5": 40, "dense": 1024,
                                                 "seven": 56, "seven11": 56,
                                                 "eight": 64, "eight11": 64, "adjacent": 64,
                                                 "circle": 64, "circle10": 64, "quartet": 64,
                                                 "trim": 64, "radius": 64, "cover": 64,
                                                 "free4": 64, "short4": 32 if names == row_holes.ARM else 64,
                                                 "exact4": 64, "shape4": 64,
                                                 "triple8": 64, "triple7": 56,
                                                 "win4": 40, "win6": 40, "win8": 40,
                                                 "part4": 64, "part8": 64, "part16": 64}.get(method, scan_size)*m+extra),
                    f"{name}/{method} expected left={left}, work={work}, step={scan_size}, "
                    f"extra={extra}, got {r}")
            require(data[name, method, "write-lru", 0, 0] ==
                    tuple(int(r[k]) for k in ("l1_rmiss", "l1_wmiss", "work_rmiss")), "plugin replay")
        if "quota6" in names:
            for k in ("insns", "loads", "stores", "read_B", "write_B", "stack_read_B", "stack_write_B"):
                require(counts[name, "full", "local6"][k] == counts[name, "full", "quota6"][k], "changed loop")
        for policy, seeds in MODES.items():
            observed = {}
            for method in names:
                values = [data[name, method, policy, seed, shift] for seed in range(seeds) for shift in range(128)]
                observed[method] = values
                row = dict(case=name, m=m, method=method, policy=policy, scenarios=len(values))
                for field, a in zip(METRICS, zip(*values), strict=True):
                    row.update({field+"_min": min(a), field+"_med": median(a), field+"_max": max(a)})
                summary.append(row)
            for method, ref in comparisons:
                row = dict(case=name, m=m, method=method, reference=ref, policy=policy, scenarios=seeds*128)
                for j, k in enumerate(METRICS):
                    d = [a[j]-b[j] for a, b in zip(observed[ref], observed[method], strict=True)]
                    row.update({k+"_min": min(d), k+"_med": median(d), k+"_max": max(d),
                                k+"_wins": sum(x > 0 for x in d), k+"_losses": sum(x < 0 for x in d)})
                differences.append(row)
    return summary, differences


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--offline", action="store_true")
    ap.add_argument("--check", action="store_true")
    variant = ap.add_mutually_exclusive_group()
    variant.add_argument("--controls", action="store_true",
                         help="add direct16 and dense in a separate --small or --fragments guest")
    variant.add_argument("--intervals", action="store_true",
                         help="free starts, variable length and controls on --small or --fragments")
    variant.add_argument("--shapes", action="store_true",
                         help="mask grouping and interval controls on --small or --fragments")
    variant.add_argument("--split", action="store_true", help="split a triple block in two for pair selection")
    variant.add_argument("--triples", action="store_true",
                         help="local triples, seven and eight loads, on --fragments")
    group = ap.add_mutually_exclusive_group()
    group.add_argument("--fresh", action="store_true", help="new local supports and paired arc boundaries")
    group.add_argument("--residue", action="store_true", help="rewrites, swaps and shared differences")
    group.add_argument("--quick", action="store_true", help="verified affine plans without rational fallback")
    group.add_argument("--join", action="store_true", help="shared address fields in two right tables")
    group.add_argument("--width", action="store_true", help="two exact lookups per 17 to 24-bit row")
    group.add_argument("--holes", action="store_true", help="two lookups from four to six omitted columns")
    group.add_argument("--bitstream", action="store_true", help="unrolled packed supports")
    group.add_argument("--pivot", action="store_true", help="fixed row degree and signed complement sharing")
    group.add_argument("--few", action="store_true", help="eight-position blocks and union controls")
    group.add_argument("--union", action="store_true", help="active column and permutation controls")
    group.add_argument("--phases", action="store_true", help="signed half tables, 6 KiB and label projections")
    group.add_argument("--used", action="store_true", help="active subsets and 16-row streams")
    group.add_argument("--offsets", action="store_true", help="fixed block strides and five-byte direct ranks")
    group.add_argument("--rivals", action="store_true", help="folded subsets and fixed-field window codes")
    group.add_argument("--windows", action="store_true", help="local circular supports with window subtraction")
    group.add_argument("--small", action="store_true", help="24 new small inputs and all start widths")
    group.add_argument("--fragments", action="store_true", help="selected intervals of starts")
    group.add_argument("--bands", action="store_true", help="only selected circular diagonals")
    group.add_argument("--quartet", action="store_true", help="336-entry quartet decoder")
    group.add_argument("--circle-ten", action="store_true", help="reordered ten-byte cyclic references")
    group.add_argument("--circle", action="store_true", help="minimum cyclic table and three controls")
    group.add_argument("--adjacent", action="store_true", help="sorted adjacent pairs and three controls")
    group.add_argument("--nested", action="store_true", help="seven, eight, both widths and the six-pair control")
    group.add_argument("--ten", action="store_true", help="six-pair compression including the joint rank")
    group.add_argument("--order", action="store_true", help="the two 11-byte forms and their 12-byte control")
    args = ap.parse_args()
    if args.residue:
        names, folder = row_residue_arm.ARM, row_residue_arm.ROOT
    elif args.join:
        names, folder = row_join_arm.ARM, row_join_arm.ROOT
    elif args.width:
        names, folder = row_width_arm.ARM, row_width_arm.ROOT
    elif args.quick:
        names, folder = row_quick.ARM, row_quick.ROOT
    elif args.holes:
        names, folder = row_holes.ARM, row_holes.ROOT
    elif args.bitstream:
        names, folder = row_bitstream.ARM, row_bitstream.ROOT
    elif args.pivot:
        names, folder = row_pivot.ARM, row_pivot.ROOT
    elif args.few:
        names, folder = row_few.ARM, row_few.ROOT
    elif args.union:
        names, folder = row_union.ARM, row_union.ROOT
    elif args.phases:
        names, folder = row_phases.ARM, row_phases.ROOT
    elif args.fresh:
        names, folder = row_used.ARM, row_fresh.ROOT
    elif args.used:
        names, folder = row_used.ARM, row_used.ROOT
    elif args.offsets:
        names, folder = row_offsets.ARM, row_offsets.ROOT
    elif args.rivals:
        names, folder = row_rivals.ARM, row_rivals.ROOT
    elif args.windows:
        names, folder = row_windows.ARM, row_windows.ROOT
    elif args.small:
        names, folder = PARTS, row_grid.ROOT
    elif args.fragments:
        names, folder = PARTS, row_fragments.ROOT
    elif args.bands:
        names, folder = BANDS, row_bands.ROOT
    elif args.quartet:
        names, folder = QUARTET, local.FOLDER.parent/"circle"/"four"
    elif args.circle_ten:
        names, folder = CIRCLE_TEN, local.FOLDER.parent/"circle"/"ten"
    elif args.circle:
        names, folder = CIRCLE, local.FOLDER.parent/"circle"
    elif args.adjacent:
        names, folder = ADJACENT, local.FOLDER.parent/"adjacent"
    elif args.ten:
        names, folder = TEN, local.FOLDER.parent/"ten"
    elif args.nested:
        names, folder = NESTED, local.FOLDER.parent/"nested"
    elif args.order:
        names, folder = ORDER, ROOT/"order"
    else:
        names, folder = NAMES, ROOT
    if args.controls:
        if names != PARTS:
            ap.error("--controls requires --small or --fragments")
        names, folder = CONTROLS, folder/"controls"
    if args.intervals or args.shapes:
        if names != PARTS:
            ap.error("the interval and shape guests require --small or --fragments")
        names, folder = (SHAPES, row_shapes.ROOT) if args.shapes else (INTERVALS, row_intervals.ROOT)
        if args.small:
            folder = folder/"small"
    if args.split:
        if not args.fragments:
            ap.error("--split requires --fragments")
        names, folder = row_split.ARM, row_split.ROOT
    if args.triples:
        if not args.fragments:
            ap.error("--triples requires --fragments")
        names, folder = TRIPLES, row_triples.ROOT
    counters = folder/"armv6.csv"
    raw_path = folder/"replay.csv.gz"
    if args.residue:
        jobs = row_residue_arm.archive(not args.offline)
        require(len(jobs) == 32, "repair inventory")
    elif args.join:
        jobs = row_join_arm.archive(not args.offline)
        require(len(jobs) == 4, "shared address inventory")
    elif args.width:
        jobs = row_width_arm.archive(not args.offline)
        require(len(jobs) == 4, "narrow row inventory")
    elif args.quick:
        jobs = row_quick.archive(not args.offline)
        require(len(jobs) == 21, "affine inventory")
    elif args.holes:
        jobs = {name: (None, r) for name, r in row_holes.archive(not args.offline).items()
                if int(r["m"]) in row_holes.SIZES[:4]}
        require(len(jobs) == 12, "omitted column inventory")
    elif args.few or args.union or args.pivot or args.bitstream:
        archive = row_few.archive if args.few else row_union.archive
        jobs = {name: (None, r) for name, r in archive(not args.offline).items()
                if int(r["m"]) in row_union.SIZES[:4]}
        require(len(jobs) == (4 if args.few else 24), "column inventory")
    elif args.fresh or args.phases:
        archive = row_phases.archive if args.phases else row_fresh.archive
        jobs = {name: (None, r) for name, r in archive(not args.offline).items()
                if int(r["m"]) in row_fresh.ARM_SIZES}
        require(len(jobs) == 20, "fresh inventory")
    elif args.windows or args.rivals or args.offsets or args.used:
        archive = row_used.archive if args.used else row_windows.archive
        jobs = {name: (None, r) for name, r in archive(not args.offline).items() if int(r["m"]) <= 16384}
        require(len(jobs) == 23, "window inventory")
    elif args.small:
        jobs = {name: (None, r) for name, r in row_grid.archive(not args.offline).items()}
    elif args.bands or args.fragments:
        ledger = row_bands.ledger()
        jobs = {name: (None, r, ledger[name]) for name, r in row_bands.references(not args.offline).items()
                if int(r["m"]) <= 16384}
        require(len(jobs) == 19, "band inventory")
    else:
        jobs = local.cases(not args.offline)
    if args.offline:
        records = row_compact.read(counters)
        counts = {(r["case"], r["phase"], r["method"]): r for r in records}
        require(len(records) == len(counts), "duplicate ARM record")
        with gzip.open(raw_path, "rt", newline="") as f:
            samples = list(csv.DictReader(f))
    else:
        counts, samples = measure(jobs, names)
    summary, diff = reports(jobs, counts, samples, names)
    if not args.offline:
        row_order.output(counters, counts.values(), args.check)
        raw = csv_text(samples).encode()
        if args.check:
            require(gzip.decompress(raw_path.read_bytes()) == raw, "changed replay records")
        else:
            raw_path.write_bytes(gzip.compress(raw, mtime=0))
    row_order.output(folder/"summary.csv", summary, args.check)
    row_order.output(folder/"differences.csv", diff, args.check)


if __name__ == "__main__":
    main()
