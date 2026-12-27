"""Active rank5 atoms, with the two half tables arranged on a cycle.

python3 -B check.py
The independent reference is an absolute 128-bit support per old rank.
"""
from collections import Counter
from random import Random
from struct import pack, unpack_from

N = 14
S = [128*i//N for i in range(N+1)]
W = [S[i+1]-S[i] for i in range(N)]
K = [24-W[(i+1)%N]-W[(i+2)%N] for i in range(N)]
R = [k-1 for k in K]
L = [w-r for w,r in zip(W,R)]
ORDER = [3*j % N for j in range(N)]
REG = [(i+i//7)*512 for i in range(N)]
END = [8192 + 129*i - 80*(2*(i//7)+min(2,max(0,i%7-4))) for i in range(N)]
ZERO = (0,0,0,0)

assert W == [9,9,9,9,9,9,10]*2
assert K == [6,6,6,6,5,5,6]*2
assert L == [4,4,4,4,5,5,5]*2
assert len(set(ORDER)) == N


def add(a,b):
    return tuple(x+y for x,y in zip(a,b))


def support_bits(x):
    while x:
        bit = x & -x
        yield bit.bit_length()-1
        x ^= bit


def direct(mask,b):
    s = ZERO
    for i in support_bits(mask):
        s = add(s,b[i])
    return s


def all_atoms():
    # Independent old-rank support and the two local 5-bit numbers.
    atoms = [None]*9678
    coords = [None]*9678
    buckets = {}
    for i in range(N):
        j = (i+3)%N
        bucket = []
        for m in range(1 << W[i]):
            idx = REG[i]+m
            x, y = m & ((1 << L[i])-1), m >> L[i]
            atoms[idx] = m << S[i]
            coords[idx] = (x,y)
            bucket.append(idx)
        buckets[i,0] = bucket
        bucket = []
        for a in range(1,K[i]):
            for h in range(1 << (a-1)):
                for t in range(1,1 << (K[i]-a)):
                    idx = END[i] + len(bucket)
                    left = (2*h+1) << (W[i]-a)
                    atoms[idx] = (left << S[i]) | (t << S[j])
                    x,y = (2*h+1) << (R[i]-a), t
                    if y >= 1 << L[j]:
                        assert i % 7 in (0,6) and K[i] == 6 and a == 1 and x == 16
                        x, y = 0, t-16
                    assert x < 1 << R[i] and y < 1 << L[j]
                    coords[idx] = x,y
                    bucket.append(idx)
        assert len(bucket) == (49 if K[i] == 5 else 129)
        buckets[i,1] = bucket
    assert all(a is not None for a in atoms)
    assert len(set(atoms)) == 9665
    assert all(0 <= x < 32 and 0 <= y < 32 for x,y in coords)
    assert atoms[8212] == sum(1 << r for r in (8,27,29,31)) and coords[8212] == (0,5)
    assert atoms[8734] == sum(1 << r for r in (43,44,64,66)) and coords[8734] == (12,5)
    return atoms,coords,buckets


ATOMS,COORDS,BUCKET = all_atoms()


def rank5(cols):
    # Same rotation and rank order as internal/indexpanel/offsets.go.
    p = sorted(cols)
    x = next(v for h,v in enumerate(p) if ((v-p[h-1]) & 127) >= 105)
    mask = sum(1 << ((r-x) & 127) for r in p)
    assert mask < 1 << 24 and mask.bit_count() == 16
    i = ((x+1)*14-1) >> 7
    t = x-S[i]
    v = mask << t
    head = v & ((1 << W[i])-1)
    v >>= W[i]
    ids = []
    for d in (1,2):
        j = (i+d)%N
        ids.append(REG[j] + (v & ((1 << W[j])-1)))
        v >>= W[j]
    if v:
        a = W[i]-t
        before = ((a-1) << (K[i]-1)) - (1 << (a-1)) + 1
        h = head >> (t+1)
        ids.append(END[i]+before+h*((1 << (K[i]-a))-1)+v-1)
    else:
        ids.append(REG[i]+head)
    union = 0
    for idx in ids:
        assert not union & ATOMS[idx]
        union |= ATOMS[idx]
    assert union == sum(1 << r for r in p)
    return ids


def compile_plan(requested):
    # All temporary structures in this function are discarded after A packing.
    # The persistent data are 28 counts, the local pairs, and five bytes/row.
    used = set(requested)
    z = int(any(ATOMS[idx] == 0 for idx in used))
    ordinary = z + sum(idx < 8192 and ATOMS[idx] != 0 for idx in used)
    mapping = {idx:0 for idx in used if ATOMS[idx] == 0}
    cursors = [z,ordinary]
    counts, pairs = [], bytearray()
    for i in ORDER:
        for edge in (0,1):
            size, special = 0, False
            for idx in BUCKET[i,edge]:
                if idx not in used or ATOMS[idx] == 0:
                    continue
                x,y = COORDS[idx]
                if edge and x == 0:
                    special = True
                # A little-endian uint16 holds two scaled byte offsets.
                pairs.extend((8*x,8*y))
                mapping[idx] = cursors[edge]
                cursors[edge] += 1
                size += 1
            counts.append(size | (int(special) << 15))
    counts[0] |= z << 15
    info = pack('<28H',*counts) + pairs
    u = cursors[1]
    assert cursors[0] == ordinary and len(info) == 56+2*(u-z)
    assert set(mapping) == used
    assert set(mapping.values()) == set(range(u))
    assert ordinary <= 8179 and u <= 9665
    assert all(mapping[idx] < 8192 for idx in used if idx < 8192)
    return info,mapping


def pack_rows(rows):
    ranks = [rank5(cols) for cols in rows]
    info,remap = compile_plan(idx for row in ranks for idx in row)
    codes = bytearray()
    for ids in ranks:
        a,b,c = (remap[r] for r in ids)
        assert a < 8192 and b < 8192 and c < 16384
        codes.extend((a | b << 13 | c << 26).to_bytes(5,'little'))
    return info,codes,remap


def half(b,begin,w):
    out = [ZERO]
    adds = 0
    for t in range(w):
        single = b[begin+t]
        out += [single] + [add(u,single) for u in out[1:]]
        adds += (1 << t)-1
    assert len(out) == 1 << w
    return out,adds


def fill(info,b,keep):
    # No recourse to the old ranks, used set, or per-row codes.
    header = unpack_from('<28H',info)
    counts = [x & 0x7fff for x in header]
    z = header[0] >> 15
    ordinary = z + sum(counts[::2])
    u = z + sum(counts)
    table = [None]*u
    if z:
        table[0] = ZERO
    cursor = [z,ordinary]
    stats = Counter()
    off = 56
    left,delta = half(b,S[0],L[0])
    stats['half_adds'] += delta
    retained = left if keep else None
    for loop,i in enumerate(ORDER):
        j = (i+3)%N
        right,delta = half(b,S[i]+L[i],R[i])
        stats['half_adds'] += delta
        for edge in (0,1):
            h = 2*loop + edge
            if not edge:
                a,bucket = left,right
            else:
                if j == 0 and keep:
                    left = retained
                else:
                    left,delta = half(b,S[j],L[j])
                    stats['half_adds'] += delta
                if header[h] >> 15:
                    assert i%7 in (0,6)
                    right[0] = add(b[S[i+1]-1],b[S[j]+4])
                    stats['special_adds'] += 1
                a,bucket = right,left
            live = len(a)+len(bucket)
            if keep and a is not retained and bucket is not retained:
                live += len(retained)
            stats['scratch'] = max(stats['scratch'],live)
            for _ in range(counts[h]):
                x,y = info[off] >> 3, info[off+1] >> 3
                off += 2
                assert x < len(a) and y < len(bucket)
                assert table[cursor[edge]] is None
                table[cursor[edge]] = add(a[x],bucket[y])
                if edge and x == 0:
                    assert header[h] >> 15
                    stats['special_pairs'] += 1
                if y == 0 or (not edge and x == 0):
                    stats['copy_possible'] += 1
                cursor[edge] += 1
                stats['emit_adds'] += 1
    assert off == len(info) and cursor == [ordinary,u]
    assert all(v is not None for v in table)
    assert stats['half_adds'] == (548 if keep else 559)
    assert stats['scratch'] == (80 if keep else 64)
    assert stats['emit_adds'] == u-z and stats['special_adds'] <= 4
    return table,stats


def verify_plan(info,remap,b):
    results = []
    for keep in (True,False):
        table,cost = fill(info,b,keep)
        for idx,addr in remap.items():
            assert table[addr] == direct(ATOMS[idx],b)
        results.append((table,cost))
    assert results[0][0] == results[1][0]
    return results[0]


def run():
    rng = Random(20481)
    b = [(-128,127,(r*101+17)%256-128,rng.randrange(-128,128)) for r in range(128)]
    b2 = [tuple(rng.randrange(-128,128) for _ in range(4)) for r in range(128)]
    info,remap = compile_plan(range(9678))
    all_values,cost = verify_plan(info,remap,b)
    assert len(all_values) == 9665 and len(info) == 56+2*9664
    assert cost['special_adds'] == 4 and cost['special_pairs'] == 64
    print("all old ranks", len(remap), "unique",len(all_values), "cost",dict(cost))
    witnesses = []
    for i in range(N):
        mid = [(i+t)%N for t in (1,2)]
        central = [x for j in mid for x in range(S[j],S[j+1])]
        for eid in BUCKET[i,1]:
            outer = list(support_bits(ATOMS[eid]))
            cols = outer + central[:16-len(outer)]
            assert rank5(cols)[2] == eid
            witnesses.append(cols)
    assert len(witnesses) == 1486
    sample = []
    for x in range(128):
        sample.append([(x+t)%128 for t in range(16)])
        for _ in range(7):
            sample.append([x]+[(x+t)%128 for t in rng.sample(range(1,24),15)])
    for label,rows in [('same',[list(range(16))]*128),
                       ('no-zero',[list(range(7,23))]),
                       ('all-ends',witnesses), ('sample',sample)]:
        meta,codes,mapping = pack_rows(rows)
        for rhs in (b,b2):
            table,cost = verify_plan(meta,mapping,rhs)
            for i,cols in enumerate(rows):
                word = int.from_bytes(codes[5*i:5*i+5],'little')
                a,d,e = word & 8191, (word >> 13) & 8191, word >> 26
                assert add(add(table[a],table[d]),table[e]) == direct(sum(1 << j for j in cols),rhs)
        if label == 'same':
            assert len(table) == 3 and len(meta) == 60 and not cost['special_adds']
        if label == 'no-zero':
            assert len(table) == 3 and len(meta) == 62
        if label == 'all-ends':
            assert cost['special_pairs'] == 64
        print(label, "rows", len(rows), "U",len(table),"plan",len(meta),
              "right80", 8*(len(table)+80), "right64",8*(len(table)+64),
              "80+plan",8*(len(table)+80)+len(meta), "stats",dict(cost))
    print("all checks passed")


if __name__ == '__main__':
    run()
