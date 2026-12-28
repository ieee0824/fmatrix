"""Verify the no-update dual packer. No execution or timing is performed."""
import argparse
import csv
from collections import Counter
from hashlib import sha256
from itertools import product
from pathlib import Path

from armprobe.report import require
from four512_words import ROOT, assemble, linked_words, target


SOURCE = ROOT / "internal/indexpanel/trit_direct_arm.s"


def check(words):
    """Check every A32 word, including predicates and shifted-operand carry."""
    index = 0

    def take(*values):
        nonlocal index
        require(words[index:index+len(values)] == values, f"word +{index*4:#x}")
        index += len(values)

    def jump(op):
        nonlocal index
        to = target(words, index, op)
        index += 1
        return to

    take(0xe28d5004, 0xe895000f, 0xe0824000, 0xe0442003, 0xe3a05008)
    row = index
    take(0xe1a0b000, 0xe042c000, 0xe35c0c01)
    tail = jump(0x3a)
    for j in range(128):
        if j % 16 == 0:
            take(0xe8b103c0)
        reg = 6+(j//4)%4
        take(0xe015c0a0 | reg | ((j % 4) << 10))
        op = words[index]
        n, shift = op & 255, 2*((op >> 8) & 15)
        value = (n >> shift | n << (32-shift)) & 0xffffffff
        require(op >> 12 == 0x238cc and value == 16*j, f"ORRCS column {j}")
        take(op, 0x20c0c0b2)
    finish = index
    take(0xe040c00b, 0xe3a06080, 0xe04660ac, 0xe5646001, 0xe2533001)
    require(jump(0x1a) == row and index-row == 402, "next full row")
    take(0xe1500002, 0xe3a05000, 0x03a05001, 0xe58d5014, 0xe28ef000)
    require(index == tail, "bounded entry")
    take(0xe3a08000)
    piece = index
    take(0xe4916004, 0xe3560000, 0x02888040)
    advance = jump(0x0a)
    for k in range(4):
        take(0xe015c0a6 | (k << 10), 0x21520000, 0x818cc008,
             0x81c0c0b0, 0x22800002, 0xe2888010)
    require(index == advance, "skip all-zero word")
    take(0xe3580b02)
    require(jump(0x3a) == piece, "next word")
    take(0xe1520000)
    require(jump(0x2a) == finish, "finish bounded row")
    take(0xe3a05000, 0xe58d5014, 0xe28ef000)
    require(index == len(words), "extra words")


def verify_lanes():
    """Every possible 4-trit load and capacity, at every position in a row."""
    total = 0
    for trits in product((-1, 0, 1), repeat=4):
        w = sum((v & 255) << (8*k) for k, v in enumerate(trits))
        for base in range(0, 128, 4):
            want = [16*(base+k)+8*(v < 0) for k, v in enumerate(trits) if v]
            for capacity in range(5):
                cursor, written = 0, []
                for k in range(4):
                    s = 1+8*k
                    val = (w >> s) & 8
                    carry, zero = (w >> (s-1)) & 1, val == 0
                    if carry:
                        carry, zero = capacity >= cursor, capacity == cursor
                    if carry and not zero:
                        written.append(val | ((base+k) << 4))
                    cursor += carry
                require(written == want[:capacity] and
                        cursor == min(len(want), capacity+1), "bounded result")
                total += 1
    return total


def direct_cost(a):
    """Exact A32 instruction positions for aligned, correctly sized dual data."""
    require(len(a) % 128 == 0 and 0 < len(a) <= 4096*128, "shape")
    m = len(a)//128
    remaining = len(a)-a.count(0)
    stats = Counter(rows=m, terms=remaining, left=m+2*remaining, instructions=10)
    for off in range(0, len(a), 128):
        row = a[off:off+128]
        if remaining >= 128:
            stats["fast"] += 1
            stats["instructions"] += 402
        else:
            stats["bounded"] += 1
            w = sum(any(row[i:i+4]) for i in range(0, 128, 4))
            stats["instructions"] += 205+24*w
        remaining -= 128-row.count(0)
    require(remaining == 0, "term count")
    return stats


def development():
    directory = ROOT / "results/row-order/book"
    with (directory / "cases.csv").open() as f:
        cases = list(csv.DictReader(f))
    with (directory / "plans.csv").open() as f:
        zero = {r["case"]: int(r["left_B"]) for r in csv.DictReader(f)
                if r["method"] == "pdual2" and r["updates"] == "0"}
    require(len(cases) == 26 and len(zero) == 13, "development roster")
    all_stats, selected = Counter(), Counter()
    for case in cases:
        name, m = case["case"], int(case["m"])
        data = (ROOT / "build/row-groups-inputs" / (name+".pmm1")).read_bytes()
        require(sha256(data).hexdigest() == case["frame"], "development frame")
        a = data[64:64+128*m]
        require(len(a) == 128*m and set(a) <= {0, 1, 255}, "trits")
        s = direct_cost(a)
        all_stats.update(s)
        if name in zero:
            require(s["left"] == zero[name], "pdual2 size")
            selected.update(s)
    require(all_stats["rows"] == 34738, "development row count")
    print("natural dual, all 26 inputs", dict(all_stats))
    print("pdual2 with zero commands, 13 inputs", dict(selected))


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("elf", nargs="*", type=Path)
    cli.add_argument("--development", action="store_true")
    args = cli.parse_args()
    for elf in args.elf or [None]:
        words = linked_words(elf, "tritDirectDualARM")[1] if elf else assemble(SOURCE)
        check(words)
        print(elf or SOURCE.name, len(words), "words,", 4*len(words), "bytes")
    print(verify_lanes(), "four-trit offset and capacity checks")
    if args.development:
        development()
