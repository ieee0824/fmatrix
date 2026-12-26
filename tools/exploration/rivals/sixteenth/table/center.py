"""Use a final entry per high interval as its shift. Run next to compare.py."""
from compare import (rect,bfs,pc,positions,vec_add,linear,apply_delta,delta,
                     blocks,plan,roots,cost,Counts)


def tree_in_place(p,width):
    """A tree program can store its signed shifts in the last consumer's slot."""
    terms,program,depth=plan(p,width)
    last={}
    dst=len(p.low)
    for src,w,ids in program:
        for j,code in enumerate(ids):
            last[code]=dst+j*w
        dst+=w*len(ids)
    assert len(set(last.values()))==len(terms) and dst==len(p.masks)
    # Symbolic masks verify every read-before-write and the final ordering.
    out=list(p.masks[:len(p.low)])+[None]*(dst-len(p.low))
    for i,q in enumerate(terms):
        out[last[i]]=q
    dst=len(p.low)
    for src,w,ids in program:
        assert src+w<=dst
        values=[out[last[i]] for i in ids]  # Read entire batch first.
        for plus,minus in values:
            u=rect.spread(plus,p.high_bits)
            v=rect.spread(minus,p.high_bits)
            for j in range(src,src+w):
                m=out[j]
                assert not m&u and m&v==v
                out[dst]=(m^v)|u
                dst+=1
    assert tuple(out)==p.masks
    # Per difference: two mask bytes and one final slot (uint16).
    # Per batch: uint16 source, uint8 width and count, then uint16 slots.
    return 4*len(terms)+4*len(program)+2*(len(p.high)-1)


def spans(p):
    out=[]
    base=0
    for a,w,r in p.runs:
        for _ in range(r):
            out.append((base,a,w))
            base+=w
    assert base==len(p.masks)
    return out


def center(n,p,pick):
    base={32:4,36:6,40:5}[n]
    ranges=spans(p)
    ok=[j for j,m in enumerate(p.low) if m<1<<base and
        all(a<=j<a+w for _,a,w in ranges)]
    if not ok:
        return None
    def score(j):
        return sum((j-a+1)//2+(a+w-j)//2 for _,a,w in ranges[1:])
    return min(ok,key=lambda i:(score(i),pc(p.low[i]),i)) if pick else ok[0]


def generate(vertices,root,x,write,seed):
    """Signs of root coordinates are reversed in the original subtraction."""
    at={root:seed}
    write(root,seed)
    alu=0
    for parent,child in bfs(vertices,root):
        j=(parent^child).bit_length()-1
        if parent==root:
            # The incident edge is already one of the signed X columns.
            at[child]=x[j]
        else:
            negative=bool((parent^root)&(1<<j))
            at[child]=vec_add(at[parent],x[j],negative)
            alu+=1
        write(child,at[child])
    return alu


def simulate(n,part,p,u,x,bias,width):
    L,H,N=len(p.low),len(p.high),len(p.masks)
    base={32:4,36:6,40:5}[n]
    lows=[x[i] for i in p.low_bits]
    highs=[x[i] for i in p.high_bits]
    h0=p.high[0]
    ranges=spans(p)
    hi={h:i for i,h in enumerate(p.high)}
    out=[None]*N
    reads=adds=stores=0
    zero=(0,)*4
    # In the anchor A, retain h0's final row and use the first slot in
    # every later run as temporary storage. In B,C use the final location.
    def slot(j):
        b,a,w=ranges[j]
        return b if u is None else b+u-a
    def high_write(h,v):
        if h!=h0:
            out[slot(hi[h])]=v
    signed_high=[vec_add(zero,v,True) if (h0>>i)&1 else v for i,v in enumerate(highs)]
    adds+=generate(p.high,h0,signed_high,high_write,zero)
    stores+=H-1
    if u is None:
        row,aa,rr,_,_=roots(n,part,p,x,bias)
        out[:L]=row
        adds+=aa
        reads+=rr
    else:
        core=[m for m in p.low if m<1<<base]
        ilow={m:i for i,m in enumerate(p.low)}
        u0=p.low[u]
        signed_low=[vec_add(zero,v,True) if (u0>>i)&1 else v for i,v in enumerate(lows)]
        def low_write(m,v):
            out[ilow[m]]=v
        adds+=generate(core,u0,signed_low,low_write,zero)
        assert out[u]==zero
        if L>len(core):
            assert L==len(core)*4
            for k in sorted(set(map(pc,core))):
                ms=[m for m in core if pc(m)==k]
                reads+=len(ms)
                adds+=3*((len(ms)+1)//2)
                for m in ms:
                    val=out[ilow[m]]
                    a=vec_add(val,lows[base])
                    b=vec_add(val,lows[base+1])
                    low_write(m|(1<<base),a)
                    low_write(m|(2<<base),b)
                    low_write(m|(3<<base),vec_add(a,lows[base+1]))
    stores+=L
    for batch in blocks(p,width):
        a=batch.start
        end=a+batch.count
        bands=[(a,end)] if u is None else [(a,u),(u+1,end)]
        deltas=[out[slot(hi[h])] for h in batch.highs]
        reads+=len(deltas)
        for lo,up in bands:
            assert lo<=up
            reads+=up-lo
            adds+=len(deltas)*((up-lo+1)//2)
            stores+=len(deltas)*(up-lo)
            for k,d in enumerate(deltas):
                basepos=ranges[batch.first+k][0]
                for r in range(lo,up):
                    out[basepos+r-a]=vec_add(out[r],d)
    assert out==[vec_add(bias,linear(x,m)) for m in p.masks]
    assert stores==N+(H-1 if u is None else 0)
    return Counts(adds,reads,stores,0,3*len(p.runs)+int(u is not None))


def test(n,move,width):
    plans=[rect.make(n,i,move) for i in range(3)]
    u=[center(n,p,True) for p in plans]
    if n==32 and move:
        assert u[0] is None
    u[0]=None
    assert u[1] is not None and u[2] is not None
    zero=(0,)*4
    K=(16*127,(-128*16)&65535,16*15,(-37*16)&65535)
    columns=[]
    biases=[K,zero,zero]
    extra=0
    in_place=0
    for i,p in enumerate(plans):
        # Distinct coefficient probes; a reused transferred column may
        # even take a different symbolic value before summing the biases.
        x=[tuple((j*259+k*43+i*111-43)&65535 for k in range(4))
           for j in range(len(p.low_bits)+len(p.high_bits))]
        columns.append(x)
        in_place+=tree_in_place(p,width)
        if i:
            m=p.masks[u[i]]
            assert m==(rect.spread(p.low[u[i]],p.low_bits)|rect.spread(p.high[0],p.high_bits))
            v=linear(x,m)
            biases[i]=vec_add(zero,v,True)
            biases[0]=vec_add(biases[0],v)
            extra+=pc(m)
    assert vec_add(vec_add(*biases[:2]),biases[2])==K
    count=[simulate(n,i,p,u[i],columns[i],biases[i],width) for i,p in enumerate(plans)]
    print("n",n,"move",int(move),"bundle",width,"u positions",u,
          "ALU",sum(c.alu for c in count)+extra,
          "read8",sum(c.read for c in count),"write8",sum(c.write for c in count),
          "recipeB",sum(c.plan for c in count),"tree-inplace-B",in_place)


if __name__=="__main__":
    for move in (True,False):
        for n in (32,36,40):
            test(n,move,4)
    print("OK")
