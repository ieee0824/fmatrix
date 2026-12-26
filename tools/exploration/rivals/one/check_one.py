"""Exact weighted distributions. Python 3.9+, standard library only."""
from collections import Counter
from functools import lru_cache
from itertools import combinations, product
from math import comb, prod

LINE6=(22,21,21,21,21,22)
CYCLE7=(19,18,18,19,18,18,18)
CYCLE10=(12,13,13,13,13)*2
def split(n):
    return tuple((n+i)//3 for i in range(3))

@lru_cache(None)
def triples(style):
    def valid(x):
        if 3 in x or style=='F': return True
        if x==(1,1,1): return style=='R'
        return (x.index(1)-x.index(2))%3==1
    return tuple(x for x in product(range(4),repeat=3) if sum(x)==3 and valid(x))

@lru_cache(None)
def remainder(x,style):
    def choices():
        for t in triples(style):
            y=tuple(a-b for a,b in zip(x,t))
            if min(y)>=0: yield (remainder(y,style)[0],t)
    return min(choices(),default=(sum(x),None))

@lru_cache(None)
def odds(cap,style):
    w=Counter()
    for x in product(*(range(v+1) for v in cap)):
        d=sum(x)
        if d>16: continue
        r,_=remainder(x,style)
        assert 0<=r<=(2 if style=='F' else 3)
        w[d,r]+=prod(comb(a,b) for a,b in zip(cap,x))
    return tuple((d,r,f) for (d,r),f in w.items())

# prefix=-1 while no zero encountered, else parity of first run
@lru_cache(None)
def law(caps,styles,cycle):
    states={(0,0,0,-1,0):1}
    for cap,style in zip(caps,styles):
        nxt=Counter()
        for (n,R,s,prefix,last),w in states.items():
            for a,r,h in odds(cap,style):
                if n+a>16: continue
                if r: key=(n+a,R+r,s,prefix,last^(r%2))
                elif prefix<0: key=(n+a,R,s,last,0)
                else: key=(n+a,R,s+last,prefix,0)
                nxt[key]+=w*h
        states=nxt
    out=Counter()
    for (n,R,s,prefix,last),w in states.items():
        if n!=16: continue
        if prefix<0: s+=last
        elif cycle: s+=prefix^last
        else: s+=prefix+last
        t=(16-R)//3
        assert R+3*t==16 and (R+s)%2==0
        out[t+(R+s)//2]+=w
    assert sum(out.values())==comb(sum(map(sum,caps)),16)
    return out

def costs(widths,styles,cycle):
    assert len(widths)==len(styles) and sum(widths)==128
    P=sum(comb(n,2) for n in widths)+sum(a*b for a,b in zip(widths,widths[1:]))
    if cycle:P+=widths[-1]*widths[0]
    T=sum(prod(comb(a,b) for a,b in zip(split(n),t)) for n,c in zip(widths,styles) for t in triples(c))
    return P,T,P+T+128

def profile(widths,styles,cycle,local=False):
    caps=tuple(map(split,widths))
    if not local: return law(caps,styles,cycle)
    out=Counter()
    groups=[(i,j) for i,u in enumerate(caps) for j,k in enumerate(u) for _ in range(k)]
    for start in range(128):
        win=Counter(groups[(start+j)%128] for j in range(24))
        x=tuple(tuple(win[i,j] for j in range(3)) for i in range(len(caps)))
        out.update(law(x,styles,cycle))
    assert sum(out.values())==128*comb(24,16)
    return out

def describe(config,local=True):
    print('params',config,costs(*config))
    for flag in range(1+local):
        dist=profile(*config,local=flag)
        print('local' if flag else 'uniform',sorted(dist.items()),'<=7 %.7f%%'%(100*(dist[6]+dist[7])/sum(dist.values())))

# Extra checks. Pairs removed across (0,1), (2,3), (4,5) only.

def holes():
    e=set()
    for i,a in product(range(3),range(6)):
        for j,b in ((-i,a),(-i,a+1),(1-i,a)):
            e.add(((i,a),(j%3,b%6)))
    assert len(e)==54
    for rel in (e,{(b,a) for a,b in e}):
        adj={a:{v for u,v in rel if u==a} for a,b in rel}
        for vals in adj.values():
            assert len(vals)==3
            assert tuple(sum(i==j for j,a in vals) for i in range(3)) in triples('C')
        assert all(len(a&b)<=1 for a,b in combinations(adj.values(),2))
    return e

@lru_cache(None)
def masks(block,style):
    # After removal of optimum triples, leave the first h_j positions
    # of each selected subgroup. Sum the weights for each exact leftover.
    sizes=tuple(map(len,block))
    result=Counter()
    for x in product(*(range(1+n) for n in sizes)):
        if sum(x)>16: continue
        r,t=remainder(x,style)
        if r not in (1,2): continue
        h=x
        while t is not None:
            h=tuple(a-b for a,b in zip(h,t))
            _,t=remainder(h,style)
        choices=[]
        for j,(arr,w,l) in enumerate(zip(block,x,h)):
            choices.append([(tuple((j,arr[k]) for k in jj),
                             comb(len(arr)-1-jj[-1] if jj else len(arr),w-l))
                            for jj in combinations(range(len(arr)),l)])
        for row in product(*choices):
            residual=tuple(v for g,b in row for v in g)
            result[residual,sum(x)]+=prod(b for g,b in row)
    assert sum(result.values())==sum(w for a,r,w in odds(sizes,style) if r in (1,2))
    by= {}
    for (v,n),w in result.items():
        if w: by.setdefault(v,[]).append((n,w))
    return by

HOLES=holes()

@lru_cache(None)
def weakstep(a,b,c,d):
    # A lost link is represented by an extra zero inserted between blocks.
    w=Counter()
    for x,r,u in odds(tuple(map(len,a)),c):
        for y,s,v in odds(tuple(map(len,b)),d):
            if x+y<=16:w[x+y,(r,s)]+=u*v
    if not any(a) or not any(b): return tuple(w.items())
    l=masks(a,c); h=masks(b,d)
    lost={((x,),(y,)) for x,y in HOLES}
    for rel,swap in [(HOLES,False),({(y,x) for x,y in HOLES},True)]:
        for x in {i for i,j in rel}:
            for yy in combinations(sorted(y for z,y in rel if x==z),2):
                lost.add((yy,(x,)) if swap else ((x,),yy))
    for U,V in lost:
        r,s=len(U),len(V)
        for n,u in l.get(U,()):
            for m,v in h.get(V,()):
                if n+m<=16:
                    w[n+m,(r,s)]-=u*v
                    w[n+m,(r,0,s)]+=u*v
    assert min(w.values())>=0
    return tuple((k,v) for k,v in w.items() if v)

def weaklaw(blocks,styles):
    states={(0,0,0,-1,0):1}
    for i in (0,2,4,6):
        if i==6:
            choices=[((n,(r,)),v) for n,r,v in odds(tuple(map(len,blocks[i])),styles[i])]
        else:
            choices=weakstep(blocks[i],blocks[i+1],styles[i],styles[i+1])
        nxt=Counter()
        for (n,R,s,f,l),w in states.items():
            for (m,run),v in choices:
                if n+m>16: continue
                t,p,q=s,f,l
                for r in run:
                    if r:q^=r%2
                    elif p<0:p,q=q,0
                    else:t,q=t+q,0
                nxt[n+m,R+sum(run),t,p,q]+=w*v
        states=nxt
    out=Counter()
    for (n,R,s,f,l),w in states.items():
        if n==16:
            s+=l if f<0 else f^l
            out[(16-R)//3+(R+s)//2]+=w
    assert max(out)<=8
    assert sum(out.values())==comb(sum(sum(map(len,b)) for b in blocks),16)
    return out

def weakprofile(styles):
    data=tuple(tuple(tuple(range(n)) for n in split(w)) for w in CYCLE7)
    out=weaklaw(data,styles)
    print('sparse',styles,'uniform',sorted(out.items()),'<=7 %.7f%%'%(100*(1-out[8]/sum(out.values()))))
    local=Counter()
    places=[(i,j,k) for i,t in enumerate(data) for j,G in enumerate(t) for k in G]
    for a in range(128):
        sel=set(places[(a+b)%128] for b in range(24))
        block=tuple(tuple(tuple(k for k in G if (i,j,k) in sel) for j,G in enumerate(t)) for i,t in enumerate(data))
        local.update(weaklaw(block,styles))
    assert sum(local.values())==128*comb(24,16)
    print('sparse',styles,'local',sorted(local.items()))

def left_check(P,T):
    # Fixed 12-byte format with a 5-bit prefix in the seven-read case.
    assert P+128<=3968 and T<=4096 and P+128+T<=8192
    def pack(ids):
        if len(ids)==7:
            bits=31
            for x in ids:bits=(bits<<13)|x
        else:
            bits=0
            for x,y in zip(ids[::2],ids[1::2]):
                bits=(bits<<24)|(x<<12)|(y-(P+128 if x>=P else 0))
        return bits.to_bytes(12,'big')
    def unpack(data):
        bits=int.from_bytes(data,'big')
        if bits>>91==31:return [(bits>>k)&8191 for k in range(78,-1,-13)]
        ids=[]
        for k in (72,48,24,0):
            x,y=(bits>>(k+12))&4095,(bits>>k)&4095
            ids.extend((x,y+(P+128 if x>=P else 0)))
        return ids
    for ids in ([P+127,P+128+T-1,0,1,P-1,P-2,P,P+128],
                [P-1,0,P-2,1,P-3,2,P-4,3],
                [P+128+T-1,P+128,P+127,P-1,0,1,2]):
        assert unpack(pack(ids))==ids
    # Alternative 11-byte bound using unordered rankings.
    num=comb(P,4)+comb(P,2)*128*T+comb(128,2)*comb(T,2)
    assert num<=2**43 and (P+128)//2<=2048
    print('left OK',P,T,'unordered 4-term count',num)

if __name__=='__main__':
    for config in ((LINE6,'C'*6,False),(CYCLE7,'C'*7,True),(CYCLE10,'F'*10,True),
                   (CYCLE7,'CRRCRRR',True)):
        describe(config)
    for st in ('CCCCCCC','CRRCRRR'):
        weakprofile(st)
        p,t,_=costs(CYCLE7,st,True)
        for k in (0,162):left_check(p-k,t)
