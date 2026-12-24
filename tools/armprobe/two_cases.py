"""Run 17 controls and 4 two-range formats with an offline prefix/suffix oracle."""
from pathlib import Path
import struct
import sys

if __package__:
    from . import patch_cases, tworange_cases
else:
    import patch_cases
    import tworange_cases

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from experiments.twobounds.report import classify

pc = patch_cases.pc
TWO = tuple(x.replace("-patch", "-two") for x in patch_cases.PATCHES)
NAMES = patch_cases.NAMES+TWO
TOTALS = tworange_cases.TOTALS
DEVELOPMENT = patch_cases.TOTALS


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
