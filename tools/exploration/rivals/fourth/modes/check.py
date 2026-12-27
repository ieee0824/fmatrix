"""Six-byte 3-lookup stream, 16 output labels. Standard library only."""
from random import Random
from math import comb
W=[9,10]+[9]*11+[10]
ST=[sum(W[:j]) for j in range(14)]
A=[7]*13+[6]
B=[23-w-a for w,a in zip(W,A)]
S=[W[j]+W[(j+1)%14] for j in range(14)]
F=[W[j]+A[j]-A[(j+1)%14] for j in range(14)]
U=sum(1<<(12*c) for c in range(4))
M=(1<<48)-1
def lin(x):return sum(v<<(12*k) for k,v in enumerate(x))
def take(seq,m):return sum(y for k,y in enumerate(seq) if m>>k&1)
def field(row,j):return (row>>ST[j%14])&((1<<W[j%14])-1)

def plans(j,even):
    # A list of batches. Each batch builds each h-block from an empty P.
    k=24-S[j];b=B[(j+1)%14]
    root=[(0,r) for r in range(1<<b)]
    groups=[None]
    for h in range(1,A[j]+1):
        groups.append([((1<<(h-1))+u,r) for u in range(1<<(h-1))
                       for r in range(1<<max(0,k-h))])
    # left bit 0 is the position immediately BEFORE the first central block.
    if j in (1,12):
        g2=groups[2]
        first=root+groups[1]
        if even:
            first.extend(x for x in g2 if x[0]&1)
            g2=[x for x in g2 if not x[0]&1]
        second=g2+sum(groups[3:],[])
        assert (len(first),len(second))==((152,152) if even else (144,160))
        return [first,second]
    return [root+sum(groups[1:],[])]

def reverse(x,w):return int(format(x,'0%db'%w)[::-1],2)
def outside(row,j):
    w=W[(j-1)%14]
    return reverse(field(row,j-1),w),field(row,j+2)

class Engine:
    def __init__(self,even,rhs):
        self.keep=104 if even else 96
        self.buffer=bytearray(b'\x1d'*(1024*6))
        self.adds=0
        self.made=set()
        self.rhs=rhs
        self.v=list(map(lin,rhs))
        self.chunks=[self.v[x:x+w] for x,w in zip(ST,W)]
        self.pb=[512,512,256]+[512]*8+[256,512,512]
        e=1024-self.keep-256
        self.db=[768,0,e,0,256,0,256,0,256,0,256,0,e,0]
        self.qs=[plans(j,even) for j in range(14)]
        self.labels={}
        for j,gr in enumerate(self.qs):
            for label,seq in enumerate(gr):
                for p,key in enumerate(seq):
                    assert (j,key) not in self.labels
                    self.labels[j,key]=(sum(map(len,self.qs[:j]))+label,p)
        self.odd=set()
        self.pin=None
        assert sum(len(x) for x in self.qs)==16 and len(self.labels)==4928

    def write(self,i,t):
        assert 0<=i<1024
        self.buffer[6*i:6*i+6]=(t&M).to_bytes(6,'little')

    def read(self,i):
        assert 0<=i<1024
        if i&1:
            o=6*i-2
            return int.from_bytes(self.buffer[o:o+8],'little',signed=True)>>16
        o=6*i
        y=int.from_bytes(self.buffer[o:o+8],'little')&M
        return y-(1<<48) if y>>47 else y

    def rid(self,j,u):
        return u if j else (u-self.keep)&255

    def dx(self,j,u):
        return self.db[j]+self.rid(j,u)

    def center(self,j):
        saved=j==14
        j%=14
        if not saved:
            t=sum(self.chunks[j])
            self.write(self.dx(j,0),t)
            self.adds+=W[j]-1
        for u in range(self.keep if saved else 1,1<<(W[j]-1)):
            t=u&-u
            self.write(self.dx(j,u),self.read(self.dx(j,u-t))-2*self.chunks[j][t.bit_length()-1])
            self.adds+=1
        if j==0 and not saved:self.pin=self.buffer[6*(1024-self.keep):]

    def outer(self,j,batch):
        p=self.pb[j]
        keys=self.qs[j][batch]
        k=(j+1)%14
        t=self.read(self.dx(j,0))+self.read(self.dx(k,0))
        zero=(t+1)//2+2048*U
        if t&1:self.odd.add(t<0)
        if not batch:
            self.write(p,zero)
            self.adds+=1
        else:assert self.read(p)&M==zero&M
        left=self.chunks[(j-1)%14][::-1]
        right=self.chunks[(j+2)%14]
        loc={key:p+i for i,key in enumerate(keys)}
        loc[0,0]=p
        # Second batch uses p as common root until h >= 3 entries are complete.
        if batch:seq=[k for k in keys if k[0]>=4]+[k for k in keys if k[0]<4]
        else:seq=keys[1:]
        for l,r in seq:
            if r:
                a=r&-r; prev=(l,r-a); val=right[a.bit_length()-1]
            elif l==3 and (2,0) not in loc:
                prev=(1,0); val=left[1]
            else:
                a=l&-l; prev=(l-a,0);val=left[a.bit_length()-1]
            self.write(loc[l,r],self.read(loc[prev])+val)
            self.adds+=1
        drange=[set(range(self.db[i],self.db[i]+(1<<(W[i]-1)))) for i in (j,k)]
        prange=set(range(p,p+len(keys)))
        assert not (drange[0]&drange[1] or (drange[0]|drange[1])&prange)
        assert max(prange)<1024-self.keep
        assert self.buffer[6*(1024-self.keep):]==self.pin
        for i in (j,k):
            a=self.chunks[i]
            for u in range(1<<(W[i]-1)):
                assert self.read(self.dx(i,u))==sum(a)-2*take(a,u),(j,i,u)
        for q,(l,r) in enumerate(keys):
            assert self.read(p+q)&M==(zero+take(left,l)+take(right,r))&M,(j,batch,l,r,q)

    def slots(self,j):
        a,b=j,(j+1)%14
        return (a,b) if W[a]==9 else (b,a)

    def encode(self,j,row):
        label,p=self.labels[j,outside(row,j)]
        code=p<<17
        for t,i in enumerate(self.slots(j)):
            m=field(row,i);hi=1<<(W[i]-1)
            pos=bool(m&hi)
            if pos:m^=(hi<<1)-1
            code|=self.rid(i,m)<<(8*t)
            code|=int(pos)<<(26+t)
        assert code<1<<28
        return label,code

    def decode(self,j,w):
        x=0
        for t,i in enumerate(self.slots(j)):
            addr=(w>>(8*t))&(255 if t==0 else 511)
            val=self.read(self.db[i]+addr)
            x+=val if (w>>(26+t))&1 else -val
        q=self.read(self.pb[j]+((w>>17)&511))
        y=(x//2+q)&M
        return tuple(((y>>(12*c))&4095)-2048 for c in range(4))

def check(even,rhs,examples):
    t=Engine(even,rhs)
    xmap={}
    for j in range(14):
        for k in range(F[j]):
            x=(ST[j]-A[j]+k)%128
            assert x not in xmap
            xmap[x]=j
    assert len(xmap)==128
    cells=[t.encode(xmap[x],r) for x,r in examples]
    ordering=sorted(range(len(cells)),key=lambda i:cells[i][0])
    coded=[cells[k][1]|(cells[i][0]<<28) for i,k in enumerate(ordering)]
    pos=label=0
    t.center(0)
    for j in range(14):
        t.center(j+1)
        for b,keys in enumerate(t.qs[j]):
            t.outer(j,b)
            for i,(x,row) in enumerate(examples):
                if coded[i]>>28!=label:continue
                q=t.decode(j,coded[pos])
                assert q==tuple(sum(rhs[h][c] for h in range(128) if row>>h&1) for c in range(4))
                pos+=1
            label+=1
    assert t.adds==(9276 if even else 9284)
    assert pos==len(examples) and label==16
    print('balanced',even,'bytes',len(t.buffer),'adds',t.adds,'rows',pos,'odd signs',sorted(t.odd))
    return t.odd

if __name__=='__main__':
    rng=Random(17);samples=[]
    for x in range(128):
        patterns=[list(range(1,16)),list(range(9,24)),list(range(1,15))+[23]]
        for rr in patterns+[rng.sample(range(1,24),15) for _ in range(16)]:
            samples.append((x,sum(1<<((x+h)%128) for h in [0]+rr)))
    rng.shuffle(samples)
    rhs=[(rng.randrange(-128,128),-128,127,((i*97+3)%256)-128) for i in range(128)]
    for even in [False,True]:check(even,rhs,samples)
    for v in (-127,127):assert check(True,[(v,)*4]*128,samples)=={v<0}
