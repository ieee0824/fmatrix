"""Validate file products against an independent scalar integer reference.

Use --hardware explicitly to open the USB device. Otherwise the client
talks only to a new QEMU process over a private PTY.
"""
import argparse
from contextlib import contextmanager
import json
from pathlib import Path
import struct
import subprocess
import sys
from tempfile import TemporaryDirectory

FORMATS = ("auto memory dense stripe dict fused combined patch compact wide adaptive "
           "packed dsp scaled8 dsp-slab scaled8-slab adaptive24 row16 row16-combined affine8 affine8-slab "
           "scalar4 vector4 scalar4-24 vector4-24 "
           "vector4-w16 vector4-w32 vector4-w64 vector4-w32h16 vector4-w32h128 scalar4-w32 vector4-w16-24 vector4-w32-24 vector4-w64-24 vector4-w32h16-24").split()


@contextmanager
def connection(hardware, folder, client):
    if hardware:
        def run(*args):
            return subprocess.run([client, *args], check=True,
                                  stdout=subprocess.PIPE, text=True)
        yield run
    else:
        from virtual import board, makecard
        img = folder / "test.img"
        makecard(img)
        with board(img, client=client) as run:
            yield run


SPARSE = "csr8 tile8 tile8-16 tile8-64 tile8-128 tile8-separate pair8 pair8-full pair8-match".split()


PATCH29 = ["patch8", "patch8-combined", "patch16-vector", "patch16-pipe",
           "patch8-scalar", "patch8-vector"]


PATCH30 = [f"patch{width}{layout}-{hint}"
           for layout in ("","-panel") for width in (8,16)
           for hint in ("nop","pld-c","pld-ref","pld-both")]
PATCH30[8:8] = ["patch8-panel", "patch16-panel"]
PATCH30 += [f"patch{width}-panel-{issue}" for issue in ("scalar","vector") for width in (8,16)]


def validate(run, folder, ternary, sparse=False, residuals=False):
    if residuals:
        # The legacy case can require >8 prototypes (in particular, +0
        # and -0 must not be interchanged in the input). Keep it intact
        # and exercise the v29 modes with 115 actual sparse corrections.
        m, k, n = 131, 129, 69
        a = [2*(1+((i%8)*(j+1)+j*j)%7)*(1,-1,2,-2)[(i//4)%4]
             + int(i>=16 and j<128 and j==(i+3)%128) for i in range(m) for j in range(k)]
        b = [(3*i + i*j + 2*j) % 13 - 6 for i in range(k) for j in range(n)]
        formats = PATCH29
    elif sparse:
        m, k, n = 139, 25, 133
        a = [((i+37*l) % 256 if (i*17+l*13) % 5 == 0 else 0)
             for i in range(m) for l in range(k)]
        b = [a[j*k+l] for l in range(k) for j in range(n)]
        formats = SPARSE
    elif ternary:
        m, k, n = 11, 37, 23
        a = [0 if l == 9 and i % 2 else 1-2*((l*i+i+3*l) % 2)
             for i in range(m) for l in range(k)]
        b = [0 if l == 19 and j % 3 else 1-2*((l*j+2*j+l) % 2)
             for l in range(k) for j in range(n)]
        formats = ["ternary", "signs"]
    else:
        m = k = n = 64
        a = [((7*(i % 4) + j*j + i % 4*j) % 15 - 7) * (1, -1, 2, -2)[(i//4) % 4]
             for i in range(m) for j in range(k)]
        b = [(3*i + i*j + 2*j) % 13 - 6 for i in range(k) for j in range(n)]
        formats = FORMATS

    def floats(x):
        return struct.pack(f"<{len(x)}f", *x)
    expected = floats([sum(a[i*k+l]*b[l*n+j] for l in range(k))
                       for i in range(m) for j in range(n)])
    left, right = folder / "a.f32", folder / "b.f32"
    left.write_bytes(floats(a))
    right.write_bytes(floats(b))
    for compressed in [False, True]:
        for fmt in formats:
            dest = folder / f"c-{fmt}-{int(compressed)}.f32"
            flags = ["-pack-output"] if compressed else []
            reply = run("-m", str(m), "-k", str(k), "-n", str(n), "-a", left,
                        "-b", right, "-out", dest, "-verify", "-json",
                        "-format", fmt, *flags, "mul")
            rec = json.loads(reply.stdout)
            if (dest.read_bytes() != expected or rec["verified_elements"] != m*n
                    or rec["max_normalized_error"] != 0 or rec["version"] < (30 if fmt in PATCH30 else 29 if residuals else 25)
                    or rec["stream"] != compressed or (rec["packed_chunks"] > 0) != compressed):
                raise ValueError((fmt, compressed, rec))
            print(f'PASS {m}x{k}x{n} v{rec["version"]} {fmt} return_packed={compressed} '
                  f'bytes={rec["returned_bytes"]} exact={rec["verified_elements"]}', flush=True)


def check_matching(run, folder):
    # Disjoint supports in each original pair become fully overlapping
    # after reordering. End with three all-zero coordinates.
    m, k, n = 64, 7, 64
    a = [float(200+l if l < 4 and i//32 == l%2 else 0) for i in range(m) for l in range(k)]
    b = [a[j*k+l] for l in range(k) for j in range(n)]
    for zero in (False, True):
        if zero:
            a, b = [0.0] * len(a), [0.0] * len(b)
        for name, data in (("x", a), ("y", b)):
            (folder/name).write_bytes(struct.pack(f"<{len(data)}f", *data))
        ref = [sum(a[i*k+l]*b[l*n+j] for l in range(k)) for i in range(m) for j in range(n)]
        for stream in (False, True):
            out = folder / f"match-{zero}-{stream}.f32"
            rec = json.loads(run("-m", str(m), "-k", str(k), "-n", str(n),
                                 "-a", folder/"x", "-b", folder/"y", "-out", out,
                                 "-format", "pair8-match", "-json", "-verify",
                                 *(["-pack-output"] if stream else []), "mul").stdout)
            if (rec["k"] != k or rec["wire_k"] != (1 if zero else 4)
                    or rec["mode"] != 33 or rec["stream"] != stream
                    or rec["verified_elements"] != m*n or rec["max_normalized_error"] != 0
                    or out.read_bytes() != struct.pack(f"<{m*n}f", *ref)):
                raise ValueError(rec)
            print(f'PASS paired permutation k={k} wire_k={rec["wire_k"]} '
                  f'return_packed={stream} exact={m*n}', flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--hardware", action="store_true")
    parser.add_argument("--virtual-client", default="build/fmctl")
    parser.add_argument("--hardware-client", default="build/fmctl")
    parser.add_argument("--v26", action="store_true", help="also check v26 panel and integer modes")
    parser.add_argument("--v27", action="store_true", help="also check v26 and v27 modes")
    parser.add_argument("--v29", action="store_true", help="also check the six v29 patch modes")
    parser.add_argument("--v30", action="store_true", help="also check cache hints and panel-order results")
    args = parser.parse_args()
    if args.v30:
        args.v29 = True
        PATCH29.extend(PATCH30)
    if args.v26 or args.v27 or args.v29:
        FORMATS.extend(["vector4-w32h128-24", "panel4", "panel4-24"])
        SPARSE.extend(["pair8-2x2", "pair8-match-2x2"])
    if args.v27 or args.v29:
        FORMATS.extend(["patch16", "patch16-combined"])
    client = args.hardware_client if args.hardware else args.virtual_client
    print("Real USB" if args.hardware else "Virtual UART, no hardware timings", flush=True)
    with TemporaryDirectory() as name:
        folder = Path(name)
        with connection(args.hardware, folder, client) as run:
            validate(run, folder, False)
            validate(run, folder, True)
            validate(run, folder, False, True)
            check_matching(run, folder)
            if args.v29:
                validate(run, folder, False, residuals=True)
    selections = len(FORMATS)+2+len(SPARSE)+(len(PATCH29) if args.v29 else 0)
    print(f"PASS all {selections} selection modes with raw and compressed return paths")
