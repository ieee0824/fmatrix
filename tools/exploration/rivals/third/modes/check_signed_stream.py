"""Signed half tables, rounded P and actual 6-byte loads. No external packages."""
from random import Random

W=[9,9,9,9,9,9,10]*2
START=[sum(W[:i]) for i in range(14)]
U=sum(1<<(12*c) for c in range(4))
M=(1<<48)-1
def lin(v):return sum(x<<(12*c) for c,x in enumerate(v))
def extract(row,i):return (row>>START[i%14])&((1<<W[i%14])-1)
def sum_at(seq,m):return sum(x for k,x in enumerate(seq) if m>>k&1)

class Signed:
    def __init__(self,tight,pin,rhs):
        self.wide=not tight
        self.pin=pin
        self.start=512 if tight else 560
        self.hi=256 if tight else 304
        self.limit=self.start+512
        self.n=self.limit+256*int(pin==2)
        self.a=([7]*5+([6,6] if tight else [7,6]))*2
        self.b=[23-w-a for w,a in zip(W,self.a)]
        self.bits=27 if tight else 28
        self.raw=bytearray(b'\xa5\x5a'+b'\xff'*(self.n*6))
        self.made=0
        self.rounding=0
        self.odd=set()
        self.rhs=rhs
        self.v=list(map(lin,rhs))
        self.groups=[self.v[i:i+w] for i,w in zip(START,W)]
        self.t0=None

    def db(self,i):
        i%=14
        if i==0 and self.pin==2:return self.limit
        if W[i]==10:return self.start
        return self.hi if i%2==0 else 0

    def pb(self,j):
        if W[j]==10:return 256 if self.db(j+1)==0 else 0
        if W[(j+1)%14]==10:return 256 if self.db(j)==0 else 0
        return self.start

    def write(self,i,x):
        assert 0<=i<self.n
        self.raw[2+6*i:8+6*i]=(x&M).to_bytes(6,'little')

    def read(self,i):
        assert 0<=i<self.n
        return int.from_bytes(self.raw[6*i:6*i+8],'little',signed=True)>>16

    def center(self,i):
        if i==14 and self.pin==2:return
        grow=i==14 and self.pin==1
        i%=14
        t=self.t0 if grow else sum(self.groups[i])
        if not grow:self.made+=W[i]-1
        if i==0 and self.pin==1:self.t0=t
        b=self.db(i)
        self.write(b,t)
        for m in range(1,1<<(W[i]-1)):
            bit=m&-m
            x=self.read(b+m-bit)-2*self.groups[i][bit.bit_length()-1]
            self.made+=1
            assert -(1<<47)<=x<1<<47
            self.write(b+m,x)

    def radius(self,j):
        s=W[j]+W[(j+1)%14]
        k=24-s
        a,b=self.a[j],self.b[(j+1)%14]
        return s,k,a,b

    def prep(self,j):
        if not j:self.center(0)
        self.center(j+1)
        s,k,a,b=self.radius(j)
        p=self.pb(j)
        t=self.read(self.db(j))+self.read(self.db(j+1))
        if t&1:self.odd.add(t<0)
        self.made+=1
        self.rounding+=1
        self.write(p,(t+1)//2+2048*U)
        left=self.groups[(j-1)%14][-a:]
        right=self.groups[(j+2)%14][:b]
        ptr=p+1
        # P index order: empty, nonempty left, nonempty right, both endpoints.
        bank={(0,0):0}
        def append(l,r,prev,x):
            nonlocal ptr
            self.write(ptr,self.read(p+bank[prev])+x)
            self.made+=1
            assert (l,r) not in bank
            bank[l,r]=ptr-p
            ptr+=1
        for l in range(1,1<<a):
            v=l&-l
            append(l,0,(l-v,0),left[v.bit_length()-1])
        for r in range(1,1<<b):
            v=r&-r
            append(0,r,(0,r-v),right[v.bit_length()-1])
        for h in range(1,k):
            for m in range(1<<(h-1)):
                l=((m<<1)|1)<<(a-h)
                for r in range(1,1<<(k-h)):
                    v=r&-r
                    append(l,r,(l,r-v),right[v.bit_length()-1])
        # Exhaust every atom, and verify that building P has not overwritten D.
        assert len(bank)==(1<<a)+(1<<b)+(k-2)*(1<<(k-1))
        assert len(bank)<=(512 if s==18 else self.hi)
        assert len(bank)<=1<<(self.bits-s)
        for (l,r),q in bank.items():
            expected=(t+1)//2+2048*U+sum_at(left,l)+sum_at(right,r)
            assert self.read(p+q)&M==expected&M
        for i in (j,(j+1)%14):
            seq=self.groups[i];base=self.db(i)
            for m in range(1<<(W[i]-1)):
                assert self.read(base+m)==sum(seq)-2*sum_at(seq,m)
        return bank

    def tag(self):
        labels={}
        for j in range(14):
            f=W[j]+self.a[j]-self.a[(j+1)%14]
            base=START[j]-self.a[j]
            for x in range(base,base+f):
                assert x%128 not in labels
                labels[x%128]=j
        assert sorted(labels)==list(range(128))
        return labels

    def fields(self,row,j):
        s,k,a,b=self.radius(j)
        l=extract(row,j-1)>>(W[(j-1)%14]-a)
        r=extract(row,j+2)
        assert l<1<<a and r<1<<b
        if l and r:
            h=a-((l&-l).bit_length()-1)
            prior=(h-1)*(1<<(k-1))-((1<<(h-1))-1)
            u=l>>(a-h+1)
            e=(1<<a)+(1<<b)-1+prior+u*((1<<(k-h))-1)+r-1
        elif r:e=(1<<a)-1+r
        else:e=l
        w=extract(row,j)|(extract(row,j+1)<<W[j])|(e<<s)
        assert w<1<<self.bits
        return w

    def decode(self,w,j):
        x=0
        for i in (j,(j+1)%14):
            full=(1<<W[i])-1;v=w&full
            if v>>(W[i]-1):x+=self.read(self.db(i)+(full^v))
            else:x-=self.read(self.db(i)+v)
            w>>=W[i]
        p=self.read(self.pb(j)+w)
        got=(x//2+p)&M
        return tuple(((got>>(12*c))&4095)-2048 for c in range(4))

class Resident(Signed):
    """All 9,024 entries resident, no per-row descriptor."""
    def __init__(self,rhs):
        super().__init__(False,2,rhs)
        self.n=9024
        self.raw=bytearray(b'\xa5\x5a'+b'\xff'*(self.n*6))

    def db(self,i):
        i%=14
        return 256*(i+((i+1)>>3))

    def pb(self,j):
        q=(j+1)>>3
        t=j-7*q
        return 4096+2464*q+384*t-80*(t==6)

def resident(rhs,rows):
    st=Resident(rhs)
    for j in range(14):st.prep(j)
    labels=st.tag()
    for x,row in rows:
        j=labels[x]
        word=(j<<28)|st.fields(row,j)
        result=st.decode(word&((1<<28)-1),word>>28)
        assert result==tuple(sum(rhs[h][c] for h in range(128) if row>>h&1) for c in range(4))
    assert st.made==9124
    print('resident',st.n,'bytes',len(st.raw),'adds',st.made,'rows',len(rows))

def run(tight,pin,rhs,rows,quiet=False):
    st=Signed(tight,pin,rhs)
    tag=st.tag()
    idx=[tag[x] for x,row in rows]
    ordered=sorted(range(len(rows)),key=idx.__getitem__)
    words=[st.fields(rows[k][1],idx[k])|(idx[i]<<28) for i,k in enumerate(ordered)]
    pos=0
    for j in range(14):
        atom=st.prep(j)
        for i,v in enumerate(words):
            if v>>28!=j:continue
            w=words[pos]&((1<<28)-1)
            pos+=1
            row=rows[i][1]
            s,k,a,b=st.radius(j)
            l=extract(row,j-1)>>(W[(j-1)%14]-a)
            r=extract(row,j+2)
            assert atom[l,r]==w>>s
            assert st.decode(w,j)==tuple(sum(rhs[h][c] for h in range(128) if row>>h&1) for c in range(4))
    assert pos==len(rows)
    assert st.made==(9252 if tight else 9124)+[263,255,0][pin]
    if not quiet:
        print('tight',tight,'pin',pin,'slots',st.n,'bytes',len(st.raw),'adds',st.made,
              'P roundings',st.rounding,'rows',pos,flush=True)
    return st.odd

def main():
    rng=Random(33)
    rows=[]
    for x in range(128):
        for z in [list(range(1,16)),list(range(9,24)),list(range(1,15))+[23]]+[rng.sample(range(1,24),15) for _ in range(16)]:
            rows.append((x,sum(1<<((x+i)&127) for i in [0]+z)))
    rng.shuffle(rows)
    rhs=[(-128,127,rng.randrange(-128,128),((97*i+3)&255)-128) for i in range(128)]
    resident(rhs,rows)
    for tight in [False,True]:
        for pin in range(3):run(tight,pin,rhs,rows)
    for v in (127,-127):
        test=[(v,127,-128,v) for _ in range(128)]
        assert run(True,0,test,rows,True)=={v<0}
    print('positive and negative odd P and signed carry checks: OK')
if __name__=='__main__':main()
