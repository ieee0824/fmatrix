"""Five-bit output labels, 18, 20 and 32 stages. Run with python3 -B."""
from check import Engine,W,A,B,S,ST,F,U,M,take,outside,field,Random
def groups(j,n):
    k=24-S[j]
    left=([7,6]+[7]*12) if n==32 else A
    a=left[j]
    b=23-W[(j+1)%14]-left[(j+1)%14]
    right=[(0,r) for r in range(1<<b)]
    hs=[[]]
    for h in range(1,a+1):
        hs.append([((1<<(h-1))+u,r) for u in range(1<<(h-1))
                   for r in range(1<<max(0,k-h))])
    def span(first,last):return sum(hs[first:last+1],[])
    if (n==32 and j in (1,12)) or (n=='small' and S[j]==19):
        step=60 if n==32 else 102
        walk=[part[t^(t>>1)] for part in [right]+hs[1:] for t in range(len(part))]
        return [walk[i:i+step] for i in range(0,len(walk),step)]
    if j in (1,12):
        return [right,span(1,5),span(6,7)]
    if n==20 and j==0:return [right+span(1,4),span(5,7)]
    if n==20 and j==13:return [right,span(1,6)]
    if n==32 or (n=='small' and S[j]==18):return [right,span(1,7)]
    return [right+span(1,7)]

class More(Engine):
    def __init__(self,n,rhs):
        super().__init__(True,rhs)
        self.n=n
        self.cap=870 if n=='small' else (896 if n==20 else 1024)
        self.buffer=bytearray(b'\xf1'*(self.cap*6))
        self.keep={18:128,20:0,32:196,'small':0}[n]
        b=self.cap-self.keep-256
        self.db=[self.cap-256,0,b,0,256,0,256,0,256,0,256,0,b,0]
        self.qs=[groups(i,n) for i in range(14)]
        self.labels={}
        label=0
        for j,seqs in enumerate(self.qs):
            for keys in seqs:
                for p,key in enumerate(keys):
                    assert (j,key) not in self.labels
                    self.labels[j,key]=label,p
                label+=1
        assert label==(32 if n=='small' else n) and len(self.labels)==4928
    def center(self,j):
        if j==14 and self.keep==0:
            super().center(0)
        else:super().center(j)
        if j==0:self.pin=self.buffer[(self.cap-self.keep)*6:]
    def outer(self,j,batch):
        keys=self.qs[j][batch]
        p=self.pb[j];k=(j+1)%14
        if batch==0:
            t=self.read(self.dx(j,0))+self.read(self.dx(k,0))
            self.adds+=1
            self.zero=(t+1)//2+2048*U
        lft=self.chunks[(j-1)%14][::-1];rgt=self.chunks[(j+2)%14]
        loc={}
        def previous(key):
            if key==(0,0):return self.zero
            return self.read(loc[key])
        for q,(l,r) in enumerate(keys):
            if (self.n==32 and j in (1,12)) or (self.n=='small' and S[j]==19):
                if not l and not r:v=self.zero
                elif not r and l and not l&(l-1):
                    v=self.zero+lft[l.bit_length()-1];self.adds+=1
                else:
                    dl=self.prev_l^l;dr=self.prev_r^r
                    assert dl.bit_count()+dr.bit_count()==1
                    val=lft[dl.bit_length()-1] if dl else rgt[dr.bit_length()-1]
                    v=self.prev_v+(val if (dl&l) or (dr&r) else -val);self.adds+=1
                self.prev_l,self.prev_r,self.prev_v=l,r,v
            elif r:
                a=r&-r;v=previous((l,r-a))+rgt[a.bit_length()-1];self.adds+=1
            elif l:
                a=l&-l;v=previous((l-a,r))+lft[a.bit_length()-1];self.adds+=1
            else:v=self.zero
            self.write(p+q,v);loc[l,r]=p+q
        assert p+len(keys)<=self.cap-self.keep
        assert self.buffer[(self.cap-self.keep)*6:]==self.pin
        assert len(self.buffer)==self.cap*6
        for q,(l,r) in enumerate(keys):assert self.read(p+q)&M==(self.zero+take(lft,l)+take(rgt,r))&M
        for t in (j,k):
            a=self.chunks[t]
            for u in range(1<<(W[t]-1)):assert self.read(self.dx(t,u))==sum(a)-2*take(a,u)
    def encode(self,j,row):
        tag,p=self.labels[j,outside(row,j)]
        di=[];signs=0
        for t,i in enumerate(self.slots(j)):
            v=field(row,i);hi=1<<(W[i]-1)
            if v&hi:v^=(hi<<1)-1;signs|=1<<t
            di.append(self.rid(i,v))
        a,b=(di[1],p) if S[j]==18 else (p,di[1])
        assert a<256 and b<512
        return tag,di[0]|(a<<8)|(b<<16)|(signs<<25)
    def decode(self,j,w):
        a=(w>>8)&255;b=(w>>16)&511
        y,p=(a,b) if S[j]==18 else (b,a)
        x=0
        for t,i in enumerate(self.slots(j)):
            v=self.read(self.db[i]+(y if t else w&255))
            x+=v if (w>>(25+t))&1 else -v
        z=(x//2+self.read(self.pb[j]+p))&M
        return tuple(((z>>(12*c))&4095)-2048 for c in range(4))

def check(n,rhs,samples):
    st=More(n,rhs)
    a=([7,6]+[7]*12) if n==32 else A
    starts={(ST[j]-a[j]+i)%128:j for j in range(14) for i in range(W[j]+a[j]-a[(j+1)%14])}
    records=[st.encode(starts[x],row) for x,row in samples]
    order=sorted(range(len(samples)),key=lambda i:records[i][0])
    left=[records[q][1]|(records[i][0]<<27) for i,q in enumerate(order)]
    st.center(0)
    pos=label=0
    for j,gr in enumerate(st.qs):
        st.center(j+1)
        for b,keys in enumerate(gr):
            st.outer(j,b)
            for i,(_,row) in enumerate(samples):
                if left[i]>>27!=label:continue
                got=st.decode(j,left[pos]);pos+=1
                assert got==tuple(sum(rhs[h][c] for h in range(128) if row>>h&1) for c in range(4))
            label+=1
    assert label==(32 if n=='small' else n) and pos==len(samples)
    assert st.adds=={18:9252,20:9387,32:9184,'small':9387}[n]
    print('labels',label,'slots',st.cap,'bytes',len(st.buffer),'adds',st.adds,'rows',pos)
if __name__=='__main__':
    r=Random(41);rhs=[(r.randrange(-128,128),-128,127,((i*97+3)%256)-128) for i in range(128)]
    samples=[]
    for x in range(128):
        for sel in [list(range(1,16)),list(range(9,24)),list(range(1,15))+[23]]+[r.sample(range(1,24),15) for _ in range(16)]:
            samples.append((x,sum(1<<((x+i)&127) for i in [0]+sel)))
    r.shuffle(samples)
    for n in (18,20,32,'small'):check(n,rhs,samples)
