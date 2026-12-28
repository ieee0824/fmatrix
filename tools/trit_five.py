"""Independent 26-byte ternary codec, A32 word audit and operation counts."""
from argparse import ArgumentParser
from hashlib import sha256
from itertools import product
from struct import pack
from subprocess import check_call, run
from tempfile import TemporaryDirectory
from pathlib import Path

from four512_words import ROOT, assemble, linked_words, target
from trit_pilot import cases, make, require

SOURCE = ROOT/"internal/indexpanel/trit_five_arm.s"
METHODS = ("five2", "five4")


def path3():
    x = [1, 0, 0]
    yield tuple(x)
    for step in (-2,-3,2,2,3,3,-2,-2,-1,-1,-3,-3,1,3,2,-3,-1,3,3,1,2,-1,-3,-3,1,3):
        x[abs(step)-1] += 1 if step > 0 else -1
        yield tuple(x)


G3 = tuple(path3())
G2 = ((0,0),(1,0),(1,-1),(0,-1),(-1,-1),(-1,0),(-1,1),(0,1),(1,1))
G5 = tuple(lo+hi for i,hi in enumerate(G2) for lo in (G3[::-1] if i&1 else G3))
RANK3 = {v:i for i,v in enumerate(G3)}
RANK5 = {v:i for i,v in enumerate(G5)}


def steps(gray):
    """Derive the signed unit move from the vector path, including block boundaries."""
    k = len(gray[0])
    require(len(gray)==3**k and set(gray)==set(product((-1,0,1), repeat=k)), "Gray coverage")
    for x,y in zip(gray, gray[1:]):
        changes = [(i,b-a) for i,(a,b) in enumerate(zip(x,y)) if a!=b]
        require(len(changes)==1 and abs(changes[0][1])==1, "non-unit move")
        yield changes[0]


def build_words(gray):
    """Generate ALU fields and store schedule independently from the complete Gray path."""
    full = gray is G5
    if full:
        yield from (0xe8b15054,0xe58d1010,0xe68f3472,0xe68f5474,0xe68f7476,0xe68f2072,
                    0xe68f4074,0xe68f6076,0xe1a01002,0xe1a08003)
        inputs = ((2,3),(4,5),(6,7))
        sums = ((1,8),(9,11))
    else:
        yield from (0xe8911280,0xe68f8477,0xe68fb479,0xe68fe47c,0xe68f7077,0xe68f9079,
                    0xe68fc07c,0xe1a01007,0xe1a02008)
        inputs = ((7,8),(9,11),(12,14))
        sums = ((1,2),(3,4),(5,6))
    require(gray[0]==(1,)+(0,)*(len(gray[0])-1), "first entry")
    for idx,(j,sign) in enumerate(steps(gray), 1):
        prev, dst = sums[(idx-1)%len(sums)], sums[idx%len(sums)]
        if j>=3:
            raw = (12,14)[j-3]
            for lane in range(2):
                base = prev[lane] if sign>0 else 15
                yield 0xe6800070 | (base<<16) | (dst[lane]<<12) | (lane<<10) | raw
        if j<3 or sign<0:
            rhs = inputs[j] if j<3 else dst
            for lane in range(2):
                yield (0xe6100f10 if sign>0 else 0xe6100f70) | (prev[lane]<<16) | (dst[lane]<<12) | rhs[lane]
        if (idx+1)%len(sums)==0:
            yield 0xe8a00b02 if full else 0xe8a0007e
    if full:
        yield 0xe8a00102


def check(code):
    """Match every A32 word, ABI offsets, all branch conditions and their destinations."""
    i = 0
    labels, pending = {}, []

    def take(*words):
        nonlocal i
        for x in words:
            require(i<len(code) and code[i]==x, f"word {i} wanted {x:#010x}, got {code[i:i+1]}")
            i += 1

    def label(name):
        require(name not in labels, "duplicate label")
        labels[name] = i

    def jump(name, op=0x1a):
        nonlocal i
        pending.append((name, target(code,i,op)))
        i += 1

    take(0xe52de028,0xe59d1034,0xe2814f7d,0xe58d4020,0xe59d403c,0xe59d002c,0xe0800184,
         0xe58d0024,0xe3c44007,0xe58d401c,0xe0805184,0xe58d5018,0xe59d3030,0xe58d3014,
         0xe0835204,0xe0855184,0xe59d6040,0xe3560001,0x00855004,0xe58d500c)
    label("stage")
    take(0xe59d0038,0xe59d3040,0xe0814203,0xe0844103,0xe58d4004,0xe58d1008)
    label("group")
    take(0xe59db020,0xe151000b)
    jump("short",0x0a)
    take(*build_words(G5))
    take(0xe59d1010,0xe59d3004,0xe1510003)
    jump("group")
    require(i-labels["group"]==629, "five-digit table cost")
    take(0xe59d0024,0xe59d1014,0xe59d2038,0xe3a0bb02,0xe24bb008,0xe59de01c,0xe35e0000)
    jump("tails",0x0a)

    second = (0xe282cd1e,0xe28cc018)
    s45,s67 = (0xe6144f18,0xe6155f19),(0xe6166f18,0xe6177f19)
    load,store = 0xe89000f0,0xe8a000f0
    read = 0xe4913004
    for tail in (False,True):
        if tail:
            label("tails")
            take(0xe58d1014,0xe59d100c,0xe59de03c,0xe21ee007)
            jump("advance",0x0a)
        end = "advance" if tail else "tails"
        take(0xe59d6040,0xe3560001)
        jump(("single",tail),0x0a)
        for banks in (2,1):
            if banks==2:
                take(*second)
            else:
                label(("single",tail))
            take(0xe59d3008,0xe59d4034,0xe1530004)
            jump((banks,False,tail))
            for first in (True,False):
                row = (banks,first,tail)
                label(row)
                if tail:
                    if banks==2:
                        take(0xe0d130b2,0xe00b6183,0xe00b72a3)
                        if first:
                            take(0xe18240d6)
                        else:
                            take(0xe18280d6,0xe8900030,*s45)
                        take(0xe18c80d7,*s45)
                    else:
                        take(0xe4d13001,0xe1a0c183)
                        if first:
                            take(0xe18240dc)
                        else:
                            take(0xe18280dc,0xe8900030,*s45)
                    take(0xe8a00030,0xe25ee001)
                    n = (6 if first else 9) + 4*(banks-1)
                elif banks==2:
                    for _ in range(4):
                        take(read,0xe00be183)
                        if first:
                            take(0xe18240de,0xe00be2a3,0xe18c80de,0xe00be6a3,*s45,0xe18260de,0xe00beaa3)
                        else:
                            take(load,0xe18280de,0xe00be2a3,*s45,0xe18c80de,0xe00be6a3,*s45,0xe18280de,0xe00beaa3,*s67)
                        take(0xe18c80de,*s67,store)
                    take(0xe59de018,0xe150000e)
                    n = 59 if first else 79
                else:
                    for _ in range(2):
                        take(read,0xe00bc183)
                        if first:
                            take(0xe18240dc,0xe00bc2a3,0xe18260dc,store,0xe00bc6a3,0xe18240dc,
                                 0xe00bcaa3,0xe18260dc,store)
                        else:
                            take(load,0xe18280dc,0xe00bc2a3,*s45,0xe18280dc,0xe00bc6a3,*s67,store,
                                 0xe18280dc,load,0xe00bcaa3,*s45,0xe18280dc,*s67,store)
                    take(0xe25ee008)
                    n = 24 if first else 44
                jump(row)
                require(i-labels[row]==n, "bulk/tail loop cost")
                if first or banks==2:
                    jump(end,0xea)

    label("advance")
    take(0xe58d100c,0xe59d1004)
    jump("stage",0xea)
    label("short")
    take(*build_words(G3))
    require(i-labels["short"]==70,"three-digit table cost")
    take(0xe59de02c,0xe59d0024,0xe59d100c,0xe59d2038,0xe59d503c,0xe59d4040,0xe3540001)
    jump("last2",0x1a)
    for banks in (1,2):
        if banks==2:
            label("last2")
            take(*second,0xe3a0bb02,0xe24bb008)
        row = ("last",banks)
        label(row)
        if banks==1:
            take(0xe4d13001,0xe1a04183)
        else:
            take(0xe0d130b2,0xe00b4183,0xe00b32a3)
        take(0xe18260d4,0xe8b00300,0xe6188f16,0xe6199f17)
        if banks==2:
            take(0xe18c60d3,0xe6188f16,0xe6199f17)
        take(0xe6bf6078,0xe6bf7079,0xe1a08848,0xe1a09849,0xe8ae03c0,0xe2555001)
        jump(row)
        require(i-labels[row]==9+4*banks,"final row cost")
        take(0xe49df028)
    require(i==len(code),"unexpected suffix")
    for name,destination in pending:
        require(destination==labels[name],f"wrong branch to {name}")
    return i


def price(name,m):
    """Executed A32 instruction positions in tritFiveARM, excluding the Go caller."""
    require(name in METHODS and 1<=m<=4096,"shape")
    q,r = divmod(m,8)
    small = name=="five2"
    passes = 26 if small else 13
    right = 25*629 + 73 + 6*passes
    if small:
        scan = 429+13*m + (176+1080*q if q else 0) + (176+222*r if r else 0)
    else:
        scan = 225+17*m + (120+928*q if q else 0) + (120+153*r if r else 0)
    return dict(left=26*m,table=1944 if small else 3888,terms=26*m,scan=scan,
                right=right,total=scan+right,passes=passes,peak=26,
                read=8*m*(passes-1),write=8*m*(passes+1))


def traffic(name,m):
    """Operand bytes moved by the A32 function, independent of cache hits."""
    p = price(name,m)
    q,r = divmod(m,8)
    n = p["passes"]-1
    sp_read = (88+2*(n+1)+7*n+3*n*((q!=0)+(r!=0))+n*q*(name=="five4"))*4
    sp_write = (32+2*(n+1)+2*n)*4
    return dict(left=26*m,b=512,table_read=208*m,table_write=48816,
                dst_read=p["read"],dst_write=p["write"],sp_read=sp_read,sp_write=sp_write)


def trace_check(code,name,m):
    """Weight each verified basic block by the number of visits and classify memory operands."""
    from collections import Counter
    q,r = divmod(m,8)
    single = name=="five2"
    n = 25 if single else 12
    blocks = [(0,20,1),(20,26,n+1),(26,29,26),(29,655,25),(947,1017,1),
              (655,663,n),(885,890,n),(944,947,n),(1017,1025,1)]
    if q:
        blocks.append((663,666,n))
        blocks.extend([(812,816,n),(816,840,q),(840,841,1),(841,885,q*(n-1))]
                      if single else [(666,672,n),(672,731,q),(731,732,1),
                                      (732,811,q*(n-1)),(811,812,n-1)])
    if r:
        blocks.append((890,893,n))
        blocks.extend([(924,928,n),(928,934,r),(934,935,1),(935,944,r*(n-1))]
                      if single else [(893,899,n),(899,909,r),(909,910,1),
                                      (910,923,r*(n-1)),(923,924,n-1)])
    blocks.extend([(1025,1038,m),(1038,1039,1)] if single else
                  [(1039,1043,1),(1043,1060,m),(1060,1061,1)])
    require(sum((b-a)*t for a,b,t in blocks)==price(name,m)["total"],"block counts")
    memory = Counter()
    for a,b,t in blocks:
        for pc in range(a,b):
            w = code[pc]
            if w>>16 in (0xe59d,0xe49d):
                memory["sp_read"] += 4*t
            elif w>>16 in (0xe58d,0xe52d):
                memory["sp_write"] += 4*t
            elif (w>>25)&7==4:
                build = 29<=pc<651 or 947<=pc<1017
                if w&(1<<20):
                    key = "b" if build else "dst_read"
                else:
                    key = "table_write" if build else "dst_write"
                memory[key] += 4*(w&65535).bit_count()*t
            elif w & 0xfff000f0 == 0xe18000d0:
                memory["table_read"] += 8*t
            elif w in (0xe4913004,0xe0d130b2,0xe4d13001):
                memory["left"] += (w&7)*t
    require(memory==traffic(name,m),f"memory counts: {memory}")


def encode(name,rows):
    """Emit whole passes by concatenating spans. Go instead jumps by a per-row stride."""
    require(name in METHODS and 1<=len(rows)<=4096,"shape")
    g = 1 if name=="five2" else 2
    ids = []
    for row in rows:
        require(len(row)==128 and set(row)<={-1,0,1},"bad ternary row")
        ids.append(bytes([RANK5[tuple(row[k:k+5])] for k in range(0,125,5)]+
                         [RANK3[tuple(row[125:])]]))
    last,bulk = 26-g,len(rows)&~7
    return b"".join(row[j:j+g] for span in (ids[:bulk],ids[bulk:]) for j in range(0,last,g)
                    for row in span) + b"".join(row[last:] for row in ids)


def table(b,gray):
    """Check every construction step against the full dot product for its absolute symbol."""
    value = tuple(b[0])
    result = [value]
    for j,d in steps(gray):
        value = tuple(x+d*y for x,y in zip(value,b[j]))
        result.append(value)
    columns = tuple(zip(*b))
    for key,item in zip(gray,result,strict=True):
        require(all(-128*len(b)<=x<=128*len(b) for x in item) and
                tuple(sum(x*y for x,y in zip(key,col,strict=True)) for col in columns)==item,
                "incorrect signed sum")
    return result


def verify(c,name,data):
    """Read exactly one aligned word, halfword or byte at a time and expand in-place."""
    m = c.m
    require(len(data)==26*m and c.k==128 and name in METHODS,"wire size")
    g = 1 if name=="five2" else 2
    bulk,last = m&~7,26-g
    cursor,tail = 0,last*bulk
    # Model 4m words of dst as 2m slots of two packed words, each with four signed lanes.
    dst = [None]*(2*m)
    for start in range(0,26,g):
        tables = []
        for j in range(start,start+g):
            tables.append(table(c.b[5*j:5*j+5],G3 if j==25 else G5))
        final = start==last
        if final:
            require(cursor==last*bulk and tail==last*m,"span boundary")
        for i,row in enumerate(c.rows):
            main = not final and i<bulk
            n = 4 if main else g
            if not main or i*g%4==0:
                at = cursor if main else tail
                require(at%n==0 and at+n<=len(data),"misaligned or short read")
                packet = int.from_bytes(data[at:at+n],"little")
                if main:
                    cursor += n
                else:
                    tail += n
            v = dst[m+i] if start else (0,0,0,0)
            for j,tab in enumerate(tables):
                shift = 8*((i*g%n)+j)-3
                offset = ((packet>>shift if shift>=0 else packet<<(-shift)) & 2040)
                rank = offset//8
                k = 5*(start+j)
                gray = G3 if k==125 else G5
                require(rank<len(tab) and gray[rank]==tuple(row[k:k+5]),"symbol changed")
                v = tuple(x+y for x,y in zip(v,tab[rank]))
                require(all(-16384<=x<=16384 for x in v),"accumulator overflow")
            if final:
                require(2*i+1<=m+i,"clobber future sum")
                dst[2*i:2*i+2] = (v[:2],v[2:])
            else:
                dst[m+i] = v
    require(tail==len(data),"wire suffix")
    require(tuple(dst[i]+dst[i+1] for i in range(0,2*m,2))==c.expected,
            f"output mismatch for {c.name}/{name}")


def compare(c):
    rows = {}
    for name in METHODS:
        wire = encode(name,c.rows)
        verify(c,name,wire)
        rows[name] = price(name,c.m)
    return rows


def count_check():
    """Independently enumerate the groups of every legal row count and compare the formula."""
    for m in range(1,4097):
        for name,g in zip(METHODS,(1,2)):
            q,r = divmod(m,8)
            right,scan = 0,20
            for start in range(0,26,g):
                right += 6
                for j in range(start,start+g):
                    right += 3+70 if j==25 else 3+622+4
                if start+g==26:
                    scan += 8+4*(g-1)+(13 if g==1 else 17)*m+1
                    break
                scan += 8+5+3
                for count,tail in ((q,False),(r,True)):
                    if count:
                        scan += 3+(2 if g==2 else 0)+4+int(g==2 or start==0)
                        if tail:
                            scan += ((9 if start else 6)+4*(g-1))*count
                        elif g==1:
                            scan += (44 if start else 24)*count
                        else:
                            scan += (79 if start else 59)*count
            p = price(name,m)
            require((p["right"],p["scan"])==(right,scan),"price mismatch")


def boundaries():
    for m in (1,2,3,4,5,6,7,8,9,15,16,17,247):
        rows = []
        for i in range(m):
            if i<3:
                rows.append(((-1,1,0)[i],)*128)
            else:
                v = tuple(x for j in range(25) for x in G5[(i+17*j)%243])
                rows.append(v+G3[(i+7)%27])
        yield make(f"edge-{m}","edge",rows,719+m)


def batch(panels,go):
    from collections import Counter
    import os
    payload = bytearray()
    counts = Counter()
    totals = {name:Counter() for name in METHODS}
    digests = {name:sha256() for name in METHODS}
    for c in panels:
        counts["panels"] += 1
        counts["rows"] += c.m
        if go:
            payload.extend(pack("<I",c.m))
            for mat in (c.rows,c.b):
                payload.extend(v&255 for row in mat for v in row)
        for name in METHODS:
            data = encode(name,c.rows)
            verify(c,name,data)
            totals[name].update(price(name,c.m))
            digests[name].update(data)
            if go:
                payload.extend(sha256(data).digest())
    for name in METHODS:
        t = totals[name]
        print(name,counts["panels"],"panels",counts["rows"],"rows",t["total"],"positions",
              t["left"],"left bytes",digests[name].hexdigest(),flush=True)
    if go:
        with TemporaryDirectory() as d:
            exe = Path(d)/"five.test"
            check_call(["go","test","-c","-o",str(exe),"./internal/indexpanel"],cwd=ROOT)
            run([str(exe),"-test.run","^TestTritFiveAudit$"],input=payload,check=True,
                env=dict(os.environ,FMATRIX_FIVE=str(counts["panels"])))


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--elf",type=Path,help="Audit an already linked A32 ELF instead of the assembly")
    cli.add_argument("--development","--fixtures",action="store_true",help="Also verify 26 development inputs")
    cli.add_argument("--go",action="store_true",help="Compare the Go packer to both streams")
    args = cli.parse_args()
    code = linked_words(args.elf,"tritFiveARM")[1] if args.elf else assemble(SOURCE)
    print(check(code),"A32 words",flush=True)
    count_check()
    for name in METHODS:
        for m in (1,2,7,8,9,16,17,509,4093,4096):
            trace_check(code,name,m)
    batch(boundaries(),args.go and not args.development)
    if args.development:
        batch(cases(),args.go)


if __name__=="__main__":
    main()
