"""Small numerical checks for the four-mobile extension of LOWER.md."""
from itertools import product
from math import prod


def single_outside(target,e):
    # With one term e outside A, a target either uses e, or is stored in A.
    # The e-free residue of a target containing e is unique.
    forced={m for m in target if m&e!=e}
    return len(forced|{m^e for m in target if m&e==e}|{0})-1


def check():
    single={1,2,4,8}
    triple={15^j for j in single}
    pairs=set(range(1,15))-single-triple
    H=single|pairs
    G=pairs|triple
    assert (len(H),len(G),len(H|G))==(10,10,14)
    for n in product(range(6),repeat=3):
        # If there were only four nonempty entries, or five entries in
        # only two arms, G leaves fewer than two wasted product choices.
        if sum(n)<=4 or (sum(n)==5 and 0 in n):
            assert prod(1+x for x in n)<=12
    # Four singleton assignments to two arms: one duplicated singleton
    # or extra pair cannot cover all the remaining within-arm pairs.
    for k in range(5):
        missing=k*(k-1)//2+(4-k)*(3-k)//2
        assert missing>max(1,k-1,3-k)
    for F,minimum in ((H,6),(G,7)):
        assert min(single_outside(F,e) for e in range(1,16))==minimum
    # If A already holds all ten terms of one layer pair, the other
    # pair of layers still needs at least two terms outside A.
    for F,T in ((H,G),(G,H)):
        assert all(any(y&e!=e for y in T-F) for e in range(1,16))
    # The x,2x,>=4x case with the third arm empty on both rows.
    for a,b in product(range(9),range(5)):
        if a+2*b<9 and (1+a)*(1+b)>=15:
            assert (a,b)==(4,2)
    price_checks=0
    for r in range(16):
        def outside(bound):
            return max(5-r, 2 if r<bound else 1 if r<10 else 0)
        h,g=outside(6),outside(7)
        assert r+2*h>=7 and r+2*g>=7
        total=max(h+g,2 if r<=10 else 1 if r<14 else 0)
        assert r+2*total>=11
        if r!=14:
            assert r+4*total>=15
        else:
            # Two shifts of the paired bit and one outside singleton
            # include both external masks needed by the all-off state.
            assert r+2>=15
        price_checks+=1
    checks=0
    for ws in product(range(1,13),repeat=3):
        if sum(ws)!=27:
            continue
        for signs in product((0,1),repeat=3):
            prices=[1<<(w-e) for w,e in zip(ws,signs)]
            i,j,k=sorted(range(3),key=prices.__getitem__)
            x,y,z=sorted(prices)
            core=list(ws)
            core[k]-=1
            assert sum(core)==26 and max(core)<=13 and core[i]<13
            if x==y:
                bound=5 if y==z else 6
            elif y==2*x:
                bound=7 if y==z else 9
            else:
                bound=11 if y==4*x else 15
            fixed=min(sum(p*((1<<r)-1) for p,r in zip(prices,split))
                      for split in product(range(5),repeat=3) if sum(split)==4)
            assert fixed==x*bound
            assert sum(prices)+fixed>=(4096,3072,2560,2048)[sum(signs)]
            checks+=1
    print("OK four mobile, local costs",price_checks,"width and sign choices",checks)


if __name__=="__main__":
    check()
