"""14 phases for circular 16 of 24. Ordinary Python, no files or external packages."""
from math import comb
from random import Random

W=([9]*6+[10])*2
A=([7]*5+[6,6])*2
B=[23-w-a for w,a in zip(W,A)]
S=[W[j]+W[(j+1)%14] for j in range(14)]
K=[24-s for s in S]
F=[W[j]+A[j]-A[(j+1)%14] for j in range(14)]
START=[sum(W[:j]) for j in range(14)]
def g(k):return (k-2)*(1<<(k-1))+1
def left(j):return (1<<A[j])-1
def right(j):return (1<<B[(j+1)%14])-1
def outer(j):return left(j)+1+g(K[j])+right(j)
def obase(j):return 512 if S[j]==18 else 1536
def rbase(j):return obase(j)+(512 if S[j]==18 else 240)-right(j)-1
def val(i,t):return t<<START[i%14]
def xof(j):return (START[j]-A[j])%128
MASK=(1<<128)-1
def local_extract(row,j):
    return (row>>START[j%14])&((1<<W[j%14])-1)

def cross(j,l,r):
    # l uses the final A[j] positions, encoded as bits zero through A[j]-1
    a=A[j]-((l&-l).bit_length()-1)
    p=l>>(A[j]-a+1)
    assert 1<=a<K[j] and 0<r<1<<(K[j]-a)
    prev=(a-1)*(1<<(K[j]-1))-((1<<(a-1))-1)
    return left(j)+1+prev+p*((1<<(K[j]-a))-1)+r-1

def addr(row,j):
    l=local_extract(row,j-1)>>(W[(j-1)%14]-A[j])
    r=local_extract(row,j+2)
    assert l<=left(j) and r<=right(j)
    if r and l:o=cross(j,l,r)
    elif r:o=rbase(j)+r-obase(j)
    else:o=l
    a=local_extract(row,j)
    b=local_extract(row,j+1)
    code=a+(b<<W[j])+(o<<S[j])
    assert 0<=code<1<<27
    return code

class Stream:
    def __init__(self,pin):
        # pin 0,1,2,3 keeps in order the M13 suffix, M1 prefix and full M0.
        self.pin=pin
        self.n=[1776,1903,2030,2542][pin]
        self.v=[None]*self.n
        self.add=self.moves=self.singles=self.zeros=0
        self.generated=set()
        self.duplicates=0

    def mb(self,j):
        j%=14
        if j==0 and self.pin==3:return 2030
        if j==13:return 512
        return 0 if j%2==0 else 1024

    def init(self,dst,supp):
        self.v[dst]=supp
        if not supp:self.zeros+=1
        elif supp.bit_count()==1:self.singles+=1
        else:
            self.add+=1
            if supp in self.generated:self.duplicates+=1
            self.generated.add(supp)

    def move(self,dst,src):
        if dst==src:return
        assert self.v[src] is not None
        self.v[dst]=self.v[src];self.moves+=1

    def transfer(self,op):
        # Preserve source data in monotone strided copies. No extra atom buffer.
        ops=list(op)
        assert all(s<t and d<e for (d,s),(e,t) in zip(ops,ops[1:]))
        for d,s in reversed(ops):
            if d>s:self.move(d,s)
        for d,s in ops:
            if d<s:self.move(d,s)

    def grow(self,base,i,count,first=1,shift=0,saved13=False):
        for x in range(first,count+1):
            if saved13 and x%8==0:
                self.move(base+x,1775+x//8)
            else:
                bit=x&-x
                y=x^bit
                atom=val(i,bit<<shift)
                if y:
                    assert self.v[base+y]==val(i,y<<shift)
                    atom|=self.v[base+y]
                self.init(base+x,atom)
            assert self.v[base+x]==val(i,x<<shift)

    def full(self,i,prior=None):
        i%=14
        m=self.mb(i)
        if i==0 and prior is not None and self.pin==3:return
        c=0
        if prior is not None:
            c=right(prior)
            self.transfer((m+x,rbase(prior)+x) for x in range(1,c+1))
        self.init(m,0)
        self.grow(m,i,(1<<W[i])-1,first=c+1,saved13=(i==13 and self.pin>=1))
        if i==1 and self.pin>=2:
            for x in range(1,128):self.move(1902+x,m+x)

    def stage(self,j):
        o=obase(j)
        if j==0:
            self.full(0);self.full(1)
            self.grow(o,13,left(0),shift=3)
            if self.pin>=1:
                for x in range(1,128):self.move(1775+x,o+x)
        else:
            old=self.mb(j-1);h=W[j-1]-A[j]
            self.transfer((o+x,old+(x<<h)) for x in range(1,left(j)+1))
            self.full(j+1,prior=j-1)
        self.init(o,0)
        # right prefix is needed now, and reused by the next central block.
        rb=rbase(j);a=(j+2)%14
        if a==0 and self.pin==3:
            for x in range(1,right(j)+1):self.move(rb+x,self.mb(0)+x)
        elif a==1 and self.pin>=2:
            for x in range(1,right(j)+1):self.move(rb+x,1902+x)
        else:self.grow(rb,a,right(j),saved13=(a==13 and self.pin>=1))
        cursor=o+1+left(j)
        for z in range(1,K[j]):
            for p in range(1<<(z-1)):
                l=((p<<1)|1)<<(A[j]-z)
                for r in range(1,1<<(K[j]-z)):
                    assert cursor==o+cross(j,l,r)
                    u,v=self.v[o+l],self.v[rb+r]
                    assert u&v==0
                    self.init(cursor,u|v)
                    cursor+=1
        assert cursor==o+1+left(j)+g(K[j]) and cursor<=rb+1
        # Check ALL live masks, in place, after every overwrite.
        for t in (j,(j+1)%14):
            for m in range(1<<W[t]):assert self.v[self.mb(t)+m]==val(t,m)
        for m in range(left(j)+1):assert self.v[o+m]==val(j-1,m<<(W[j-1]-A[j]))
        for m in range(1,right(j)+1):assert self.v[rb+m]==val(j+2,m)

    def decode(self,word,j):
        u=word&((1<<W[j])-1)
        v=(word>>W[j])&((1<<W[(j+1)%14])-1)
        z=(word>>S[j])&((1<<(27-S[j]))-1)
        a,b,c=(self.v[i] for i in (self.mb(j)+u,self.mb(j+1)+v,obase(j)+z))
        assert a&b==b&c==c&a==0
        return a|b|c,(a,b,c)

def entry(mask,b):
    return sum(b[i] for i in range(128) if mask>>i&1)

def check():
    assert sum(W)==128 and sum(F)==128 and F==([9,9,9,9,10,9,9]*2)
    assert [outer(i) for i in range(7)]==[384,384,384,384,512,240,240]
    tags={}
    for j in range(14):
        for x in range(xof(j),xof(j)+F[j]):
            assert x%128 not in tags
            tags[x%128]=j
    assert len(tags)==128
    rng=Random(20261226)
    rows=[]
    for x in range(128):
        for pattern in [list(range(1,16)),list(range(9,24)),list(range(1,15))+[23]]+[rng.sample(range(1,24),15) for _ in range(16)]:
            row=sum(1<<((x+k)&127) for k in [0]+pattern)
            j=tags[x]
            rows.append((row,j,addr(row,j)))
    rng.shuffle(rows)
    sortedrows=sorted(rows,key=lambda x:x[1])
    # Two rows per seven bytes for 28-bit addresses and two tags per byte.
    tagsum=sum(j<<(4*i) for i,(_,j,_) in enumerate(rows))
    body=sum(w<<(28*i) for i,(_,_,w) in enumerate(sortedrows))
    assert (len(rows)*28+7)//8+(len(rows)*4+7)//8==4*len(rows)
    rhs=[[-128,127,((97*i+3)&255)-128,rng.randrange(-128,128)] for i in range(128)]
    bias=[sum((v+128)<<(12*c) for c,v in enumerate(x)) for x in rhs]
    for pin in range(4):
        st=Stream(pin)
        pos=0
        for j in range(14):
            st.stage(j)
            for i,(row,tag,_) in enumerate(rows):
                if (tagsum>>(4*i))&15!=j:continue
                assert tag==j
                code=(body>>(28*pos))&((1<<28)-1)
                pos+=1
                rec,atoms=st.decode(code,j)
                assert row==rec
                if pin==3:
                    v=sum(entry(x,bias) for x in atoms)
                    for c in range(4):
                        assert ((v>>(12*c))&4095)-2048==sum(y[c] for k,y in enumerate(rhs) if row>>k&1)
        assert pos==len(rows)
        print('pin',pin,'capacity',st.n,'adds',st.add,'copies',st.moves,'single fills',st.singles,'zeros',st.zeros,'repeated adds',st.duplicates,'rows',pos,flush=True)
        assert len(st.generated)==9536 and st.add==[10278,10158,10038,9536][pin]
    print('all local row supports',128*comb(23,15))
if __name__=='__main__':check()
