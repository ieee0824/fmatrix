"""Generate the matched 128-column table scans for Apple Silicon and ARM1176."""
from argparse import ArgumentParser
from pathlib import Path


MODES = ("AA", "AB", "BB", "AC", "BC", "CC")
SIZES = {"A": [8]*8, "B": [9]+[8]*6, "C": [7]*8}
OUT = Path(__file__).resolve().parents[1]/"internal"/"indexpanel"


def tables(mode):
    base = 0
    for side, form in enumerate(mode):
        start = 0 if form == "A" else len(SIZES[form])
        for lane, width in enumerate(SIZES[form]):
            yield side, lane, base, start, width
            base += 1 << width
            start += width
        assert start == 64
    assert base <= 4096


def lane_op(dst, x, reg, lane, accumulate):
    # The multiplier register in this encoding has to be V0..V15.
    op, opcode = ("MLA", 0x2f400000) if accumulate else ("MUL", 0x0f408000)
    code = opcode | (lane & 3) << 20 | (lane & 4) << 9 | reg << 16 | x << 5 | dst
    return f"WORD $0x{code:08x} // {op} V{dst}.4H,V{x}.4H,V{reg}.H[{lane}]"


def scan64(mode):
    def base(side, lane):
        return ((2, 4, 5, 6, 7, 8, 9, 10), (11, 12, 13, 14, 15, 16, 17, 19))[side][lane]
    # R18 is reserved. Each table has its own base throughout the scan.
    rows = list(tables(mode))
    yield f"prep{mode}:"
    last, offset = 2, 0
    for side, lane, addr, _, _ in rows[1:]:
        target = base(side, lane)
        yield f"ADD ${8*(addr-offset)},R{last},R{target}"
        last, offset = target, addr
    yield f"loop{mode}:"
    yield "LDP.P 16(R1),(R20,R21)"
    for side, form in enumerate(mode):
        if form != "A":
            yield f"VDUP R{20+side},V{side}.H8"
            yield f"VCMTST V30.H8,V{side}.H8,V{side}.H8"
            yield f"VORR V31.B16,V{side}.B16,V{side}.B16"
    # Addresses from four independent fields before each set of loads.
    for off in range(0, len(rows), 4):
        chunk = rows[off:off+4]
        for k, (side, lane, _, start, width) in enumerate(chunk):
            yield f"UBFX ${start},R{20+side},${width},R{22+k}"
        for k, (side, lane, _, _, _) in enumerate(chunk):
            yield f"FMOVD (R{base(side, lane)})(R{22+k}<<3),F{2+side*8+lane}"
    if mode[0] == "A":
        for lane in range(len(SIZES[mode[1]])):
            if mode[1] == "A":
                yield f"VADD V{10+lane}.H4,V{2+lane}.H4,V{2+lane}.H4"
            else:
                yield lane_op(2+lane, 10+lane, 1, lane, True)
        sums = list(range(2, 10))
    else:
        low, high = map(lambda form: len(SIZES[form]), mode)
        for lane in range(low):
            yield lane_op(18+lane, 2+lane, 0, lane, False)
        for lane in range(high):
            yield lane_op(18+lane, 10+lane, 1, lane, lane < low)
        sums = list(range(18, 18+high))+[28]
    while len(sums) > 1:
        add = "VSHADD" if len(sums) == 2 and mode != "AA" else "VADD"
        for left, right in zip(sums[::2], sums[1::2]):
            yield f"{add} V{right}.H4,V{left}.H4,V{left}.H4"
        sums = sums[::2]
    yield f"VSXTL V{sums[0]}.H4,V2.S4"
    yield "FMOVQ.P F2,16(R0)"
    yield "SUBS $1,R3"
    yield f"BNE loop{mode}"
    yield "RET"


def scan32(mode):
    yield f"prep{mode}:"
    if mode[0] != "A":
        yield "MOVW total_lo+16(FP),R8"
        yield "MOVW total_hi+20(FP),R9"
    for side, lane, base, start, width in tables(mode):
        form = mode[side]
        if form == "A":
            yield f"MOVBU {8*side+lane}(R1),R5"
        else:
            if lane == 0:
                yield f"MOVW {8*side}(R1),R11"
                yield f"MOVW {8*side+4}(R1),R12"
            if start+width <= 32:
                yield f"MOVW R11>>{start},R5"
            elif start < 32:
                yield f"MOVW R11>>{start},R5"
                yield f"ORR R12<<{32-start},R5"
            elif start == 32:
                yield "MOVW R12,R5"
            else:
                yield f"MOVW R12>>{start-32},R5"
            if start+width not in (32, 64):
                if width == 9:
                    yield "MOVW R5<<23,R5"
                    yield "MOVW R5>>23,R5"
                else:
                    yield f"AND ${(1<<width)-1},R5"
        if base:
            yield f"ADD ${base},R5"
        yield "MOVW R5<<3,R5"
        if form == "A" and base == 0:
            yield "WORD $0xe18280d5 // LDRD R8,R9,[R2,R5]"
            continue
        yield "WORD $0xe18260d5 // LDRD R6,R7,[R2,R5]"
        if form == "A":
            yield "WORD $0xe6188f16 // SADD16"
            yield "WORD $0xe6199f17"
        else:
            yield f"TST ${1<<lane},R11"
            yield "WORD $0x06188f16 // SADD16EQ"
            yield "WORD $0x06199f17"
            yield "WORD $0x16188f76 // SSUB16NE"
            yield "WORD $0x16199f77"
    yield "ADD $16,R1"
    yield "WORD $0xe6bf6078 // SXTH R6,R8"
    if mode != "AA":
        yield "MOVW R6->1,R6"
    shift = 16 if mode == "AA" else 17
    yield f"MOVW R8->{shift},R7"
    yield "WORD $0xe6bf8079 // SXTH R8,R9"
    if mode != "AA":
        yield "MOVW R8->1,R8"
    yield f"MOVW R9->{shift},R9"
    yield "MOVM.IA.W [R6-R9],(R0)"
    yield "SUB.S $1,R14"
    yield f"BNE prep{mode}"
    yield "RET"


def program(arch):
    a64 = arch == "arm64"
    tag = "!armprobe && !purego" if a64 else "arm.6 && armprobe && partialprobe && !purego"
    yield "// Code generated by tools/row_partial_asm.py. DO NOT EDIT."
    yield "//go:build "+tag
    yield ""
    yield '#include "textflag.h"'
    yield ""
    yield "// A is eight ordinary tables, B seven signed tables, C eight signed tables."
    yield "// Mixed A+signed modes start with the total folded into the first A table."
    if a64:
        yield "TEXT ·partialARM64(SB),NOSPLIT,$0-48"
        yield "MOVD dst+0(FP),R0"
        yield "MOVD rows+8(FP),R1"
        yield "MOVD w+16(FP),R2"
        yield "MOVD n+24(FP),R3"
        yield "MOVD mode+40(FP),R22"
        yield "CBZ R22,prepAA"
        yield "MOVD total+32(FP),R23"
        yield "FMOVD R23,F28"
        yield "MOVD $0x0008000400020001,R23"
        yield "MOVD $0x0080004000200010,R24"
        yield "VMOV R23,V30.D[0]"
        yield "VMOV R24,V30.D[1]"
        yield "MOVD $1,R25"
        yield "VDUP R25,V31.H8"
    else:
        yield "TEXT ·partialARM(SB),NOSPLIT,$4-28"
        yield "MOVW dst+0(FP),R0"
        yield "MOVW rows+4(FP),R1"
        yield "MOVW w+8(FP),R2"
        yield "MOVW n+12(FP),R14"
        yield "MOVW mode+24(FP),R3"
    for i, name in enumerate(MODES[:-1]):
        if i == 0 and a64:
            continue
        yield f"CMP ${i},R{22 if a64 else 3}"
        yield f"BEQ prep{name}"
    yield "B prepCC"
    for mode in MODES:
        yield ""
        yield from (scan64 if a64 else scan32)(mode)


if __name__ == "__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    for arch in ("arm64", "arm"):
        target = OUT/("partial_"+arch+".s")
        data = "".join(("" if not line or line.startswith(("/", "#", "TEXT")) or line.endswith(":") else "\t") +
                       line+"\n" for line in program(arch))
        if args.check:
            if target.read_text() != data:
                raise SystemExit(f"stale assembly: {target}")
        else:
            target.write_text(data)
