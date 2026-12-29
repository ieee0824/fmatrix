"""Check borrowed-output A32 passes, traffic, live ranges and register results."""
from argparse import ArgumentParser
from pathlib import Path
from struct import pack

import sign_seams
from sign_passes import alphabet
from trit_signs import LANE, SOURCE, execute, make, require

SIGNS = alphabet(8)
RANK = {word: i for i,word in enumerate(SIGNS)}


def encode(rows, joined=False):
    """Original sign order converted with an independent reflected code."""
    n = 96 if joined else 128
    result = bytes(RANK[tuple(row[t:t+8])] for col in range(0,n,32)
                   for row in rows for t in range(col,col+32,8))
    if joined:
        result += sign_seams.encode(rows)[12*len(rows):]
    return result


def table(b, begin, groups):
    def slot(g, s):
        block = b[begin+8*g:begin+8*g+8]
        return pack("<4h", *(sum(x*r[k] for r,x in zip(block,s)) for k in LANE))
    return b"".join(slot(g, s) for g in range(groups) for s in SIGNS)


def final_table(b, mode):
    if mode == 0:
        return table(b,96,4)
    if mode == 1:
        return table(b,96,2)
    if mode == 3:
        # 446*8 bytes overwritten, then the end of the previous A,B.
        joined = sign_seams.end_table(b,True)
        return joined + table(b,64,2)[len(joined):]
    return table(b,112,2)


def traffic(m, mode, phase=0):
    """Bytes crossing the caller's buffer boundaries, not cache line fills."""
    require(1<=m<=4096 and 0<=mode<5 and phase in (0,1), "octet shape")
    if mode in (1,2,3):
        require(m>=512+phase, "borrowed table does not fit")
    r = 512+phase
    table_read = (128*m, 64*m, 80*m, 88*m, 128*m)[mode]
    table_write = (32768,16384,20480,15872,32768)[mode]
    dst_read = (24*m,88*m+8*r,80*m,72*m,56*m)[mode]
    dst_write = (40*m,40*m+16384+8*r,48*m+12288,40*m+12288,72*m)[mode]
    return dict(left=16*m, table=8192 if mode==0 else 4096, a_read=16*m,
                b_read=2204 if mode==3 else 2496, table_read=table_read, table_write=table_write,
                read=dst_read, write=dst_write, frame=48)


def loop(count):
    """Control positions per four-way unrolled sweep, net of early entries."""
    return 2*((count+3)//4)-(0,4,2,0)[count%4]


def price(m, mode, phase=0):
    p = traffic(m, mode, phase)
    r = 512+phase
    h = m-r
    if mode == 1:
        # Each suffix row has one compact store and an eight-position
        # backwards widening, instead of the five-position direct emit.
        total = 13090 + 81*m + 4*r + 3*loop(m) + loop(r)
        total += loop(h) if h else -13
    else:
        total = (13060,0,13100,11311,13214)[mode]
        total += (81,0,83,84,89)[mode]*m + (4,0,5,4,8)[mode]*loop(m)
    right = 12*797+1486 if mode==3 else 16*797
    return dict(p,right=right,scan=total-right,total=total,
                stack_read=(348,356 if h else 352,384,308,528)[mode],
                stack_write=(76,76,92,84,140)[mode])


def builders(words):
    # Count from the first load through the final advance for a
    # 256-entry table, plus the dedicated 7,7,6,6,6 joined builder.
    heads = [i for i,x in enumerate(words) if x==0xe8910054]
    end = [i for i,x in enumerate(words) if x==0xe2811020]
    partials = [i for i,x in enumerate(words) if x==0xe59d0028]
    require(len(heads)==6 and len(end)==1 and len(partials)==2, "builder markers")
    require(end[0]-heads[0]+1==797 and partials[-1]-heads[1]==1486, "builder length")
    return set(range(heads[0],end[0]+1)) | set(range(heads[1],partials[-1]))


def address_check():
    count = 0
    for m in range(512,4097):
        for phase in (0,1):
            d = 4*phase
            h = m-512-phase
            if h<0:
                continue
            p = d+8*h
            q = p+8*m+d
            require(d<=p and q%8==0 and q+4096<=d+16*m, "tail placement")
            require(d+16*h==p+8*h, "cursor equality")
            require(((d+7)&~7)+4096<=d+8*m, "front placement")
            count += 1
    require(count == 7169, "alignment coverage")


def check(words):
    address_check()
    build, seen = builders(words), set()
    rows = [(-1,)*128, (1,)*128]
    for i in range(515):
        rows.append(sum((SIGNS[(i+31*g)%256] for g in range(16)), ()))
    checks = 0
    for m in (1,2,3,4,512,513,514,515,516,517):
        c = make("bytepasses", "test", rows[:m], 990+m)
        plain = encode(c.rows)
        for mode in range(5):
            if mode not in (0,4) and m < 512:
                continue
            wire = encode(c.rows, True) if mode == 3 else plain
            end = final_table(c.b, mode)
            for phase in (0,1):
                if mode not in (0,4) and m<512+phase:
                    continue
                cost = price(m, mode, phase)
                require(len(wire)==cost["left"] and len(end)==cost["table"], "extents")
                seen |= execute(words,build,c,mode,wire,end,cost,phase=phase)
                checks += 1
    require(seen==set(range(len(words))), "unvisited positions")
    print("checked", checks, "products and all", len(words), "A32 positions")


if __name__ == "__main__":
    from four512_words import assemble, linked_words
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("elf", nargs="*")
    args = parser.parse_args()
    if args.elf:
        for elf in args.elf:
            check(linked_words(Path(elf),"signOctetsARM")[1])
    else:
        check(assemble(SOURCE.with_name("sign_octets_arm.s")))
