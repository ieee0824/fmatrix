"""Inputs for the uncapped interval experiment, independent of the optimizer."""
import random
import struct

if __package__:
    from . import product_cases as pc, tworange_cases as tc
else:
    import product_cases as pc
    import tworange_cases as tc


RUNS = (3, 4, 6, 8, 12, 16)
TAIL = (1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 33)
EDGES = (1, 13, 15, 16, 17, 63, 64, 65, 8191, 8192, 8193, 8211, 16401)
TOTALS = dict(chain=12, shuffle=12, broken=6, short=6, tailchain=len(TAIL),
              edgechain=len(EDGES), uniform=7, scalechain=4)


def spread(runs, total, holes=0, *, m=49, k=1536, n=4, seed="main"):
    """Keep the number and sequence of original dense entries fixed when possible."""
    length, stride = total//runs, k//runs
    assert total % runs == 0 and length+32 <= stride
    noise = runs//2 if total == 672 else 0

    def positions(i, rng):
        touched = set()
        for j in range(runs):
            start = j*stride+rng.randint(16, stride-length-16)
            touched.update(range(start, start+length))
        if holes:
            touched.difference_update(rng.sample(sorted(touched), total*holes//100))
        # One isolated extra at a cell boundary. The active runs leave a
        # 16-position guard at each side, even for 16 cells.
        touched.update(rng.sample([j*stride for j in range(1, runs)], noise))
        return touched
    name = f"{seed}-{runs:02}-{total:04}-{holes:02}"
    return tc.generated(name, m, k, n, positions, f"chains-v1-{seed}-{total}-{k}")


def problems(suite):
    if suite in ("chain", "shuffle"):
        for total in (384, 672):
            for r in RUNS:
                p = spread(r, total)
                yield p if suite == "chain" else pc.permute(p)
    elif suite == "broken":
        for h in (5, 15, 25, 35, 50, 75):
            yield spread(8, 672, h, seed="broken")
    elif suite == "short":
        for length in (1, 6, 10, 14, 17, 23):
            yield spread(12, 12*length, seed="short")
    elif suite == "tailchain":
        p = spread(6, 192, m=21, k=509, n=max(TAIL), seed="tail")
        for n in TAIL:
            yield pc.Problem(f"tailchain-{n:02}", p.m, p.k, n, p.a,
                             [p.b[j*p.n+c] for j in range(p.k) for c in range(n)])
    elif suite == "edgechain":
        for k in EDGES:
            def positions(i, rng):
                if i == 0:
                    return range(k)
                if i == 1:
                    return [j for j in range(k) if j % 32 < 16]
                if i == 2:
                    return [j for j in range(k) if j % 48 < 16 or j % 48 == 31]
                if i == 3:
                    return [j for j in range(k) if j % 8192 < 16 or j % 8192 >= 8176
                            or 32 <= j % 8192 < 48 or j == k-1]
                if i == 4:
                    return [k-1]
                return []
            yield tc.generated(f"edgechain-{k:05}", 6, k, 4, positions)
    elif suite == "uniform":
        for size in (0, 1, 24, 95, 384, 1200, 1536):
            yield pc.generated(f"uniform-{size:04}", 23, 1536, 4, "scattered", size, seed=846120)
    elif suite == "scalechain":
        for k in (384, 1152, 3072, 6144):
            yield spread(k//96, k//4, m=37, k=k, n=4, seed="scale")
    else:
        raise ValueError(suite)


def pack(problems):
    """Same aligned PMM1 frame for the native and emulated kernels."""
    data = bytearray(32)
    count = 0
    for p in problems:
        encoded, _, _ = pc.encode(p)
        data.extend(encoded)
        count += 1
    struct.pack_into("<4I", data, 0, pc.MAGIC, len(data), count, 0)
    return data
