"""Verify arbitrary centered subgroups, including physical 6-byte accesses."""
from random import Random
from check import split,masks,lin,signed,ONE,LOW


def build(b,q,centers):
    n=len(b)
    widths=split(n,q)
    assert 0 not in centers
    w0=widths[0]
    a=lin(b[w0-1])
    diff=[lin(x)-a for x in b]
    additions=n-1
    # Use half the doubled-normal sum for every uncentered group.
    # Only the centered total X is right-shifted at the end.
    t=0
    starts=[sum(widths[:j]) for j in range(q)]
    totals={}
    for i in sorted(centers):
        totals[i]=sum(diff[starts[i]:starts[i]+widths[i]])
        t+=totals[i]
        additions+=widths[i] # w-1 inside the group, plus one accumulation
    data=bytearray()
    bases=[]
    for i,w in enumerate(widths):
        bases.append(len(data)//6)
        if i==0:
            seed=((t+1)>>1)+16*a+2048*ONE
        elif i in centers:
            seed=totals[i]
        else:
            seed=0
        bits=w-int(i==0 or i in centers)
        vals=[seed]
        for j in range(bits):
            inc=diff[starts[i]+j]*(-2 if i in centers else 1)
            additions+=len(vals)-int(i>0 and i not in centers)
            vals.extend([v+inc for v in vals])
        if i:
            assert all(-(1<<47)<=v<1<<47 for v in vals)
        data.extend(b''.join((v&LOW).to_bytes(6,'little') for v in vals))
    h=len(data)//6
    assert h==sum(1<<(w-int(i==0 or i in centers)) for i,w in enumerate(widths))
    assert additions==h-q+w0-1+2*sum(widths[i] for i in centers)
    return data,bases,widths,starts,additions


def eval_row(plan,centers,row):
    data,bases,widths,starts,_=plan
    code=0
    off=0
    tags=0
    for i,(w,p) in enumerate(zip(widths,starts)):
        m=(row>>p)&((1<<w)-1)
        if i in centers:
            sign=m>>(w-1)
            tags|=sign<<sum(k<i for k in centers)
            if sign:
                m^=(1<<w)-1
        h=w-int(i==0 or i in centers)
        code|=(m&((1<<h)-1))<<off
        off+=h
    code|=tags<<off
    assert off+len(centers)==sum(widths)-1
    normal=x=0
    bit=0
    for i,(w,base) in enumerate(zip(widths,bases)):
        h=w-int(i==0 or i in centers)
        idx=base+((code>>bit)&((1<<h)-1))
        bit+=h
        pos=4*(idx+idx//2)
        assert pos+8<=len(data)
        v=signed(int.from_bytes(data[pos:pos+8],'little')>>((idx&1)*16),48)
        if i in centers:
            x+=v if (code>>off)&1 else -v
            off+=1
        else:
            normal+=v
    total=(normal+(x>>1))&LOW
    return tuple(((total>>(12*c))&4095)-2048 for c in range(4))


if __name__=='__main__':
    rng=Random(53491)
    tested=0
    for n in (28,32):
        b=[(127 if i%2 else -128,-128 if i%2 else 127,
            rng.randrange(-128,128),rng.randrange(-128,128)) for i in range(n)]
        for q in (4,5):
            rows=masks(n,q,rng)
            expected=[tuple(sum(b[j][k] for j in range(n) if m>>j&1)
                            for k in range(4)) for m in rows]
            tradeoffs=set()
            for flags in range(1<<(q-1)):
                centers={j for j in range(1,q) if flags>>(j-1)&1}
                plan=build(b,q,centers)
                assert [eval_row(plan,centers,m) for m in rows]==expected
                tested+=len(rows)
                tradeoffs.add((len(centers),len(plan[0])//6,plan[-1]))
            print(n,q,'(signs,size,additions)',sorted(tradeoffs))
    print('all mixed products',tested)
