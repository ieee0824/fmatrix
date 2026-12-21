"""Construct both reference formats independently, including malformed tails."""
from random import Random
from struct import pack

from quad_test import words, records


def operands(m,widths,n,all_codes=False):
    rng=Random(5201)
    k=sum(widths)
    a=[[0.]*k for _ in range(m)]
    b=[[rng.randrange(-3,4) for _ in range(n)] for _ in range(k)]
    book8,book16,coded=bytearray(),bytearray(),bytearray()
    first=0
    for start in range(0,len(widths),16):
        batch=widths[start:start+16]
        for book in book8,book16:
            book.extend(words(len(batch)))
        ref8,ref16=[[] for _ in range(m)],[[] for _ in range(m)]
        pos,base=first,0
        for g,w in enumerate(batch):
            count=8 if all_codes else 1+(g*5)%8
            proto=[[rng.randrange(-2,3) for _ in range(w)] for _ in range(count)]
            for book in book8,book16:
                book.extend(words((count<<16)|w)+pack(f"<{count*w}f",*(x for r in proto for x in r)))
            for i in range(m):
                tag=i if all_codes else rng.randrange(32)*8+rng.randrange(count)
                value=((-1.) if tag>=128 else 1.)*2.**(((tag>>3)&15)-8)
                local=tag&7
                a[i][pos:pos+w]=[value*x for x in proto[local]]
                ref8[i].append(tag)
                ref16[i].append(int.from_bytes(pack("<f",value)[2:],"little") | (base+local))
            pos+=w
            base+=count
        for short,long in zip(ref8,ref16):
            book8.extend(bytes(short))
            book16.extend(pack(f"<{len(long)}H",*long))
        book8.extend(bytes(-len(book8)%4))
        book16.extend(bytes(-len(book16)%4))
        for j in range(0,n,8):
            l=first
            for w in batch:
                for z in range(0,w,64):
                    panel=[8*x for row in b[l+z:l+min(w,z+64)] for x in row[j:j+8]]
                    coded.extend(b"".join(records(panel)))
                l+=w
        first=pos
    corr=bytearray()
    if not all_codes:
        for l,i in sorted({(0,0),(0,m-1),(k//2,0),(k-1,m-1)}):
            a[i][l]+=1
            corr.extend(pack("<If",(l<<16)|i,1))
    raw=pack(f"<{k*n}f",*(v for r in b for v in r))
    expected=pack(f"<{m*n}f",*(sum(x*y for x,y in zip(r,col)) for r in a for col in zip(*b)))
    return book8,book16,corr,raw,coded,expected


def verify_patch8(call,proc,version=29):
    cases=[(3,[3],9,False)]
    if not getattr(verify_patch8,"checked",False):
        cases.extend([(256,[1],8,True),(1,[2],1,False),(3,[5]*2,16,False),
                      (7,[7]*3,17,False),(5,[65,64],15,False),(5,[3]*16,8,False),
                      (3,[2]*17,19,False),(5,[3]*32+[15],11,False)])
    for m,widths,n,all_codes in cases:
        k=sum(widths)
        book8,book16,corr,raw,coded,expected=operands(m,widths,n,all_codes)
        panels=b"".join(expected[4*(i*n+j):4*(i*n+min(j+8,n))]
                        for j in range(0,n,8) for i in range(m))
        for mode in range(53,83 if version>=30 else 61):
            wanted=panels if mode>=69 else expected
            book=book8 if mode in (55,56,59,60,61,62,63,64,69,71,72,73,74,79,81) else book16
            right=raw if mode in (53,55) else coded
            head=words(mode,m,k,n,2,0,len(book),len(corr)//8)
            data=head+book+corr+right
            # Signed zero has no numerical impact on the matrix product.
            ans=call(proc,2,data)
            if ans[16:]!=wanted:
                from struct import unpack
                x=unpack(f"<{m*n}f",ans[16:])
                y=unpack(f"<{m*n}f",wanted)
                assert x==y, (mode,m,k,n,next((i,u,v) for i,(u,v) in enumerate(zip(x,y)) if u!=v))
            call(proc,2,data[:-1],4)
            call(proc,2,data+bytes(1),4)
            if widths==[3] and book is book8:
                # r=1, three live reference bytes, then a zero pad byte.
                for pos in (-4,-3,-2,-1):
                    bad=bytearray(book)
                    bad[pos]|=1
                    call(proc,2,head+bad+corr+right,4)
                bad=bytearray(book)
                bad[4:8]=words(9<<16|3)
                call(proc,2,head+bad+corr+right,4)
        if version>=30:
            call(proc,2,words(83)+data[4:],4)
        # Confirm that vector length did not leak into scalar arithmetic.
        ident=words(0,2,2,2,1,0)+pack("<8f",1,2,3,4,1,2,3,4)
        assert call(proc,2,ident)[16:]==pack("<4f",7,10,15,22)
        print("verified ref8 and ref16",m,k,n,"groups",len(widths),flush=True)
    verify_patch8.checked=True
