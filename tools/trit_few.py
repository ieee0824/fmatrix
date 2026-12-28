"""R22. Independent encoding and A32 word audit for the tritfew readers.

The default checks use assembly and small panels only. --fixtures adds
the 26 saved development panels. No timings or guest execution.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from hashlib import sha256
import os
from pathlib import Path
import re
from struct import pack, iter_unpack
from subprocess import check_output

from armprobe.report import require
from four512_words import target
from trit_one import SPARSE, INDEX, check_build, table, price as one_price

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT/"internal/tritfew/few_arm.s"
SYMBOLS = ("buildARM","scanARM")


def price(short, short_terms, partial=0, partial_terms=0, dense=0, peak=None):
    """A32 positions for one column. Sizes are bytes, not bit counts."""
    right = 870 if partial or dense else 0
    work = 2048 if right else 0
    m = short+partial+dense
    left = 2*short+short_terms+4*partial+partial_terms+32*dense
    terms = short_terms+partial_terms+48*dense
    scan = 8+10*short+3*short_terms+48*partial+3*partial_terms+183*dense
    return dict(left=left,table=work,right=right,scan=scan,total=right+scan,
                passes=1,terms=terms,short=short,partial=partial,dense=dense,
                short_terms=short_terms,partial_terms=partial_terms,read=0,
                write=4*m,right_read=short_terms+(128 if right else 0),
                table_read=2*(partial_terms+48*dense),table_write=work,
                peak=peak,refs=0)


def banks(row):
    """Offsets in the common 2 KiB table, relative to each 16-column bank."""
    groups = [[] for _ in range(8)]
    dense = bytearray()
    for j in range(0,128,8):
        a = INDEX[row[j:j+3]]
        b = INDEX[row[j+3:j+6]]
        c = INDEX[row[j+6:j+8]+(0,)]
        if c:
            c += 26
        for offset,x in ((0,a),(28,b),(28,c)):
            if x:
                groups[j//16].append(128*((j//8)%2)+2*(offset+x))
        dense.extend(pack("<H",(28-a)+(b<<5)+(c<<10)))
    return groups, dense


def encode(rows, optimal=False):
    """Find the minimum by comparing two complete feasible solutions."""
    require(1 <= len(rows) <= 4096,"row count")
    lo,hi = bytearray(),bytearray()
    s,p,d,t,h,peak = (0,)*6
    for row in rows:
        row = tuple(row)
        require(len(row)==128 and set(row)<={-1,0,1},"trits")
        neg = [j for j,x in enumerate(row) if x<0]
        pos = [j for j,x in enumerate(row) if x>0]
        n = len(pos)+len(neg)
        groups, dense = banks(row)
        k = sum(map(len,groups))
        if n<=30 and (not optimal or k>28 or 10+3*n<=48+3*k):
            hi.extend([160+3*(30-len(neg)),*neg,3*(30-len(pos)),*pos])
            s += 1
            t += n
            peak = max(peak,2+n)
        elif k<=28:
            for i in range(0,8,2):
                u,v = groups[i:i+2]
                hi.extend([8*(i==0)+6-len(u)+16*(6-len(v)),*u,*v])
            p += 1
            h += k
            peak = max(peak,4+k)
        else:
            hi.extend(dense[:4][::-1])
            lo.extend(dense[4:])
            d += 1
            peak = 32
    data = bytes(lo+hi[::-1])
    v = price(s,t,p,h,d,peak)
    require(len(data)==v["left"]<=32*len(rows) and peak<=32,"stream size")
    # A panel entirely in short lists needs no shared table.
    if optimal and p+d and all(sum(x!=0 for x in row)<=30 for row in rows):
        base,other = encode(rows)
        if (other["total"],len(base)) < (v["total"],len(data)):
            return base,other
    return data,v


def decode(data,m):
    """Return (signed raw column IDs, table slots) for each output row.

    Raw IDs are ±(j+1). Table addresses count signed halfwords.
    """
    lo,hi = 0,len(data)

    def pop():
        nonlocal hi
        require(lo<hi,"high cursor")
        hi -= 1
        return data[hi]

    for _ in range(m):
        size = hi-lo
        tag = pop()
        ids,slots = [],[]
        if tag>=160:
            for sign in (-1,1):
                skip = tag-160 if sign<0 else pop()
                require(skip<=90 and skip%3==0,"direct displacement")
                for _ in range(30-skip//3):
                    j = pop()
                    require(j<128,"right index")
                    ids.append(sign*(1+j))
        elif 8<=tag<=110:
            for g in range(4):
                code = pop() if g else tag-8
                for bank,skip in enumerate((code&15,code>>4)):
                    require(skip<=6,"bank displacement")
                    for _ in range(6-skip):
                        offset = pop()
                        require(offset%2==0,"table alignment")
                        slots.append(128*(2*g+bank)+offset//2)
        else:
            first = bytes([tag,pop(),pop(),pop()])[::-1]
            require(lo%4==0 and lo+28<=hi,"low cursor")
            for j,(x,) in enumerate(iter_unpack("<H",first+data[lo:lo+28])):
                base = 64*j+28
                keys = (base-(x&31),base+(x>>5&31),base+(x>>10))
                require(all(k//64==j for k in keys),"dense table index")
                slots.extend(keys)
            lo += 28
        require(2<=size-(hi-lo)<=32,"record size")
        yield ids,slots
    require(lo==hi,"cursor gap")


def check(data,rows,columns,expected):
    tables = [table(b,False) for b in columns]
    for i,(ids,slots) in enumerate(decode(data,len(rows))):
        restored = [0]*128
        for x in ids:
            restored[abs(x)-1] += 1 if x>0 else -1
        for k in slots:
            for j,v in SPARSE[False][k]:
                restored[j] += v
        require(tuple(restored)==tuple(rows[i]),"trit reconstruction")
        for col,(b,w) in enumerate(zip(columns,tables,strict=True)):
            y = sum((1 if x>0 else -1)*b[abs(x)-1] for x in ids)
            y += sum(w[k] for k in slots)
            require(y==expected[i][col],"integer output")


def small():
    digest = sha256()
    for m in (1,3,31,64,257):
        rows = []
        for i in range(m):
            row = [0]*128
            for j in range((0,30,31,33,44,1,96,128)[i%8]):
                row[(19*i+37*j)%128] = 2*((i+7*j)%2)-1
            rows.append(row)
        b = [(83*j+39+128)%256-128 for j in range(128)]
        columns = (b,[-128]*128,[127]*128)
        expected = [[sum(x*y for x,y in zip(r,col)) for col in columns] for r in rows]
        data, _ = encode(rows)
        check(data,rows,columns,expected)
        digest.update(data)
        digest.update(pack(f"<{m}i",*(r[0] for r in expected)))
    require(digest.hexdigest()=="750a82863f0bc54bea2bed3286eaf28ba02df28a0f7224c3c8f89279fd524da6",
            "Go digest")
    print("mixed stream and answers",digest.hexdigest())

    def packed(n):
        r = [0]*128
        for j in range(n):
            r[8*(j//6)+j%6]=1-2*(j%2)
        return r

    for m in (39,40):
        rows = [packed(30)]*m
        _,info = encode(rows,True)
        require(info["total"]==8+min(100*m,870+78*m),"table startup")
        require(info["partial"]==m*(m==40),"promotion boundary")
    # Check all 27^2*9 possible values in one eight-column group in
    # both partial and dense records, including both dense header ranges.
    for tail in ((1,)*40+(0,)*80,(1,)*120):
        for start in range(0,6561,729):
            rows = [tuple((v//3**j)%3-1 for j in range(8))*2+tail[8:]
                    for v in range(start,start+729)]
            data,info = encode(rows)
            require(info["dense" if all(tail) else "partial"]==729,"field mode")
            answers = [[sum(x*y for x,y in zip(r,b))] for r in rows]
            check(data,rows,[b],answers)
    print("6561 full fields on both partial and dense paths, 39/40 row crossover")


def compare(c,digest=None):
    columns = tuple(zip(*c.b))
    base, v = encode(c.rows)
    check(base,c.rows,columns,c.expected)
    alt, q = encode(c.rows,True)
    if alt!=base:
        check(alt,c.rows,columns,c.expected)
    require(v["total"]>=q["total"] and len(alt)<=len(base),"promotion")
    if digest is not None:
        for data,info in ((base,v),(alt,q)):
            digest.update(pack("<III",len(data),info["right"],info["scan"]))
            digest.update(data)
    return {"few":v,"fewopt":q}


def development():
    from trit_block_sparse import saved
    scores = defaultdict(Counter)
    paired = Counter()
    digest = sha256()
    for c in saved():
        per = compare(c,digest)
        nz = sum(v!=0 for r in c.rows for v in r)
        raw4 = 4+17*c.m+4*nz
        other = one_price(c.m,all(0 not in r for r in c.rows))
        one = other["total"]
        few,q = per["few"],per["fewopt"]
        selected = min((few,other),key=lambda z:(z["total"],z["left"]))
        paired.update(combo=selected["total"],combo_B=selected["left"],
                      raw_per_row=int(all(sum(x!=0 for x in r)<=30 for r in c.rows)))
        if nz<=30*c.m:
            paired.update(fit_raw=raw4,fit_few=few["total"],fit_one=one,
                          fit_cases=1,fit_wins=int(few["total"]<raw4))
        for k in ("all", c.band):
            scores[k].update(few)
            scores[k].update(m=c.m,raw4=raw4,one=one,opt=q["total"],optB=q["left"],
                             builds=int(few["right"]>0),win=int(few["total"]<one),
                             optwin=int(q["total"]<one),rawfit=int(nz<=30*c.m),
                             raised=q["partial"]-few["partial"])
    require(digest.hexdigest()=="5908d29820d9ffc2c74f6c879e4cbf6613723b1d7281119f0701766cd3212a20",
            "Go development stream and cost digest")
    print("development stream and cost digest",digest.hexdigest())
    print("per-panel choice and raw-compatible panels",dict(paired))
    names = "m short partial dense short_terms partial_terms builds total left opt optB raised one win optwin raw4 rawfit".split()
    print("band",*names)
    for k,v in scores.items():
        print(k,*(v[x] for x in names))



def code(elf=None):
    if elf:
        for name in SYMBOLS:
            text = check_output(["go","tool","objdump","-s",f"tritfew[.]{name}$",str(elf)],text=True)
            lines = [r.split() for r in text.splitlines() if r.strip() and not r.startswith("TEXT")]
            addresses = [int(x[1],16) for x in lines]
            require(lines and addresses == list(range(addresses[0],addresses[0]+4*len(lines),4)),
                    "missing, duplicated or discontinuous symbol "+name)
            yield name, tuple(int(x[2],16) for x in lines)
        return
    goroot = Path(check_output(["go","env","GOROOT"],text=True).strip())
    listing = check_output(["go","tool","asm","-p","fmatrix/internal/tritfew","-I",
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




def check_scan(words):
    """Verify dispatches, table base motion, signed loads and instruction counts."""
    pos = 0

    def take(*expected):
        nonlocal pos
        require(words[pos:pos+len(expected)]==expected,f"unexpected words at +{4*pos:#x}")
        pos += len(expected)

    def jump(op):
        nonlocal pos
        dest = target(words,pos,op)
        pos += 1
        return dest

    def dispatch(reg,count,triple):
        # ARM PC points two instructions ahead. Every legal displacement
        # lands at an integral number of slots from the common endpoint.
        start = pos
        take(0xe08ff100+reg,0xe1a00000)
        for _ in range(count):
            take(*triple)
        for n in range(count+1):
            skip = 3*(count-n)
            require(start+2+skip==pos-3*n,"dispatch range")

    take(0xe52de008,0xe28d600c,0xe896003f,0xe0844001,0xe2822038,0xe3a0b03e,0xe3a0c07e)
    row = pos
    take(0xe5746001,0xe25660a0)            # LDRB -1!, SUBS 160
    longer = jump(0x3a)                    # BLO
    direct = pos
    take(0xe3a0e000)
    dispatch(6,30,(0xe5747001,0xe19370d7,0xe04ee007))
    take(0xe5746001)
    dispatch(6,30,(0xe5747001,0xe19370d7,0xe08ee007))
    out = pos
    take(0xe480e004,0xe2555001)
    require(jump(0x1a)==row,"back edge")
    tail = pos-out
    take(0xe49df008)
    require(longer==pos,"longer entry")
    take(0xe2866098,0xe3560066)
    dense = jump(0x8a)                     # BHI dense
    field = pos
    take(0xe3a0e000,0xe2422038)
    for k in range(8):
        if k:
            take(0xe2822c01)               # ADD table,256
            if k%2==0:
                take(0xe5746001)
        take(0xe1a07226 if k%2 else 0xe2067007,0xe0877087)
        dispatch(7,6,(0xe5748001,0xe19280f8,0xe08ee008))
    take(0xe2422c07,0xe2822038)            # SUB table,1792 then ADD 56
    require(jump(0xea)==out and pos==dense,"partial exit and dense entry")

    # Restore the tag, then append three descending bytes to form the
    # original little-endian word. All other words arrive at the low end.
    take(0xe2866008)
    for _ in range(3):
        take(0xe5747001,0xe1876406)
    for g in range(16):
        if g%2==0 and g:
            take(0xe4916004)
        # Address masks are 62,62,126. Shift then mask yields twice
        # the 5-, 5-, 6-bit fields at 16*(g%2)+(0,5,10).
        def mask(reg,bits,start):
            shift = 16*(g%2)+start-1
            source = 11 if bits==5 else 12
            return (0xe0000006 | (source<<16) | (reg<<12) |
                    (abs(shift)<<7) | (32 if shift>0 else 0))
        take(mask(7,5,0),mask(8,5,5),0xe11270f7,
             mask(9,6,10),0xe19280f8,0xe19290f9)
        take(0xe2822080 if g<15 else 0xe2422d1e)  # ADD 128 or SUB 1920
        if g:
            take(0xe08ee007,0xe08ee008)
        else:
            take(0xe087e008)
        take(0xe08ee009)
    require(jump(0xea)==out and pos==len(words),"dense exit")

    fixed = row+1
    short = out-row-2*(30*3+1)+tail
    common = (direct-row)+(field-longer)+tail
    partial = common+(dense-field)-8*(6*3+1)
    full = common+pos-dense
    require((fixed,short,partial,full)==(8,10,48,183),"predicted scan costs")
    return f"{fixed}+{short}S+3Tshort+{partial}P+3Hpart+{full}D"


def verify(elf=None):
    for name,words in code(elf):
        estimate = check_build(words,False) if name=="buildARM" else check_scan(words)
        print(name,len(words)*4,"bytes",estimate,"positions")


def main():
    cli=ArgumentParser(description=__doc__)
    cli.add_argument("executable",nargs="?",type=Path)
    cli.add_argument("--elf",type=Path)
    cli.add_argument("--fixtures",action="store_true")
    args=cli.parse_args()
    verify(args.elf or args.executable)
    small()
    if args.fixtures:
        development()


if __name__=="__main__":
    main()
