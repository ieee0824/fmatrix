"""Run three packing policies with a common A32 loop and a matched raw loop."""

if __package__:
    from . import entry
else:
    import entry


o, require = entry.o, entry.require
FLAG = 32768
NAMES = ("jump-words", "direct-all", "direct-local", "direct-budget")
REMAINDERS, INFO = entry.REMAINDERS, entry.INFO
SUITES, PHASES, BASE, series = entry.SUITES, entry.PHASES, entry.BASE, entry.series


def linked(body):
    first = [p for p, op in body.items() if op == 0xe08ff10c]
    second = [p for p, op in body.items() if op == 0xe08ff32c]
    require(len(first) == len(second) == 1, "expected two ADD-to-PC sites")
    a, b = first[0], second[0]
    start = a+8
    require(body[a-4] == 0xe202c0ff and body[start] == 0xe8914080, "prefix entry")
    require(start+4*79 == b+12, "prefix and suffix disagree")
    require(tuple(body[start+4*i] for i in range(70, 76)) ==
            (0xe2522601, 0xcaffffb7, 0xe59d0008, 0x0a00004e, 0xe2622000, 0xe202ccff),
            "prefix exit changed")
    suffix = b+12
    require(tuple(body[suffix+4*i] for i in range(72)) == entry.SLOT*8, "invalid suffix")
    require(body[suffix+288] == 0xe2522801 and body[suffix+292] == 0xaaffffb5, "loop end")
    return b, a


def audit(elf):
    plain = entry.linked(entry.words(elf, "octetJumpWords"), True)
    return (plain,)+linked(entry.words(elf, "octetDirectChoice"))


if __name__ == "__main__":
    o.main(SUITES, series, names=NAMES, info=INFO, flag=FLAG, audit=audit)
