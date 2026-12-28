"""Verify linked A32 halfword readers and enumerate all dispatch bytes."""
from argparse import ArgumentParser
import os
from pathlib import Path
import re
from struct import iter_unpack
from subprocess import check_output

from armprobe.report import require
from four512_words import linked_words, target


SOURCE = Path(__file__).resolve().parents[1]/"internal/indexpanel/trit_half_arm.s"
FUNCTIONS = {"tritHalfARM": False, "tritRefARM": True}
TERM = (0xe0d150b2, 0xe18260d5, 0xe6188f16, 0xe6199f17)
PROMOTE = (0xe6bf6078, 0xe6bf7079, 0xe1a08848, 0xe1a09849)
RETURN = 0xe28ef000


def scan_cost(rows, ref=False):
    """One invocation on (width, has_parent) pairs. Excludes the table."""
    cost = 4
    for width, parent in rows:
        require(parent in (False, True) and (ref or not parent), "unexpected parent")
        require(isinstance(width, int) and 0 <= width <= (126 if parent else 128), "invalid width")
        cost += 4*width + (13 + 5*parent if ref else 11 - (width == 0))
    require(cost > 4, "empty stream")
    return cost


def assemble():
    """Split the machine bytes of the Go assembler listing by function."""
    goroot = Path(check_output(["go", "env", "GOROOT"], text=True).strip())
    out = check_output(["go", "tool", "asm", "-p", "fmatrix/internal/indexpanel",
                        "-I", str(goroot/"pkg/include"), "-S", "-o", os.devnull, str(SOURCE)],
                       text=True, env=dict(os.environ, GOOS="linux", GOARCH="arm", GOARM="6"))
    result = {}
    name = None
    for line in out.splitlines():
        sym = re.match(r"\S+[.](\w+) STEXT ", line)
        if sym:
            name = sym[1]
            require(name in FUNCTIONS and name not in result, "unexpected or duplicate symbol")
            result[name] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})", line)
        if raw:
            require(name and int(raw[1], 16) == len(result[name]), "listing gap")
            result[name].extend(bytes.fromhex(raw[2]))
    require(set(result) == set(FUNCTIONS), "missing assembly symbol")
    return {k: (0, tuple(v for v, in iter_unpack("<I", b))) for k, b in result.items()}


def check(words, ref):
    """Verify every word and both direct and computed branch targets."""
    i = 0

    def take(*expected):
        nonlocal i
        require(words[i:i+len(expected)] == expected, f"unexpected A32 word at +{4*i:#x}")
        i += len(expected)

    def branch(op):
        nonlocal i
        dest = target(words, i, op)
        require(0 <= dest < len(words), "branch leaves reader")
        i += 1
        return dest

    def store():
        take(0xe8a003c0, 0xe2544001)  # STMIA R0!,{R6-R9}, SUBS R4,R4,#1
        require(branch(0x1a) == row, "row loop backedge")
        take(RETURN)

    take(0xe28d5004, 0xe895001f, 0xe0833001)
    row = i
    take(0xe5735001)
    if ref:
        take(0xe3550080)
        parent = branch(0x8a)
        before_parent = i-row
        take(0xe3a08000, 0xe3a09000)
        pc = i
        take(0xe08ff205, 0)
    else:
        # MOVS R8,R5,LSR #8 forms a zero and sends bit 7 to carry.
        take(0xe1b08425, 0xe3a09000)
        pc = i
        take(0x308ff205)
        empty = branch(0xea)
    first = i
    take(*(TERM*128))
    promote = i
    take(*PROMOTE)
    store()
    after_store = i
    if ref:
        require(parent == i, "parent branch")
        # SUB 127, LDRB predecrement, SUB address, LDMDB, two PKHBT.
        take(0xe245507f, 0xe573b001, 0xe040b20b, 0xe91b03c0, 0xe6868818, 0xe6879819)
        require(branch(0xea) == pc, "parent bypasses dispatch")
    else:
        require(empty == i, "empty branch")
        take(0xe3a06000, 0xe3a07000)
        store()
    require(i == len(words), "unexpected code suffix")
    fixed = row + 1  # one return per invocation
    header = pc-row+1
    entries = set()
    for tag in range(256):
        has_parent = ref and tag > 128
        t = (255 if has_parent else 128) - tag
        if not ref and tag & 128:
            # Covers zero and every untrusted high-bit header. No term
            # or indirect branch, even if the stream has only one byte.
            require(tag >> 8 == 0 and t <= 0, "carry or zero register")
            if tag == 128:
                entries.add(empty)
                measured = header + 1 + (i-empty-1)
                require(scan_cost([(0, False)]) == fixed+measured, "empty cost")
            continue
        skip = tag - (127 if has_parent else 0)
        at = pc+2+4*skip
        entries.add(at)
        require(first <= at <= promote and at == promote-4*t, "PC target")
        require(words[at:promote] == TERM*t, "term count or offset load")
        consumed = before_parent + (i-parent) + 1 if has_parent else header
        measured = consumed + (after_store-at-1)
        require(scan_cost([(t, has_parent)], ref) == fixed+measured, "row cost")
    require(len(entries) == 129 and fixed == 4, "entry coverage")
    return len(entries)


def boundaries():
    # LDMDB reads the four natural-order words preceding the pointer.
    for d in range(256):
        base = 16*257 - (d << 4)
        require([base-16+4*k for k in range(4)] ==
                [16*(257-d-1)+4*k for k in range(4)], "parent address")
    for v in (-16384, -128, -1, 0, 1, 127, 128, 16384):
        original = (v, v-13, -v, v+19)
        packed = [(original[k] & 65535) | ((original[k+2] & 65535) << 16) for k in (0, 1)]
        result = tuple(((packed[k%2] >> (16*(k//2)) & 65535) ^ 32768)-32768 for k in range(4))
        require(result == original, "PKHBT or promotion order")
    for rows, ref in (([], False), ([(-1, False)], True), ([(129, False)], False),
                      ([(0, True)], False), ([(127, True)], True), ([(128, True)], True)):
        try:
            scan_cost(rows, ref)
        except ValueError:
            continue
        raise ValueError("invalid price accepted")


def verify(elf=None, mutations=False):
    code = {name: linked_words(elf, name) for name in FUNCTIONS} if elf else assemble()
    boundaries()
    for name, ref in FUNCTIONS.items():
        addr, words = code[name]
        print(elf or SOURCE.name, name, hex(addr), 4*len(words), "bytes", check(words, ref), "entries")
        if mutations:
            for i, w in enumerate(words):
                bad = words[:i] + (w ^ 1,) + words[i+1:]
                try:
                    check(bad, ref)
                except ValueError:
                    continue
                raise ValueError(f"undetected change at +{4*i:#x}")
            print("mutations rejected", len(words))


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf", nargs="?", type=Path)
    cli.add_argument("--mutations", action="store_true")
    args = cli.parse_args()
    verify(args.elf, args.mutations)
