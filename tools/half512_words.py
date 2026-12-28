"""Verify the linked A32 halfword scans, computed entries and final loads."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from hashlib import sha256
from pathlib import Path
from struct import unpack_from
from subprocess import check_output

from armprobe.report import require


LOAD = 0xe0db50b2       # LDRH R5,[R11],#2
GET = 0xe18260d5        # LDRD R6,R7,[R2,R5]
POS = 0xe5714001        # LDRB R4,[R1,#-1]!
BIAS = 0xe8920300       # LDMIA R2,{R8,R9}
SUM = (0xe6188f16, 0xe6199f17)
PROMOTE = (0xe6bf6078, 0xe1a07848, 0xe6bf8079, 0xe1a09849)
PLACE = (0xe0804204, 0xe88403c0)
SERIAL = (LOAD, GET, *SUM)
PIPE = (GET, LOAD, *SUM)
LAST = (GET, POS, *SUM)
LEAF_RET, FRAME_RET = 0xe28ef000, 0xe49df008


def branch(words, at, cond, dest):
    require(words[at] >> 24 == cond, f"branch condition at {4*at}")
    disp = words[at] & 0xffffff
    if disp & 0x800000:
        disp -= 0x1000000
    require(at+2+disp == dest, f"wrong branch destination at {4*at}")


def check_serial(w):
    require(len(w) == 530, "serial size")
    require(w[:10] == (0xe59d0004, 0xe59db008, 0xe59d200c, 0xe59d1010,
                       0xe081100b, POS, BIAS, 0xe2744080, 0x508ff204, LEAF_RET),
            "serial arguments, width check or dispatch")
    end = 10+4*128
    require(w[10:end] == SERIAL*128, "serial slots")
    require(w[end:end+6] == (*PROMOTE, 0xe8a003c0, 0xe151000b) and w[-1] == LEAF_RET,
            "serial write, end test or return")
    branch(w, end+6, 0x1a, 5)
    targets = set()
    for t in range(256):
        # ADDPL PC,PC,R4,LSL #4. A32 reads PC at the second successor.
        skip = 128-t
        if skip < 0:
            require(t >= 129 and w[9] == LEAF_RET, "serial width guard")
            continue
        entry = 8+2+4*skip
        require(w[entry:end] == SERIAL*t and entry == end-4*t, "serial target")
        targets.add(entry)
    require(len(targets) == 129, "missing serial width")
    return targets


def check_half(w):
    require(len(w) == 558, "grouped size")
    require(w[:11] == (0xe52de008, 0xe59d000c, 0xe59db010, 0xe59d2014,
                       0xe59d1018, 0xe081100b, 0xe5713001, POS, 0xe571c001,
                       BIAS, 0xe3540000), "grouped arguments or fields")
    require(w[12:20] == (0xe2744081, 0xc0db50b2, 0xe08fe204, 0xc1a0f00e,
                         FRAME_RET, 0, 0, 0), "grouped guard, prefetch or dispatch")
    end = 20+4*128
    require(w[20:end] == PIPE*127 + LAST, "grouped slots or position read")
    require(w[end:end+10] == (*PROMOTE, *PLACE, 0xe25cc001, 0xa8920300,
                              0xa0db50b2, 0xa1a0f00e), "scatter or conditional next row")
    nxt, empty = end+10, end+16
    require(w[nxt] == 0xe2533001 and w[nxt+2:nxt+4] == (0xe2800a01, 0xe151000b)
            and w[nxt+5] == FRAME_RET, "group or tile boundary")
    branch(w, nxt+1, 0x1a, 7)
    branch(w, nxt+4, 0x1a, 6)
    branch(w, 11, 0x0a, empty)
    require(w[empty:empty+8] == (*PROMOTE, POS, *PLACE, 0xe25cc001), "empty group")
    branch(w, empty+8, 0xaa, empty+4)
    branch(w, empty+9, 0xea, nxt)
    targets = {empty}
    for t in range(1, 256):
        skip = 129-t
        if skip <= 0:
            # The prefetch and the PC transfer both require GT.
            require(t >= 129 and w[16] == FRAME_RET, "grouped width guard")
            continue
        entry = 14+2+4*skip
        require(entry == end-4*t and w[entry:end] == PIPE*(t-1) + LAST, "grouped target")
        targets.add(entry)
        for count in (1, 2, 127, 128, 255, 256):
            # First load at group entry. Conditional LDRH and LDM
            # occur only after non-final rows, even for count == 256.
            reads = 1 + count*w[entry:end].count(LOAD) + (count-1)
            require(reads == count*t and w[entry:end].count(POS) == 1, "selector overread")
    require(len(targets) == 129, "missing grouped width")
    return targets


def disassemble(elf):
    pattern = r"(^|[.])pairs(Serial|Half)ARM$"
    table = {}
    lines = check_output(["go", "tool", "objdump", "-s", pattern, str(elf)], text=True)
    for line in lines.splitlines():
        parts = line.split()
        if not parts:
            continue
        if parts[0] == "TEXT":
            name = parts[1].split("(")[0].rsplit(".", 1)[-1]
            require(name not in table, "duplicate symbol")
            table[name] = []
        else:
            table[name].append((int(parts[1], 16), int(parts[2], 16)))
    require(set(table) == {"pairsSerialARM", "pairsHalfARM"}, "missing halfword scan")
    return table


def verify(elf):
    table = disassemble(elf)
    for name, check in (("pairsSerialARM", check_serial), ("pairsHalfARM", check_half)):
        data = table[name]
        require(data, "empty symbol")
        pc = data[0][0]
        require([p for p, _ in data] == list(range(pc, pc+4*len(data), 4)), "instruction gaps")
        targets = check(tuple(word for _, word in data))
        print(elf, name, hex(pc), 4*len(data), "bytes", len(targets), "valid widths")


def fixtures():
    """Recount slots from the frozen left operand and pairs, with no timing."""
    root = Path(__file__).resolve().parents[1]
    totals = defaultdict(Counter)
    with (root/"results/row-order/pairs512/cases.csv").open() as f:
        rows = list(DictReader(f))
    require(len(rows) == 42, "fixture roster")
    for case in rows:
        m = int(case["m"])
        data = (root/"build/row-groups-inputs"/(case["case"]+".pmm1")).read_bytes()
        end = 64 + m*128
        at = end+512+((16*m+31) & ~31)
        payload = data[at:at+1088]
        require(sha256(data[64:end+512]).hexdigest() == case["inputs"] and
                sha256(payload).hexdigest() == case["recipe_sha"], "fixture identity")
        before, after, extra = unpack_from("<IIH", payload)
        base = payload[544:816]
        d = base[0]
        require(before == int(case["hint"]) and after == int(case["after"]) and d <= 127 and
                extra == int(case["extra"]) and extra <= 256 and (not extra or d == 127),
                "recipe fields")
        flip = int.from_bytes(base[2:18], "little")
        # One bit per byte, so a sum of at most 128 live IDs per row
        # cannot carry into its neighbour.
        ones = ((1 << (8*m))-1)//255
        cols = [int.from_bytes(data[64+j:end:128], "little") ^ (ones if flip >> j & 1 else 0)
                for j in range(128)]
        for pairs, terms in ((base[18:18+2*d], before), (payload[10:10+2*extra], after)):
            for x, y in zip(pairs[::2], pairs[1::2], strict=True):
                require(x < y < min(255, len(cols)), "invalid positive pair")
                common = cols[x] & cols[y]
                cols[x] ^= common
                cols[y] ^= common
                cols.append(common)
            require(sum(x.bit_count() for x in cols) == terms, "term total")
        widths = sum(cols).to_bytes(m, "little")
        require(max(widths) <= 128 and sum(widths) == after, "widths")
        tiles = [set(widths[i:i+256]) for i in range(0, m, 256)]
        l, g = len(tiles), sum(map(len, tiles))
        z, g0 = widths.count(0), sum(0 in tile for tile in tiles)
        serial = 6+11*m+4*after
        half = 7+4*l+11*g+g0+10*m-5*z+4*after
        require(serial-half == m+5*z-11*g-g0-4*l-1, "comparison")
        # RIVAL_REVIEW_IV used an assumed common K instead of counting
        # the two assembled entry/exit sequences. Keep the bases apart.
        fixed = 1607+14*(d+extra) if d+extra else 1586
        prefix = 18+2*(d+extra)
        group = case["band"]
        if group.startswith("piece"):
            group = "piece"
        elif group not in ("public", "columns"):
            group = "held"
        for name in (group, "all"):
            totals[name].update(cases=1, m=m, T=after, L=l, G=g, G0=g0, Z=z,
                                serial=serial, half=half, less=int(half < serial),
                                serial_B=m+2*after, half_B=m+2*after+l+2*g,
                                prefix_B=prefix, legacy_K=fixed,
                                serial_delta=2*m+2*sum(t//4 for t in widths),
                                half_delta=l+3*g0)
    for name, reference in (("public", (2876509, 799859, 2416572, 807015)),
                            ("all", (11074630, 3554986, 9457086, 3573657))):
        s = totals[name]
        old = (s["serial"]-6*s["cases"]+s["serial_delta"]+s["legacy_K"],
               s["serial_B"]+s["prefix_B"],
               s["half"]-7*s["cases"]+s["half_delta"]+s["legacy_K"],
               s["half_B"]+s["prefix_B"])
        require(old == reference, f"legacy model drift in {name}: {old}")
    for name in ("public", "columns", "piece", "held", "all"):
        print(name, dict(totals[name]))


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf", type=Path, nargs="*")
    cli.add_argument("--fixtures", action="store_true")
    args = cli.parse_args()
    if not args.fixtures and not args.elf:
        cli.error("provide an ELF file or --fixtures")
    for path in args.elf:
        verify(path)
    if args.fixtures:
        fixtures()
