"""Exact dyadic products at v24 bank, panel, and tail boundaries."""
from random import Random
from struct import pack


def words(*values):
    return pack(f"<{len(values)}I", *values)


def records(values):
    # Deliberately use 24-bit records even for small integers. Each record
    # is independent and the next panel starts on an arbitrary byte.
    for i in range(0, len(values), 64):
        yield bytes([36, 124]) + b"".join(v.to_bytes(3, "little", signed=True)
                                          for v in values[i:i+64])


def compact(a, b, m, k, n):
    left, right = bytearray(), bytearray()
    for l in range(0, k, 64):
        for i in range(0, m, 16):
            left.extend(b"".join(records([a[r*k+p] for r in range(i, min(i+16, m))
                                           for p in range(l, min(l+64, k))])))
        for j in range(0, n, 8):
            right.extend(b"".join(records([b[p*n+c] for p in range(l, min(l+64, k))
                                            for c in range(j, min(n, j+8))])))
    return words(len(left)) + left + right


def verify_quad(call, proc):
    rng = Random(490)
    shapes = [(1, 1, 1), (4, 1, 4), (3, 2, 6), (4, 2, 8), (8, 3, 255),
              (16, 64, 256), (17, 65, 257), (5, 127, 513), (23, 129, 9),
              (1, 8192, 1), (1, 1, 8192), (8192, 1, 1)]
    for m, k, n in shapes:
        a, b = [[rng.randrange(-23, 24) for _ in range(size)] for size in (m*k, k*n)]
        dense = pack(f"<{len(a)+len(b)}f", *(v/8 for v in b+a))
        encoded = compact(a, b, m, k, n)
        expected = pack(f"<{m*n}f", *(sum(a[i*k+p]*b[p*n+j] for p in range(k))/64
                                       for i in range(m) for j in range(n)))
        # Return to the scalar control and to the original VFP kernel after
        # both vector runs to catch leaked FPSCR length and stride settings.
        for mode in (36, 35, 38, 37, 13):
            req = words(mode, m, k, n, 2, 0) + (encoded if mode >= 37 else dense)
            assert call(proc, 2, req)[16:] == expected, (m, k, n, mode)
            call(proc, 2, req[:-1], 4)
            call(proc, 2, req + b"x", 4)
            if mode >= 37:
                call(proc, 2, req[:24] + words(0xffffffff) + req[28:], 4)
    print(f"verified scalar/vector FP32 and 24-bit quad products over {len(shapes)} shapes", flush=True)


def verify_strips(call, proc):
    # Exercise the complete family on the first boot. A second compact
    # case checks that the selected application survives each SD change.
    cases = [(5, 3, 13)]
    if not getattr(verify_strips, "checked", False):
        cases.extend([(16, 1, 32), (19, 5, 71), (65, 7, 64), (131, 65, 269)])
    rng = Random(1537)
    for m, k, n in cases:
        a, b = [[rng.randrange(-11, 12) for _ in range(s)] for s in (m*k, k*n)]
        dense = pack(f"<{len(a)+len(b)}f", *(v/8 for v in b+a))
        encoded = compact(a, b, m, k, n)
        expected = pack(f"<{m*n}f", *(sum(a[i*k+p]*b[p*n+j] for p in range(k))/64
                                       for i in range(m) for j in range(n)))
        for mode in range(39, 49):
            req = words(mode, m, k, n, 1, 0) + (encoded if mode >= 45 else dense)
            assert call(proc, 2, req)[16:] == expected, (m, k, n, mode)
            if n < 128:
                call(proc, 2, req[:-1], 4)
                call(proc, 2, req+bytes(4), 4)
    verify_strips.checked = True
    print(f"verified 10 strip loops on {len(cases)} shapes", flush=True)
