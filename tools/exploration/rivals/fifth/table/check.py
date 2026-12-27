"""Exact active-column products. Standard library only; no timing."""
from random import Random

ZERO=(0,0,0,0)
ONE=sum(1<<(12*k) for k in range(4))
LOW=(1<<48)-1


def signed(v,w):
    return ((v+(1<<(w-1)))&((1<<w)-1))-(1<<(w-1))


def lin(row):
    return sum(x<<(12*c) for c,x in enumerate(row))


def scale(row,k):
    return tuple(k*x for x in row)


def split(n,q):
    base,extra=divmod(n,q)
    return [base+int(i<extra) for i in range(q)]


class Table:
    def __init__(self,b,q,mode):
        n=len(b)
        assert n in (28,32) and q in (4,5)
        assert mode in ('pivot','plain','weight')
        assert mode!='weight' or n==28
        self.mode,self.width,self.b=mode,split(n,q),b
        self.start=[sum(self.width[:i]) for i in range(q)]
        self.free=[w-int(i==0 or mode!='plain') for i,w in enumerate(self.width)]
        self.sign=[mode=='weight' or (mode=='pivot' and i>0) for i in range(q)]
        self.anchor=self.width[0]-1
        self.banks=[]
        self.adds=0
        self.overflows=0
        self.base=[]
        self.packed=bytearray()
        def add(a,z):
            self.adds+=1
            return tuple(x+y for x,y in zip(a,z))
        def total(items):
            v=items[0]
            for y in items[1:]:
                v=add(v,y)
            return v
        if mode=='weight':
            block_sums=[total(b[p:p+w]) for p,w in zip(self.start,self.width)]
            entire=total(block_sums)
            # 7=8-1, 6=4+2, 5=4+1
            factors={7:(8,-1),6:(4,2),5:(4,1)}
            products={w:add(*(scale(entire,k) for k in factors[w])) for w in set(self.width)}
            seeds=[add(scale(t,4),products[w]) for t,w in zip(block_sums,self.width)]
            increments=[[scale(add(scale(b[p+j],4),entire),-2) for j in range(h)]
                        for p,h in zip(self.start,self.free)]
        else:
            a=b[self.anchor]
            diff=[ZERO if j==self.anchor else add(v,scale(a,-1)) for j,v in enumerate(b)]
            if mode=='pivot':
                seeds=[scale(a,32)]+[total(diff[p:p+w])
                                     for p,w in zip(self.start[1:],self.width[1:])]
                for t in seeds[1:]:
                    seeds[0]=add(seeds[0],t)
                increments=[[scale(diff[p+j],-2 if i else 2) for j in range(h)]
                            for i,(p,h) in enumerate(zip(self.start,self.free))]
            else:
                seeds=[scale(a,16)]+[ZERO]*(q-1)
                increments=[diff[p:p+h] for p,h in zip(self.start,self.free)]
        for i,seed in enumerate(seeds):
            self.base.append(sum(len(t) for t in self.banks))
            table=[seed]
            for step in increments[i]:
                if mode=='plain' and i:
                    table.extend([step]+[add(x,step) for x in table[1:]])
                else:
                    table.extend([add(x,step) for x in table])
            self.banks.append(table)
        self.size=sum(len(t) for t in self.banks)
        self.bits=sum(self.free)+sum(self.sign)
        if mode=='weight':
            assert self.adds==self.size+2*n-q-1+len(set(self.width))
            assert self.bits==n
        else:
            expected=self.size-q+self.width[0]-1 if mode=='plain' else self.size+2*n-self.width[0]-q-1
            assert self.adds==expected and self.bits==n-1
            for i,bank in enumerate(self.banks):
                for item in bank:
                    value=lin(item)
                    if not i:
                        value=((value+1)>>1 if mode=='pivot' else value)+2048*ONE
                    else:
                        assert -(1<<47)<=value<(1<<47)
                    self.packed.extend((value&LOW).to_bytes(6,'little'))
            assert len(self.packed)==self.size*6
        for bank in self.banks:
            assert all(-32768<=v<=32767 for row in bank for v in row)

    def code(self,mask):
        word=offset=0
        signpos=sum(self.free)
        for i,(p,w,h) in enumerate(zip(self.start,self.width,self.free)):
            m=(mask>>p)&((1<<w)-1)
            if self.sign[i]:
                bit=m>>(w-1)
                word |= bit<<signpos
                signpos+=1
                if bit:
                    m^=(1<<w)-1
            word |= (m&((1<<h)-1))<<offset
            offset+=h
        assert word<(1<<self.bits)
        return word

    def read(self,idx):
        off=4*(idx+idx//2)
        assert off+8<=len(self.packed)
        raw=int.from_bytes(self.packed[off:off+8],'little')
        return signed(raw>>((idx&1)*16),48)

    def evaluate(self,word):
        shift=0
        signpos=sum(self.free)
        simd=[0]*4
        small=0
        head=0
        for i,h in enumerate(self.free):
            idx=(word>>shift)&((1<<h)-1)
            shift+=h
            sg=1
            if self.sign[i]:
                sg=1 if (word>>signpos)&1 else -1
                signpos+=1
            item=self.banks[i][idx]
            for c in range(4):
                v=simd[c]+sg*item[c]
                simd[c]=signed(v,16)
                self.overflows+=int(v!=simd[c])
            if self.mode!='weight':
                v=self.read(self.base[i]+idx)
                if i==0:
                    head=v
                else:
                    small+=sg*v
        down={'weight':3,'pivot':1,'plain':0}[self.mode]
        assert not any(v&((1<<down)-1) for v in simd)
        ans=tuple(v>>down for v in simd)
        if self.mode!='weight':
            word48=head+(small>>down)
            other=tuple(((word48>>(12*c))&4095)-2048 for c in range(4))
            assert other==ans
        return ans


def masks(n,q,rng):
    # Exercise every local mask in every bank, plus endpoint and random cases.
    seen=set()
    start=0
    for w in split(n,q):
        rest=[i for i in range(n) if not start<=i<start+w]
        for m in range(1<<w):
            r=16-m.bit_count()
            assert 0<=r<=len(rest)
            seen.add((m<<start)|sum(1<<v for v in rest[:r]))
        start+=w
    for _ in range(80):
        s=sum(1<<v for v in rng.sample(range(n),16))
        seen.add(s)
        if n==32:
            seen.add(((1<<32)-1)^s)
    return sorted(seen)


def run():
    rng=Random(57921)
    tests=0
    for n in (28,32):
        positions=sorted(rng.sample(range(128),n))
        rhs=[(rng.randrange(-128,128),-128,127,127 if i%2 else -128) for i in range(128)]
        b=[rhs[pos] for pos in positions]
        for q in (4,5):
            family=masks(n,q,rng)
            want=[tuple(sum(rhs[positions[i]][c] for i in range(n) if mask>>i&1)
                        for c in range(4)) for mask in family]
            for mode in (['plain','pivot','weight'] if n==28 else ['plain','pivot']):
                plan=Table(b,q,mode)
                words=[plan.code(m) for m in family]
                assert len(words)==len(set(words))
                assert [plan.evaluate(word) for word in words]==want
                if mode=='weight':
                    assert plan.overflows
                print(n,q,mode,'entries',plan.size,'init',plan.adds,
                      'bits',plan.bits,'rows',len(words),'wrapped intermediate lanes',plan.overflows)
                tests+=len(words)
    print('all products',tests)


if __name__=='__main__':
    run()
