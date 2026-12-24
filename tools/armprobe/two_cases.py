"""Run 17 controls and 4 two-range formats with an offline prefix/suffix oracle."""
from pathlib import Path
import struct
import sys

if __package__:
    from . import align_cases, patch_cases, tworange_cases
else:
    import align_cases
    import patch_cases
    import tworange_cases

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from experiments.twobounds.report import classify

pc = patch_cases.pc
TWO = tuple(x.replace("-patch", "-two") for x in patch_cases.PATCHES)
NAMES = patch_cases.NAMES+TWO
TOTALS = tworange_cases.TOTALS
DEVELOPMENT = patch_cases.TOTALS
BOUNDARIES = (1, 2, 3, 4, 31, 32, 33, 61, 62, 63, 64, 65, 66, 67, 68,
              124, 125, 126, 127, 128, 129, 130, 131, 191, 192, 193, 8191, 8192, 8193)
ADDRESSES = {"mask-lane": 12, "mask-limits": 4*len(BOUNDARIES), "mask-runs": 32, "skew": 48}


def address_problems(suite):
    if suite == "mask-lane":
        for k in (63, 64, 129):
            # Every possible position, both signs, and one empty row.
            a = [0]*((k+1)*k)
            for i in range(k):
                a[i*(k+1)] = -128 if i % 2 else 127
            yield pc.Problem(f"lane-{k}", k+1, k, 4, a, tworange_cases.right(str(k), k, 4))
    elif suite == "mask-limits":
        for k in BOUNDARIES:
            def positions(i, rng):
                if i == 0:
                    return range(k)
                if i == 1:
                    return set(range(0, k, 31)) | {k-1}
                if i == 2:
                    return set(range(min(16, k))) | set(range(max(0, k-16), k)) | {k//2}
                if i == 3:
                    return [j for j in range(k) if j % 4 in (1, 3)]
                return []
            yield tworange_cases.generated(f"limit-{k}", 5, k, 4, positions)
    elif suite == "mask-runs":
        yield from tworange_cases.problems("dualfar")
    else:
        yield from align_cases.problems(suite)


def address_series(suite):
    buf, tests = bytearray(32), []
    for p in address_problems(suite):
        data, meta, base = pc.encode(p)
        sizes = tables(p, base)
        for off in range(4):
            buf += align_cases.shift(data, p, off)
            tests.append((dict(suite=suite, **(meta | {"case": p.case+f"-at{off}"})), sizes))
    if len(tests) != ADDRESSES[suite] or len(buf) > 96 << 20:
        raise ValueError("bad alignment suites")
    struct.pack_into("<4I", buf, 0, pc.MAGIC, len(buf), len(tests), 0)
    return buf, tests


def tables(p, base):
    for info in base.values():
        info["mixed"] = 0
    base.update(patch_cases.configurations(p))
    for info in base.values():
        info["second"] = 0
    for name, acc in classify(p):
        src = base[name]
        def fields(prefix):
            return dict(retained_B=acc[prefix+"_B"], records=acc[prefix+"_E"],
                        dense_pairs=8*acc[prefix+"_D"], dense_segments=acc[prefix+"_dense"],
                        loop_insns=acc[prefix+"_T"], mixed=acc[prefix+"_J"])
        if any(src[k] != v for k, v in fields("old").items()):
            raise ValueError(f"disagreeing one-range oracles {p.case}, {name}")
        base[name.replace("-patch", "-two")] = src | fields("new") | {"second": acc["two"]}
    return base


def series(suite):
    if suite in ADDRESSES:
        return address_series(suite)
    cases = tworange_cases if suite in TOTALS else patch_cases
    buf = bytearray(32)
    tests = []
    for p in cases.problems(suite):
        data, meta, base = pc.encode(p)
        buf += data
        tests.append((dict(suite=suite, **meta), tables(p, base)))
    if len(tests) != cases.TOTALS[suite] or len(buf) > 96 << 20:
        raise ValueError("wrong two-range suite")
    struct.pack_into("<4I", buf, 0, pc.MAGIC, len(buf), len(tests), 0)
    return buf, tests
