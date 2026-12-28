"""Ternary sparse subsets, bounds and ARMv6 instruction counts.

Read only the 26 development panels. No timings and no generated files.
"""
from argparse import ArgumentParser
from csv import DictReader
from dataclasses import dataclass
from hashlib import sha256
from pathlib import Path
from struct import iter_unpack


ROOT = Path(__file__).resolve().parents[1]
BOOK = ROOT / "results/row-order/book"


@dataclass
class Case:
    name: str
    band: str
    m: int
    rows: tuple
    b: tuple
    expected: tuple


def saved():
    with (BOOK/"cases.csv").open(newline="") as src:
        cases = list(DictReader(src))
    assert len(cases) == 26
    for c in cases:
        name, m = c["case"], int(c["m"])
        assert name.startswith("book-") and Path(name).name == name
        data = (ROOT/"build/row-groups-inputs"/(name+".pmm1")).read_bytes()
        assert sha256(data).hexdigest() == c["frame"]
        mid = 64 + 128*m
        rows = tuple(iter_unpack("<128b", data[64:mid]))
        b = tuple(iter_unpack("<4b", data[mid:mid+512]))
        expected = tuple(iter_unpack("<4i", data[mid+512:mid+512+16*m]))
        yield Case(name, c["band"], m, rows, b, expected)


def masks(row):
    assert len(row) == 128
    v = bytearray(32)
    for i, x in enumerate(row):
        if x:
            assert x in (-1, 1)
            v[i//4] |= 1 << (i%4 + 4*(x < 0))
    return bytes(v)


def encode(rows, half):
    """Return exactly the left bytes, including each local alignment gap."""
    data = bytearray()
    n = 16 if half else 32
    for start in range(0, 32, n):
        for v in rows:
            part = v[start:start+n]
            lists = []
            for bank in range(0, n, 16):
                for shift in (0, 4):
                    lists.append(bytes((i << 4) | (x >> shift & 15)
                                       for i, x in enumerate(part[bank:bank+16])
                                       if x >> shift & 15))
            h = sum(map(len, lists))
            if h + 1 + n//16 > n or any(len(z) > 15 for z in lists):
                data.extend(part)
                continue
            data.append(255)
            for j in range(0, len(lists), 2):
                data.append((15-len(lists[j])) | ((15-len(lists[j+1])) << 4))
            for z in lists:
                data.extend(z)
            data.extend(bytes(-len(data) % 4))
    return bytes(data)


def table(b):
    """Unpacked signed lanes, one logical entry per 8 bytes on ARM."""
    values = []
    for g in range(0, len(b), 4):
        for subset in range(16):
            lanes = [sum(b[g+j][k] for j in range(4) if subset >> j & 1)
                     for k in range(4)]
            assert all(-512 <= x <= 508 for x in lanes)
            values.append(lanes)
    return values


def unpack_row(data, offset, n):
    """Return the accesses in sign-list order, or paired dense order."""
    if data[offset] != 255:
        reads = []
        for j, x in enumerate(data[offset:offset+n]):
            reads.append((1, 16*j + (x & 15)))
            reads.append((-1, 16*j + (x >> 4)))
        return reads, offset+n, False
    reads = []
    k = offset + 1 + n//16
    for bank, tag in enumerate(data[offset+1:k]):
        for sign, length in ((1, 15-(tag & 15)), (-1, 15-(tag >> 4))):
            last = -1
            for _ in range(length):
                entry = data[k]
                assert entry >> 4 > last and entry & 15
                last = entry >> 4
                reads.append((sign, 256*bank+entry))
                k += 1
    nxt = (k+3) & ~3
    assert not any(data[k:nxt]) and nxt-offset <= n
    return reads, nxt, True


def audit(c, data, half):
    """Check recovered coefficients, signed products, in-place output and prices."""
    n = 16 if half else 32
    dst = [None] * (4*c.m)
    lengths = [0]*c.m
    at = terms = sparse = 0
    scan = 19 if half else 7
    for sweep in range(1+half):
        base = 64*sweep
        w = table(c.b[base:base+4*n])
        for i, row in enumerate(c.rows):
            reads, end, short = unpack_row(data, at, n)
            h = len(reads)
            assert 4 <= end-at <= n and end%4 == 0
            lengths[i] += end-at
            at = end
            terms += h
            sparse += short
            if half:
                scan += (19+3*sweep+5*h) if short else (151+9*sweep)
            else:
                scan += (32+5*h) if short else 301

            # The first sweep writes four signed halves into two output words.
            # Read both before overwriting the current destination row.
            v = [0]*4
            if sweep:
                slot = 2*c.m+2*i
                for j in (0, 1):
                    word = dst[slot+j]
                    v[j], v[j+2] = word
            recovered = [0]*(4*n)
            for sign, code in reads:
                first = 4*(code//16)
                part = code & 15
                while part:
                    bit = part & -part
                    j = first + bit.bit_length()-1
                    assert recovered[j] == 0
                    recovered[j] = sign
                    part ^= bit
                x = w[code]
                for k in range(4):
                    v[k] += sign*x[k]
                    assert -16384 <= v[k] <= 16384
            assert tuple(recovered) == tuple(row[base:base+4*n])
            if half and not sweep:
                slot = 2*c.m+2*i
                dst[slot], dst[slot+1] = (v[0], v[2]), (v[1], v[3])
            else:
                assert tuple(v) == tuple(c.expected[i])
                dst[4*i:4*i+4] = v
    assert tuple(dst) == tuple(x for r in c.expected for x in r)
    assert at == sum(lengths) == len(data) and max(lengths) <= 32
    right = 1348 if half else 1342
    price = dict(left=at, table=2048 if half else 4096, terms=terms,
                 scan=scan, right=right, total=scan+right, passes=1+half)
    return price, sparse


def evaluate(c):
    rows = [masks(row) for row in c.rows]
    for half in (True, False):
        data = encode(rows, half)
        price, sparse = audit(c, data, half)
        yield "skip2" if half else "skip4", price, sparse, data


def compare(c):
    return {name: price for name, price, _, _ in evaluate(c)}


def small():
    b = tuple((-128, 127, (13*j+5)%256-128, (j*17-1)%256-128) for j in range(128))
    rows = []
    for q in ((), (15,), (16,), (14, 0, 0, 15), (15, 0, 0, 15),
              (8, 6, 9, 6), (8, 7, 7, 7), (0, 16), (13, 0, 2, 14),
              (16, 16, 16, 16)):
        row = [0]*128
        for lane, count in enumerate(q):
            for j in range(count):
                row[64*(lane//2)+4*j+lane%2] = 1-2*(lane%2)
        rows.append(tuple(row))
    rows.extend([(1,)*128, (-1,)*128])
    for i in range(81):
        rows.append(tuple(((i+11*g)%81//(3**k))%3-1 for g in range(32) for k in range(4)))
    expected = tuple(tuple(sum(x*y[k] for x, y in zip(r, b)) for k in range(4)) for r in rows)
    for m in (1, 2, len(rows)):
        compare(Case("edge", "manual", m, rows[:m], b, expected[:m]))
    r = [0]*128
    r[0], r[1], r[3], r[63], r[64], r[127] = 1, -1, 1, -1, 1, -1
    check = [masks(r), bytes(32)]
    assert encode(check, False).hex() == "ffdeee0902f801f8ffffff00"
    assert encode(check, True).hex() == "ffde0902f8000000ffff0000ffee01f8ffff0000"


def check_assembly():
    """Assemble for ARMv6, validate the A32 dispatch and every unrolled slot."""
    import os
    import subprocess
    here = ROOT / "internal/indexpanel"
    env = dict(os.environ, GOOS="linux", GOARCH="arm", GOARM="6")
    goroot = subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()
    listing = subprocess.check_output(
        ["go", "tool", "asm", "-S", "-I", here, "-I", Path(goroot)/"pkg/include",
         "-o", os.devnull, here/"trit_skip_arm.s"], text=True, env=env)
    code = {}
    for line in listing.splitlines():
        parts = line.split()
        if not parts:
            continue
        if " STEXT " in line:
            name = parts[0].split(".")[-1]
            blob = code[name] = bytearray()
        elif parts[0].startswith("0x") and len(parts[1]) == 2:
            assert len(blob) == int(parts[0], 16)
            for x in parts[1:17]:
                if len(x) != 2:
                    break
                blob.append(int(x, 16))
    specifications = (
        # name, byte length, loop entry, dense end, release, jump starts,
        # fixed, dense, sparse excluding the 5 instructions per token.
        ("tritSkipScanARM", 2536, 24, 1228, 1232, (1248, 1564, 1884, 2200), 7, 301, 32),
        ("tritSkipFirstARM", 1308, 28, 632, 648, (660, 976), 11, 151, 19),
        ("tritSkipLastARM", 1328, 28, 668, 672, (680, 996), 8, 160, 22),
    )
    for name, size, entry, end, sparse, jumps, fixed, dense, short in specifications:
        blob = code[name]
        assert len(blob) == size
        w = [x for x, in iter_unpack("<I", blob)]

        def branch(pc, top):
            x = w[pc//4]
            assert x >> 24 == top
            return pc+8 + 4*((x & 0x7fffff) - (x & 0x800000))

        assert branch(entry+8, 0x0a) == sparse
        assert branch(end-4, 0x1a) == entry
        emit = branch(size-4, 0xea)
        assert (entry+sparse-end)//4 == fixed
        assert (end-entry)//4 == dense
        assert 3+(size-sparse+end-emit)//4-76*len(jumps) == short
        for k, pc in enumerate(jumps):
            j = pc//4
            shift = 5+4*k
            assert w[j:j+4] == [0xe00b5024 | (shift << 7), 0xe0855105, 0xe08ff0a5, 0xe1a00000]
            op = (0xe6188f76, 0xe6199f77) if k%2 else (0xe6188f16, 0xe6199f17)
            slot = [0xe4d1c001, 0xe1a0c18c, 0xe18260dc, *op]
            assert w[j+4:j+79] == slot*15
            for skip in range(16):
                offset = ((skip << 3)*5) >> 1
                assert (pc+16+offset)//4 == j+4+skip*5
        print(name, size, "B", "fixed", fixed, "dense", dense, "sparse", short, "+5h")


def report(verbose):
    all_panels = []
    digest = {"skip2": sha256(), "skip4": sha256()}
    for c in saved():
        widths = [sum(x != 0 for x in r) for r in c.rows]
        t = sum(widths)
        for name, price, sparse, data in evaluate(c):
            digest[name].update(c.name.encode() + b"\0" + sha256(data).digest())
            old = (1373+306*c.m if name == "skip2" else 1349+298*c.m)
            raw = 4+17*c.m+4*t
            # Require even a single row to fit the bound for the strict rule.
            alternatives = [old]
            if max(widths) <= 30:
                alternatives.append(raw)
            baseline = min(alternatives)
            chosen = min(baseline, price["total"])
            # A weaker panel-only budget admits some longer raw rows.
            average = min(old, raw) if t <= 30*c.m else old
            loose = min(average, price["total"])
            all_panels.append((c.band, name, c.m, price["left"], sparse, old, price["total"],
                               raw, baseline, chosen, average, loose))
            if verbose:
                print(c.name, name, c.m, price["left"], sparse, old, price["total"], raw)
    for name in digest:
        print(name, "sha256", digest[name].hexdigest())
    print("band method rows left sparse_records masks skip raw_unbounded old_strict new_strict old_average new_average")
    for band in ("difference", "control", "all"):
        for name in ("skip2", "skip4"):
            group = [r[2:] for r in all_panels if r[1] == name and
                     (band == "all" or (r[0] == "difference") == (band == "difference"))]
            print(band, name, *(sum(z) for z in zip(*group)))


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--asm", action="store_true", help="also inspect assembled A32 words")
    cli.add_argument("--verbose", action="store_true", help="print per-panel costs")
    args = cli.parse_args()
    if args.asm:
        check_assembly()
    small()
    report(args.verbose)
