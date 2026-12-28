"""Audit the JOIN512 and SAVE512 A32 machine code, including the final store.

With no arguments assemble both macros in memory with stub exits. --source
assembles the containing Go source. With ELF arguments check the real functions
via go tool objdump. No mode runs ARM code.
"""
import argparse
import os
from pathlib import Path
import re
from struct import iter_unpack
from subprocess import check_output


ROOT = Path(__file__).resolve().parents[1]
NAMES = {"pairsJoinARM": "JOIN512", "pairsSaveARM": "SAVE512"}
DISPATCH = 0xe08ff104             # ADD pc,pc,r4,LSL #2
SUB_TAG = 0xe24440ac              # SUB r4,r4,#172
MID = (0xe282eb02, 0xe3c33b02)    # ADD r14,r2,#2048 / BIC r3,r3,#2048
RESTORE = 0xe3833b02
COUNT = 0xe25ccc01                # SUBS r12,r12,#256
BIAS = 0xe8920300
WORD = 0xe49b4004
GET = 0xe18260d5
NEG, POS = 0xe10e60d5, 0xe18e60d5
SUM = (0xe6188f16, 0xe6199f17)
READ_POS, INDEX = 0xe5715001, 0xe0805205
TOP = 0xe0805a24                  # ADD r5,r0,r4,LSR #20
STORE = (0xe6bf6078, 0xe1a07848, 0xe6bf8079, 0xe1a09849, 0xe88503c0)


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def target(words, i, byte):
    require(words[i] >> 24 == byte, f"branch type at +{4*i:#x}")
    imm = words[i] & 0xffffff
    j = i+2+(imm if imm < 0x800000 else imm-0x1000000)
    require(0 <= j < len(words), "branch leaves function")
    return j


def check(words, save):
    """Walk the branch table in tag order, accounting for every body word."""
    entries = [(t, None) for t in range(1, 9)]
    if save:
        entries = ([(t, h) for t in range(1, 5) for h in range(t+1)]
                   + [None]*4 + entries[4:])
    starts = [i for i, w in enumerate(words) if w == SUB_TAG and
              words[i+3:i+5] == (DISPATCH, 0)]
    require(len(starts) == 1, "missing or duplicate four-row PC dispatch")
    start = starts[0]
    p = start

    def take(*expected):
        nonlocal p
        got = words[p:p+len(expected)]
        require(got == expected, f"word mismatch at +{4*p:#x}: {got} vs {expected}")
        p += len(expected)

    take(SUB_TAG, 0xe3540000 | (len(entries)-1))
    bad = target(words, p, 0x8a)   # BHI badClass (unsigned)
    p += 1
    take(DISPATCH, 0)
    table = p
    p += len(entries)
    exits = set()
    blocks = {}
    for k, spec in enumerate(entries):
        dest = target(words, table+k, 0xea)
        if spec is None:
            require(dest == bad, "reserved 9-bit tag accepted")
            continue
        require(dest == p, f"tag {172+k} has wrong destination")
        t, h = spec
        signed = h is not None
        if signed:
            take(*MID)
        loop = p
        for r in range(4):
            take(BIAS)
            for j in range(t):
                slot = (r*t+j) % (4 if signed else 3)
                if slot:
                    shift = (8 if signed else 9)*slot-3
                    take(0xe0035024 | (shift << 7))
                else:
                    take(WORD, 0xe0035184)  # aligned post-indexed load, AND ... LSL #3
                if j:
                    take(*SUM)  # previous LDRD, with next offset already available
                take((NEG if j < t-h else POS) if signed else GET)
            if not signed and r == 3 and t % 3:
                take(TOP, *SUM, *STORE)
            else:
                take(READ_POS, *SUM, INDEX, *STORE)
        take(COUNT)
        require(target(words, p, 0x5a) == loop, "BPL misses start of four rows")
        p += 1
        expected = 34+17*t if signed else 34+16*t+(4*t+2)//3-int(t % 3 != 0)
        require(p-loop == expected, "block cost")
        blocks[172+k] = p-loop
        if signed:
            take(RESTORE)
        exits.add(target(words, p, 0xea))
        p += 1
    require(len(exits) == 1 and bad not in exits, "inconsistent exits")
    require(all(i < start or i >= p for i in exits | {bad}), "exit into a body")
    require(4*(p-start) == (7312 if save else 3656), "unexpected static size")
    return start, p, bad, exits.pop(), blocks


def assemble(source=False):
    # Keep Go's normal stack-frame handling. Neither exit is inside the
    # macro. The only word preceding it is the store of the link register.
    cmd = ["go", "tool", "asm", "-S", "-o", os.devnull]
    if source:
        src = None
        goroot = Path(check_output(["go", "env", "GOROOT"], text=True).strip())
        cmd += ["-I", str(goroot/"pkg/include"), "-I", "internal/indexpanel",
                "internal/indexpanel/pairs512_arm.s"]
    else:
        cmd.append("/dev/stdin")
        src = '#include "internal/indexpanel/join512_arm.h"\n'
        for name, macro in NAMES.items():
            src += (f"TEXT ·{name}(SB),4,$4-0\nspecial:\n\t{macro}\n"
                    "badClass:\n\tRET\nnextGroup:\n\tRET\n")
    lines = check_output(cmd, cwd=ROOT, env=dict(os.environ, GOARCH="arm", GOARM="6"),
                         input=src, text=True)
    code = {}
    key = None
    for line in lines.splitlines():
        symbol = re.match(r"\S+[.](\w+) STEXT ", line)
        if symbol:
            key = symbol[1]
            if key in NAMES:
                code[key] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})", line)
        if raw and key in NAMES:
            require(len(code[key]) == int(raw[1], 16), "gap in assembler bytes")
            code[key].extend(bytes.fromhex(raw[2]))
    return {k: (0, tuple(n for n, in iter_unpack("<I", b))) for k, b in code.items()}


def disassemble(elf):
    listing = check_output(["go", "tool", "objdump", "-s",
                            "indexpanel[.]pairs(Join|Save)ARM$", str(elf)], text=True)
    code = {}
    for line in listing.splitlines():
        fields = line.split()
        if not fields:
            continue
        if fields[0] == "TEXT":
            key = fields[1].split("(")[0].rsplit(".", 1)[-1]
            require(key in NAMES and key not in code, "unexpected symbol")
            code[key] = []
            continue
        address, word = int(fields[1], 16), int(fields[2], 16)
        if code[key]:
            require(address == code[key][-1][0]+4, "instruction gap")
        code[key].append((address, word))
    return {k: (v[0][0], tuple(w for _, w in v)) for k, v in code.items()}


def arithmetic():
    for j in range(1, 512):
        encoded = abs(j-256)
        offset = 2048+8*encoded if j >= 256 else 2048-8*encoded
        require(offset == 8*j and encoded < 256, "midpoint")
    for pos in range(256):
        # With 1 or 2 terms the entire low payload is below bit 18.
        # Test both extreme payloads, including j0 = j1 = 511.
        for payload in (1, 511, (1 << 18)-1):
            w = (pos << 24) | payload
            require(w >> 20 == 16*pos, "last-word destination")
    for groups in range(1, 152):
        for blocks in range(1, 65):
            counter = ((blocks-1) << 8) | groups
            require(counter-256*(blocks-1) == groups and
                    -255 <= counter-256*blocks <= -105, "signed loop counter")


def verify(elf=None, source=False):
    code = assemble(source) if elf is None else disassemble(elf)
    require(set(code) == set(NAMES), "expected pairsJoinARM and pairsSaveARM")
    result = {}
    for name, (addr, words) in code.items():
        start, end, bad, done, blocks = check(words, name == "pairsSaveARM")
        if elf is not None or source:
            require(words[bad] == 0xe49df008, "badClass must return")
            require(words[done] == 0xe29cc0ff, "nextGroup must recover g-1")
            require(any(words[i-1] == 0xe35400ab and words[i] >> 24 == 0x8a
                        and target(words, i, 0x8a) == start for i in range(1, start)),
                    "expected CMP #171 and BHI special")
        else:
            require((start, bad, done) == (1, end, end+1), "stub layout")
            # Reject a one-bit change to the output position shift, a
            # bank sign (or base register), and the decrement amount.
            for opcode in (TOP, NEG if name == "pairsSaveARM" else GET, COUNT):
                i = words.index(opcode)
                change = {TOP: 128, NEG: 1 << 23, GET: 1 << 16, COUNT: 1}[opcode]
                damaged = words[:i]+(words[i] ^ change,)+words[i+1:]
                try:
                    check(damaged, name == "pairsSaveARM")
                except ValueError:
                    continue
                raise AssertionError("damaged body passed")
        print(elf or ("source" if source else "asm"), name, hex(addr+4*start),
              4*(end-start), "of", 4*len(words), "bytes",
              "bad", hex(addr+4*bad), "next", hex(addr+4*done), "blocks", *blocks.values())
        result[name] = blocks
    return result


def fixtures(kernels):
    """Match actual tag use to the audited paths and the pre-existing model."""
    from collections import Counter
    from pair_stream import fixtures as inputs, groups, four

    modes = {"join8": kernels["pairsJoinARM"], "save8": kernels["pairsSaveARM"]}
    counters = {mode: (Counter(), Counter()) for mode in modes}
    for _, _, _, rows in inputs():
        for start in range(0, len(rows), 256):
            tile = rows[start:start+256]
            order = sorted(range(len(tile)), key=lambda i: len(tile[i]))
            for mode, blocks in modes.items():
                usage, costs = counters[mode]
                before = list(groups(tile, mode))
                after = list(groups([tile[i] for i in order], mode))
                require(before == [(k, [(order[i], row) for i, row in items])
                                    for k, items in after], "unstable ordering")
                for tag, batch in before:
                    if tag < 172:
                        continue
                    t = len(batch[0][1])
                    signed = mode == "save8" and tag < 186
                    n = len(batch)//4
                    require(tag in blocks and len(batch) == 4*n and 1 <= n <= 64, "tag")
                    if signed:
                        h = tag-172-(t-1)*(t+2)//2
                        require(0 <= h <= t <= 4 and all(
                            len(row) == t and sum(j >= 256 for j in row) == h
                            for _, row in batch), "wrong signs")
                    else:
                        require(tag == (186 if mode == "save8" else 172)+t-1, "length")
                    # Five instructions to enter, one to leave. Signed
                    # groups also move the base and change the mask twice.
                    issued = 6+3*signed+n*blocks[tag]
                    require(issued+10 == four(t, n, signed, True)[0], "old model")
                    usage[tag] += n
                    costs.update(groups=1, ops=issued, blocks=n,
                                 top=n*int(not signed and t % 3 != 0))
    for mode, blocks in modes.items():
        usage, costs = counters[mode]
        expected = (3399, 44128, 36698, 4018746) if mode == "join8" else (
            3918, 40926, 8443, 3763311)
        require(tuple(costs[k] for k in ("groups", "blocks", "top", "ops")) == expected
                and usage.keys() == blocks.keys(), "fixture coverage")
        print(mode, dict(costs), "unused tags", sorted(blocks.keys()-usage.keys()))


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("elf", nargs="*", type=Path)
    cli.add_argument("--source", action="store_true", help="assemble pairs512_arm.s")
    cli.add_argument("--fixtures", action="store_true", help="check the saved 42 inputs")
    args = cli.parse_args()
    if args.source and args.elf:
        cli.error("select --source or provide ELF paths")
    arithmetic()
    for path in args.elf or [None]:
        kernels = verify(path, args.source)
    if args.fixtures:
        fixtures(kernels)
