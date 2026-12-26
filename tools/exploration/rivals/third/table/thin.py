"""Optional sparse-half packing with the same 56-byte header as check.py."""
from collections import Counter
from functools import reduce
from operator import or_
from random import Random
from struct import pack,unpack_from
import check as c


def owners(i, edge):
    return (2*i+1, 2*((i+3)%c.N)) if edge else (2*i,2*i+1)


def compress(old):
    prev = unpack_from('<28H',old)
    used = [set() for _ in range(28)]
    raw = []
    for s,i in enumerate(c.ORDER):
        for edge in (0,1):
            left,right = owners(i,edge)
            for _ in range(prev[2*s+edge] & 0x7fff):
                offset = 56 + 2*len(raw)
                x,y = old[offset] >> 3, old[offset+1] >> 3
                if x:
                    used[left].add(x)
                if y:
                    used[right].add(y)
                raw.append((left,x,right,y))
    active = [reduce(or_,v,0) for v in used]
    single = [len(v) <= 1 for v in used]
    head = []
    for s,i in enumerate(c.ORDER):
        a,b = prev[2*s:2*s+2]
        assert (a & 0x7fff) < 1024 and (b & 0x7fff) < 256
        head.extend((a | (active[2*i] << 10),
                     b | (active[2*i+1] << 8) |
                     (single[2*i] << 13) | (single[2*i+1] << 14)))
    def shrink(idx,m):
        if single[idx]:
            return int(m != 0)
        return sum(((m >> h) & 1) << k for k,h in enumerate(c.support_bits(active[idx])))
    out = bytearray(pack('<28H',*head))
    for a,x,b,y in raw:
        out.extend((8*shrink(a,x),8*shrink(b,y)))
    assert len(out) == len(old)
    return out


def fill(info,b,keep):
    header = unpack_from('<28H',info)
    counts, by_block = [], {}
    for s,i in enumerate(c.ORDER):
        m,e = header[2*s:2*s+2]
        counts.extend((m & 1023,e & 255))
        by_block[i] = (((m >> 10) & 31, (e >> 13) & 1),
                       ((e >> 8) & 31, (e >> 14) & 1))
    z = header[0] >> 15
    total = z + sum(counts)
    dest = [None]*total
    if z:
        dest[0] = c.ZERO
    pos = [z,z+sum(counts[::2])]
    stats = Counter()
    def make(i,side):
        mask,single = by_block[i][side]
        begin = c.S[i]+(c.L[i] if side else 0)
        assert mask < (1 << (c.R[i] if side else c.L[i]))
        if not mask:
            stats['empty'] += 1
            return [c.ZERO]
        if single:
            stats['single'] += 1
            stats['half_adds'] += mask.bit_count()-1
            return [c.ZERO,c.direct(mask << begin,b)]
        vals = [b[begin+h] for h in c.support_bits(mask)]
        table,adds = c.half(vals,0,len(vals))
        stats['half_adds'] += adds
        return table
    left = make(0,0)
    first = left if keep else None
    off = 56
    for s,i in enumerate(c.ORDER):
        j = (i+3)%c.N
        right = make(i,1)
        for edge in (0,1):
            h = 2*s+edge
            if edge:
                left = first if j == 0 and keep else make(j,0)
                if header[h] >> 15:
                    right[0] = c.add(b[c.S[i+1]-1],b[c.S[j]+4])
                    stats['special_adds'] += 1
                a,d = right,left
            else:
                a,d = left,right
            scratch = len(a)+len(d)
            if keep and a is not first and d is not first:
                scratch += len(first)
            stats['scratch'] = max(stats['scratch'],scratch)
            for _ in range(counts[h]):
                x,y = info[off] >> 3, info[off+1] >> 3
                off += 2
                dest[pos[edge]] = c.add(a[x],d[y])
                pos[edge] += 1
                stats['emit_adds'] += 1
    assert off == len(info) and all(val is not None for val in dest)
    assert stats['half_adds'] <= (548 if keep else 559)
    assert stats['scratch'] <= (80 if keep else 64)
    return dest,stats


def run():
    rng = Random(709)
    b = [(-128,127,rng.randrange(-128,128),rng.randrange(-128,128)) for _ in range(128)]
    for label,ids in [
        ('all',list(range(9678))),
        ('repeated',c.rank5(range(16))*128),
        ('virtual', [c.END[0]+15]),
        ('zero',c.REG),
        ('one regular', [c.REG[2]+78]),
        ('mixed',[i for i in range(9678) if i%79 == 0]),
        ('random',[rng.randrange(9678) for _ in range(85)])]:
        old,index = c.compile_plan(ids)
        compressed = compress(old)
        costs = []
        for keep in (True,False):
            expected,_ = c.fill(old,b,keep)
            got,stats = fill(compressed,b,keep)
            assert got == expected
            for rank,offset in index.items():
                assert got[offset] == c.direct(c.ATOMS[rank],b)
            costs.append(stats['half_adds']+stats['special_adds']+stats['emit_adds'])
        if label == 'repeated':
            assert costs[0] == 14
        if label == 'zero':
            assert costs == [0,0]
        print(label,'plan',len(compressed),'adds80/64',costs)
    print("all sparse-half checks passed")


if __name__ == '__main__':
    run()
