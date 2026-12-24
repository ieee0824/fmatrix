"""Change only the left starting address or the count of trailing zeros."""
import struct

if __package__:
    from . import product_cases as pc
else:
    import product_cases as pc

NAMES = pc.NAMES
TOTALS = {"skew": 48, "limits": 60}


def problems(suite):
    if suite == "skew":
        for nnz in (9, 195, 803):
            p = pc.generated("seed", 32, 1020, 4, "scattered", nnz, seed=986241)
            for pad in range(1, 5):
                a = []
                for i in range(p.m):
                    a += p.a[i*p.k:(i+1)*p.k]+[0]*pad
                yield pc.Problem(f"pad-{nnz:03}-{pad}", p.m, p.k+pad, p.n, a, p.b+[93]*(pad*p.n))
    elif suite == "limits":
        for k in (1, 2, 3, 4, 5, 6, 7, 2047, 2048, 2049, 4095, 4096, 4097, 16383, 16385):
            p = pc.generated(f"lim-{k:05}", 6, k, 4, "edge", seed=7237)
            # Two interleaved gaps, including pairs that can straddle the prefix.
            for j in range(k):
                if j % 6 in (0, 2, 3, 5):
                    p.a[3*k+j] = -97
            yield p
    else:
        raise ValueError(suite)


def shift(data, p, offset):
    """Offset A only. B and the reference product still start on 32-byte lines."""
    if offset == 0:
        return data
    start = 32+p.m*p.k
    tail = (start+31) & ~31
    frame = data[:32]+bytes([113])*offset+data[32:start]+bytes(-(start+offset) % 32)+data[tail:]
    struct.pack_into("<I", frame, 0, len(frame))
    struct.pack_into("<I", frame, 16, offset)
    return frame


def series(suite):
    buf = bytearray(32)
    cases = []
    for p in problems(suite):
        data, meta, sizes = pc.encode(p)
        for offset in range(4):
            buf += shift(data,p,offset)
            cases.append((dict(suite=suite, **(meta | {"case": p.case+f"-at{offset}"})), sizes))
    if len(cases) != TOTALS[suite] or len(buf) > 96 << 20:
        raise ValueError("bad skew series")
    struct.pack_into("<4I", buf, 0, pc.MAGIC, len(buf), len(cases), 0)
    return buf, cases
