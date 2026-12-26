"""Reference packing of active plans as dense bitmaps or sparse pairs.

The verifier expands into a byte array for comparison. A direct fill can
consume the yielded pairs without materializing the expanded plan.
"""
from struct import unpack_from
from random import Random
import check as c


def layout(data, mixed):
    header = unpack_from('<28H',data)
    for s,i in enumerate(c.ORDER):
        for edge in (0,1):
            n = header[2*s+edge] & 0x7fff
            extent = (c.R[i]*(1 << c.R[i]) if edge else 1 << c.W[i]) // 8
            yield i,edge,n,extent,not mixed or extent < 2*n


def bit_number(i,edge,x,y):
    if not edge:
        return x | (y << c.L[i])
    if not x:
        assert i%7 in (0,6)
        x,y = 16,y+16
    a = c.R[i] - ((x & -x).bit_length()-1)
    h = x >> (c.R[i]-a+1)
    assert 0 < y < 1 << (c.K[i]-a)
    return ((a-1) << c.R[i]) + (h << (c.K[i]-a)) + y


def encode(info, mixed):
    result = bytearray(info[:56])
    p = 56
    for i,edge,n,size,use_bits in layout(info,mixed):
        if not use_bits:
            result.extend(info[p:p+2*n])
            p += 2*n
            continue
        word = 0
        for _ in range(n):
            idx = bit_number(i,edge,info[p] >> 3,info[p+1] >> 3)
            p += 2
            assert idx >= word.bit_length()
            word |= 1 << idx
        result.extend(word.to_bytes(size,'little'))
    assert p == len(info)
    assert len(result) <= 1312 and (not mixed or len(result) <= len(info))
    return result


def pairs(data,mixed):
    off = 56
    for i,edge,n,size,use_bits in layout(data,mixed):
        if not use_bits:
            for _ in range(n):
                yield data[off] >> 3,data[off+1] >> 3
                off += 2
            continue
        group = int.from_bytes(data[off:off+size],'little')
        off += size
        assert group.bit_count() == n
        for idx in c.support_bits(group):
            if not edge:
                yield idx & ((1 << c.L[i])-1), idx >> c.L[i]
                continue
            a = 1 + (idx >> c.R[i])
            b = idx & ((1 << c.R[i])-1)
            h = b >> (c.K[i]-a)
            t = b & ((1 << (c.K[i]-a))-1)
            assert t != 0
            x,y = (2*h+1) << (c.R[i]-a),t
            if y >= 1 << c.L[(i+3)%c.N]:
                assert x == 16 and i%7 in (0,6)
                x,y = 0,y-16
            yield x,y
    assert off == len(data)


def verify(label,info):
    lengths = []
    for mixed in (False,True):
        data = encode(info,mixed)
        test = bytearray(data[:56])
        for x,y in pairs(data,mixed):
            test.extend((x<<3,y<<3))
        assert test == info
        lengths.append(len(data))
    u = (len(info)-56)//2 + (unpack_from('<H',info)[0] >> 15)
    print(label,'U',u,'pairs/bitmap/mixed',len(info),*lengths,
          'mixed with right80',8*(u+80)+lengths[1])


if __name__ == '__main__':
    for label,ids in [('all',range(9678)),('zero',c.REG),
                      ('special',[c.END[0]+15]),('ends',range(8192,9678)),
                      ('sparse',range(0,9678,43)),('middle',range(0,9678,13))]:
        verify(label,c.compile_plan(ids)[0])
    witnesses = []
    for i in range(c.N):
        central = [x for j in ((i+1)%c.N,(i+2)%c.N) for x in range(c.S[j],c.S[j+1])]
        for eid in c.BUCKET[i,1]:
            outer = list(c.support_bits(c.ATOMS[eid]))
            witnesses.append(outer + central[:16-len(outer)])
    verify('all-ends witnesses',c.pack_rows(witnesses)[0])
    verify('repeated',c.pack_rows([list(range(16))]*128)[0])
    rng = Random(20481)
    for _ in range(128+4*128):
        rng.randrange(-128,128)
    sample = []
    for x in range(128):
        sample.append([(x+t)%128 for t in range(16)])
        sample.extend([x]+[(x+t)%128 for t in rng.sample(range(1,24),15)] for _ in range(7))
    verify('sample',c.pack_rows(sample)[0])
    print('all bitmap checks passed')
