"""Trace the six-product I8MM readers on already packed right panels."""
import os
import re
import subprocess
from collections import Counter
from pathlib import Path
from struct import iter_unpack, pack

from trit_carry_one import encode, ints, lanes, signed

ROOT = Path(__file__).resolve().parents[1]
# entry, per ten-row block, per 32 inner positions per block
COUNTS = {4: (12, 41, 73), 6: (11, 58, 99), 8: (8, 74, 126)}


def price(m, k, n):
    """Full left storage. Kernel counts exclude the tail and common pack."""
    if m < 1 or k % 128 or not 128 <= k <= 65408 or n not in COUNTS:
        raise ValueError("shape")
    g, t = m//10, k//32
    start, block, step = COUNTS[n]
    total = start+g*(block+t*step) if g else 0
    return dict(total=total, left=2*k*g+(m % 10)*(k//4), table=n*k if g else 0,
                a_read=2*k*g, b_read=n*k*g, write=40*n*g, mac=12*n*t*g,
                vmul=20*t*g, a_load=(4 if n == 8 else 1)*t*g,
                b_load=(2 if n == 4 else 4)*t*g, vmls=5*n//2*g)


def assemble():
    inc = subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()+"/pkg/include"
    src = ROOT/"internal"/"tritcarry"/"wide_six_arm64.s"
    listing = subprocess.check_output(["go", "tool", "asm", "-S", "-I", inc, "-o",
                                       os.devnull, str(src)], text=True,
                                      env=dict(os.environ, GOARCH="arm64"))
    out = {}
    for line in listing.splitlines():
        if " STEXT " in line:
            name = line.split()[0].split(".")[-1]
            out[name] = bytearray()
        if hit := re.match(r"\s+0x(\w+) ((?:[0-9a-f]{2} ){1,16}) ", line):
            assert int(hit[1], 16) == len(out[name])
            out[name].extend(bytes.fromhex(hit[2]))
    return {key: [x for x, in iter_unpack("<I", v)] for key, v in out.items()}


def fixture(m, k, n):
    """Populate all 243 codewords, with both signs and K-dependent RHS."""
    b = [[signed((31*t+17*j+43*t*j+57*(t//8))-128) for j in range(n)]
         for t in range(k)]
    w = bytes(b[t+r][j] & 255 for t in range(0, k, 8)
              for j in range(n) for r in range(8))
    z = bytearray()
    y = [0]*(m*n)
    for i in range(0, m, 10):
        for start in range(0, k, 8):
            for r in range(2):
                for t in range(start, start+8):
                    u = (29*i+2*t+r) % 243
                    z.append(encode(u-121) & 255)
                    for j in range(4, -1, -1):
                        x = u % 3-1
                        u //= 3
                        for col, right in enumerate(b[t]):
                            y[(i+2*j+r)*n+col] += x*right
    return z, w, pack(f"<{m*n}i", *y)


def run(code, m, k, n):
    """Decode only the opcodes emitted by the three leaf functions."""
    z, w, want = fixture(m, k, n)
    dst = bytearray()
    gpr = [0]*32
    gpr[3:5] = [m, k]
    vec = [bytes([0xb3])*16 for _ in range(32)]
    pc = flags = 0
    c = Counter()
    seen = set()
    while True:
        assert 0 <= pc < len(code) and c["total"] < 100000
        seen.add(pc)
        ins = code[pc]
        d, x, r = ins & 31, (ins >> 5) & 31, (ins >> 16) & 31
        op = ins & 0xffe0fc00
        nxt = pc+1
        c["total"] += 1
        if ins == 0xd65f03c0:
            break
        if ins >> 24 == 0xf9:
            assert d < 5 and x == 31
        elif ins >> 24 == 0xf1:
            flags = gpr[x]-((ins >> 10) & 4095)
            gpr[d] = flags
        elif ins >> 24 == 0x54:
            assert ins & 15 == 1
            if flags:
                nxt = pc+signed(ins >> 5, 19)
        elif op == 0xaa000000 and x == 31:
            gpr[d] = gpr[r]
        elif ins & 0xfff8fc00 == 0x4f00e400:   # MOVI .16B
            vec[d] = bytes([32*(r & 7)+x])*16
        elif ins & 0xfff8fc00 == 0x4f000400:   # MOVI .4S
            vec[d] = lanes([32*(r & 7)+x]*4)
        elif op in (0x4cc02000, 0x4cc06000, 0x3cc00400):
            size = {0x4cc02000:64, 0x4cc06000:48, 0x3cc00400:16}[op]
            assert x in (1, 5)
            data, side = (z, "a") if x == 1 else (w, "b")
            pos = gpr[x]
            assert 0 <= pos <= len(data)-size
            for j in range(size//16):
                vec[d+j] = data[pos+16*j:pos+16*(j+1)]
            gpr[x] += size
            c[side+"_read"] += size
            c[side+"_load"] += 1
        elif op == 0x4e209c00:                # MUL .16B
            vec[d] = bytes((u*v) & 255 for u, v in zip(vec[x], vec[r]))
            c["vmul"] += 1
        elif op == 0x4e80a400:                # SMMLA .4S
            sums = list(ints(vec[d]))
            for i in range(4):
                sums[i] += sum(signed(vec[x][8*(i//2)+t])*signed(vec[r][8*(i%2)+t])
                               for t in range(8))
            vec[d] = lanes(sums)
            c["mac"] += 1
        elif op == 0x6ea09400:
            vec[d] = lanes(u-v*f for u, v, f in zip(ints(vec[d]), ints(vec[x]), ints(vec[r])))
            c["vmls"] += 1
        elif op == 0x4f200400:
            assert r == 24 and all(t % 256 == 0 for t in ints(vec[x]))
            vec[d] = lanes(t >> 8 for t in ints(vec[x]))
        elif op in (0x4c808c00, 0x4c804c00, 0x4c800c00):
            count = {0x4c808c00:2, 0x4c804c00:3, 0x4c800c00:4}[op]
            assert count == n//2 and x == 0 and gpr[x] == len(dst)
            for half in (0, 8):
                for j in range(count):
                    dst.extend(vec[d+j][half:half+8])
            c["write"] += 16*count
            gpr[x] += 16*count
        else:
            raise AssertionError((pc, hex(ins)))
        pc = nxt
    assert dst == want and gpr[1] == len(z) and gpr[5] == len(w)
    p = price(m, k, n)
    assert c == Counter({key: v for key, v in p.items() if key not in ("left", "table")}), (
        m, k, n, c, p)
    return seen


def check():
    obj = assemble()
    assert set(obj) == {"six4", "six6", "six8"}
    for n in COUNTS:
        code = obj["six"+str(n)]
        seen = set()
        for m, k in ((10, 128), (30, 256), (20, 384), (10, 1024)):
            seen |= run(code, m, k, n)
        assert seen == {i for i, w in enumerate(code) if w}
        print("six"+str(n), len(seen), "positions")
    # Deliberately make 3*U overflow, including the sign -128 limit.
    k = 65408
    for x in range(-121, 122):
        for b in (-128, 127):
            u = [signed(encode(x)*3**j)*b*k for j in range(6)]
            for j in range(5):
                numerator = signed(u[j+1]-signed(3*u[j], 32), 32)
                assert numerator == 256*k*b*(((x+121)//(3**(4-j))) % 3-1)
    print("m k six4 six6 six8 (ten-row blocks only)")
    for m, k in ((10, 128), (20, 128), (509, 128), (4096, 128), (10, 1024)):
        print(m, k, *(price(m, k, n)["total"] for n in COUNTS))


if __name__ == "__main__":
    check()
