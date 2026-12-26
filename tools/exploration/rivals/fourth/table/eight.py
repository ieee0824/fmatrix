"""Independent eight-position partition for at most 16 distinct starts.

Run after timing experiments: python3 -B eight.py
cap=1 -> 2304 bytes. cap=4 -> 4608 bytes. Both retain 4-byte words.
"""
from random import Random
from collections import Counter

BIAS=2048*sum(1<<(12*k) for k in range(4))
MASK=(1<<48)-1


def groups(starts,rotation,cap):
    assert 1<=len(starts)<=16 and cap in (1,4)
    bins=[[] for _ in range(16)]
    for x in starts:
        j,t=divmod((x-rotation)&127,8)
        bins[j].append(t)
    start=next(((j+1)%16 for j,ts in enumerate(bins) if not ts),0)
    table=[]
    for k in range(16):
        j=(start+k)%16
        ts=sorted(bins[j])
        for p in range(0,len(ts),cap):
            table.append((j,ts[p:p+cap]))
    assert len(table)<=16
    return table


def score(starts,rot,cap):
    tabs=groups(starts,rot,cap)
    active={j for j,_ in tabs}
    b=len(active)
    runs=sum(((j-1)%16 not in active) for j in active)
    d=b+runs if b<16 else 17
    return 134*d+128*len(starts)+b,len(tabs),d,b


def choose(starts,cap):
    return min((score(starts,r,cap),r) for r in range(8))


def encode(rows,cap):
    starts={x for x,cols in rows}
    best,rot=choose(starts,cap)
    info=sum(1<<x for x in starts).to_bytes(16,'little')+bytes([rot])
    route={}
    for tag,(j,ts) in enumerate(groups(starts,rot,cap)):
        for q,t in enumerate(ts):
            route[(rot+8*j+t)&127]=tag,q,t
    words=[]
    for x,cols in rows:
        tag,q,t=route[x]
        m=sum(1<<((i-x)&127) for i in cols)
        assert m&1 and m<1<<24 and m.bit_count()==16
        u=(m>>(8-t))&255
        v=(m>>(16-t))&255
        a=u^255 if u&128 else u
        d=v^255 if v&128 else v
        k=7-t
        outside=((m>>1)&((1<<k)-1))|((m>>(24-t))<<k)
        e=(q<<7)|outside
        assert max(a,d,outside)<128 and e<512
        words.append(a|(d<<8)|(e<<17)|((u>>7)<<26)|((v>>7)<<27)|(tag<<28))
    return info,words,best


def run(info,words,b,cap):
    starts={x for x in range(128) if (info[x//8]>>(x%8))&1}
    rot=info[16]
    slots=256+128*cap
    buf=bytearray(6*slots)
    out=[None]*len(words)
    stats=Counter()
    def src(i):
        return sum(v<<(12*k) for k,v in enumerate(b[(rot+i)&127]))
    def put(i,v):
        assert 0<=i<slots
        at=4*(i+i//2)
        shift=(i&1)*16
        raw=int.from_bytes(buf[at:at+8],'little')
        packed=(raw&~(MASK<<shift))|((v&MASK)<<shift)
        buf[at:at+8]=packed.to_bytes(8,'little')
    def get(i):
        assert 0<=i<slots
        at=4*(i+i//2)
        val=(int.from_bytes(buf[at:at+8],'little')>>((i&1)*16))&MASK
        return (val^(1<<47))-(1<<47)
    def subtree(base,seed,loc,factor):
        put(base,seed)
        assert len(loc)==7
        for z,x in enumerate(loc):
            inc=factor*src(x)
            for u in range(1<<z):
                put(base+(1<<z)+u,get(base+u)+inc)
            stats['adds']+=1<<z
    def center(i):
        total=sum(src(8*i+k) for k in range(8))
        stats['adds']+=7
        stats['D']+=1
        subtree((i&1)*128,total,range(8*i,8*i+7),-2)
    prev=None
    for tag,(j,ts) in enumerate(groups(starts,rot,cap)):
        a=128*((j+1)&1)
        d=128*((j+2)&1)
        if prev!=j:
            if prev is None or (prev+1)%16!=j:
                center(j+1)
            center(j+2)
            root=((get(a)+get(d)+1)>>1)+BIAS
            stats['adds']+=1
            stats['bins']+=1
        for q,t in enumerate(ts):
            pos=8*j+t
            free=list(range(pos+1,8*j+8))+list(range(8*j+24,8*j+24+t))
            subtree(256+128*q,root+src(pos),free,1)
            stats['adds']+=1
        for p,word in enumerate(words):
            if word>>28!=tag:
                continue
            assert out[p] is None
            one=get(a+(word&255))
            two=get(d+((word>>8)&511))
            v=get(256+((word>>17)&511))
            x=(one if (word>>26)&1 else -one)+(two if (word>>27)&1 else -two)
            result=v+(x>>1)
            out[p]=tuple(((result>>(12*k))&4095)-2048 for k in range(4))
        stats['tags']+=1
        prev=j
    assert len(buf)==6*slots and all(v is not None for v in out)
    got=(stats['adds'],stats['tags'],stats['D'],stats['bins'])
    assert got==score(starts,rot,cap) and got[0]<=397*len(starts)
    return out


if __name__=='__main__':
    rng=Random(488)
    cases=[{38},{0,1,125,126,127},{126,0,2,5,10},{0,9,18,27,36},
           {0,18,36,64,91},{115,121,125,1,8},set(range(0,128,8)),set(range(16))]
    cases.extend(set(rng.sample(range(128),n)) for n in range(1,17))
    for xs in cases:
        rows=[]
        for x in sorted(xs):
            seqs=[range(1,16),range(9,24)]+[rng.sample(range(1,24),15) for _ in range(8)]
            rows.extend((x,[x]+[(x+d)&127 for d in seq]) for seq in seqs)
        rng.shuffle(rows)
        rhs=[[(127,-128,rng.randrange(-128,128),127 if i%2 else -128) for i in range(128)],
             [tuple(rng.randrange(-128,128) for _ in range(4)) for i in range(128)]]
        for cap in (1,4):
            info,words,best=encode(rows,cap)
            assert len(info)==17 and all(w<1<<32 for w in words)
            for b in rhs:
                expect=[tuple(sum(b[i][j] for i in cols) for j in range(4)) for x,cols in rows]
                assert run(info,words,b,cap)==expect
            if len(xs)<=5:
                assert best[0]<=1985
            print('starts',sorted(xs),'cap',cap,'rotation',info[16],'cost/tags/D/bins',best)
    print('all eight-position checks passed')
