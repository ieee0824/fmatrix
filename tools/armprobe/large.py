"""Verify every output while streaming through a bounded ARM workspace."""
import argparse
import csv
import struct
import sys

if __package__:
    from . import probe
else:
    import probe

SHAPES = {"edge": (1, 1, 1), "odd": (193, 131071, 197),
          "medium": (1025, 1 << 27, 1023), "large": (65536, 1 << 27, 65536)}
MASK = (1 << 64)-1
POINT, VISIT = 3, 28
METHODS = {POINT: "point", VISIT: "visit48"}


def marks(m, k, n):
    # Both sides hit the endpoints. Other coordinates are not in owner order.
    def changes(count, a, b, shift):
        return [(0 if i == 0 else k-1 if i == count-1 else (a*i+b) % k,
                 (-1, 1, 2, 3)[(i+(i >> shift)) % 4]) for i in range(count)]
    return changes(m, 7273741, 1729, 4), changes(n, 5854739, 3917, 3)


def integral(left, right, k, weighted):
    # At each time cell multiply the current two step functions. For
    # the sum, a left change reaches m-i rows and a right one n-j columns.
    events = sorted((t, side, v*(len(data)-i if weighted else 1))
                    for side, data in enumerate((left, right))
                    for i, (t, v) in enumerate(data))
    a = [0, 0]
    last = total = 0
    for t, side, v in events:
        total += (t-last)*a[0]*a[1]
        a[side] += v
        last = t
    return (total+(k-last)*a[0]*a[1]) & MASK


def encode(name, reverse):
    m, k, n = SHAPES[name]
    left, right = marks(m, k, n)
    length = 32+16*(m+n)
    data = bytearray(struct.pack("<12I", 0x31545041, length+16, 1, 10+int(reverse),
                                 length, m, k, n, m, n, (1 << POINT) | (1 << VISIT), 4))
    for i, (t, v) in enumerate(left):
        data.extend(struct.pack("<iiq", i, t, v))
    for j, (t, v) in enumerate(right):
        data.extend(struct.pack("<iiq", t, j, v))
    return data, (m*n, integral(left, right, k, False), integral(left, right, k, True))


def run(directory, markers, name, reverse, timeout):
    m, k, n = SHAPES[name]
    payload = directory / f"{name}.bin"
    buf, expected = encode(name, reverse)
    payload.write_bytes(buf)
    rows = []
    title = f"stream-{name}-{int(reverse)}"

    def add(method, phase, retained, work, arena):
        rows.append(dict(case=name, m=m, k=k, n=n, outputs=expected[0], last=expected[1],
                         checksum=expected[2], method=method, phase=phase,
                         retained_B=retained, work_B=work, arena_B=arena))

    def receive(words):
        for i, side in enumerate(("left", "right")):
            tag, retained, arena = words(3)
            if tag != 0xff01+i:
                raise ValueError(f"{title} input")
            add(side, "input", retained, 0, arena)
        for index in sorted(METHODS, reverse=reverse):
            label = METHODS[index]
            if words(1) != (index+1,):
                raise ValueError(f"{title} expected {label}")
            retained, work, arena = words(3)
            add(label, "prepare", retained, work, arena)
            add(label, "visit", retained, work, 0)
            for stop in range(4096, m+1, 4096):
                if words(1) != (0x70000000 | stop,):
                    raise ValueError(f"{title} failed before row {stop}")
                print(f"{title} {label} checked {stop*n} values", file=sys.stderr, flush=True)
            got = tuple(lo | hi << 32 for lo, hi in (words(2) for _ in range(3)))
            if got != expected:
                raise ValueError(f"{title} {label} mismatch {got}, expected {expected}")

    trace = probe.boot(directory, markers, title, payload, receive, timeout,
                       shift=7 if reverse else 3)[3:]
    probe.validate_exclusion(trace[0])
    for rec, stats in zip(rows, trace[1:], strict=True):
        if stats["dst_read_B"] or stats["dst_write_B"]:
            raise ValueError(f"unexpected dense output access {stats}")
        rec.update(stats)
    return sorted(rows, key=lambda r: (r["method"], r["phase"]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cases", nargs="*", default=["edge", "odd", "medium"])
    parser.add_argument("--timeout", type=float, default=14400)
    args = parser.parse_args()
    directory, markers = probe.build()
    writer = None
    for case in args.cases:
        if case not in SHAPES:
            parser.error("unknown case")
        a, b = (run(directory, markers, case, order, args.timeout) for order in (False, True))
        if a != b:
            raise ValueError(f"inconsistent orders {a} {b}")
        if writer is None:
            writer = csv.DictWriter(sys.stdout, list(a[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(a)
        sys.stdout.flush()
        print(f"{case}: both methods verified {a[0]['outputs']} values each, "
              "counters identical in reverse order", file=sys.stderr)


if __name__ == "__main__":
    main()
