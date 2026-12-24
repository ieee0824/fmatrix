"""Measure a complete four-column run and its separate right/multiply calls."""
import argparse
import csv
import struct
import sys

if __package__:
    from . import panel4_cases as cases, probe
    from .report import require, counts
else:
    import panel4_cases as cases
    import probe
    from report import require, counts


def stages(name):
    yield "left", 0
    yield "fresh", 0
    for i in range(4 if name.startswith("one-") else 1):
        yield "right", i
        yield "mul", i


def output_bytes(name, phase, m):
    if phase == "fresh" or phase == "mul" and name.startswith("four-"):
        return 16*m
    return 4*m if phase == "mul" else 0


def run(out, markers, title, payload, tests, reverse, timeout):
    path = out/f"{title}.bin"
    struct.pack_into("<I", payload, 12, int(reverse))
    path.write_bytes(payload)
    rows = []

    def receive(read):
        for i, meta in enumerate(tests, 1):
            case = meta["case"]
            require(read(1) == (i,), f"wrong case {case}")
            names = cases.OFFSETS if "offset1" in meta else cases.NAMES
            ids = range(len(names))
            for mode in (reversed(ids) if reverse else ids):
                name = names[mode]
                require(read(1) == (mode,), f"missing {case} {name}")
                size, work, records, arena = read(4)
                expected = cases.sizes(name, meta)
                require((size, work, records) == expected,
                        f"wrong size for {case} {name}: {(size,work,records)} vs {expected}")
                error, = read(1)
                if error:
                    got, want = read(2)
                    raise ValueError(f"error {case} {name} output {error-1}: {got} vs {want}")
                for phase, col in stages(name):
                    rows.append(dict(meta, method=name, phase=phase, column=col,
                                     retained_B=size, work_B=work, records=records,
                                     arena_B=arena if phase == "left" else 0))

    traces = probe.boot(out, markers, title, path, receive, timeout, shift=7 if reverse else 3,
                        detail=True)
    probe.validate_branches(traces[3])
    for r, stats in zip(rows, traces[4:], strict=True):
        counts(stats)
        require(not stats["dst_read_B"] and stats["dst_write_B"] ==
                output_bytes(r["method"], r["phase"], r["m"]), f"output traffic {r} {stats}")
        r.update(stats)
    return sorted(rows, key=lambda r: tuple(r[k] for k in ("case", "method", "phase", "column")))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("suites", nargs="*")
    p.add_argument("--timeout", type=float, default=1800)
    p.add_argument("--offsets", action="store_true")
    args = p.parse_args()
    out, markers = probe.build()
    writer = None
    for suite in args.suites or cases.TOTALS:
        names = cases.OFFSETS if args.offsets else cases.NAMES
        payload, tests = cases.series(suite, args.offsets)
        a, b = (run(out, markers, f"{suite}-{int(rev)}", payload, tests, rev, args.timeout)
                for rev in (False, True))
        if a != b:
            x, y = next((x, y) for x, y in zip(a, b, strict=True) if x != y)
            raise ValueError(f"order-dependent results {x} vs {y}")
        if not writer:
            writer = csv.DictWriter(sys.stdout, list(a[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(a)
        sys.stdout.flush()
        print(f"{suite}: {len(tests)} inputs, {len(tests)*len(names)} products, "
              f"{sum(4*v['m'] for v in tests)*len(names)} outputs per measurement, "
              "identical orders", file=sys.stderr, flush=True)


if __name__ == "__main__":
    main()
