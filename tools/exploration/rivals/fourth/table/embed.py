"""Optional 17-byte plan embedded in the otherwise unused rank bit."""
import check as c
from random import Random


def hole(tag):
    phase=tag if tag<14 else (5 if tag==14 else 12)
    return 16 if c.S[phase]==18 else 25


def pack(words,info):
    meta=int.from_bytes(info,'little')
    out=bytearray()
    for i,w in enumerate(words):
        if i<136:
            p=hole(w>>28)
            assert not (w>>p)&1
            w=(w&~(1<<27))|(((w>>27)&1)<<p)|(((meta>>i)&1)<<27)
        out.extend(w.to_bytes(4,'little'))
    n=max(136-len(words),0)
    out.extend((meta>>len(words)).to_bytes((n+7)//8,'little'))
    assert len(out)==4*len(words)+(n+7)//8
    return out


def unpack(data,n):
    info=int.from_bytes(data[4*n:],'little')<<n
    words=[]
    for i in range(n):
        w=int.from_bytes(data[4*i:4*i+4],'little')
        if i<136:
            p=hole(w>>28)
            info|=((w>>27)&1)<<i
            w=(w&~((1<<27)|(1<<p)))|(((w>>p)&1)<<27)
        words.append(w)
    return words,info.to_bytes(17,'little')


if __name__=='__main__':
    rng=Random(189)
    for n in (1,7,8,9,64,127,128,129,135,136,137,256,500):
        for cfg in (0,63,64,128,192,255):
            starts={x%128 for x in range(n)}
            info=c.plan(starts,cfg)
            rows=[(x%128,[x%128]+[(x+j)%128 for j in rng.sample(range(1,24),15)]) for x in range(n)]
            words=c.encode(rows,info)
            data=pack(words,info)
            assert unpack(data,n)==(words,info)
    print('embedded metadata, lengths 1..500: 78 cases passed')
