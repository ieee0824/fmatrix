"""Precount the number of instructions to skip in a partial octet."""
from pathlib import Path
import re

if __package__:
    from . import countdown as before
else:
    import countdown as before


o = before.o
FLAG = 16384
NAMES = ("words-8", "walk-8", "jump-words", "jump-walk")
REMAINDERS = tuple(f"rem{i}" for i in range(8))
INFO = before.previous.INFO+REMAINDERS
SUITES, PHASES, BASE = before.SUITES, before.PHASES, before.BASE
series = before.series
require = o.require
SLOT = (0xe491e004, 0xe080c82e, 0xe89c0b80, 0xe68ee41e, 0xe68fe07e,
        0xe703371e, 0xe704481e, 0xe705591e, 0xe7066b1e)


def linked(body, plain):
    sites = [addr for addr, op in body.items() if op == 0xe08ff10c]
    require(len(sites) == 1, "expected one ADD to PC")
    pc = sites[0]
    require(body[pc-4] == (0xe202c07f if plain else 0xe202c03f), "wrong entry mask")
    for skip in range(8):
        addr = pc+8+4*(int(plain)+9*skip)
        require(tuple(body[addr+4*i] for i in range(9)) == SLOT, "misaligned A32 entry")
    limit = addr+36
    require(body[limit] == (0xe2522080 if plain else 0xe2922040), "counter update changed")
    require(body[limit+4] == (0xaaffffb5 if plain else 0xbaffffb5), "loop branch changed")
    return pc


def words(elf, name):
    text = o.probe.command("go", "tool", "objdump", "-s", r"blockdot\."+name+"$", Path(elf))
    return {int(addr, 16): int(op, 16) for addr, op in
            re.findall(r"\s(0x[0-9a-f]+)\s+([0-9a-f]{8})\s", text)}


def audit(elf):
    control = tuple(words(elf, "octetWords4").values())
    require(any(control[i:i+72] == SLOT*8 for i in range(len(control))), "baseline slot changed")
    return linked(words(elf, "octetJumpWords"), True), linked(words(elf, "octetJumpWalk"), False)


if __name__ == "__main__":
    o.main(SUITES, series, names=NAMES, info=INFO, flag=FLAG, audit=audit)
