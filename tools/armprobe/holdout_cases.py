"""Unseen inputs for the fixed d30a505 selector, separate from two-range trials."""
import random
import struct

if __package__:
    from . import patch_cases
else:
    import patch_cases

pc = patch_cases.pc
NAMES = patch_cases.NAMES
TOTALS = {"stratified": 10, "paired": 16, "spray": 10, "thin": 8,
          "rare": 8, "external": 6, "ragged": 6}


def custom(name, m, k, n, seed, active):
    rng = random.Random(seed)
    a = []
    for i in range(m):
        row = [0]*k
        for j in sorted(active(i, rng)):
            row[j] = rng.randrange(-128, 128) or 1
        a.extend(row)
    b = [rng.randrange(-128, 128) for _ in range(k*n)]
    return pc.Problem(name, m, k, n, a, b)


def problems(suite):
    if suite == "stratified":
        for i, period in enumerate((2, 3, 4, 5, 6, 7, 8, 9, 11, 13)):
            m, k = (71, 117, 50)[i % 3], (380, 523, 277)[i % 3]
            def alt(t, rng):
                return range(k) if (t+2*i) % period < (period+1)//2 else rng.sample(range(k), 9)
            yield custom(f"cadence-{period}", m, k, (1, 3, 4, 9)[i % 4], 801581+i, alt)
    elif suite == "paired":
        for i, width in enumerate((13, 28, 52, 93, 137, 174, 225, 310)):
            k = 461
            def block(t, rng):
                lo = rng.randint(0, k-width)
                return set(range(lo, lo+width)) | set(rng.sample(range(k), (0, 2, 7)[i % 3]))
            p = custom(f"stretch-{width}", 87, k, (4, 5, 11)[i % 3], 1863911+i, block)
            yield p
            yield pc.permute(p)
    elif suite == "spray":
        for i, z in enumerate((1, 4, 11, 22, 38, 59, 95, 142, 183, 210)):
            yield pc.generated(f"spray-{z}", 113, 227, (2, 4, 7, 15)[i % 4], "scattered", z, seed=805415)
    elif suite == "thin":
        for i, (m, k, n) in enumerate(((1, 73, 1), (3, 20, 3), (5, 7, 17), (7, 255, 3),
                                        (13, 53, 5), (24, 70, 33), (47, 499, 1), (9, 1005, 4))):
            yield pc.generated(f"thin-{m}-{k}", m, k, n, "edge", seed=381063+i)
    elif suite == "rare":
        for i in range(8):
            m, k = 133, 336
            def rare(t, rng):
                if i < 4:
                    return range(k) if (t+17*i) % m < (1, 4, 11, 23)[i] else ()
                if (t+11*i) % m < (14, 37, 70, 115)[i-4]:
                    s = rng.randrange(250)
                    return range(s, s+72)
                return rng.sample(range(k), 72)
            yield custom(f"rare-{i}", m, k, (4, 5)[i % 2], 724337+i, rare)
    elif suite == "external":
        for kind, bits, k, start, m, n in (("mnist", 2, 784, 8192, 179, 6),
                                            ("mnist", 4, 784, 8580, 197, 13),
                                            ("chess", 2, 36, 1370, 173, 3)):
            rows = pc.sc.lc.public_rows(kind)[start:start+m+n]
            a, b = pc.sc.lc.public_pair(rows, kind, bits, m, k, n)
            p = pc.Problem(f"reserve-{kind}-{bits}", m, k, n, a, b)
            yield p
            yield pc.permute(p)
    elif suite == "ragged":
        for i, k in enumerate((1027, 2053, 4093, 4101, 8177, 8204)):
            yield pc.generated(f"ragged-{k}", 9, k, (1, 6)[i % 2], "window", k//6, 3, seed=715387)
    else:
        raise ValueError(suite)


def series(suite):
    buf = bytearray(32)
    tests = []
    for p in problems(suite):
        data, meta, tables = pc.encode(p)
        buf += data
        for info in tables.values():
            info["mixed"] = 0
        tables.update(patch_cases.configurations(p))
        tests.append((dict(suite=suite, **meta), tables))
    if len(tests) != TOTALS[suite] or len(buf) > 96 << 20:
        raise ValueError("wrong evaluation suite")
    struct.pack_into("<4I", buf, 0, pc.MAGIC, len(buf), len(tests), 0)
    return buf, tests
