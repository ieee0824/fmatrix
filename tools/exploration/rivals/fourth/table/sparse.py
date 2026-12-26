"""Additional check for the sparse-ancestor variant; run after benchmarks.

Store each 64-node group's 64 pending flags *in the not-yet-built
destination*.  Only one 64-bit word is live while this chunk is filled.
No per-row permutation, and no extra right table or persistent bitmap.
"""
from collections import Counter
from random import Random
import check as c


def owner(tag):
    return tag if tag<14 else 5+7*(tag-14)


class Work:
    def __init__(self):
        self.buf=bytearray([0x3d])*6144
        self.stats=Counter()

    def setword(self,at,v):
        assert 0<=at<=6136 and 0<=v<1<<64
        self.buf[at:at+8]=v.to_bytes(8,'little')

    def word(self,at):
        assert 0<=at<=6136
        return int.from_bytes(self.buf[at:at+8],'little')

    def put(self,i,v):
        at=4*(i+i//2)
        shift=(i&1)*16
        self.setword(at,(self.word(at)&~(c.MASK48<<shift))|((v&c.MASK48)<<shift))

    def get(self,i):
        v=(self.word(4*(i+i//2))>>((i&1)*16))&c.MASK48
        return (v^(1<<47))-(1<<47)

    def begin(self,base,n):
        assert n>=16 and base+n<=1024 and base%16==0 and n&(n-1)==0
        for m in range(0,n,64):
            self.setword(6*(base+m),int(m==0))
        self.stats['dense_slots']+=n

    def mark(self,base,n,m):
        assert 0<=m<n
        while m:
            at=6*(base+(m&~63))
            bit=1<<(m&63)
            pending=self.word(at)
            if pending&bit:
                break
            self.setword(at,pending|bit)
            m&=m-1

    def fill(self,base,seed,n,src,loc,factor):
        for start in range(0,n,64):
            pending=self.word(6*(base+start))
            while pending:
                m=start+(pending&-pending).bit_length()-1
                if m:
                    bit=(m&-m).bit_length()-1
                    val=self.get(base+(m&(m-1)))+factor*src(loc(bit))
                    self.stats['adds']+=1
                else:
                    val=seed
                self.put(base+m,val)
                self.stats['built_slots']+=1
                pending&=pending-1


def run(info,codes,b):
    starts,config=c.read_plan(info)
    gs,_=c.layout(starts,config)
    order=c.order(gs)
    rot=config&63
    work=Work()
    stats=work.stats
    output=[None]*len(codes)
    def src(pos):
        return sum(v<<(12*d) for d,v in enumerate(b[(rot+pos)&127]))
    def center(i,roles):
        lo,hi,_=c.profile(gs,i)
        n=1<<(hi-lo-1)
        base=c.BASE[i]
        total=sum(src(c.P[i]+p) for p in range(lo,hi))
        stats['adds']+=hi-lo-1
        work.begin(base,n)
        for word in codes:
            j=owner(word>>28)
            if j not in roles:
                continue
            first=(j==i)
            use_low=first != (c.W[j]==10)
            rank=(word&255) if use_low else ((word>>8)&511)
            work.mark(base,n,rank)
        work.fill(base,total,n,src,lambda bit:c.P[i]+lo+bit,-2)
        return total
    prev=None
    for step,i in enumerate(order):
        j=(i+1)%14
        t0=work.get(c.BASE[i]) if prev==i else center(i,(i,))
        share=step+1<len(order) and order[step+1]==j
        t1=center(j,(i,j) if share else (i,))
        root=((t0+t1+1)>>1)+c.BIAS
        stats['adds']+=1
        fixed=c.profile(gs,i)[2]
        if fixed is not None:
            root+=src(c.P[i]+fixed)
            stats['adds']+=1
        for tag,groups in c.split_groups(i,gs[i]):
            # This verifier scans the words in place.  Production code may
            # use the same phase bit planes as in the output loop.
            offset=0
            for h,n in groups:
                work.begin(c.OUT[i]+offset,n)
                offset+=n
            for word in codes:
                if word>>28!=tag:
                    continue
                r=(word>>17)&511
                offset=0
                for h,n in groups:
                    if r<offset+n:
                        work.mark(c.OUT[i]+offset,n,r-offset)
                        break
                    offset+=n
                else:
                    raise AssertionError('outside rank not covered')
            offset=0
            for h,n in groups:
                seed=root
                if h:
                    seed+=src(c.P[i]-h)
                    stats['adds']+=1
                def position(bit):
                    if h and bit<h-1:
                        return c.P[i]-h+1+bit
                    return c.P[i]+c.S[i]+bit-max(0,h-1)
                work.fill(c.OUT[i]+offset,seed,n,src,position,1)
                offset+=n
            for row,word in enumerate(codes):
                if word>>28!=tag:
                    continue
                assert output[row] is None
                f,g=(j,i) if c.W[i]==10 else (i,j)
                a=work.get(c.BASE[f]+(word&255))
                d=work.get(c.BASE[g]+((word>>8)&511))
                e=work.get(c.OUT[i]+((word>>17)&511))
                x=(a if (word>>26)&1 else -a)+(d if (word>>27)&1 else -d)
                v=e+(x>>1)
                output[row]=tuple(((v>>(12*k))&4095)-2048 for k in range(4))
        prev=j
    normal=c.estimate(starts,config)
    assert all(v is not None for v in output) and len(work.buf)==6144
    assert stats['dense_slots']==normal[2]+normal[3]
    assert stats['adds']<=min(normal[0],44*len(set(codes)))
    return output,stats


if __name__=='__main__':
    rng=Random(3892)
    for label,starts,n in [
        ('one-row',{38},1),
        ('five-different',{0,18,36,64,91},1),
        ('five-neighbor',{0,9,18,27,36},18),
        ('five-same',{0,1,125,126,127},18),
        ('two-split',set(range(38,48))|set(range(102,112)),4),
        ('all',set(range(128)),3)]:
        rows=[(x,[x]+[(x+d)&127 for d in rng.sample(range(1,24),15)])
              for x in sorted(starts) for _ in range(n)]
        rows*=2
        rng.shuffle(rows)
        for config in sorted(set((0,192,c.choose(starts)[1]))):
            plan=c.plan(starts,config)
            words=c.encode(rows,plan)
            for b in [[(-128,127,127 if i%2 else -128,rng.randrange(-128,128)) for i in range(128)],
                      [tuple(rng.randrange(-128,128) for _ in range(4)) for i in range(128)]]:
                out,stats=run(plan,words,b)
                assert out==[tuple(sum(b[idx][d] for idx in cols) for d in range(4))
                             for _,cols in rows]
            print(label,config,len(set(words)),dict(stats))
    print('all sparse ancestor checks passed')
