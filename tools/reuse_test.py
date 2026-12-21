"""Retain the left dictionary only after a completed, matching request."""
from struct import pack
from zlib import crc32

from patch16_test import matrices
from quad_test import words

KEEP = 0x31554146


def verify_keep(call, proc):
    m, k, n = 5, 129, 13
    book, corr, _, coded, expected = matrices(m, [65, 64], n, True)
    left = words(len(book), len(corr)//8)+book+corr
    head = words(54, m, k, n, 1, 0)
    original = head+left+coded
    old = crc32(original)
    off = 24+len(left)
    ack0 = lambda prev, new: words(KEEP, new, prev, 0)
    def keep(prev, new, size, width):
        return [KEEP, new, prev, size, off, 54, m, k, width, crc32(left)]
    def cmd(data, err=0):
        return call(proc, 2, data, err)
    def frame(data, key, start=0):
        for pos in range(start,len(data),4064):
            end = min(pos+4064,len(data))
            sent = words(18,key,len(data),pos)+data[pos:end]
            assert cmd(sent) == words(key,end)
    def check(key, want):
        answer = cmd(words(19,key))
        assert len(answer)==24 and answer[16:]==words(len(want),key)
        assert cmd(words(19,key))==answer
        assert cmd(words(20,key,0,len(want))) == words(key,0)+want
    # Re-encode a one-column B = 0 using 24-bit records.
    # Build it independently from the Go encoder.
    from quad_test import records
    zero = b"".join(b"".join(records([0]*x)) for x in (64,1,64))
    second = words(54,m,k,1,1,0)+left+zero
    new = crc32(second)
    args = keep(old,new,len(second),1)
    assert cmd(words(*args))==ack0(old,new)
    frame(original,old)
    # Original upload alone is insufficient.
    assert cmd(words(*args))==ack0(old,new)
    check(old,expected)
    cmd(words(*args[:-1]),4)
    for i,bad in ((3,off),(3,129*(1<<20)+1),(4,0),(4,len(second)),(5,29),
                  (6,0),(7,8193),(8,0),(8,8193)):
        x=args.copy(); x[i]=bad
        cmd(words(*x),4)
    for i,bad in ((2,old^1),(4,off-1),(5,53),(6,m+1),(7,k+1),(9,crc32(left)^1)):
        x=args.copy(); x[i]=bad
        assert cmd(words(*x))==ack0(x[2],new)
        check(old,expected)
    for _ in range(2):
        assert cmd(words(*args))==words(KEEP,new,old,off)
    cmd(words(19,old),4)
    cmd(words(19,new),4)
    cmd(words(20,new,0,4),4)
    cmd(words(18,new,len(second),off+1)+zero[1:],4)
    frame(second,new,off)
    assert cmd(words(*args))==ack0(old,new)
    check(new, bytes(m*4))
    # Identical adjacent tiles can have exactly the same CRC.
    same=keep(new,new,len(second),1)
    assert cmd(words(*same))==words(KEEP,new,new,off)
    frame(second,new,off)
    check(new, bytes(m*4))
    # Grow the right side again, then invalidate through a non-stream call.
    back=keep(new,old,len(original),n)
    assert cmd(words(*back))==words(KEEP,old,new,off)
    frame(original,old,off)
    check(old,expected)
    assert cmd(words(0,1,1,1,1,0)+pack('<2f',2,3))[16:]==pack('<f',6)
    assert cmd(words(*args))==ack0(old,new)
    print('verified retained left, stale data, lost acknowledgement, column tails, and invalidation',flush=True)


def verify_panel_keep(call,proc):
    from quad_test import panels
    # The first word of A is deliberately zero. Mode 50 has a computed
    # prefix size, no length field. Exercise both partial K and row padding.
    for mode in (50,51):
        m,k=3,5
        a=list(range(m*k))
        x,xc=panels(a,m,k,k,1)
        left=x if mode==50 else words(len(xc))+xc
        start=24+len(left)
        def request(n):
            b=[i%7-3 for i in range(k*n)]
            raw,coded=panels(b,n,k,1,n)
            req=words(mode,m,k,n,1,0)+left+(raw if mode==50 else coded)
            expected=pack(f"<{m*n}f",*(sum(a[i*k+p]*b[p*n+j] for p in range(k))/64
                                       for i in range(m) for j in range(n)))
            return req,expected
        def cmd(data,err=0):
            return call(proc,2,data,err)
        def run(pair,pos):
            r,want=pair
            key=crc32(r)
            assert cmd(words(18,key,len(r),pos)+r[pos:])==words(key,len(r))
            assert cmd(words(19,key))[16:]==words(len(want),key)
            assert cmd(words(20,key,0,len(want)))==words(key,0)+want
            return key
        prev=run(request(9),0)
        nextpair=request(3)
        key=crc32(nextpair[0])
        args=[KEEP,key,prev,len(nextpair[0]),start,mode,m,k,3,crc32(left)]
        for idx in [4,6,7,9]+([3,8] if mode==50 else []):
            bad=args.copy()
            bad[idx]+=5
            assert cmd(words(*bad))==words(KEEP,key,prev,0)
        for _ in range(2):
            assert cmd(words(*args))==words(KEEP,key,prev,start)
        run(nextpair,start)
    print("verified panel4 and panel4-24 retained prefix, padding and changed width",flush=True)
