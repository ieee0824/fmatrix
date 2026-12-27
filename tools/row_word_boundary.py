"""Sharp one-bit boundaries for a pair of K-word binary sum dictionaries."""
from argparse import ArgumentParser
from functools import reduce
from itertools import combinations,product
from math import isqrt
from operator import or_


def require(ok,detail):
    if not ok:
        raise AssertionError(detail)


def rank(rows):
    basis = {}
    for r in rows:
        while r:
            j = r.bit_length()-1
            if j not in basis:
                basis[j] = r
                break
            r ^= basis[j]
    return len(basis)


def marker(i,p):
    a,b,c = i%(p-1),i//(p-1)%p,i//((p-1)*p)
    return sum(1<<(p*x-int(x>0)+(a+b*x+c*x*x)%p) for x in range(5))


def check_markers(k,p):
    require(k>=3 and p>=5 and not any(p%d==0 for d in range(2,isqrt(p)+1)) and
            2*k-2<=(p-1)*p**2,"dimensions")
    marks = [marker(i,p) for i in range(2*k-2)]
    require(all(x.bit_count()==5 and x<1<<(5*p-1) for x in marks),"one symbol per block")
    require(all((u&v).bit_count()<=2 for u,v in combinations(marks,2)),"shared positions")
    return marks


def core(p):
    a = 7<<(5*p-1)
    c,b,d = (3<<(5*p+2*j) for j in range(1,4))
    flag = 1<<(5*p+8)
    return a,c,b,d,flag


def build(k,p,offset,changed):
    # A_i + B_j is disjoint addition. For the +1 case only, -1 denotes
    # one free zero operand. Every other reference is charged.
    a,c,b,d,flag = core(p)
    if offset==-1:
        special = [(0,0)]
        left,right = [a|c],[b|d]
    else:
        require(offset in (0,1),"core")
        special = [(0,1),(1,1),(1,0),(0,0)]
        if offset==1:
            special.insert(0,(0,-1))
        left,right = [a,c],[b,d]
    base = len(left)
    ids = []
    for i in range(2*(k-base)):
        value = marker(i,p) | (flag if i==0 else 0)
        if i<k-base:
            ids.append((len(left),0))
            left.append(value)
        else:
            ids.append((0,len(right)))
            right.append(value)
    if changed:
        left.append(left[0]|flag)
        special[-1] = (k,0)
    ids.extend(special)
    rows = []
    for i,j in ids:
        l,r = left[i],right[j] if j>=0 else 0
        require(not l&r,"overlapping words")
        rows.append(l|r)
    require(len(set(rows))==len(rows)==2*k+offset and 0 not in rows,"row count")
    require(len(left)==k+int(changed) and len(right)==k and
            len(set(left+right))==2*k+int(changed),"allocated words")
    require(set(i for i,j in ids)==set(range(len(left))) and
            {j for i,j in ids if j>=0}==set(range(k)),"unused word")
    return rows,ids,left,right


def unit_choices(x):
    return (0,)+tuple(1<<j for j in range(x.bit_length()) if x>>j&1)


def free_units(special,flag):
    first,last = special[:-1],special[-1]
    require(len(first)==4 and last&flag and all(x.bit_count()>=3 for x in special),"nonempty blocks")
    count = 0
    for omit in product(*map(unit_choices,first)):
        rest = [x^y for x,y in zip(first,omit,strict=True)]
        require(rank(rest)==4,"independent path")
        for f in unit_choices(last):
            if f==flag:
                # The entirety of the rest is one paid word. It cannot
                # also be used as part of any of the previous four rows.
                require(all((last^flag)&~x for x in first),"private closing edge")
            else:
                require(rank(rest+[last^f])==5,"changed rank")
            count += 1
    return count


def check(k,p):
    marks = check_markers(k,p)
    flag = core(p)[-1]
    for offset in (-1,0,1):
        old = build(k,p,offset,False)[0]
        new = build(k,p,offset,True)[0]
        require(old[:-1]==new[:-1] and old[-1]^new[-1]==flag and not old[-1]&flag,"one bit")
        require(reduce(or_,old)==reduce(or_,new),"live columns")
        if k==256 and p==11:
            require(reduce(or_,old)==(1<<64)-1,"all 64 bits active")
        private = 2*k-(2 if offset<0 else 4)
        for rows in (old,new):
            require([x & ((1<<(5*p-1))-1) for x in rows]==marks[:private]+[0]*(len(rows)-private),
                    "forced private words")
        if offset==-1:
            freq = sum(bool(x&flag) for x in new)
            require(freq==2<k and len(old)==2*(k-1)+1,"rare flag")
            why = f"flag frequency {freq} < {k}"
        elif offset==0:
            small = rank(old[private:]),rank(new[private:])
            require(small==(3,4),"rank certificate")
            why = f"private {private}, ranks {small}"
        else:
            count = free_units(new[private:],flag)
            require(count==4200,"all possible omissions")
            why = f"private {private}, single-column deletions {count}"
        print(f"K={k} p={p} rows={len(old)} width={5*p+9}: {why}")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",required=True)
    cli.parse_args()
    for size,prime in ((3,5),(4,5),(11,5),(64,7),(256,11)):
        check(size,prime)
