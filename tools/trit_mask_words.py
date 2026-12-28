"""Check both table sizes for the signed two-nibble ternary reader."""
import argparse
import csv
from hashlib import sha256
import os
from pathlib import Path
import re
from struct import iter_unpack, pack_into, unpack_from
from subprocess import check_output

from armprobe.report import require
from four512_words import ROOT, linked_words, target


SOURCE = ROOT / "internal/indexpanel/trit_mask_arm.s"
BUILD, SCAN, HALF = "tritMaskBuildARM", "tritMaskScanARM", "tritMaskHalfARM"
PART = "tritMaskBuildHalfARM"
NAMES = (BUILD, PART, SCAN, HALF)
PUSH, RET = 0xe52de008, 0xe49df008
READ8 = 0xe8b11008
OUTPUT = (0xe6bf4078, 0xe6bf5079, 0xe1a06848, 0xe1a07849, 0xe8a000f0)


def build_cost(half=False):
    """Both builds together in the two-pass case."""
    return 1348 if half else 1342


def scan_cost(m, half=False):
    require(isinstance(m, int) and m > 0, "positive row count")
    return 25+306*m if half else 7+298*m


def compare(c):
    result = {}
    for half in (False, True):
        right, scan = build_cost(half), scan_cost(c.m, half)
        result["mask2" if half else "mask4"] = dict(
            left=32*c.m, table=2048 if half else 4096, terms=64*c.m,
            right=right, scan=scan, total=right+scan, passes=1+int(half))
    return result


def assemble():
    """Read all function listings without running an ARM program."""
    env = dict(os.environ, GOOS="linux", GOARCH="arm", GOARM="6")
    root = check_output(["go", "env", "GOROOT"], text=True).strip()
    out = check_output(["go", "tool", "asm", "-p", "fmatrix/internal/indexpanel",
                        "-I", root+"/pkg/include", "-I", str(SOURCE.parent),
                        "-S", "-o", os.devnull, str(SOURCE)],
                       text=True, env=env)
    code, name = {}, None
    for line in out.splitlines():
        header = re.match(r"\S+[.](\w+) STEXT ", line)
        if header:
            name = header[1]
            require(name not in code, "duplicate symbol")
            code[name] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})", line)
        if raw:
            require(name and int(raw[1], 16) == len(code[name]), "instruction gap")
            code[name].extend(bytes.fromhex(raw[2]))
    require(set(code) == set(NAMES), "function coverage")
    return {k: tuple(v for v, in iter_unpack("<I", b)) for k, b in code.items()}


def check(name, words):
    """Verify register numbers, offsets, predicates, loop bounds and counts."""
    pos = 0

    def take(*items):
        nonlocal pos
        require(words[pos:pos+len(items)] == items, f"{name} +{pos*4:#x}")
        pos += len(items)

    def jump(op=0x1a):
        nonlocal pos
        dest = target(words, pos, op)
        pos += 1
        return dest

    def tables():
        start = pos
        add_c = [0xe680007b | r << 16 | r << 12 | (r & 1) << 10 for r in range(2, 10)]
        replace = [0xe6100f10 | r << 16 | r << 12 | (14 if r & 1 else 12)
                   for r in range(2, 10)]
        store = 0xe8a003fc
        for _ in range(4):
            take(0xe8b11850, 0xe3a02000, 0xe3a03000,
                 0xe68f5474, 0xe68f7476, 0xe68f4074, 0xe68f6076,
                 0xe6148f16, 0xe6159f17, store,
                 *add_c, store,
                 0xe68fe47c, 0xe68fc07c, 0xe61eef73, 0xe61ccf72,
                 *replace, store, *add_c, store)
        take(0xe59d3004, 0xe1510003)
        require(jump() == start and pos-start == 167, "four-table loop")
        return pos-start

    def row(groups, second=False):
        start = pos
        if second:
            take(0xe491c020, 0xe8b30300)  # +32 post-index, scratch LDMIA
        else:
            take(READ8)
        for g in range(groups):
            k = g % 4
            src = 12 if second or g % 8 >= 4 else 3
            pshift = ((8*k-3) << 7 | 32) if k else (3 << 7)
            nshift = (8*k+1) << 7 | 32
            take(0xe00b6000 | pshift | src, 0xe00be000 | nshift | src)
            initial = not g and not second
            take(0xe18280d6 if initial else 0xe18240d6, 0xe18260de)
            if g == groups-1:
                take(0xe2422d3e if groups == 32 else 0xe2422d1e,
                     0xe59dc004 if second else 0xe59d3004)
            else:
                take(0xe2822080)
                if second and k == 3:
                    take(0xe511c000 | (31-g))
                if not second and g % 8 == 7:
                    take(READ8)
            if not initial:
                take(0xe6188f14, 0xe6199f15)
            take(0xe6188f76, 0xe6199f77)
        if groups == 16 and not second:
            take(0xe2811010, 0xe8a00300)
        else:
            take(*OUTPUT)
        take(0xe150000c if second else 0xe1500003)
        require(jump() == start, "row loop")
        return pos-start

    if name in (BUILD, PART):
        take(PUSH, 0xe28d200c, 0xe8920003,
             0xe2813c02 if name == BUILD else 0xe2813c01, 0xe58d3004)
        loop = tables()
        take(RET)
        if name == BUILD:
            require(pos+7*loop == build_cost(), "full table count")
        else:
            require(2*(pos+3*loop) == build_cost(True), "two standalone builds")
    elif name == SCAN:
        take(PUSH, 0xe28d500c, 0xe895000f, 0xe0803203, 0xe58d3004, 0xe3a0b078)
        full = row(32)
        take(RET)
        require(full == 298 and pos+16*full == scan_cost(17), "one pass")
    elif name == HALF:
        take(PUSH, 0xe59d1014)
        half = pos
        take(0xe59d0018, 0xe2813c01, 0xe58d3004)
        loop = tables()
        after = pos
        take(0xe59d4014, 0xe0414004, 0xe2402b02, 0xe59d000c, 0xe59d1010,
             0xe59d301c, 0xe0805203, 0xe58d5004, 0xe3a0b078, 0xe3540c01)
        second = jump()
        common = pos-half
        take(0xe0800183)
        first = row(16)
        take(0xe59d1014, 0xe2811c01)
        require(jump(0xea) == half and pos == second, "two half-table branches")
        take(0xe0803183, 0xe2811010)
        last = row(16, True)
        take(RET)
        fixed = pos+common+6*loop-first-last
        right = 2+2*(after-half+3*loop)+3+1
        require((first, last, right) == (149, 157, build_cost(True)), "two passes")
        require(fixed-right+17*(first+last) == scan_cost(17, True), "half count")
    else:
        raise ValueError(name)
    require(pos == len(words), "unexpected words")


def check_offsets():
    for byte in range(256):
        for k in range(4):
            word = (0xffffffff ^ (255 << (8*k))) | byte << (8*k)
            positive = (word << 3 if not k else word >> (8*k-3)) & 120
            negative = (word >> (8*k+1)) & 120
            require((positive, negative) == ((byte & 15)*8, (byte >> 4)*8),
                    "adjacent-byte leakage")
    for m in range(1, 4097):
        # After consuming i+1 packed records the first unread byte is at
        # 8*(m+i+1). The gap to 16*(i+1) decreases monotonically in i.
        for i in (0, m-1):
            require(8*(m+i+1)-16*(i+1) == 8*(m-i-1) >= 0, "scratch overlap")


def development():
    with (ROOT/"results/row-order/book/cases.csv").open() as f:
        cases = list(csv.DictReader(f))
    require(len(cases) == 26, "development input count")
    count = 0
    for case in cases:
        name, m = case["case"], int(case["m"])
        frame = (ROOT/"build/row-groups-inputs"/(name+".pmm1")).read_bytes()
        require(sha256(frame).hexdigest() == case["frame"], "development frame")
        b0 = 64+128*m
        a = frame[64:b0]
        require(set(a) <= {0, 1, 255}, "ternary left")
        b = list(iter_unpack("<4b", frame[b0:b0+512]))
        expected = list(iter_unpack("<4i", frame[b0+512:b0+512+16*m]))
        table = []
        for g in range(32):
            x, y, z, t = b[4*g:4*g+4]
            entries = []
            for k in range(4):
                base = [0, x[k], y[k], x[k]+y[k]]
                with_z = [s+z[k] for s in base]
                with_t = [s+t[k]-z[k] for s in with_z]
                entries.append(base+with_z+with_t+[s+z[k] for s in with_t])
            table.append(entries)
        packed = bytes(sum(((v == 1)+16*(v == 255)) << k
                           for k, v in enumerate(a[i:i+4])) for i in range(0, len(a), 4))
        out = bytearray(16*m)
        for start in (0, 16):
            for i in range(m):
                value = list(unpack_from("<4h", out, 8*(m+i))) if start else [0]*4
                for g in range(start, start+16):
                    byte = packed[32*i+g]
                    for k, lane in enumerate(table[g]):
                        value[k] += lane[byte & 15]-lane[byte >> 4]
                if start:
                    require(tuple(value) == expected[i], f"{name} row {i}")
                    pack_into("<4i", out, 16*i, *value)
                else:
                    pack_into("<4h", out, 8*(m+i), *value)
        require(out == frame[b0+512:b0+512+16*m], "original row order")
        count += m
    require(count == 34738, "development rows")
    print(len(cases), "panels,", count, "rows,", 4*count, "signed answers")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("elf", nargs="*", type=Path)
    cli.add_argument("--development", action="store_true")
    cli.add_argument("--standalone-half", action="store_true",
                     help="also require the optional half-table helper in each linked ELF")
    args = cli.parse_args()
    for elf in args.elf or [None]:
        linked = NAMES if args.standalone_half else (BUILD, SCAN, HALF)
        data = ({name: linked_words(elf, name)[1] for name in linked}
                if elf else assemble())
        for name, code in data.items():
            check(name, code)
            print(elf or SOURCE.name, name, len(code), "words,", 4*len(code), "bytes")
    check_offsets()
    if args.development:
        development()
