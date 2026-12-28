"""Symbolically verify the four A32 ternary table paths. No guest execution."""
from argparse import ArgumentParser
from pathlib import Path

from armprobe.report import require
from four512_words import RET, SOURCE, assemble, linked_words, target


TABLE = SOURCE.with_name("trit_table_arm.s")
FACTORS = ((1,), (1, -1), (1, -1, 2, -2), (1, 2))
LOADS = (26, 32, 43, 32)
STORES = (26, 64, 128, 64)


def table_cost(mode):
    """Count instructions from the helper's prologue through its return."""
    require(mode in range(4), "unknown ternary table")
    return (7 + LOADS[mode] + STORES[mode] + 256*len(FACTORS[mode])
            + int(mode in (1, 2)))


def walk(words, mode):
    """Propagate (row, 0/2 or 1/3 lane pair, multiplier) through actual words."""
    data = {2, 3, 4, 5, 6, 7, 8, 9, 11, 12}
    regs = {}
    source = loads = stores = 0
    result = []
    for op in words:
        if op == 0xe3a0e000:  # MOV R14,#0
            require(14 not in regs, "redundant zero")
            regs[14] = None
        elif op >> 16 in (0xe8b1, 0xe8a0):  # LDMIA R1!, STMIA R0!
            group = [j for j in range(16) if op >> j & 1]
            require(group and set(group) <= data, "invalid multiple transfer")
            if op >> 16 == 0xe8b1:
                loads += 1
                for j in group:
                    require(source < 128, "input overrun")
                    regs[j] = (source, -1, 1)  # one unexpanded int8x4 word
                    source += 1
            else:
                stores += 1
                result.extend(regs[j] for j in group)
        elif op & 0xffff0bf0 == 0xe68f0070:  # SXTB16 with optional ROR #8
            dst, src = op >> 12 & 15, op & 15
            require({dst, src} <= data, "invalid extension registers")
            row, pair, factor = regs[src]
            require(pair == -1 and factor == 1, "extension needs a raw row")
            regs[dst] = (row, op >> 10 & 1, 1)
        elif op & 0xfff00ff0 in (0xe6100f70, 0xe6100f10):
            dst, a, b = op >> 12 & 15, op >> 16 & 15, op & 15
            require({dst, b} <= data, "invalid arithmetic registers")
            row, pair, factor = regs[b]
            require(pair in (0, 1), "arithmetic on int8")
            if op & 0x60:  # SSUB16, zero minus a pair
                require(a == 14 and regs[a] is None, "wrong zero")
                factor = -factor
            else:  # SADD16, doubling only
                require(a == b, "mixed operands")
                factor *= 2
            require(abs(factor) <= 2, "halfword multiplier")
            regs[dst] = (row, pair, factor)
        else:
            raise ValueError(f"unexpected A32 word {op:#010x}")
    expected = [(j, pair, f) for j in range(128) for f in FACTORS[mode] for pair in range(2)]
    require(source == 128 and result == expected, "input count or lane/slot order")
    require((loads, stores) == (LOADS[mode], STORES[mode]), "transfer counts")
    require(7+len(words) == table_cost(mode), "instruction count")
    return 4*len(result)


def check(words):
    # The unsigned comparison rejects negative modes as well. ADDLS is
    # exactly two instructions before its first slot. All others return.
    require(words[:6] == (0xe52de008, 0xe28d300c, 0xe8930007, 0xe3520003,
                          0x908ff102, RET), "arguments, frame or mode guard")
    at = 10
    sizes = []
    for mode in range(4):
        require(target(words, 4+2+mode, 0xea) == at, "dispatch target")
        end = words.index(RET, at)
        sizes.append(walk(words[at:end], mode))
        at = end+1
    require(at == len(words), "trailing words")
    require(sizes == [1024, 2048, 4096, 2048], "table footprints")
    return tuple(table_cost(mode) for mode in range(4))


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf", nargs="?", type=Path)
    elf = cli.parse_args().elf
    if elf:
        start, code = linked_words(elf, "tritTableARM")
        print(elf, hex(start), len(code)*4, "bytes", check(code))
    else:
        code = assemble(TABLE)
        print(TABLE.name, len(code)*4, "bytes", check(code))
