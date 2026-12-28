"""Check tritRawARM in an ARMv6 assembly listing or linked ELF, without execution."""
from argparse import ArgumentParser
from collections import Counter
from pathlib import Path


SOURCE = Path(__file__).resolve().parents[1]/"internal/indexpanel/trit_raw_arm.s"


def require(ok, message):
    if not ok:
        raise ValueError(message)


def scan_cost(rows):
    """A32 positions for nonempty rows of (negative count, positive count)."""
    m = terms = 0
    for u, v in rows:
        require(isinstance(u, int) and isinstance(v, int) and min(u, v) >= 0
                and u+v <= 128, "invalid ternary row")
        m += 1
        terms += u+v
    require(m, "empty panel")
    return 4 + 17*m + 4*terms


def check(code):
    """Compare all instructions, then check PC+8 arithmetic and both skip bytes."""
    from four512_words import target

    code = tuple(code)
    ret = 0xe28ef000
    # LDRB postincrement, LDR word [R1,R11,LSL #2], SXTAB16 twice.
    slot = (0xe4d2b001, 0xe791b10b, 0xe688807b, 0xe689947b)
    pos = 0

    def take(*words):
        nonlocal pos
        require(code[pos:pos+len(words)] == words, f"unexpected instruction at +{4*pos:#x}")
        pos += len(words)

    take(0xe28d5004, 0xe895000f, 0xe3a04000)
    row = pos
    take(0xe4d25001, 0xe4d2c001, 0xe3a08000, 0xe3a09000)
    take(0xe3550080, 0x935c0080)  # CMP R5,#128 / CMPLS R12,#128
    neg_pc = pos
    take(0x908ff205, ret)
    neg_base = pos
    for _ in range(128):
        take(*slot)
    negate = pos
    take(0xe6148f78, 0xe6149f79)  # SSUB16 from zero, independently per lane
    pos_pc = pos
    take(0xe08ff20c, ret)
    pos_base = pos
    for _ in range(128):
        take(*slot)
    emit = pos
    # SXTH R6,R8, SXTH R7,R9, ASR R8/R9 by 16, STMIA R0!, SUBS.
    take(0xe6bf6078, 0xe6bf7079, 0xe1a08848, 0xe1a09849, 0xe8a003c0, 0xe2533001)
    require(pos < len(code) and target(code, pos, 0x1a) == row, "bad row backedge")
    pos += 1
    end = pos
    take(ret)
    require(pos == len(code), "unexpected suffix or literal pool")
    fixed = row + pos-end
    overhead = neg_pc+1-row + pos_pc+1-negate + end-emit
    require((fixed, overhead) == (4, 17), "fixed or row costs")
    for pc, base, limit in ((neg_pc, neg_base, negate), (pos_pc, pos_base, emit)):
        for skip in range(129):
            entry = pc + 2 + (skip << 4)//4
            n = 128-skip
            require(base <= entry == limit-4*n, "entry outside complete slots")
            require(code[entry:limit] == slot*n, "wrong number of column loads")

    valid = invalid = 0
    for first in range(256):
        for second in range(256):
            # LS = unsigned <=. If the first comparison was HI, the second
            # is suppressed and ADDLS must fall through to the first RET.
            ls = first <= 128
            if ls:
                ls = second <= 128
            if not ls:
                require(code[neg_pc+1] == ret and max(first, second) > 128, "unsafe skip")
                invalid += 1
                continue
            u, v = 128-first, 128-second
            if u+v > 128:
                continue  # PC-safe, but not a disjoint ternary support.
            charges = negate-(neg_pc+2+4*first) + emit-(pos_pc+2+4*second)
            require(scan_cost([(u, v)]) == fixed+overhead+charges, "row price")
            valid += 1
    require((valid, invalid) == (8385, 256**2-129**2), "incomplete header coverage")
    require(scan_cost([(0, 0), (1, 127), (128, 0)]) == fixed+3*overhead+1024,
            "multiple rows")
    return valid


def verify(name, code, mutate):
    print(name, 4*len(code), "bytes", check(code), "ternary lengths, 2 x 129 entries")
    if mutate:
        for i in range(len(code)):
            bad = list(code)
            bad[i] ^= 1
            try:
                check(bad)
            except ValueError:
                continue
            raise ValueError(f"undetected change at +{4*i:#x}")
        print("mutations rejected", len(code))


def fixtures():
    from trit_pilot import cases

    totals = Counter()
    for case in cases():
        rows = [(r.count(-1), r.count(1)) for r in case.rows]
        terms = sum(u+v for u, v in rows)
        totals.update(cases=1, rows=case.m, terms=terms, left_B=2*case.m+terms,
                      right_read_B=4*terms, dst_B=16*case.m, scan=scan_cost(rows))
    require(totals["cases"] == 26 and totals["rows"] == 34738, "pilot roster")
    print("pilot", dict(totals))


def main():
    from four512_words import assemble, linked_words

    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf", type=Path, nargs="*")
    cli.add_argument("--mutations", action="store_true")
    cli.add_argument("--fixtures", action="store_true")
    args = cli.parse_args()
    for invalid in ([], [(-1, 0)], [(0, -1)], [(128, 1)], [(0, 129)]):
        try:
            scan_cost(invalid)
        except ValueError:
            continue
        raise ValueError("invalid length accepted")
    if not args.elf:
        verify(SOURCE.name, assemble(SOURCE), args.mutations)
    for elf in args.elf:
        address, code = linked_words(elf, "tritRawARM")
        verify(f"{elf} {address:#x}", code, args.mutations)
    if args.fixtures:
        fixtures()


if __name__ == "__main__":
    main()
