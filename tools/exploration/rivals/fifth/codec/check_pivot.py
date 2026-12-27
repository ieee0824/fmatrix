"""Check the affine lower bound witnesses and one omitted column."""
from math import comb

def widths(k,q):
    return [k//q+int(i<k%q) for i in range(q)]

def masks(k):
    # Every pair can be exchanged keeping fifteen other positions.
    for i in range(k):
        for j in range(i+1,k):
            fixed=[u for u in range(k) if u!=i and u!=j][:15]
            yield sum(1<<s for s in fixed+[i])
            yield sum(1<<s for s in fixed+[j])
    yield (1<<16)-1
    yield ((1<<16)-1)<<(k-16)
    for i in range(k):
        yield sum(1<<((i+2*s)%k) for s in range(16)) if k==32 else sum(1<<((i+s)%k) for s in range(16))

def right(k):
    return [(-128 if i%3 else 127,127 if i%2 else -128,(19*i)%256-128,127-(i*77)%256)
            for i in range(k)]

def check(k,q):
    b=right(k)
    p=b[-1]
    rv=[tuple(u-v for u,v in zip(row,p)) for row in b[:-1]]
    tables=[]
    pos=0
    for j,w in enumerate(widths(k-1,q)):
        t=[tuple(16*v if not j else 0 for v in p)]
        for row in rv[pos:pos+w]:
            t+=[tuple(x+y for x,y in zip(z,row)) for z in t]
        assert all(-32768<=x<=32767 for entry in t for x in entry)
        tables.append(t)
        pos+=w
    assert pos==k-1
    n=0
    for m in masks(k):
        assert m.bit_count()==16
        expected=tuple(sum(row[c] for i,row in enumerate(b) if m>>i&1) for c in range(4))
        got=[0]*4
        for t,w in zip(tables,widths(k-1,q)):
            v=t[m&((1<<w)-1)]
            for i,x in enumerate(v):got[i]+=x
            m>>=w
        assert tuple(got)==expected
        n+=1
    print(k,q,"ordinary",sum(1<<w for w in widths(k,q)),"pivot",sum(map(len,tables)),"tested",n)

def count():
    for k in (28,32):
        for q in (3,4,5):check(k,q)
    for k in (28,32):
        n=comb(k,16)
        print("support count",k,n,"minimum bits",(n-1).bit_length())
    assert 5*comb(23,15)==2451570
    assert comb(27,15)>1<<24
    assert comb(8,4)>1<<6
    assert comb(11,9)+comb(11,6)>1<<9
    assert max(comb(12,16-w)+comb(12,w) for w in range(16))==1012

if __name__=="__main__":count()
