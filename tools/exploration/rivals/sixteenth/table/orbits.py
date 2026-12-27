"""Pair related XY masks by a column involution; follow one-bit edges.

Only the partner's rectangles.table_masks is used as the legality oracle.
"""
from collections import defaultdict, deque
from compare import rect,pc,positions,linear,vec_add,delta,apply_delta


def parameters(n,part,move):
    if n==36:
        if part==0:
            return 11,(1,0,3,2,5,4,6,8,7,10,9),0
        return 12,tuple(j^1 for j in range(12)),0
    w=4 if n==32 else 5
    return 2*w,tuple((i+w)%(2*w) for i in range(2*w)),int(n==32 and part==0)*2


def permute(m,pi):
    return sum(1<<pi[j] for j in positions(m))


def root_tree(keys,pi):
    # Traversal decides orientation. Sorting each pair independently at
    # lookup time would occasionally interchange the two SIMD lanes.
    canonical={min(m,permute(m,pi)) for m in keys}
    root=min(canonical,key=lambda x:(pc(x),x))
    seen={root}
    children=defaultdict(list)
    active=deque([root])
    while active:
        m=active.popleft()
        for j in range(len(pi)):
            y=m^(1<<j)
            k=min(y,permute(y,pi))
            if y in keys and k not in seen:
                seen.add(k)
                children[m].append((y,j))
                active.append(y)
    assert seen==canonical, (len(keys),sorted(canonical-seen)[:5])
    sizes={}
    def reorder(m):
        sizes[m]=1+sum(reorder(y) for y,j in children[m])
        children[m].sort(key=lambda edge:sizes[edge[0]])
        return sizes[m]
    reorder(root)
    return root,children,len(canonical)


def tail_tree(active,z0):
    # In eight4 A, z=1 may be isolated. Its edge from z=2 uses a single
    # preformed column difference. No other non-single edge is allowed.
    seen={z0}
    arcs=[]
    while len(seen)<len(active):
        _,u,v=min((pc(a^b),a,b) for a in seen for b in active if b not in seen)
        assert pc(u^v)==1 or (u,v)==(2,1)
        seen.add(v)
        arcs.append((u,v))
    return arcs


def test(n,part,move):
    oracle=rect.table_masks(n,part,move)
    w,pi,z0=parameters(n,part,move)
    assert all(pi[pi[i]]==i for i in range(w))
    tails=defaultdict(set)
    for mask in oracle:
        tails[mask&((1<<w)-1)].add(mask>>w)
    for m,allowed in list(tails.items()):
        assert z0 in allowed and set(allowed)==tails[permute(m,pi)]
    root,children,P=root_tree(tails,pi)
    # A fixed category order is shared by the different parts in the
    # transpose case. Each category has one tail family.
    def group(m):
        if n==36:
            return (int(part!=0 and pc(m&63)==3 and pc(m>>6)==2),)
        cut=w//2
        return tuple(sorted((pc(m&((1<<cut)-1)),pc(m>>cut))))
    b=[(-128+(79*j+21)%256,127 if j%2 else -128,
        -128 if j%3 else 127,-128+(113*j+31)%256) for j in range(16)]
    pivot=(127,-128,1,-43)
    xx=[vec_add(v,pivot,True) for v in b]
    K=tuple((16*v if part==0 else 0)&65535 for v in pivot)
    seed=vec_add(K,linear(xx[w:],z0))
    packed=[(xx[j],xx[pi[j]]) for j in range(w)]
    def pair_step(v,t,negate):
        return tuple(vec_add(a,c,negate) for a,c in zip(v,t))
    xy=defaultdict(list)
    depth=live=0
    def walk(m,v,stack,d):
        nonlocal depth,live
        depth=max(depth,d)
        live=max(live,stack)
        mate=permute(m,pi)
        assert group(m)==group(mate)
        assert v[0]==vec_add(seed,linear(xx,m))
        assert v[1]==vec_add(seed,linear(xx,mate))
        xy[group(m)].append(((m,mate),v))
        for i,(y,j) in enumerate(children[m]):
            last=(i+1==len(children[m]))
            walk(y,pair_step(v,packed[j],bool(m&(1<<j))),stack+int(not last),d+1)
    walk(root,(vec_add(seed,linear(xx,root)),vec_add(seed,linear(xx,permute(root,pi)))),1,0)
    assert live<=P.bit_length()
    # Place all fixed points of an orbit category after its non-fixed
    # pairs. A fixed point writes just one eight-byte slot.
    full_output={}
    fixed=0
    reread=0
    tail_ops=0
    swaps=set()
    for key,rows in sorted(xy.items()):
        chosen=[]
        for singleton in (False,True):
            for (a,c),(u,v) in rows:
                if (a==c)!=singleton:
                    continue
                chosen.append((a,u))
                if not singleton:
                    chosen.append((c,v))
                else:
                    fixed+=1
                    assert u==v
        assert len(chosen)%2==0
        allowed=tails[chosen[0][0]]
        assert all(tails[m]==allowed for m,v in chosen)
        if len(allowed)>1:
            reread+=len(chosen)
        arcs=tail_tree(allowed,z0)
        tail_ops+=len(arcs)*len(chosen)//2
        for a,v in chosen:
            values={z0:v}
            for left,right in arcs:
                if pc(left^right)==2:
                    swaps.add(delta(left,right))
                values[right]=apply_delta(values[left],xx[w:],delta(left,right))
            for z,t in values.items():
                key=a|(z<<w)
                assert key not in full_output
                full_output[key]=t
    assert set(full_output)==oracle
    assert all(v==vec_add(K,linear(xx,m)) for m,v in full_output.items())
    assert 2*P==len(tails)+fixed
    seed_add=pc(root)+pc(z0)-int(part!=0)
    alu=P-1+seed_add+tail_ops+len(swaps)
    assert alu==(len(oracle)+fixed)//2+seed_add-1+len(swaps)
    return len(oracle),len(tails),fixed,P,depth,live,seed_add,len(swaps),alu,reread


if __name__=="__main__":
    print("n part N XY fixed pairs depth live seed swaps ALU read8")
    for move in (True,False):
        for n in (32,36,40):
            data=[test(n,p,move) for p in range(3)]
            if move:
                for i,row in enumerate(data):
                    print(n,i,*row)
            print("total",n,"move",int(move),"ALU/read8/write8",
                  *(sum(row[j] for row in data) for j in (8,9,0)))
    print("OK")
