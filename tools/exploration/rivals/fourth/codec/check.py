"""Independent finite checks of the codebooks, direct-order scatter and byte tails."""
import random

S14 = [(6,24),(10,20),(14,13),(15,17),(16,3),(17,13),(18,14),
       (21,6),(22,21),(23,11),(25,10),(26,25),(27,7),(31,28)]
P14 = [(0,24),(10,18),(8,11),(9,17),(22,5),(23,11),(18,14),
       (21,6),(16,19),(17,13),(31,12),(26,25),(27,7),(25,26)]
S16 = [(0,26),(2,3),(8,13),(3,25),(9,19),(11,14),(12,22),(15,22),
       (16,25),(17,11),(19,22),(25,28),(28,25),(23,12),(29,7),(31,26)]

def verify(book):
    n=len(book)
    for i,(c,m) in enumerate(book):
        winners=[j for j,(d,_) in enumerate(book) if ((d^c)&m)==0]
        assert winners==[i]
        assert m.bit_count()==min(t.bit_count() for t in range(32)
            if all(i==j or (c^d)&t for j,(d,_) in enumerate(book)))
    spare=[x for x in range(32) if x not in [c for c,_ in book]
        and sum(((c^x)&m)==0 for c,m in book)==1]
    assert not spare
    print(n,"planes",sum(m.bit_count() for _,m in book),
          "negative",sum(not(c&m) for c,m in book),
          "nonadjacent",sum(not(m&(m>>1)) for _,m in book))

def roundtrip(raw,book):
    n=len(book)
    m=len(raw)
    q,r=divmod(m,32)
    # For a 32-row complete block: 5 uint32s. Put the tail planes
    # at the very end, so all payloads start at bit 160*q.
    buf=0
    for i,(j,_) in enumerate(raw):
        start=(i//32)*160 if i<32*q else 160*q+27*m
        width=32 if i<32*q else r
        for b in range(5):
            buf|=((book[j][0]>>b)&1)<<(start+b*width+i%32)
    for i,(_,payload) in enumerate(sorted(raw,key=lambda x:x[0])):
        buf|=payload<<(160*q+27*i)
    assert 160*q+27*m+5*r==32*m
    buf=int.from_bytes(buf.to_bytes(4*m,'little'),'little')
    out=[None]*m
    index=0
    for j,(code,mask) in enumerate(book):
        for chunk in range(q+bool(r)):
            w=32 if chunk<q else r
            start=chunk*160 if chunk<q else 160*q+27*m
            good=(1<<w)-1
            for b in range(5):
                if mask>>b&1:
                    v=buf>>(start+w*b)
                    good&=v if code>>b&1 else ~v
            while good:
                t=good&-good
                i=32*chunk+t.bit_length()-1
                payload=(buf>>(160*q+27*index))&((1<<27)-1)
                assert out[i] is None
                out[i]=(j,payload)
                index+=1
                good^=t
    assert index==m and out==raw

def run():
    rng=random.Random(1703)
    for b in (S14,P14,S16):
        # Translate so that only the first stage has entirely negative literals.
        b=[(c^b[0][0],m) for c,m in b]
        verify(b)
        for n in range(97):
            roundtrip([(rng.randrange(len(b)),rng.randrange(1<<27)) for _ in range(n)],b)
            roundtrip([(n%len(b),(1<<27)-1)]*n,b)
        for j in range(len(b)):
            roundtrip([(j,0)]*65,b)
    print("all tails, repeated labels, shuffled stages and full 27-bit payloads passed")
if __name__=="__main__":run()
