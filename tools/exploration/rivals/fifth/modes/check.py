"""Fixed 16 of 28/32. Three lookups with optional P, no external dependencies."""
from random import Random
from math import comb
from itertools import combinations_with_replacement
UNIT=sum(1<<(12*i) for i in range(4))
MOD=1<<48
MASK=MOD-1

def linear(x):
    return sum(v<<(12*i) for i,v in enumerate(x))
def part(seq,m):
    return sum(v for j,v in enumerate(seq) if m>>j&1)
def gray(t):return t^(t>>1)
def invgray(x):
    y=x
    while x:
        x>>=1;y^=x
    return y

def packed(addr,value,buf):
    assert 0<=addr<len(buf)//6
    buf[addr*6:addr*6+6]=(value&MASK).to_bytes(6,'little')
def load(addr,buf):
    p=addr*6
    if addr&1:
        assert p>=2
        return int.from_bytes(buf[p-2:p+6],'little',signed=True)>>16
    assert p+8<=len(buf)
    q=int.from_bytes(buf[p:p+8],'little')&MASK
    return q-(MOD if q>>47 else 0)

def costs(n,k,w,pivot,fold):
    assert sum(w)+k+int(pivot)==n
    a,b,c=w
    assert min(w)>=1 and max(w)<=16
    d=(1<<(a-1))+(1<<(b-1))
    if fold:
        p=1<<c
        base=(n-1 if pivot else 0)+(a+b-2)+(d-2)+(2 if pivot else 1)
        adds=base+p*(1<<k)-1
        return d+p,adds
    d+=1<<(c-1)
    f=a+b+c
    base=(n-1 if pivot else 0)+(f-3)+(d-3)+(3 if pivot else 2)
    return d,base+(1<<k)-1

class Table:
    def __init__(self,n,k,w,pivot,fold,right):
        self.n=n;self.k=k;self.w=w;self.pivot=pivot;self.fold=fold
        self.f=sum(w)
        self.cut=3-int(fold)
        self.slots,self.expected=costs(n,k,w,pivot,fold)
        self.buf=bytearray(6*self.slots)
        self.count=0
        self.v=list(map(linear,right))
        self.pv=self.v[-1] if pivot else 0
        self.x=[v-self.pv for v in self.v[:n-int(pivot)]]
        self.count+=n-1 if pivot else 0
        self.tags=self.x[self.f:]
        self.c=16*self.pv+2048*UNIT
        self.tabs=[];self.odds=[];self.groups=[]
        ptr=off=0
        for i,width in enumerate(w[:self.cut]):
            seq=self.x[off:off+width];off+=width
            self.groups.append(seq)
            self.tabs.append(ptr)
            t=sum(seq);self.count+=width-1
            h=(t+1)//2
            self.odds.append(t&1)
            self.c+=h
            if pivot or i:self.count+=1
            packed(ptr,-h,self.buf)
            for b in range(width-1):
                bit=1<<b
                for u in range(bit):
                    v=load(ptr+u,self.buf)+seq[b]
                    assert -(1<<47)<=v<(1<<47)
                    packed(ptr+u+bit,v,self.buf)
                    self.count+=1
            for u in range(1<<width):
                high=1<<(width-1)
                v=load(ptr+(u if u<high else u^(2*high-1)),self.buf)
                if u>=high:v=~v if (t&1) else -v
                assert v+h==part(seq,u)
            ptr+=1<<(width-1)
        self.pbase=ptr
        self.tail=self.x[off:self.f]
        self.prev=0
        self.amask=(1<<self.f)-1
        self.c0=self.c
        assert ptr+(1<<len(self.tail) if fold else 0)==self.slots

    def stage(self,t):
        label=gray(t)
        if t:
            q=self.prev^label
            assert q.bit_count()==1
            delta=self.tags[q.bit_length()-1]
            self.c+=delta if label&q else -delta
            self.count+=1
        self.prev=label
        assert self.c==self.c0+part(self.tags,label)
        if self.fold:
            packed(self.pbase,self.c,self.buf)
            for b,v in enumerate(self.tail):
                bit=1<<b
                for u in range(bit):
                    packed(self.pbase+bit+u,load(self.pbase+u,self.buf)+v,self.buf)
                    self.count+=1
            for u in range(1<<len(self.tail)):
                assert load(self.pbase+u,self.buf)&MASK==(self.c+part(self.tail,u))&MASK
        return label

    def encode(self,row):
        out=0;off=0
        for width in self.w[:self.cut]:
            high=1<<(width-1)
            m=(row>>off)&(2*high-1)
            code=m if m<high else m^(high-1)
            out|=code<<off;off+=width
        if self.fold:out|=row&self.amask&~((1<<off)-1)
        label=(row>>self.f)&((1<<self.k)-1)
        return label,out

    def decode(self,word):
        code=word&self.amask
        vals=[]
        for width,b,p in zip(self.w,self.tabs,self.odds):
            high=1<<(width-1)
            v=load(b+(code&(high-1)),self.buf)
            if code&high:v=~v if p else -v
            vals.append(v)
            code>>=width
        if self.fold:
            vals.append(load(self.pbase+code,self.buf))
        assert len(vals)==3
        v=sum(vals)+(0 if self.fold else self.c)
        return tuple(((v>>(12*j))&4095)-2048 for j in range(4))

def trial(n,k,w,pivot,fold,rows,right,verbose=False):
    t=Table(n,k,w,pivot,fold,right)
    rec=[t.encode(row) for row in rows]
    order=sorted(range(len(rec)),key=lambda i:invgray(rec[i][0]))
    left=[(rec[i][0]<<t.f)|rec[q][1] for i,q in enumerate(order)]
    assert all(0<=v<(1<<(n-int(pivot))) for v in left)
    count=0
    for step in range(1<<k):
        tag=t.stage(step)
        for i,word in enumerate(left):
            if word>>t.f!=tag:continue
            got=t.decode(left[count]);count+=1
            expected=tuple(sum(right[j][c] for j in range(n) if rows[i]>>j&1) for c in range(4))
            assert got==expected,(n,k,w,pivot,fold,rows[i],got,expected)
    assert count==len(rows) and t.count==t.expected
    if verbose:print('n',n,'labels',1<<k,'widths',w,'pivot',pivot,'P',fold,'entries',t.slots,
                     'bytes',len(t.buf),'adds',t.count,'perrow',3-int(fold),'cases',count,flush=True)

CONFIGS=[
(28,4,(8,8,8),False,False),(32,4,(9,9,10),False,False),
(28,4,(7,8,8),True,False),(32,4,(9,9,9),True,False),
(28,4,(9,9,5),True,True),(32,4,(10,11,6),True,True),
(28,4,(8,9,6),True,True),(32,4,(10,10,7),True,True),
(28,4,(8,8,7),True,True),(32,4,(9,10,8),True,True),
(28,0,(9,9,9),True,True),(32,0,(10,11,10),True,True),
(28,0,(9,9,9),True,False),(32,0,(10,10,11),True,False),
(28,6,(7,7,7),True,False),(32,7,(8,8,8),True,False),
(28,6,(7,7,7),True,True),(32,7,(8,8,8),True,True),
]
def best():
    for n in (28,32):
        for p in (False,True):
            candidates=[]
            for k in range(0,11):
                for w in combinations_with_replacement(range(1,17),3):
                    if sum(w)+k+int(p)!=n:continue
                    entries,pre=costs(n,k,w,p,False)
                    candidates.append((pre,entries,k,w))
            print('best half',n,p,min(candidates))
        for k in (0,4):
            raw=set()
            for a in range(1,17):
                for b in range(a,17):
                    c=n-1-k-a-b
                    if not 1<=c<=16:continue
                    w=(a,b,c)
                    entries,pre=costs(n,k,w,True,True)
                    raw.add((entries,pre,w))
            pareto=[x for x in raw if not any(y[0]<=x[0] and y[1]<=x[1] and y[:2]!=x[:2] for y in raw)]
            print('P frontier',n,k,sorted(pareto))

if __name__=='__main__':
    best()
    rng=Random(20261226)
    for n,k,w,p,f in CONFIGS:
        rows=[((1<<16)-1)<<j for j in range(n-15)]
        rows+=[sum(1<<v for v in rng.sample(range(n),16)) for _ in range(150)]
        for tag in range(1<<k):
            for pivotbit in range(1+int(p)):
                need=16-tag.bit_count()-pivotbit
                if 0<=need<=sum(w):
                    rows.append(sum(1<<v for v in rng.sample(range(sum(w)),need)) |
                                (tag<<sum(w)) | (pivotbit<<(n-1)))
        rng.shuffle(rows)
        base=[tuple(rng.randrange(-128,128) for c in range(4)) for j in range(n)]
        trial(n,k,w,p,f,rows,base,True)
        bad=[(-128,127,-127,127) for j in range(n-1)]+[(127,-128,126,-128)]
        trial(n,k,w,p,f,rows,bad)
