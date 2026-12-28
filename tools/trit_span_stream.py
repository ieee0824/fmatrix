"""A64 two-bit ternary streams. Instruction positions and matrix bytes only."""
from argparse import ArgumentParser
from collections import Counter
from itertools import product
import os
from pathlib import Path
import re
from struct import iter_unpack
from subprocess import check_output

from armprobe.report import require
from trit_span_wide import fixture, lanes, signed, words

ROOT = Path(__file__).resolve().parents[1]
HEIGHTS = 48, 32, 16, 8, 2, 1
FIXED = {1: (69, 46, 26, 14, 9, 4), 2: (57, 38, 22, 12, 8, 4)}
DEPTH = {1: (183, 123, 63, 35, 15, 15), 2: (188, 128, 68, 40, 20, 20)}


def count_blocks(m, rows):
    counts = []
    for size in HEIGHTS:
        blocks = m//size if size <= rows else 0
        m -= blocks*size
        counts.append(blocks)
    return tuple(counts)


def price(m, k, n, rows):
    """Count an entire MulStream assembly call, including both row tails."""
    if m < 1 or k < 128 or k > 65408 or k % 128 or n not in (1, 2) or rows not in (16, 48):
        raise ValueError("shape")
    counts = count_blocks(m, rows)
    u = k//32
    total = 15 + 3*(rows == 48) + sum(
        b*(c+u*d) for b, c, d in zip(counts, FIXED[n], DEPTH[n]))
    q, r, a, e, p, s = counts
    passes = sum(counts)
    return dict(total=total, scan=total, right=0, left=m*k//4, table=0, passes=passes,
                a_read=m*k//4, b_read=n*k*passes, write=4*m*n, mac=((m+1)//2)*(k//8),
                vmls=3*(m//8), vshift=12*(m//8)*u+7*(p+s)*u,
                a_load=(4*(3*q+2*r+a+e)+p+s)*u, b_load=passes*n*u,
                zip=4*(n-1)*passes*u, peak=max(h for h, c in zip(HEIGHTS, counts) if c)*k//4+n*k)


def assembly():
    src = ROOT/"internal/tritspan"
    inc = Path(check_output(["go", "env", "GOROOT"], text=True).strip())/"pkg/include"
    listing = check_output(["go", "tool", "asm", "-p", "fmatrix/internal/tritspan",
                            "-I", str(inc), "-I", str(src), "-S", "-o", os.devnull,
                            str(src/"stream_arm64.s")], text=True, env=dict(os.environ, GOARCH="arm64"))
    result = {}
    for line in listing.splitlines():
        match = re.match(r"\S+[.](\w+) STEXT ", line)
        if match:
            name = match[1]
            require(name not in result, "duplicate symbol")
            result[name] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})", line)
        if raw:
            require(len(result[name]) == int(raw[1], 16), "listing gap")
            result[name].extend(bytes.fromhex(raw[2]))
    require(set(result) == {"spanStream1", "spanStream2"}, "symbols")
    return {k: [x for x, in iter_unpack("<I", raw)] for k, raw in result.items()}


def trace(code, m, k, n, rows):
    """Run the emitted instructions on wrapped int32 products from untransposed B."""
    left, _, want = fixture(m, k, n)
    b = bytes((115*i+29*(i%13)-128) & 255 for i in range(k*n))
    out = bytearray()
    expected = price(m, k, n, rows)
    stats, seen = Counter(), set()
    g = [0]*32
    args = (0, 0, 0, m, k, rows)
    v = [bytes([0xaa])*16 for _ in range(32)]
    flag = pc = 0
    while True:
        require(0 <= pc < len(code) and stats["total"] < expected["total"]+100, "control flow")
        seen.add(pc)
        ins = code[pc]
        op = ins & 0xffe0fc00
        d, x, r = ins & 31, (ins >> 5) & 31, (ins >> 16) & 31
        top = ins >> 24
        step = pc+1
        stats["total"] += 1
        if ins == 0xd65f03c0:
            break
        if top == 0xf9:
            slot = (ins >> 10 & 4095)-1
            require(x == 31 and d == (0, 1, 2, 3, 4, 8)[slot], "arguments")
            g[d] = args[slot]
        elif ins == 0xb27e03e7:
            g[d] = 4
        elif ins == 0x4e040cf8:
            v[d] = lanes([g[7]]*4)
        elif top == 0xf1:
            flag = g[x]-(ins >> 10 & 4095)
            if d != 31:
                g[d] = flag
        elif top == 0x54:
            if {1: flag != 0, 2: flag >= 0, 3: flag < 0}[ins & 15]:
                step = pc+signed(ins >> 5, 19)
        elif top == 0x36:
            if not g[d] & (1 << (ins >> 19 & 31)):
                step = pc+signed(ins >> 5, 14)
        elif top == 0xb4:
            if g[d] == 0:
                step = pc+signed(ins >> 5, 19)
        elif ins >> 26 == 5:
            step = pc+signed(ins, 26)
        elif top == 0xd1:
            g[d] = g[x]-(ins >> 10 & 4095)
        elif op == 0x8b000800:
            g[d] = g[x]+(g[r] << 2)
        elif op == 0xaa000000 and x == 31:
            g[d] = g[r]
            if d == 5:
                stats["passes"] += 1
        elif ins == 0xd345fc86:
            g[6] = g[4] >> 5
        elif ins & 0xffffffe0 == 0x4f00e400:
            v[d] = bytes(16)
        elif ins in (0xacc16438, 0xacc16518, 0xacc16538, 0x3cc10438, 0xfc408438):
            size = {0x3cc10438: 16, 0xfc408438: 8}.get(ins, 32)
            start = g[x]
            require(0 <= start <= len(left)-size, "left bounds")
            for j in range(0, size, 16):
                v[d+j//16] = left[start+j:start+min(j+16, size)].ljust(16, b"\0")
            g[x] += size
            stats["a_load"] += 1
            stats["a_read"] += size
        elif ins in (0x0cdf20bc, 0x4cdf80b8, 0x4cdf80ba):
            start = g[x]
            require(0 <= start <= len(b)-32, "right bounds")
            chunk = b[start:start+32]
            if ins == 0x0cdf20bc:
                for j in range(4):
                    v[d+j] = chunk[8*j:8*j+8]+bytes(8)
            else:
                v[d], v[d+1] = chunk[0::2], chunk[1::2]
            g[x] += 32
            stats["b_load"] += 1
            stats["b_read"] += 32
        elif op in (0x4ec03800, 0x4ec07800):
            offset = 8 if op == 0x4ec07800 else 0
            v[d] = v[x][offset:offset+8]+v[r][offset:offset+8]
            stats["zip"] += 1
        elif op == 0x4e801800:
            v[d] = lanes(words(v[x])[::2]+words(v[r])[::2])
        elif op in (0x4f002400, 0x4f000400, 0x4f005400):
            require(8 <= r <= 15, "lane width")
            if op == 0x4f005400:
                v[d] = bytes((a << (r-8)) & 255 for a in v[x])
            else:
                shift = 16-r
                add = 1 << (shift-1) if op == 0x4f002400 else 0
                v[d] = bytes(((signed(a)+add) >> shift) & 255 for a in v[x])
            stats["vshift"] += 1
        elif op == 0x4e80a400:
            sums = list(words(v[d]))
            for lane in range(4):
                sums[lane] += sum(signed(v[x][lane//2*8+j])*signed(v[r][lane%2*8+j])
                                  for j in range(8))
            v[d] = lanes(sums)
            stats["mac"] += 1
        elif op == 0x6ea09400:
            v[d] = lanes(a-b*c for a, b, c in zip(words(v[d]), words(v[x]), words(v[r])))
            stats["vmls"] += 1
        elif ins == 0xac816819:
            out.extend(v[25]+v[26])
        elif ins & 0xffffffe0 == 0x4c9f2000:
            out.extend(b"".join(v[d:d+4]))
        elif ins in (0xfc008400, 0x3c810400, 0xbd000000, 0xfd000000):
            size = {0xfc008400: 8, 0x3c810400: 16, 0xbd000000: 4, 0xfd000000: 8}[ins]
            out.extend(v[0][:size])
        else:
            raise ValueError(f"position {pc}, word {ins:#x}")
        pc = step
    require(out == want and g[1] == len(left) and g[5] == len(b), "answers or final pointers")
    stats["write"] = len(out)
    for field in ("total", "write", "vshift", "vmls", "a_load", "b_load", "zip",
                  "mac", "a_read", "b_read", "passes"):
        require(stats[field] == expected[field],
                f"m={m} k={k} n={n} rows={rows} {field} {stats[field]} vs {expected[field]}")
    return seen


def check_assembly():
    for name, code in assembly().items():
        seen = set()
        n = int(name[-1])
        for m, rows in product((1, 2, 7, 8, 15, 16, 31, 32, 47, 48, 49, 79, 80, 95, 97), (16, 48)):
            seen |= trace(code, m, 128*(1+m%3), n, rows)
        require(seen == {i for i, x in enumerate(code) if x}, "uncovered instruction")
        print(name, len(seen), "static positions covered")


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--asm", action="store_true")
    args = cli.parse_args()
    if args.asm:
        check_assembly()
    fields = "total left passes a_read b_read write mac peak".split()
    print("m k n rows", *fields)
    for (m, k), n, rows in product(((16, 128), (40, 128), (80, 128), (239, 128),
                                    (240, 128), (241, 128), (240, 12288), (240, 65408)),
                                   (1, 2), (16, 48)):
        data = price(m, k, n, rows)
        print(m, k, n, rows, *(data[f] for f in fields))


if __name__ == "__main__":
    main()
