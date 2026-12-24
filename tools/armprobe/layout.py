"""Run the fixed 64-value layout experiment in both ARM orders."""
import argparse
import csv
import struct
import sys

if __package__:
    from . import layout_cases as cases, probe, report
else:
    import layout_cases as cases
    import probe
    import report

PHASES = ("left", "right", "mul")


def rounded(size):
    return (size+7) & ~7


def configuration(code, meta):
    if code >= cases.MASK_START:
        return mask_configuration(code-cases.MASK_START, meta)
    layout = cases.LAYOUTS[code & 7]
    offset = 4*((code >> 4) & 7)
    shift = 32*(code >> 7)
    skip = int(bool(code & 8))
    mapping = dict(layout=layout, skip=skip, offset=offset, right_offset=shift)
    blocks = (meta["k"]+63)//64
    if layout == "unrolled":
        expected = (meta["m"]*meta["k"], 0, 0, 0, 0xffffffff, 0)
    elif layout == "natural":
        copied = meta["k"] % 64 != 0
        size = meta["blocks"] * 64
        expected = (size, 128*blocks, 0, 8 if copied else 0, 0xffffffff,
                    40 + (size if copied else 0))
    elif layout == "signed":
        size = 32*meta["blocks"]+60
        expected = (size, 128*blocks+4, 0, offset, 0xffffffff, 40+rounded(size))
    elif layout == "index":
        payload = 60+32*meta["nonflat"]
        tags = 4*(meta["m"]+meta["nonflat"]+meta["constant"])
        # Go 1.27.5 keeps the transient slice on the stack up to 8 words.
        temporary = rounded(4*meta["blocks"]) if meta["blocks"] > 8 else 0
        expected = (payload+tags, 132*blocks, meta["nonflat"], offset, meta["constant"],
                    48+rounded(payload)+rounded(tags)+temporary)
    else:
        byte = layout == "bytes"
        space = 60 + (64 if layout in ("padded", "bytes") else 36)*meta["blocks"]
        marker = 0xffffffff if byte else 0 if layout == "separate" else offset
        expected = (space, (128 if byte else 132)*blocks, 0 if byte else meta["nonflat"],
                    offset, marker, 48+((space+7) & ~7))
    return mapping, expected


def mask_configuration(mode, meta):
    layout = cases.MASK_LAYOUTS[mode]
    config = dict(layout=layout, skip=1, offset=0, right_offset=0)
    m, k, nnz = (meta[z] for z in ("m", "k", "nnz"))
    if layout in ("csr", "armcsr"):
        parts = m if layout == "csr" else m*((k+65535)//65536)
        alloc = 32+rounded(4*parts)+rounded(4*nnz)
        return config, (4*(parts+nnz), 0, nnz, 0, 0xffffffff, alloc)
    used = meta["nonflat"]+meta["constant"]
    size = 4*m*((k+2047)//2048)
    alloc = 64 + rounded(size)
    offset = 0
    if layout == "view8":
        data = 64*meta["blocks"]
        if k % 64:
            offset = alloc % 32
            alloc += data
    else:
        data = (64*used+31 if mode == 1 else 32*used+28) if used else 0
        alloc += rounded(data)
    work = ((k+63)//64)*(132 if mode == 2 else 128) if used else 0
    return config, (data+size, work, used, offset, 0xffffffff, alloc)


def run(directory, markers, title, payload, tests, reverse, timeout, describe=None):
    f = directory / f"{title}.bin"
    struct.pack_into("<I", payload, 12, int(reverse))
    f.write_bytes(payload)
    data = []

    def receive(read):
        for num, (meta, codes) in enumerate(tests, 1):
            case = meta["case"]
            if read(1) != (num,):
                raise ValueError(f"{case} not started")
            for code in (reversed(codes) if reverse else codes):
                if read(1) != (code,):
                    raise ValueError(f"{case} could not start {code}")
                size = read(6)
                if describe:
                    config, expected = describe(code, meta, size)
                else:
                    config, expected = configuration(code, meta)
                if size != expected:
                    raise ValueError(f"{case} {config} memory {size} expected {expected}")
                error, = read(1)
                if error:
                    raise ValueError(f"{case} {config} output {error-1} gave {read(1)}")
                for phase in PHASES:
                    data.append(dict(meta, **config, phase=phase, retained_B=size[0],
                                     work_B=size[1], arena_B=size[5] if phase == "left" else 0))

    traced = probe.boot(directory, markers, title, f, receive, timeout, shift=7 if reverse else 3,
                        detail=True)
    probe.validate_branches(traced[3])
    for row, stats in zip(data, traced[4:], strict=True):
        report.counts(stats)
        if stats["dst_read_B"] or stats["dst_write_B"] != (4*row["m"] if row["phase"] == "mul" else 0):
            raise ValueError(f"inconsistent output traffic {row} {stats}")
        row.update(stats)
    return sorted(data, key=lambda r: tuple(r[k] for k in
                  ("case", "layout", "skip", "offset", "right_offset", "phase")))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("suites", nargs="*")
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--indexed", action="store_true")
    modes.add_argument("--bitmap", action="store_true")
    parser.add_argument("--timeout", type=float, default=1800)
    args = parser.parse_args()
    directory, markers = probe.build()
    writer = None
    for suite in args.suites or (cases.MASK_SUITES if args.bitmap else
                                cases.INDEX_SUITES if args.indexed else cases.SUITES):
        packet, tests = cases.series(suite, args.indexed, args.bitmap)
        a, b = (run(directory, markers, f"{suite}-{int(rev)}", packet, tests, rev, args.timeout)
                for rev in (False, True))
        if a != b:
            i = next((j for j, (x, y) in enumerate(zip(a, b)) if x != y), None)
            if i is None:
                raise ValueError("different numbers of records")
            raise ValueError(f"order-dependent counts at {a[i]} vs {b[i]}")
        if not writer:
            writer = csv.DictWriter(sys.stdout, list(a[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(a)
        sys.stdout.flush()
        print(f"{suite}: {len(tests)} cases, {len(a)//3} products, "
              f"{sum(r['m'] for r in a if r['phase']=='mul')} outputs per order, identical traces",
              file=sys.stderr, flush=True)


if __name__ == "__main__":
    main()
