"""Audit the two six-projection readers with no right staging or timing."""
import os
import re
import subprocess
from collections import Counter
from pathlib import Path
from struct import iter_unpack

from trit_carry_one import ints, lanes, signed
from trit_wide_six import fixture as wide_fixture


def price(m, k, n, rows):
    """Measure the main assembly call. Storage includes a non-overlapped tail."""
    if m < 1 or k % 128 or not 128 <= k <= 65408 or n not in (1, 2) or rows not in (10, 30):
        raise ValueError("shape")
    g, rem = divmod(m, 10)
    u = g//3 if rows == 30 else 0
    v, t = g-3*u, k//32
    fixed = 14 if g else 0
    if n == 1:
        total = fixed+u*(60+138*t)+v*(25+48*t)
    else:
        total = fixed+u*(62+143*t)+v*(23+53*t)
    return dict(total=total, fixed=fixed, left=2*g*k+rem*k//4, table=0,
                a_read=2*g*k, b_read=(u+v)*n*k, write=40*g*n, passes=u+v,
                mac=24*g*t, vmul=20*g*t, vmls_int=8*u+3*v if n == 1 else 5*g,
                main30=u, main10=v, recoveries=2*u+v if n == 1 else g)


def assemble():
    env = dict(os.environ, GOARCH="arm64")
    inc = subprocess.check_output(["go", "env", "GOROOT"], text=True, env=env).strip()+"/pkg/include"
    src = Path(__file__).resolve().parents[1]/"internal/tritcarry/stream_six_arm64.s"
    text = subprocess.check_output(["go", "tool", "asm", "-I", inc, "-S", "-o", os.devnull,
                                    str(src)], text=True, env=env)
    files = {}
    for line in text.splitlines():
        if " STEXT " in line:
            name = line.split()[0].split(".")[-1]
            files[name] = bytearray()
        if line_bytes := re.match(r"\s+0x(\w+) ((?:[0-9a-f]{2} ){1,16}) ", line):
            assert len(files[name]) == int(line_bytes[1], 16)
            files[name].extend(bytes.fromhex(line_bytes[2]))
    return {name: [w for w, in iter_unpack("<I", raw)] for name, raw in files.items()}


def run(code, m, k, n, rows):
    """Trace actual code bytes on the same raw B for both sharing heights."""
    z, packed_b, expected = wide_fixture(m, k, n)
    b = bytes(packed_b[(j//8)*8*n+h*8+j%8] for j in range(k) for h in range(n))
    dst = bytearray()
    reg = [0]*32
    g = m//10
    reg[3], reg[4] = divmod(g, 3) if rows == 30 else (0, g)
    reg[5] = k
    vec = [bytes([77])*16 for _ in range(32)]
    pc = flags = 0
    seen, used = set(), set()
    c = Counter()
    while True:
        assert 0 <= pc < len(code) and c["total"] < 100000
        seen.add(pc)
        w = code[pc]
        d, x, y = w & 31, (w >> 5) & 31, (w >> 16) & 31
        op = w & 0xffe0fc00
        to = pc+1
        c["total"] += 1
        if w == 0xd65f03c0:
            break
        if w >> 24 == 0xf9:
            assert x == 31 and d < 6
        elif w >> 24 == 0xb4:
            if not reg[d]:
                to = pc+signed(w >> 5, 19)
        elif w >> 24 == 0xf1:
            flags = reg[x]-((w >> 10) & 4095)
            reg[d] = flags
        elif w >> 24 == 0x54:
            assert w & 15 == 1
            if flags:
                to = pc+signed(w >> 5, 19)
        elif w >> 24 == 0x8b:
            reg[d] = reg[x]+(reg[y] << ((w >> 10) & 63))
        elif op == 0xaa000000 and x == 31:
            reg[d] = reg[y]
            if d == 6:
                c["passes"] += 1
        elif w & 0xfff8fc00 == 0x4f00e400:
            vec[d] = bytes([32*(y & 7)+x])*16
        elif w == 0x4f00047a:
            vec[d] = lanes([3]*4)
        elif op in (0x4de0ec00, 0x4cc08000):  # LD4R or LD2
            j = reg[x]
            assert x == 6 and 0 <= j <= len(b)-32
            if op == 0x4de0ec00:
                for i in range(4):
                    vec[d+i] = b[j+i*8:j+i*8+8]*2
            else:
                vec[d] = b[j:j+32:2]
                vec[d+1] = b[j+1:j+32:2]
            reg[x] += 32
            c["b_read"] += 32
        elif op in (0x4ec03800, 0x4ec07800):
            j = 0 if op == 0x4ec03800 else 8
            vec[d] = vec[x][j:j+8]+vec[y][j:j+8]
        elif op == 0x4cc02000:
            j = reg[x]
            assert x in (1, 8, 9) and j%64 == 0 and 0 <= j <= len(z)-64 and j not in used
            used.add(j)
            for i in range(4):
                vec[d+i] = z[j+i*16:j+i*16+16]
            reg[x] += 64
            c["a_read"] += 64
        elif op == 0x4e209c00:
            vec[d] = bytes((u*v) & 255 for u, v in zip(vec[x], vec[y]))
            c["vmul"] += 1
        elif op in (0x4e809400, 0x4e80a400):
            acc = list(ints(vec[d]))
            for i in range(4):
                if op == 0x4e809400:
                    j = h = i*4
                    size = 4
                else:
                    j, h, size = (i//2)*8, (i%2)*8, 8
                acc[i] += sum(signed(vec[x][j+r])*signed(vec[y][h+r]) for r in range(size))
            vec[d] = lanes(acc)
            c["mac"] += 1
        elif op == 0x4ea0bc00:
            v = ints(vec[x])+ints(vec[y])
            vec[d] = lanes(v[i]+v[i+1] for i in (0, 2, 4, 6))
        elif op == 0x6e004000:
            vec[d] = vec[x][8:]+vec[y][:8]
        elif op == 0x6ea09400:
            vec[d] = lanes(a-u*v for a, u, v in zip(ints(vec[d]), ints(vec[x]), ints(vec[y])))
            c["vmls_int"] += 1
        elif op == 0x4f200400:
            assert y == 24 and all(a%256 == 0 for a in ints(vec[x])[:2 if d == 23 else 4])
            vec[d] = lanes(a >> 8 for a in ints(vec[x]))
        elif w in (0x0dbfa401, 0x4dbfa401, 0x0d9f8405, 0x4d9f8405):  # ST4/ST1 D lane
            j = 8*((w >> 30) & 1)
            for r in range(4 if d == 1 else 1):
                dst.extend(vec[d+r][j:j+8])
        elif op in (0x4c802800, 0x4c80a800, 0x4c807800):
            for r in range({0x4c802800:4, 0x4c80a800:2, 0x4c807800:1}[op]):
                dst.extend(vec[d+r])
        elif w == 0xfc008417:
            dst.extend(vec[23][:8])
        else:
            raise AssertionError((pc, hex(w)))
        pc = to
    c["write"] = len(dst)
    assert dst == expected and len(used)*64 == len(z) and reg[6] == len(b)
    p = price(m, k, n, rows)
    assert c == Counter({key: p[key] for key in ("total", "passes", "mac", "vmul", "vmls_int",
                                                 "a_read", "b_read", "write")}), (c, p)
    return seen


def check():
    asm = assemble()
    assert set(asm) == {"sixStreamDot", "sixStreamMM"}
    for n, name in enumerate(("sixStreamDot", "sixStreamMM"), 1):
        code = asm[name]
        seen = set()
        for m, k in ((10, 128), (30, 256), (50, 384), (70, 128), (80, 256)):
            for rows in (10, 30):
                seen |= run(code, m, k, n, rows)
        assert seen == {i for i, word in enumerate(code) if word}
        print(name, len(seen), "instruction positions")
    print("m k n rows10 rows30 right10_B right30_B")
    for m, k in ((20, 128), (30, 128), (80, 128), (120, 1024), (180, 128)):
        for n in (1, 2):
            a, b = (price(m, k, n, rows) for rows in (10, 30))
            assert a["mac"] == b["mac"] and a["vmul"] == b["vmul"]
            print(m, k, n, a["total"], b["total"], a["b_read"], b["b_read"])


if __name__ == "__main__":
    check()
