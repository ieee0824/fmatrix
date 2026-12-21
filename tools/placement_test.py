"""Compare four 32-byte line offsets in RAM without PMU or USB."""
from zlib import crc32

from patch16_test import matrices
from quad_test import words

OP = 0x31504D46


def verify_placement(call, proc):
    m, k, n = 17, 67, 13
    book, corr, _, coded, expected = matrices(m, [64,3], n, True)
    data = words(54,m,k,n,1,0,len(book),len(corr)//8)+book+corr+coded
    for pos in range(0,len(data),4064):
        end=min(pos+4064,len(data))
        assert call(proc,2,words(16,1,pos)+data[pos:end])==words(end)
    checks = set()
    for layout in (0,1,2,3,3,2,1,0):
        req = words(OP,1,len(data),1,0,layout)
        r = call(proc,2,req)
        assert r[16:]==expected
        checks.add(r[4:16])
        assert call(proc,2,words(OP,1,len(data),1,1,layout))[4:]==r[4:16]
    assert len(checks)==1
    good=[OP,1,len(data),1,0,3]
    for i,value in ((1,8),(1,0),(2,len(data)-1),(3,0),(4,3),(5,4)):
        bad=good.copy();bad[i]=value
        call(proc,2,words(*bad),4)
    call(proc,2,words(*good[:-1]),4)
    assert call(proc,2,words(17,1,len(data),1,0))[16:]==expected
    print("verified all four input/output offsets, CRC %08x and rejected invalid requests" % crc32(expected),flush=True)
