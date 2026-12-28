"""R21. Independent one-column streams, scalar answers and A32 word audit.

With no ELF argument the Go assembler is used. No guest execution or timing.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from hashlib import sha256
from itertools import product
import os
from pathlib import Path
import re
from struct import pack, iter_unpack
from subprocess import check_output

from armprobe.report import require
from four512_words import target


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT/"internal/tritone/one_arm.s"
SYMBOLS = ("buildTritsARM", "scanTritsARM", "buildSignsARM", "scanSignsARM")
WIDTHS = (6,6,5,5,5,5)
ZERO = (0,)*128
# Each positive form is immediately followed by its arithmetic negative.
BASE = ((1,0), (0,1), (1,1), (1,-1))
PAIRS = [(0,0,0), *((x,y,0) for x,y in BASE), (0,0,1)]
for x,y in BASE:
    PAIRS.extend(((x,y,1),(-x,-y,1)))
CODES = tuple(tuple(s*x for x in form) for form in PAIRS for s in (1,-1))
INDEX = {v:CODES.index(v) for v in product((-1,0,1),repeat=3)}


def price(m, signs):
    right = 950 if signs else 870
    scan = 3+83*m if signs else 6+166*m
    return dict(left=(24 if signs else 32)*m, table=2048, right=right, scan=scan,
                total=right+scan, terms=(24 if signs else 48)*m, passes=1,
                read=0, write=4*m, right_read=128, table_write=2048,
                table_read=(48 if signs else 96)*m)


def encode(rows, signs):
    data = bytearray()
    for row in rows:
        require(len(row) == 128 and set(row) <= ({-1,1} if signs else {-1,0,1}), "trits")
        if signs:
            pos = 0
            for _ in range(4):
                slot = 0
                for width in WIDTHS:
                    key = sum(1 << j for j in range(width) if row[pos+j] == 1)
                    data.append((2*(slot+key))%256)
                    slot += 1 << width
                    pos += width
        else:
            for j in range(0,128,8):
                a = INDEX[tuple(row[j:j+3])]
                b = INDEX[tuple(row[j+3:j+6])]
                c = INDEX[tuple(row[j+6:j+8])+(0,)]
                data.extend(pack("<H", (28-a) | b<<5 | ((26+c if c else 0)<<10)))
    return bytes(data)


def keys(data, signs):
    """Return absolute halfword addresses. All reads are naturally aligned."""
    stride = 24 if signs else 32
    require(len(data)%stride == 0, "stream size")
    for i in range(0,len(data),stride):
        row = []
        if signs:
            for j,x in enumerate(data[i:i+stride]):
                require(not x&1, "odd table offset")
                row.append(256*(j//6)+128*(j%6>=2)+x//2)
        else:
            for g,(n,) in enumerate(iter_unpack("<H",data[i:i+stride])):
                base = 64*g+28
                row.extend((base-(n&31),base+((n>>5)&31),base+(n>>10)))
        require(min(row) >= 0 and max(row) < 1024, "halfword bounds")
        yield row


def forms(signs):
    """Every table halfword as a vector of 128 integer coefficients."""
    if signs:
        pos = 0
        for width in WIDTHS*4:
            for t in range(1<<width):
                yield (0,)*pos + tuple(t>>j&1 for j in range(width)) + (0,)*(128-pos-width)
            pos += width
    else:
        for j in range(0,128,8):
            for offset, patterns in ((j,CODES),(j+3,CODES),(j+6,CODES[2:10])):
                for code in patterns:
                    yield (0,)*offset + code[:min(3,8-(offset-j))] + (0,)*(128-min(j+8,offset+3))


TABLES = {s:tuple(forms(s)) for s in (False,True)}
SPARSE = {s:[[(j,x) for j,x in enumerate(r) if x] for r in t] for s,t in TABLES.items()}


def verify_coefficients(rows, slots, signs):
    for row, addresses in zip(rows,slots,strict=True):
        restored = [-1 if signs else 0]*128
        for index in addresses:
            for j,x in SPARSE[signs][index]:
                restored[j] += (2 if signs else 1)*x
        require(tuple(restored) == tuple(row), "reconstructed coefficients")


def table(b, signs):
    values = [sum(b[j]*x for j,x in r) for r in SPARSE[signs]]
    require(len(values)==1024 and max(map(abs,values))<=768, "table range")
    return values


def result(addresses, values, signs, total):
    y = sum(values[i] for i in addresses)
    return 2*y-total if signs else y


def small():
    require(len(INDEX) == 27 and len(CODES)==28 and INDEX[(0,0,0)]==0, "codes")
    # Distinct, nonempty column groups; one read per group. The empty
    # coefficient vector may be shared across all groups.
    def slots(width, groups, radix, share=True):
        q,r = divmod(width,groups)
        return (groups-r)*radix**q+r*radix**(q+1)-(groups-1)*share
    require((slots(128,23,2),slots(128,24,2,False)) == (1130,1024), "sign bound")
    require((slots(128,45,3),slots(128,46,3),slots(128,47,3,False)) ==
            (1045,1017,1035), "trit bound")
    require(slots(8,2,3)==161 and slots(8,3,3,False)==63, "eight-column bank")
    # All ternary 8-column fields in one section. Every other field is
    # exercised by the same group of 16-bit offsets at a different base.
    for chunk in range(0,6561,729):
        rows = [tuple((i//3**j)%3-1 for j in range(8)) + (0,)*120
                for i in range(chunk,chunk+729)]
        verify_coefficients(rows,keys(encode(rows,False),False),False)
    rows = [tuple(1 if i>>j&1 else -1 for g in WIDTHS*4 for j in range(g)) for i in range(64)]
    verify_coefficients(rows,keys(encode(rows,True),True),True)
    digest = sha256()
    for m in (1,3,17,64,257):
        for signs in (False,True):
            rows = [tuple(2*(x%2)-1 if signs else x%3-1
                          for j in range(128) for x in [(91*i+37*j+21*i*j+7*(j%19))%251])
                    for i in range(m)]
            data = encode(rows,signs)
            slots = list(keys(data,signs))
            verify_coefficients(rows,slots,signs)
            digest.update(data)
            for run in range(3):
                b = [(-128,127,(37*j+91*run+128)%256-128)[run] for j in range(128)]
                values = table(b,signs)
                dst = [result(q,values,signs,sum(b)) for q in slots]
                require(dst == [sum(x*y for x,y in zip(row,b)) for row in rows], "scalar answers")
                digest.update(pack("<1024h",*values))
                digest.update(pack(f"<{m}i",*dst))
    require(digest.hexdigest()=="96036ae9acf3061a9e717a355fe8e81520a293caeace92edce037b95d9df8415",
            "Go audit digest")
    print("6561 ternary fields, 64 binary masks, Go audit digest",digest.hexdigest())


def compare(c):
    """Check four independent vector products. The price is for one call."""
    signs = all(0 not in r for r in c.rows)
    data = encode(c.rows,signs)
    slots = list(keys(data,signs))
    verify_coefficients(c.rows,slots,signs)
    for col in range(4):
        b = [r[col] for r in c.b]
        values = table(b,signs)
        total = sum(b)
        for q,expected in zip(slots,c.expected,strict=True):
            require(result(q,values,signs,total)==expected[col], "development output")
    v = price(c.m,signs)
    require(v["left"]==len(data), "retained bytes")
    return {"one":v}


def development():
    from trit_block_sparse import saved
    scores = defaultdict(Counter)
    for c in saved():
        cost = compare(c)["one"]
        nz = sum(v != 0 for r in c.rows for v in r)
        # Existing four-output kernels with three padded right columns.
        cost["raw4"] = 4+17*c.m+4*nz
        cost["mask2"] = 1348+25+306*c.m
        for group in ("all", c.band):
            scores[group].update(cost)
    print("band positions right scan left_B terms padded_raw4 padded_mask2")
    for k,v in scores.items():
        print(k,*(v[x] for x in ("total","right","scan","left","terms","raw4","mask2")))


def code(elf=None):
    if elf:
        for name in SYMBOLS:
            text = check_output(["go","tool","objdump","-s",f"tritone[.]{name}$",str(elf)],text=True)
            lines = [r.split() for r in text.splitlines() if r.strip() and not r.startswith("TEXT")]
            addresses = [int(x[1],16) for x in lines]
            require(lines and addresses == list(range(addresses[0],addresses[0]+4*len(lines),4)),
                    "missing, duplicated or discontinuous symbol "+name)
            yield name, tuple(int(x[2],16) for x in lines)
        return
    goroot = Path(check_output(["go","env","GOROOT"],text=True).strip())
    listing = check_output(["go","tool","asm","-p","fmatrix/internal/tritone","-I",
                            str(goroot/"pkg/include"),"-S","-o",os.devnull,str(SOURCE)],
                           text=True,env=dict(os.environ, GOOS="linux", GOARCH="arm", GOARM="6"))
    result = {}
    for line in listing.splitlines():
        match = re.match(r"\S+[.](\w+) STEXT ",line)
        if match:
            name = match[1]
            require(name not in result, "duplicate assembly symbol")
            result[name] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})",line)
        if raw:
            require(len(result[name]) == int(raw[1],16), "listing gap")
            result[name].extend(bytes.fromhex(raw[2]))
    require(set(result)==set(SYMBOLS), "assembly symbols")
    for name in SYMBOLS:
        yield name, tuple(x for x, in iter_unpack("<I",result[name]))


def body(words,prefix,suffix):
    n = len(prefix)
    branch = len(words)-len(suffix)-1
    require(words[:n]==prefix and words[branch+1:]==suffix, "arguments, frame or return")
    require(target(words,branch,0x1a)==n, "BNE loop target")
    return words[n:branch], branch-n+1


def linear(a,b,sign=1,limit=6):
    v = tuple(x+sign*y for x,y in zip(a,b,strict=True))
    require(sum(map(abs,v)) <= limit, "halfword magnitude proof")
    return v


def check_build(words, signs):
    """Propagate a 128-coordinate symbolic vector in every halfword."""
    prefix = ((0xe28d3004,0xe8930003,0xe3a02004,0xe3a03000) if signs else
              (0xe52de008,0xe28d300c,0xe8930003,0xe3a02008,0xe3a03000))
    suffix = (0xe58d300c,0xe28ef000) if signs else (0xe49df008,)
    ops, stride = body(words,prefix,suffix)
    reps = 4 if signs else 8
    require(ops[-1]==0xe2522001, "builder decrement")
    inputs = 0
    outputs = []
    total = ZERO
    for _ in range(reps):
        regs = {} if signs else {3:(ZERO,ZERO)}
        for op in ops[:-1]:
            d,n,m = op>>12&15, op>>16&15, op&15
            require(d not in (10,13,15), "reserved destination")
            if op & 0xffff0fff == 0xe0d100d1:         # LDRSB post-increment
                require(inputs < 128, "right overrun")
                regs[d] = ((0,)*inputs+(1,)+(0,)*(127-inputs),None)
                inputs += 1
            elif op & 0xfff00fff == 0xe2600000:       # RSB from zero
                regs[d] = (linear(ZERO,regs[n][0],-1),None)
            elif op & 0xfff00ff0 == 0xe6800810:       # PKHBT, LSL #16
                regs[d] = (regs[n][0],regs[m][0])
            elif op == 0xe1a04804:                    # LSL #16
                regs[4] = (ZERO,regs[4][0])
            elif op & 0xfff00ff0 in (0xe6100f10,0xe6100f70):
                sign = -1 if op & 0x60 else 1
                regs[d] = tuple(linear(a,b,sign) for a,b in zip(regs[n],regs[m]))
            elif op>>16 == 0xe8a0:                    # STMIA R0!
                for i in range(16):
                    if op>>i & 1:
                        require(i in regs and i != 10 and None not in regs[i], "STM source")
                        outputs.extend(regs[i])
            elif op==0xe0833847 and signs:            # ADD R3,R3,R7,ASR #16
                total = linear(total,regs[7][1],limit=128)
            else:
                raise ValueError(f"builder word {op:#x}")
    require(inputs==128 and tuple(outputs)==TABLES[signs], "table entries or reads")
    require(not signs or total==(1,)*128, "incorrect right sum")
    size = len(prefix)+stride*reps+len(suffix)
    require(size==price(1,signs)["right"], "builder cost")
    return str(size)


def check_scan(words, signs):
    """Follow input fields, halfword addresses and additions in one iteration."""
    prefix = ((0xe28d5004,0xe895001f) if signs else
              (0xe28d5004,0xe895000f,0xe2822038,0xe3a0b03e,0xe3a0c07e))
    suffix = (0xe28ef000,)
    ops, stride = body(words,prefix,suffix)
    require(ops[-2:]==(0xe4809004,0xe2533001), "store and decrement")
    if signs:
        require(ops[-3]==0xe0649089, "2*selected - total")
    base = start = 0 if signs else 56
    cursor = 0
    regs, loaded = {}, []
    for op in ops[:-(2+int(signs))]:
        d,n,m = op>>12&15, op>>16&15, op&15
        if op==0xe8b10030 and not signs:              # LDMIA R1!,{R4,R5}
            require(cursor%8==0, "input word alignment")
            regs[4],regs[5] = cursor*8,(cursor+4)*8
            cursor += 8
        elif op & 0xffff0fff == 0xe4d10001 and signs:
            require(5 <= d <= 8, "byte register")
            regs[d] = (8*cursor,8)
            cursor += 1
        elif op & 0xfff00010 == 0xe0000000 and not signs:
            require(n in (11,12) and m in (4,5) and d in (6,7,8), "field registers")
            shift, kind = op>>7&31, op>>5&3
            require(kind in (0,1) and shift>0, "field shift")
            bit = 1+(shift if kind else -shift)
            width = 5 if n==11 else 6
            require(0 <= bit <= 32-width, "field out of loaded word")
            regs[d] = (regs[m]+bit,width)
        elif op & 0xff7f0ff0 == 0xe11200f0:          # LDRSH [R2, +/- Rm]
            require(m==d and 5<=d<=8 and base%2==0, "table load")
            bit,width = regs[m]
            key = (bit,width,base//2,1 if op>>23&1 else -1)
            regs[d] = (key,)
            loaded.append(key)
        elif op in (0xe2822080,0xe2822c01,0xe2422d1e,0xe2422c07):
            base += {0xe2822080:128,0xe2822c01:256,0xe2422d1e:-1920,0xe2422c07:-1792}[op]
        elif op & 0xfff00ff0 == 0xe0800000:
            require(d==9 and n in (6,9) and 5<=m<=8, "addition")
            regs[d] = regs[n]+regs[m]
        else:
            raise ValueError(f"scan word {op:#x}")
    expected = []
    if signs:
        for j in range(24):
            expected.append((8*j,8,256*(j//6)+128*(j%6>=2),1))
    else:
        for g in range(16):
            for j,width,sign in ((0,5,-1),(5,5,1),(10,6,1)):
                expected.append((16*g+j,width,64*g+28,sign))
    require(base==start and loaded==expected and sorted(regs[9])==expected, "table address or sum")
    require(cursor==price(1,signs)["left"], "stream consumption")
    setup = len(prefix)+len(suffix)
    require(all(setup+m*stride == price(m,signs)["scan"] for m in (1,2,4096)), "scan cost")
    return f"{setup}+{stride}m"


def verify(elf=None):
    for name,words in code(elf):
        check = check_build if name.startswith("build") else check_scan
        estimate = check(words, "Signs" in name)
        print(name, len(words)*4,"bytes",estimate,"positions")


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("executable",nargs="?",type=Path)
    cli.add_argument("--elf",type=Path)
    cli.add_argument("--fixtures",action="store_true")
    args=cli.parse_args()
    verify(args.elf or args.executable)
    small()
    if args.fixtures:
        development()


if __name__ == "__main__":
    main()
