"""Inspect the actual AArch64 instructions for one RHS, without timing."""
import os
import re
import subprocess
from collections import Counter
from itertools import product
from pathlib import Path
from struct import iter_unpack, pack, unpack

from trit_vector_one import price as tail_cost

ROOT = Path(__file__).resolve().parents[1]


def price(m, k=128):
    """Native assembly only. Tail accumulation in Go is counted in bytes."""
    if m < 1 or not 128 <= k <= 65408 or k % 128:
        raise ValueError("shape")
    g, r = divmod(m, 10)
    a, h = divmod(g, 2)
    chunks = k//128
    core = 0
    if g:
        core = (15+203*g if k == 128 else
                15+(49+93*(k//32))*a+(22+48*(k//32))*h)
    passes = int(g > 0) if k == 128 else a+h
    mac = g*6*(k//8)
    right = passes*(k//32)
    left = 2*g*k+r*(k//4)
    total = core
    if r:
        t = tail_cost(r, 1)
        total += chunks*t["total"]
        mac += chunks*t["mac"]
        right += chunks*t["right"]
    return dict(left=left, a_read=left, b_read=k*(passes+bool(r)), table=0,
                write=4*m+8*r*(chunks-1), read=8*r*(chunks-1), right=right,
                mac=mac, vmul=g*5*(k//8), scan=total-right, total=total, core=core,
                extra=4*r if chunks > 1 else 0, go_add=r*(chunks-1))


def signed(x, bits=8):
    return (x+(1 << (bits-1))) % (1 << bits)-(1 << (bits-1))


def encode(x):
    # q = -nearest(256*x/243), with no tie.
    return -((256*x+121)//243)


def check_scalar():
    distinct = set()
    for row in product((-1, 0, 1), repeat=5):
        x = sum(u*3**(4-j) for j, u in enumerate(row))
        q = encode(x)
        assert q == 127-(256*(x+121)+6)//243
        distinct.add(q)
        for b in (-128, 0, 127):
            k = 65408
            sums = [k*b*signed(q*3**j) for j in range(6)]
            for j, v in enumerate(row):
                f = signed(sums[j+1]-signed(3*sums[j], 32), 32)
                assert not f % 256 and f >> 8 == k*b*v
    assert len(distinct) == 243 and min(distinct) == -127 and max(distinct) == 127
    assert signed(65536*128*256, 32) >> 8 == -(65536*128)


def fixture(m, k):
    """Return negative code bytes, raw RHS and the original ternary products."""
    z = bytearray()
    b = bytes((59*j+17*(j//7)+9-128) & 255 for j in range(k))
    y = [0]*m
    for i in range(0, m, 10):
        for base in range(0, k, 8):
            for r in range(2):
                for t in range(base, base+8):
                    x = (71*i+17*t+128*r+t//243) % 243-121
                    z.append(encode(x) & 255)
                    for j in range(5):
                        trit = (x+121)//(3**(4-j)) % 3-1
                        y[i+2*j+r] += trit*signed(b[t])
    return bytes(z), b, pack(f"<{m}i", *y)


def assemble():
    headers = subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()+"/pkg/include"
    src = ROOT/"internal"/"tritcarry"/"dot_arm64.s"
    text = subprocess.check_output(["go", "tool", "asm", "-I", headers, "-o",
                                    os.devnull, "-S", str(src)], text=True,
                                   env=dict(os.environ, GOARCH="arm64"))
    out = {}
    for line in text.splitlines():
        if " STEXT " in line:
            name = line.split()[0].split(".")[-1]
            out[name] = bytearray()
        if hit := re.match(r"\s+0x(\w+) ((?:[0-9a-f]{2} ){1,16}) ", line):
            assert int(hit[1], 16) == len(out[name])
            out[name].extend(bytes.fromhex(hit[2]))
    return {key: [x for x, in iter_unpack("<I", v)] for key, v in out.items()}


def ints(v):
    return unpack("<4i", v)


def lanes(v):
    return pack("<4i", *(signed(x, 32) for x in v))


def check_code(code, m, k):
    """A small interpreter restricted to the instructions in dot_arm64.s."""
    z, b, y = fixture(m, k)
    reg = [0]*32
    reg[3:5] = [m, k]
    vec = [bytes([0x9b])*16 for _ in range(32)]
    count = Counter()
    seen, used = set(), set()
    dst = bytearray()
    pc = flags = 0
    while True:
        assert 0 <= pc < len(code) and count["total"] < 100000
        seen.add(pc)
        w = code[pc]
        d, x, r = w & 31, (w >> 5) & 31, (w >> 16) & 31
        op = w & 0xffe0fc00
        count["total"] += 1
        to = pc+1
        if w == 0xd65f03c0:
            break
        if w >> 26 == 5:
            to = pc+signed(w, 26)
        elif w >> 24 == 0x54:
            if {1:flags != 0, 3:flags < 0}[w & 15]:
                to = pc+signed(w >> 5, 19)
        elif w >> 24 == 0xb4:
            if not reg[d]:
                to = pc+signed(w >> 5, 19)
        elif w >> 24 == 0xf9:
            assert x == 31 and d < 5
        elif w >> 24 in (0xd1, 0xf1):
            value = reg[x]-((w >> 10) & 4095)
            if d != 31:
                reg[d] = value
            if w >> 24 == 0xf1:
                flags = value
        elif w == 0xb24007e8:  # MOVD $3, R8
            reg[8] = 3
        elif op == 0x8b000400:  # ADD R4<<1, Rx, Rd
            reg[d] = reg[x]+2*reg[r]
        elif op == 0xaa000000 and x == 31:
            reg[d] = reg[r]
        elif w & 0xfff8fc00 == 0x4f00e400:
            vec[d] = bytes([32*(r & 7)+x])*16
        elif op == 0x4e000c00:
            vec[d] = lanes([reg[x]]*4)
        elif op == 0x4de0ec00:  # VLD4R.D2
            pos = reg[x]
            assert 0 <= pos <= len(b)-32
            for j in range(4):
                vec[d+j] = b[pos+8*j:pos+8*(j+1)]*2
            reg[x] += 32
            count["right"] += 1
            count["b_read"] += 32
        elif op == 0x4cc02000:  # VLD1.B16, four regs
            pos = reg[x]
            assert pos % 64 == 0 and 0 <= pos <= len(z)-64 and pos not in used
            used.add(pos)
            for j in range(4):
                vec[d+j] = z[pos+16*j:pos+16*(j+1)]
            reg[x] += 64
            count["a_read"] += 64
        elif op == 0x4e209c00:
            vec[d] = bytes((a*c) & 255 for a, c in zip(vec[x], vec[r]))
            count["vmul"] += 1
        elif op == 0x4e809400:
            acc = list(ints(vec[d]))
            for j, (a, c) in enumerate(zip(vec[x], vec[r])):
                acc[j//4] += signed(a)*signed(c)
            vec[d] = lanes(acc)
            count["mac"] += 1
        elif op == 0x4ea0bc00:
            z32 = ints(vec[x])+ints(vec[r])
            vec[d] = lanes(z32[j]+z32[j+1] for j in (0, 2, 4, 6))
        elif op == 0x6e004000:
            vec[d] = vec[x][8:]+vec[r][:8]
        elif op == 0x6ea09400:
            vec[d] = lanes(a-c*f for a, c, f in zip(ints(vec[d]), ints(vec[x]), ints(vec[r])))
        elif op == 0x4f200400:
            assert r == 24
            assert all(t % 256 == 0 for t in ints(vec[x])[:2 if d == 14 else 4])
            vec[d] = lanes(t >> 8 for t in ints(vec[x]))
        elif w in (0x4c9fa80c, 0xfc00840e):
            assert len(dst) == reg[x] and x == 0
            part = vec[d]+vec[d+1] if w == 0x4c9fa80c else vec[d][:8]
            dst.extend(part)
            reg[x] += len(part)
            count["write"] += len(part)
        else:
            raise AssertionError((pc, hex(w)))
        pc = to
    assert dst == y and 64*len(used) == len(z)
    p = price(m, k)
    keys = ("total", "right", "mac", "vmul", "a_read", "b_read", "write")
    assert count == Counter({key: p[key] for key in keys}), (m, k, count, p)
    return seen


def check():
    from trit_duo import price as duo

    check_scalar()
    asm = assemble()
    for name, widths in (("dot128", (128,)), ("dotLong", (256, 384, 1024))):
        seen = set()
        for k in widths:
            for m in (10, 20, 30, 50, 60, 70):
                seen |= check_code(asm[name], m, k)
        assert seen == {i for i, w in enumerate(asm[name]) if w}
        print(name, len(seen), "instruction positions")
    for m in range(1, 4097):
        a, b = price(m), duo(m, n=1, balanced=True)
        assert (a["total"] < b["total"]) == (m in (10, 11))
        assert (a["total"] == b["total"]) == (m < 8)
        assert b["left"]-a["left"] == 64*(m//10)
    assert price(4096)["total"]-duo(4096, balanced=True)["total"] == 17918
    print("m k left b_read total go_add")
    for k in (128, 1024):
        for m in (9, 10, 11, 19, 20, 21, 30, 509, 4096):
            p = price(m, k)
            print(m, k, p["left"], p["b_read"], p["total"], p["go_add"])


if __name__ == "__main__":
    check()
