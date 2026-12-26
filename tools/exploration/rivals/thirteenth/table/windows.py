"""Three direct index fields into one packed unsigned dictionary.

Default tests are by count and group profile. --all also checks all 74,613
six-hole supports for each of two concrete layouts.
"""
from collections import defaultdict
from itertools import combinations, permutations, product
from math import comb
from sys import argv
from check import F, choices, slots


def layout(u, family, length):
    """Return (owner bit mask, count) runs, or None if no layout exists."""
    lo, h, j = sorted(range(3), key=family.__getitem__)
    s = family[lo]
    g = family[h]-s
    assert s > 0
    p = [u[i]-s-(g if i != lo else 0) for i in range(3)]
    slack = [z-v for z,v in zip(length,u)]
    if min(slack)<0:
        return None
    for left,right in combinations(range(3),2):
        mid = 3-left-right
        if slack[left]+slack[right]<p[mid]:
            continue
        common = [(7,s),(7^(1<<lo),g)]
        if g and mid == lo:
            if slack[left]>=p[mid]:
                x = p[mid]
            elif slack[right]>=p[mid]:
                x = 0
                common.reverse()
            elif slack[mid]>=g:
                x = slack[left]
            else:
                continue
        else:
            if g and right == lo:
                left,right = right,left
            x = min(slack[left],p[mid])
        runs = [(1<<left,p[left]),(1<<mid,x)]+common+[
            (1<<mid,p[mid]-x),(1<<right,p[right])]
        return tuple((m,v) for m,v in runs if v)
    return None


def valid(runs, u, length):
    for i in range(3):
        z = 0
        hits = []
        for mask,count in runs:
            assert count>0
            if mask&(1<<i):
                hits.append((z,z+count))
            z += count
        assert sum(b-a for a,b in hits)==u[i]
        if hits[-1][1]-hits[0][0]>length[i]:
            return False
    return True


def small():
    # Compare against placing each individual cell in any order. The
    # restricted test has a common cell, zero/one two-arm cell and up to
    # four private cells. Each of the three windows may have 0..2 slack.
    checks=0
    for p in product(range(3),repeat=3):
        if sum(p)>4:
            continue
        for g in range(2):
            family=(1,1+g,1+g)
            u=tuple(x+y for x,y in zip(p,family))
            cells=[7]+[6]*g+[1]*p[0]+[2]*p[1]+[4]*p[2]
            front=[]
            for order in set(permutations(cells)):
                spans=[]
                for i in range(3):
                    ids=[j for j,m in enumerate(order) if m&(1<<i)]
                    spans.append(ids[-1]-ids[0]+1)
                front.append(tuple(spans))
            front=set(front)
            for extra in product(range(3),repeat=3):
                length=tuple(x+y for x,y in zip(u,extra))
                got=layout(u,family,length)
                want=any(all(a<=b for a,b in zip(span,length)) for span in front)
                assert (got is not None)==want,(u,family,length,got,want)
                if got:
                    assert valid(got,u,length)
                checks+=1
    print("window order checks",checks)


def designs(n=22):
    d=min(16,n-16)
    for a,ws in choices(n):
        menus=[[slots(w,a,b,d) for b in range(d+1)] for w in ws]
        common=[F(a,b) for b in range(d+1)]
        for i in range((d if a else 0)+1):
            for j in range((d-i if a else 0)+1):
                bs=(i,j,d-i-j if a else 0)
                u=tuple(t[b] for t,b in zip(menus,bs))
                family=tuple(common[b] for b in bs)
                yield a,ws,bs,u,family


def sweep():
    # One physical slot per distinct mask, no duplicate copies. The local
    # index must be added to a single fixed base per arm. A record may be
    # visible in the window of an arm that will never use it.
    bounds=(18,19,20,21)
    best={budget:None for budget in bounds}
    native={budget:None for budget in bounds}
    for a,ws,bs,u,fam in designs():
        bits=tuple((v-1).bit_length() for v in u)
        cost=sum(u)-sum(fam)+max(fam)
        for budget in bounds:
            rem=budget-sum(bits)
            if rem<0:
                continue
            if native[budget] is None or cost<native[budget]:
                native[budget]=cost
            if best[budget] and cost>=best[budget][0]:
                continue
            for i in range(rem+1):
                for j in range(rem-i+1):
                    k=rem-i-j
                    lengths=tuple(1<<(v+x) for v,x in zip(bits,(i,j,k)))
                    runs=layout(u,fam,lengths)
                    if runs:
                        assert valid(runs,u,lengths)
                        assert sum(z for _,z in runs)==cost
                        best[budget]=(cost,a,ws,bs,u,lengths,runs)
                        break
                else:
                    continue
                break
    for budget in bounds:
        print("n22",budget,"optimistic",native[budget],"direct",best[budget])
    assert best[20] and best[20][0]<=221
    assert best[21] and best[21][0]==199


def packed(ws,a,bits,runs,full):
    """Construct a physical dictionary, then encode and decode by bit fields."""
    assert len(ws)==3 and sum(ws)+a==21
    def sub(lo,width,d):
        for k in range(min(width,d)+1):
            for group in combinations(range(lo,lo+width),k):
                yield sum(1<<j for j in group),k
    owners=defaultdict(int)
    first=0
    for i,w in enumerate(ws):
        for x,k in sub(first,w,6):
            for extra,_ in sub(21-a,a,max(0,2-k)):
                owners[x|extra] |= 1<<i
        first+=w
    by_type=defaultdict(list)
    for x,flags in owners.items():
        by_type[flags].append(x)
    physical=[]
    for flags,num in runs:
        physical.extend(by_type[flags][:num])
        del by_type[flags][:num]
    assert not any(by_type.values())
    pos={m:i for i,m in enumerate(physical)}
    assert len(pos)==len(owners)==len(physical)
    bases=[]
    for i,width in enumerate(bits):
        legal=[pos[x] for x,m in owners.items() if m&(1<<i)]
        base=min(min(legal),len(physical)-(1<<width))
        assert base>=0 and max(legal)<base+(1<<width)
        bases.append(base)
        # The last arm takes the upper 48 bits of an 8-byte read that
        # starts two bytes earlier. Other arms take the lower 48.
        assert (min(legal)>0 if i==2 else max(legal)+1<len(physical))
    def test(s):
        mobile=s & (((1<<a)-1)<<(21-a))
        word=first=off=0
        for i,w in enumerate(ws):
            group=s&(((1<<w)-1)<<first)
            for _ in range(max(0,2-bin(group).count("1"))):
                bit=mobile&-mobile
                mobile ^= bit
                group |= bit
            rank=pos[group]-bases[i]
            assert 0<=rank<1<<bits[i]
            word |= rank<<off
            first+=w
            off+=bits[i]
        assert not mobile and word<1<<sum(bits)
        actual=0
        for base,width in zip(bases,bits):
            x=physical[base+(word&((1<<width)-1))]
            assert not actual&x
            actual |= x
            word >>= width
        assert actual==s&((1<<21)-1)
    if full:
        count=0
        for chosen in combinations(range(22),6):
            test(sum(1<<j for j in chosen))
            count+=1
        assert count==comb(22,6)
    else:
        count=0
        for ks in product(*(range(w+1) for w in (*ws,a,1))):
            if sum(ks)!=6:
                continue
            first=s=0
            for k,w in zip(ks,(*ws,a,1)):
                s |= ((1<<k)-1)<<first
                first+=w
            test(s)
            count+=1
    print("physical",len(physical),"bits",bits,"bases",bases,
          "all supports" if full else "profiles",count)


if __name__=="__main__":
    small()
    sweep()
    packed((4,4,4),9,(7,7,7),[(1,51),(2,25),(7,46),(2,26),(4,51)],"--all" in argv)
    packed((4,5,6),6,(6,7,7),[(2,61),(1,37),(7,22),(1,2),(4,99)],"--all" in argv)
    print("OK")
