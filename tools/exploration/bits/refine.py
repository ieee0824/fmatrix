"""Parity cover by perfect matchings, table migration and fixed-width row coding.

Self-contained verification. No file access and no timing.
"""
from collections import Counter
from itertools import combinations, product
from math import comb
from random import Random


def canonical(edges):
    m = tuple(sorted(tuple(sorted(edge)) for edge in edges))
    assert len(set(x for pair in m for x in pair)) == 2*len(m)
    return m


def octet():
    # Group A is 0..3 and B is 4..7.
    out = {}
    for a, b in product((1,2,3),repeat=2):
        if 3 in (a,b):
            out[f"M{a}{b}"] = canonical(
                (i,i^d) for d,start in ((a,0),(b,4))
                for i in range(start,start+4) if i < i^d)
    for a,b in product((0,3),range(4)):
        alpha = 1 if b in (0,3) else 2
        beta = 1 if a == 0 else 2
        c,i = a^alpha, b^beta
        rest_a = set(range(4)) - {a,c}
        rest_b = set(range(4,8)) - {4+b,4+i}
        out[f"X{a}{b}"] = canonical(((a,4+i),(c,4+b),rest_a,rest_b))
    return out


F8 = octet()
ORDER = "X00 X03 X02 X01 M31 M32 M33 M13 M23 X31 X32 X30 X33".split()
PATH8 = [F8[k] for k in ORDER]


def embedding(m, blocks):
    def phi(x):
        return 4 * blocks[x // 4] + x % 4
    return canonical((phi(x),phi(y)) for x,y in m)


def full16():
    return [([embedding(m, (0,i)) for m in PATH8],
             [embedding(m, sorted(set((1,2,3)) - {i})) for m in PATH8])
            for i in (1,2,3)]


def snake16():
    for left, right in full16():
        for j,m in enumerate(left):
            for n in (right if j % 2 == 0 else right[::-1]):
                yield canonical(m+n)


def essential16(m):
    # Keep all inter-block matchings. For internal matchings retain only
    # those whose direction differs from 3 in at most one 4-vertex block.
    return (any(x//4 != y//4 for x,y in m)
            or sum((x^y)!=3 for x,y in m) <= 2)


def compatible(m):
    masks = [0]
    for x,y in m:
        t = (1<<x) | (1<<y)
        masks += [v | t for v in masks]
    return masks


def verify_cover(fam, n):
    assert len(set(fam)) == len(fam)
    tally = Counter()
    for m in fam:
        assert sorted(x for e in m for x in e) == list(range(n))
        tally.update(compatible(m))
    assert set(tally) == {t for t in range(1<<n) if t.bit_count()%2 == 0}
    edges = Counter(e for m in fam for e in m)
    assert len(edges) == comb(n,2)
    return Counter(edges.values()), Counter(tally[t] for t in tally if t.bit_count() == n//2 and t&1)


def cache_cost(path, capacity):
    # Edge tables only. Current matching cannot be evicted during its use.
    # Evict the retained, unneeded edges with farthest next uses.
    keep, reads = set(), 0
    for t, m in enumerate(path):
        need = set(m)
        reads += len(need - keep)
        def use(edge):
            return next((j for j in range(t+1,len(path)) if edge in path[j]),len(path))
        retain = sorted(keep-need, key=use)[:capacity - len(need)]
        keep = need.union(retain)
        assert len(keep) <= capacity
    return reads


def gap_cost(path, capacity):
    # Independent exhaustive test of the extra gaps we may bridge.
    uses = {}
    for t,m in enumerate(path):
        for e in m:
            uses.setdefault(e,[]).append(t)
    gaps = [(a+1,b) for ts in uses.values() for a,b in zip(ts,ts[1:]) if b>a+1]
    saved = 0
    for k in range(len(gaps)+1):
        if any(all(sum(a<=t<b for a,b in choice) <= capacity - len(path[t])
                   for t in range(len(path))) for choice in combinations(gaps,k)):
            saved = k
    return len(uses)+len(gaps)-saved


def masks16_schedule():
    # Keep 24 internal edges, all 16 cross edges of one side,
    # and at most 2 crossing edges of the other.
    within = {e for e in combinations(range(16),2) if e[0]//4 == e[1]//4}
    assert len(within) == 24
    seen = set(within)
    peak, visited = len(within), set()
    for left,right in full16():
        side = set(e for m in right for e in m)-within
        assert len(side)==16 and not (side & seen)
        seen.update(side)
        for m in left:
            transient = set(m)-within
            assert len(transient)<=2 and not (transient & seen)
            seen.update(transient)
            live = within | side | transient
            peak = max(peak,len(live))
            for n in right:
                assert set(m+n) <= live
                visited.add(canonical(m+n))
    return len(seen),peak,len(visited)


def lower16():
    # For a balanced split of 16 vertices, require a fixed pair or triple
    # to lie in the same half. There are respectively C(14,6) and C(13,5).
    assert comb(16,8)//2 == 6435
    assert comb(8,4)//2 == 35
    assert 183*35 < 6435 <= 184*35
    assert comb(14,6) == 3003 and comb(13,5) == 1287
    assert 15*184 + 20*12 < 3003
    assert 13*120 > 8*184
    assert 5*185 + 10*36 < 1287
    assert 14*8*185 == 37*comb(16,3)
    assert 37%3 != 0
    # Independent check of the balanced incidence counts for a single matching.
    closed = [t for t in compatible(tuple((j,j+1) for j in range(0,16,2))) if t.bit_count() == 8]
    for n, expected in ((2,(15,35)),(3,(5,15))):
        for u in combinations(range(16),n):
            same = int(len({x//2 for x in u}) < n)
            check = sum(all(t & (1<<x) for x in u) for t in closed)
            assert check == expected[same]


def comps(total,n):
    if n==1:
        yield total,
    else:
        for v in range(total+1):
            for c in comps(total-v,n-1):
                yield (v,)+c


def width(q,k):
    return (comb(q,k)-1).bit_length()


def score_tags(q,b):
    # q columns per final group. k is the number of pairs in a group.
    stats, tags, offsets = Counter(), [], {}
    for c in comps(8,128//q):
        w = sum(width(q,2*k) for k in c)
        stats[w] += 1
        offsets[c]=len(tags)
        tags += [(c,j) for j in range(1<<max(0,w-b))]
    return stats, tags, offsets


def rank_subset(xs):
    return sum(comb(x,j) for j,x in enumerate(sorted(xs),1))


def unrank_subset(r,n,k):
    if r>=comb(n,k):
        raise ValueError("invalid local rank")
    a=[]
    for j in range(k,0,-1):
        n -= 1
        while comb(n,j)>r:
            n -= 1
        r -= comb(n,j)
        a.append(n)
    return a


def choose_factors(fam,n):
    targets={}
    for i,m in enumerate(fam):
        for t in compatible(m):
            targets.setdefault(t,i)
    assert len(targets)==1<<(n-1)
    return targets


def encode(row,fam,q,b,tbits,targets,offsets):
    u = q//2
    t=0
    for x in row:
        t ^= 1<<(x//u)
    idx=targets[t]
    m=fam[idx]
    parts=[]
    for a,d in m:
        parts.append([x%u + (u if x//u==d else 0) for x in row if x//u in (a,d)])
    assert all(len(p)%2 == 0 for p in parts)
    c=tuple(len(p)//2 for p in parts)
    shift=0
    code=0
    for p in parts:
        code |= rank_subset(p) << shift
        shift += width(q,len(p))
    tag=offsets[c]+(code>>b)
    assert tag<1<<tbits
    return ((idx << (b+tbits)) | (tag<<b) | (code & ((1<<b)-1))).to_bytes(9,"little")


def decode(raw,fam,q,b,tbits,tags):
    u=q//2
    code=int.from_bytes(raw,"little")
    m=fam[code>>(b+tbits)]
    c,extra=tags[(code>>b)&((1<<tbits)-1)]
    r=(code&((1<<b)-1)) | extra<<b
    result=[]
    for e,k in zip(m,c):
        w=width(q,2*k)
        xs=unrank_subset(r&((1<<w)-1),q,2*k)
        result.extend(e[x//u]*u+x%u for x in xs)
        r>>=w
    assert r==0
    return sorted(result)


def cyclic_pair_ids(ids,modulus):
    if not ids:
        return []
    if len(ids)==1:
        return list(ids)
    v=sorted(ids)
    gaps=[(v[i]-v[i-1])%modulus for i in range(len(v))]
    j=gaps.index(max(gaps))
    out=[v[j]]+gaps[j+1:]+gaps[:j]
    assert max(out[1:])<=modulus//2
    return out


def ten_bytes(row,fam,q,targets,offsets,counts):
    # Encode, then independently reconstruct from 80 bits. Pair numbering
    # is lexicographic. A native implementation can number the slots by area.
    u=q//2
    s=8 if q==32 else 6
    n=128//q
    count_bits=8 if q==32 else 13
    pairlist=list(combinations(range(q),2))
    inverse={p:i for i,p in enumerate(pairlist)}
    mask=0
    for x in row:
        mask ^= 1<<(x//u)
    idx=targets[mask]
    parts=[]
    for a,d in fam[idx]:
        xs=sorted(x%u + (u if x//u==d else 0) for x in row if x//u in (a,d))
        assert len(xs)%2==0
        ids=[inverse[(xs[j],xs[j+1])] for j in range(0,len(xs),2)]
        parts.append(cyclic_pair_ids(ids,len(pairlist)))
    c=tuple(map(len,parts))
    # Absolute local IDs, no delta decoding. For q=32 the grouping is
    # supplied by the caller. For q=16 the grouping is inside the 80 bits.
    width_id=9 if q==32 else 7
    absolute=[]
    for p in parts:
        for i,t in enumerate(p):
            state=t if i==0 else (state+t)%len(pairlist)
            absolute.append(state)
    a=sum(x<<(width_id*i) for i,x in enumerate(absolute))
    if q==32:
        a |= offsets[c]<<72
    else:
        sep=sum(1<<(sum(c[:i+1])+i) for i in range(7))
        a |= (sep<<56)|(idx<<71)
    a=int.from_bytes(a.to_bytes(10,"little"),"little")
    if q==32:
        aa,cc=idx,counts[a>>72]
    else:
        aa=a>>71
        boundaries=[-1]+[i for i in range(15) if (a>>(56+i))&1]+[15]
        cc=tuple(v-u0-1 for u0,v in zip(boundaries,boundaries[1:]))
    assert cc==c and aa==idx
    out=[]
    off=0
    for e,k in zip(fam[aa],cc):
        for _ in range(k):
            state=(a>>(width_id*off))&((1<<width_id)-1)
            out.extend(e[x//u]*u+x%u for x in pairlist[state])
            off+=1
    assert off==8 and sorted(out)==row
    word=0
    z=0
    for j,p in enumerate(parts):
        for i,t in enumerate(p):
            word |= (t & ((1<<s)-1)) << (s*z)
            if i==0:
                word |= (t>>s) << (8*s+j)
            z+=1
    word |= offsets[c] << (8*s+n)
    word |= idx << (8*s+n+count_bits)
    encoded=word.to_bytes(10,"little")
    word=int.from_bytes(encoded,"little")
    m=fam[word>>(8*s+n+count_bits)]
    c=counts[(word>>(8*s+n))&((1<<count_bits)-1)]
    out=[]
    z=0
    for j,(edge,k) in enumerate(zip(m,c)):
        for i in range(k):
            v=(word>>(s*z))&((1<<s)-1)
            if i==0:
                state=v|(((word>>(8*s+j))&1)<<s)
            else:
                state=(state+v)%len(pairlist)
            out.extend(edge[x//u]*u+x%u for x in pairlist[state])
            z+=1
    assert z==8 and sorted(out)==row


def test_tags(q,b,tbits,fam):
    hist,tags,offsets=score_tags(q,b)
    print("tag data",q,len(offsets),len(tags),{w:v for w,v in hist.items() if w>b})
    assert len(tags) == {32:192,16:6890}[q]
    assert len(tags)<=(1<<tbits)
    assert len(fam)<=(1<<(72-b-tbits))
    for z,(c,hi) in enumerate(tags):
        assert z==offsets[c]+hi
    targets=choose_factors(fam,256//q)
    rng=Random(20261226)
    rows=[sorted(rng.sample(range(128),16)) for _ in range(512)]
    rows += [sorted(((x+i)%128 for x in range(16))) for i in range(128)]
    counts=list(offsets)
    tag10={c:i for i,c in enumerate(counts)}
    for row in rows:
        ten_bytes(row,fam,q,targets,tag10,counts)
        s=encode(row,fam,q,b,tbits,targets,offsets)
        assert decode(s,fam,q,b,tbits,tags)==row
    # Check local rank extremes for every admissible size.
    for k in range(0,17,2):
        for r in {0,comb(q,k)-1,comb(q,k)//2}:
            assert rank_subset(unrank_subset(r,q,k))==r


def main():
    assert len(F8)==13 and set(ORDER)==set(F8)
    print("8-vertex matchings")
    for name in ORDER:
        print(name," ".join(f"{a}{b}" for a,b in F8[name]))
    print("8-vertex edge frequencies and balanced cover multiplicities",verify_cover(PATH8,8))
    assert comb(6,2)==15 and 12+2<15 and 2*28>4*12
    common = [len(set(m) & set(n)) for m,n in zip(PATH8,PATH8[1:])]
    print("adjacent overlaps",common)
    assert common==[1]*4+[2]*4+[1]*4
    for cap,built in zip(range(4,9),[36,32,30,29,28]):
        assert cache_cost(PATH8,cap)==gap_cost(PATH8,cap)==built
        print("octet peak slots, built chunks, bytes, additions",cap,built,(960+256*cap)*8,960+256*built)
    lower16()
    all16 = list(snake16())
    f16 = list(dict.fromkeys(all16))
    print("16-vertex catalogue",len(all16),len(f16))
    assert len(all16)==507 and len(f16)==465
    print("16-vertex edge frequencies and balanced cover multiplicities",verify_cover(f16,16))
    assert masks16_schedule()==(120,42,465)
    full_cost=cache_cost(all16,8)
    pruned_cost=cache_cost(f16,8)
    print("snake16 new cross chunks, raw and pruned",full_cost,pruned_cost)
    assert pruned_cost <= full_cost <= 1368
    essential=[m for m in f16 if essential16(m)]
    assert len(essential)==441
    print("essential subfamily",len(essential),verify_cover(essential,16))
    balanced=[tuple(t for t in compatible(m) if t.bit_count()==8 and t&1) for m in essential]
    freq=Counter(t for xs in balanced for t in xs)
    assert all(any(freq[t]==1 for t in xs) for xs in balanced)
    print("essential family new cross chunks",cache_cost(essential,8))
    test_tags(32,60,8,PATH8)
    test_tags(16,50,13,essential)
    print("OK")


if __name__=="__main__":
    main()
