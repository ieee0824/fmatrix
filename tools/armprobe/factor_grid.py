"""Check portable factorgrid programs in the OS-free ARMv6 guest.

The measured quantities are guest events, never seconds or cycle predictions.
The Python reference uses every entry of the uncompressed integer matrix.
"""

import argparse
import csv
from pathlib import Path
import struct
import sys
import tempfile

import probe

NAMES = ("plain", "dictionary", "planned", "extra", "axis", "pair", "overlap",
         "reweighted", "joint", "joint-extra")
MASK = 2**64 - 1
MAGIC = 0x31474641


def signed(i):
    return (1 + (5*i + 1) % 7) * (-1 if i % 3 == 0 else 1)


def parity(k, q, extra_rows=0, extra_cols=0):
    size = 1 << k
    m, n = size + extra_rows, size + extra_cols
    a = []
    for i in range(m):
        x = (29*i + 3) % size
        for j in range(n):
            y = (11*j + 2) % size
            h = (x ^ y).bit_count() + y.bit_count() % 2 - x.bit_count() % 2
            a.append(signed(i) * signed(j+4) * q**(h//2))
    return m, n, a


def star(reverse):
    # Three binary leaves and a ternary center. See factorgrid/families_test.go.
    center = ((1, 900, 1), (900, 1, 27000), (1, 1, 30))
    a = []
    for i in range(24):
        for j in range(24):
            u, v = i // 8, j // 8
            z = center[v][u] if reverse else center[u][v]
            for k, p in enumerate((2, 3, 5)):
                pair = 7 ^ (1 << k)
                h = (pair & j).bit_count()
                if v == 1:
                    h = 2-h
                if v == 2 and reverse:
                    h = max(h, 2-h)
                z *= p**(h + (pair & (i ^ j)).bit_count())
            a.append(z)
    return 24, 24, a


def capacity():
    # The physical 72 by 72 example with a cheaper 81-element intermediate.
    a = []
    for i in range(9):
        for s in range(8):
            row = []
            for w in range(8):
                u = 0
                if 0 < i <= 3:
                    u = 1 - ((w >> (i-1)) & 1)
                elif i > 3 and w:
                    u = ((i-3) >> (w-1)) & 1
                for z in range(9):
                    b = v = 0
                    if 0 < z <= 3:
                        b = (w >> (z-1)) & 1
                        if s:
                            v = 1 - ((s >> (z-1)) & 1)
                    elif s:
                        v = 1 + ((((z-3) >> (s-1)) & 1) if z > 3 else 0)
                    row.append(b + u + v)
            low = min(row)
            a.extend(1 << (x-low) for x in row)
    return 72, 72, a


def mixed():
    # Three ternary axes. The best mixed plan beats every
    # order with a uniform direction. See factorgrid.TestMixedOnly.
    weights = {2: 2, 8: 4, 18: 2, 20: 2, 24: 4}
    a = []
    for i in range(27):
        for j in range(27):
            d = sum(abs((i//b) % 3 - (j//b) % 3) for b in (1, 3, 9))
            a.append(weights.get(j, 1) * 4**(6-d))
    return 27, 27, a


def cases():
    # name, (rows, columns, weights), batch, bitset of methods, optional (k,Q)
    generic, specialized = 15 | (7 << 7), 112
    yield "small", parity(2, 2), 1, 127, (2, 2)
    yield "copies", parity(5, 3, 9, 5), 4, 127, (5, 3)
    yield "mixed", mixed(), 4, generic, None
    yield "star", star(False), 1, generic, None
    yield "other-center", star(True), 4, generic, None
    yield "capacity", capacity(), 4, generic, None
    yield "large-words", parity(3, 2**26+39), 4, 127, (3, 2**26+39)
    yield "composite", parity(6, 4), 1, 127, (6, 4)
    yield "odd", parity(7, 257), 4, 127, (7, 257)
    yield "even", parity(8, 3), 1, specialized, (8, 3)
    yield "wide", parity(9, 2), 4, specialized, (9, 2)


def vectors(count, seed):
    # Deliberately include products overflowing signed int64.
    return [((i+seed)*0x61c8864680b583eb & MASK) - 2**63 for i in range(count)]


def reference(a, m, n, w, x, z):
    forward = [0] * (m*w)
    reverse = [0] * (n*w)
    for i in range(m):
        for j in range(n):
            v = a[i*n+j]
            for t in range(w):
                forward[i*w+t] += v*x[j*w+t]
                reverse[j*w+t] += v*z[i*w+t]
    return forward, reverse


def check_stats(name, ident, meta, dim, m, n, work, stats):
    mult, add, factors, coeff, index_bytes = stats
    if name == "mixed" and ident in (2, 3, 8, 9):
        payload = 1107 if ident in (2, 3) else 1035
        if (8*coeff+index_bytes, mult, add, work) != (payload, 297, 162, 30):
            raise AssertionError((name, ident, stats, work))
    if 4 <= ident <= 6:
        k, q = meta
        size = 1 << k
        extra = 0 if q == 2 else k * (size//2)
        saved = (0, k//2, k-1)[ident-4] * (size//4)
        expected = (m+n+extra, dim-size+k*size-saved, k, 1, 0)
        if stats != expected or work != size:
            raise AssertionError((name, ident, expected, stats, work))
    if name == "capacity" and ident in (2, 3):
        expected = (2312, 9216, 80) if ident == 2 else (2583, 4626, 89)
        if (mult+add, 8*coeff+index_bytes, work) != expected or factors != 2:
            raise AssertionError((name, ident, stats, work))
    if name in ("star", "other-center") and ident in (2, 3):
        if (coeff, index_bytes, factors) != (96, 36, 4):
            raise AssertionError((name, ident, stats))


def run(out, markers, label, data, w, modes, meta, shift, *,
        names=NAMES, validate=check_stats, trailer=()):
    m, n, a = data
    x, z = vectors(n*w, 11), vectors(m*w, 37)
    ref = reference(a, m, n, w, x, z)
    payload = out / (label + ".bin")
    with payload.open("wb") as f:
        f.write(struct.pack("<4I", MAGIC, m, n, w | (modes << 8)))
        for buf in (a, x, z, trailer):
            f.write(struct.pack(f"<{len(buf)}q", *buf))
    outputs = []

    def receive(words):
        for ident, method in enumerate(names):
            if not (modes >> ident) & 1:
                continue
            got, arena, keep, work = words(4)
            if got != ident or not (0 < keep <= arena) or work < 1:
                raise AssertionError((label, method, got, arena, keep, work))
            common = dict(case=label, m=m, n=n, rhs=w, method=method,
                          retained_B=keep, work_B=8*work)
            outputs.append(dict(**common, phase="prepare", arena_B=arena,
                                checked=0, mult="", add="", axes="", table_B=""))
            for direction, dim, want in zip(("mul", "transpose"), (n, m), ref):
                s = words(5)
                validate(label, ident, meta, dim, m, n, work, s)
                raw = words(2*len(want))
                for i, row in enumerate(want):
                    actual = raw[2*i] | (raw[2*i+1] << 32)
                    if actual != row & MASK:
                        raise AssertionError((label, method, direction, i, row & MASK, actual))
                outputs.append(dict(**common, phase=direction, arena_B=0,
                                    checked=len(want), mult=w*s[0], add=w*s[1],
                                    axes=s[2], table_B=8*s[3]+s[4]))

    events = probe.boot(out, markers, label, payload, receive, timeout=300, shift=shift)
    if len(events) != 3 + 3*modes.bit_count():
        raise AssertionError((label, len(events)))
    for sample, event in zip(outputs, events[3:], strict=True):
        if min(event["insns"], event["read_B"], event["write_B"]) <= 0:
            raise AssertionError((sample, event))
        yield {**sample, **event}


def main(*, layer=False, merge=False, tape=False, budget=False, programs=cases, names=NAMES, validate=check_stats):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--case", action="append", help="run a subset of named cases")
    ap.add_argument("--shift", type=int, choices=(3, 7), default=3)
    ap.add_argument("--verify", type=Path, help="check against an earlier CSV")
    args = ap.parse_args()
    top = probe.ROOT / "build"
    top.mkdir(exist_ok=True)
    out = Path(tempfile.mkdtemp(dir=top, prefix="factor-check.")).resolve()
    print(out, file=sys.stderr)
    markers = probe.compile_guest(out, factor=True, layer=layer, merge=merge, tape=tape, budget=budget)
    probe.compile_plugin(out)
    calibration = probe.boot(out, markers, "calibration", shift=args.shift)
    if len(calibration) != 3:
        raise AssertionError("unexpected calibration")
    rows = []
    todo = set(args.case or ())
    for case in programs():
        label = case[0]
        if args.case and label not in todo:
            continue
        todo.discard(label)
        print(label, file=sys.stderr, flush=True)
        trailer = case[4] if layer and case[3] & (1 << 14) else ()
        rows.extend(run(out, markers, *case, args.shift, names=names,
                        validate=validate, trailer=trailer))
    if todo or not rows:
        raise ValueError(f"unknown cases {sorted(todo)}")
    if args.verify:
        with args.verify.open(newline="") as fh:
            old = list(csv.DictReader(fh))
        got = [{k: str(v) for k, v in row.items()} for row in rows]
        if old != got:
            raise AssertionError(f"event or result mismatch vs {args.verify}")
    writer = csv.DictWriter(sys.stdout, fieldnames=list(rows[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
    print(len(rows)//3, "programs,", sum(row["checked"] for row in rows),
          "output elements verified", file=sys.stderr)


if __name__ == "__main__":
    main()
