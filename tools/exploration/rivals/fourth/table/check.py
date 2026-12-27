"""Active starts, adaptive 14/16 stages, 6144-byte packed right.
python3 -B check.py; no third-party modules and no timing.
"""
from random import Random
from collections import Counter

N=14
P=[128*i//14 for i in range(15)]
W=[P[i+1]-P[i] for i in range(14)]
S=[W[i]+W[(i+1)%14] for i in range(14)]
K=[24-s for s in S]
BIAS=2048*sum(1<<(12*t) for t in range(4))
MASK48=(1<<48)-1
BASE=[512 if W[i]==10 else 256*((i+1)&1) for i in range(N)]
OUT=[512 if S[i]==18 else 256-min(BASE[i],BASE[(i+1)%N]) for i in range(N)]


def params(flags):
    return [7,7,7,7,7,6+(flags&1),6,7,7,7,7,7,6+(flags>>1),6]


def G(i,times):
    # Groups are (forced distance h, size); h=0 is the right-only group.
    result=[]
    if times and max(times)>=0:
        result.append((0,1<<(K[i]+max(times))))
    result.extend((-t,1<<max(K[i]-1,-t-1)) for t in sorted(times,reverse=True) if t<0)
    return result


def split_groups(i,times):
    g=G(i,times)
    if sum(c for h,c in g) <= (512 if S[i]==18 else 256):
        return [(i,g)]
    assert i in (5,12) and g[0][0]==0
    return [(i,g[1:]),(14+i//7,g[:1])]


def layout(starts,config):
    rot,flags=config&63,config>>6
    a=params(flags)
    groups=[[] for _ in range(14)]
    owner={}
    for i in range(14):
        for t in range(-a[i], W[i]-a[(i+1)%14]):
            x=(rot+P[i]+t)&127
            if x in starts:
                assert x not in owner
                groups[i].append(t)
                owner[x]=i,t
    assert len(owner)==len(starts)
    return groups,owner


def order(groups):
    cut=next(((j+1)%14 for j,g in enumerate(groups) if not g),0)
    return [(cut+t)%14 for t in range(14) if groups[(cut+t)%14]]


def profile(gs,i):
    # A skipped prefix/suffix is not used in either D or the P constant.
    # A single mandatory point, if any, is added into P instead.
    if gs[i] and not gs[i-1] and min(gs[i])>=0:
        t=min(gs[i])
        single=len(gs[i])==1
        return t+int(single),W[i],(t if single else None)
    if gs[i-1] and not gs[i]:
        return 0,W[i]+min(0,K[i-1]+max(gs[i-1])),None
    return 0,W[i],None


def estimate(starts,config):
    gs,_=layout(starts,config)
    ords=order(gs)
    prev=None
    cost=nd=np=stages=0
    for i in ords:
        j=(i+1)%14
        for u in ([i,j] if prev!=i else [j]):
            lo,hi,_=profile(gs,u)
            nodes=1<<(hi-lo-1)
            cost+=hi-lo-1+nodes-1
            nd+=nodes
        cost+=int(profile(gs,i)[2] is not None)
        g=split_groups(i,gs[i])
        width=sum(count for _,chunk in g for _,count in chunk)
        cost+=width+int(max(gs[i])<0)
        np+=width
        stages+=len(g)
        prev=j
    return cost,stages,nd,np


def choose(starts,allow16=True):
    trials=[]
    for config in range(256):
        cost=estimate(starts,config)
        if not allow16:
            gs,_=layout(starts,config)
            if any(g and len(split_groups(i,g))>1 for i,g in enumerate(gs)):
                continue
        trials.append((cost,config))
    return min(trials)


def plan(starts,config):
    return sum(1<<x for x in starts).to_bytes(16,'little')+bytes([config])


def read_plan(info):
    assert len(info)==17
    starts={i for i in range(128) if (info[i>>3]>>(i&7))&1}
    return starts,info[16]


def encode(rows,info):
    starts,config=read_plan(info)
    gs,owner=layout(starts,config)
    rot=config&63
    a=params(config>>6)
    codes=[]
    for x,columns in rows:
        i,t=owner[x]
        j=(i+1)%14
        local=[(v-P[i]-rot+a[i])&127 for v in columns]
        assert max(local)<=32
        m=sum(1<<pos for pos in local)
        left=m&((1<<a[i])-1)
        m>>=a[i]
        right=m>>S[i]
        masks=[m&((1<<W[i])-1),(m>>W[i])&((1<<W[j])-1)]
        ids=[]
        for k,(idx,u) in enumerate(zip((i,j),masks)):
            lo,hi,mandatory=profile(gs,idx)
            expected=0 if mandatory is None else 1<<mandatory
            assert (u&((1<<lo)-1))==expected and u < 1<<hi
            u >>= lo
            sign=u>>(hi-lo-1)
            rank=u^((1<<(hi-lo))-1 if sign else 0)
            ids.append((rank,sign))
        if W[i]==10:
            ids.reverse()
        (d0,s0),(d1,s1)=ids
        h=max(0,-t)
        match=[]
        for tag,group in split_groups(i,gs[i]):
            offset=0
            for anchor,size in group:
                if anchor==h:
                    raw=right if h==0 else (left>>(a[i]-h+1))+(right<<(h-1))
                    assert raw<size
                    match.append((tag,offset+raw))
                offset+=size
        assert len(match)==1
        tag,e=match[0]
        assert d0<256 and d1<512 and e<512 and tag<16, (x,i,t,d0,d1,e,tag,masks,gs[i],config)
        word=d0+(d1<<8)+(e<<17)+(s0<<26)+(s1<<27)+(tag<<28)
        codes.append(word)
    return codes


def run(info,codes,b):
    starts,config=read_plan(info)
    rot=config&63
    gs,_=layout(starts,config)
    buf=bytearray(b'\xd6'*6144)
    outputs=[None]*len(codes)
    cnt=Counter()
    def src(k):
        row=b[(rot+k)&127]
        return sum(v<<(12*c) for c,v in enumerate(row))
    def put(i,v):
        assert 0<=i<1024
        off=4*(i+i//2)
        pair=int.from_bytes(buf[off:off+8],'little')
        shift=(i&1)*16
        pair=(pair&~(MASK48<<shift))|((v&MASK48)<<shift)
        buf[off:off+8]=pair.to_bytes(8,'little')
    def get(i):
        assert 0<=i<1024
        off=4*(i+i//2)
        u=(int.from_bytes(buf[off:off+8],'little')>>((i&1)*16)) & MASK48
        return (u^(1<<47))-(1<<47)
    def double(base,seed,positions,factor):
        put(base,seed)
        size=1
        for p in positions:
            v=src(p)*factor
            for k in range(size):
                put(base+size+k,get(base+k)+v)
            cnt['cost']+=size
            size*=2
        return size
    def build(i):
        lo,hi,_=profile(gs,i)
        key=P[i]
        total=sum(src(key+k) for k in range(lo,hi))
        cnt['cost']+=hi-lo-1
        n=double(BASE[i],total,range(key+lo,key+hi-1),-2)
        cnt['D']+=n
        return total
    prev=None
    for i in order(gs):
        j=(i+1)%14
        if prev!=i:
            first=build(i)
        else:
            first=get(BASE[i])
        second=build(j)
        u=((first+second+1)>>1)+BIAS
        cnt['cost']+=1
        mandatory=profile(gs,i)[2]
        if mandatory is not None:
            u+=src(P[i]+mandatory)
            cnt['cost']+=1
        for tag,groups in split_groups(i,gs[i]):
            cnt['stages']+=1
            pos=OUT[i]
            for h,size in groups:
                seed=u
                positions=[]
                if h:
                    seed+=src(P[i]-h)
                    cnt['cost']+=1
                    positions+=list(range(P[i]-h+1,P[i]))
                    tail=max(0,K[i]-h)
                else:
                    tail=K[i]+max(gs[i])
                positions+=list(range(P[i]+S[i],P[i]+S[i]+tail))
                assert size==double(pos,seed,positions,1)
                pos+=size
                cnt['P']+=size
            assert pos-OUT[i]<=(512 if S[i]==18 else 256)
            for k,word in enumerate(codes):
                if word>>28!=tag:
                    continue
                assert outputs[k] is None
                f,g=(j,i) if W[i]==10 else (i,j)
                a=get(BASE[f]+(word&255))
                d=get(BASE[g]+((word>>8)&511))
                e=get(OUT[i]+((word>>17)&511))
                x=(a if (word>>26)&1 else -a)+(d if (word>>27)&1 else -d)
                result=e+(x>>1)
                outputs[k]=tuple(((result>>(12*c))&4095)-2048 for c in range(4))
        prev=j
    assert len(buf)==6144 and all(x is not None for x in outputs)
    assert (cnt['cost'],cnt['stages'],cnt['D'],cnt['P'])==estimate(starts,config)
    return outputs


def verify(starts,configs,rng):
    rows=[]
    for x in sorted(starts):
        seqs=[range(1,16),range(9,24)]+[rng.sample(range(1,24),15) for _ in range(3)]
        for seq in seqs:
            rows.append((x,[x]+[(x+d)&127 for d in seq]))
    rng.shuffle(rows)
    mats=[[(rng.randrange(-128,128),-128,127,rng.randrange(-128,128)) for i in range(128)],
          [(127 if i%2 else -128,rng.randrange(-128,128),-128,127) for i in range(128)]]
    for config in sorted(set(configs)):
        info=plan(starts,config)
        codes=encode(rows,info)
        for b in mats:
            want=[tuple(sum(b[c][j] for c in cols) for j in range(4)) for x,cols in rows]
            assert run(info,codes,b)==want
    return len(rows)*len(set(configs))*len(mats)


def main():
    rng=Random(417)
    cases={
        'all':set(range(128)), 'single':{38}, 'first-negative':{121},
        'five-same':{0,1,125,126,127},'five-neighbor':{126,0,2,5,10},
        'five-adjacent':{0,9,18,27,36}, 'five-gaps':{0,18,36,64,91},
        'five-wrap':{115,121,125,1,8},'one-sided':{35,37,38,102,101},
        'two-split':set(range(38,48))|set(range(102,112)),
    }
    tested=0
    for name,starts in cases.items():
        base=estimate(starts,0)
        free,code=choose(starts)
        restricted,code14=choose(starts,False)
        assert free<=restricted<=base
        print(name,'base',base,'best',free,code,'14',restricted,code14)
        tested+=verify(starts,[0,192,code,code14],rng)
    for _ in range(24):
        starts=set(rng.sample(range(128),rng.choice([1,2,5,10,14,27])))
        tested+=verify(starts,[rng.randrange(256)],rng)
    print('row*rhs*config checks',tested)


if __name__=='__main__':
    main()
