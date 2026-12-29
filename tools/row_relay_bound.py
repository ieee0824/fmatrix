"""Exhaust small row covers, certify the price bound and exhibit equality."""
from fractions import Fraction
from itertools import combinations, product


def groups(seq):
    """A fixed dropped nonzero code, arbitrary host labels."""
    return tuple(sum(1<<i for i,x in enumerate(seq) if x==j) for j in sorted(set(seq)))


def choices(parts,limit):
    # Different local keys of one host represent disjoint row sets.
    assert sum(p.bit_count() for p in parts)==sum(parts).bit_count()
    for k in range(min(limit,len(parts))+1):
        for selection in combinations(parts,k):
            yield sum(selection),k


def check(hosts,price):
    covered = count = 0
    options = []
    for parts,limit in hosts:
        options.append(list(choices(parts,limit)))
        order = sorted(parts,key=lambda p:-(p&~covered).bit_count())
        for p in order[:limit]:
            if (p&~covered).bit_count()>price:
                covered |= p
                count += 1
    gain = covered.bit_count()-price*count
    best = 0
    for allocation in product(*options):
        used = size = 0
        for mask,k in allocation:
            used |= mask
            size += k
        best = max(best,used.bit_count()-price*size)
    assert 0<=gain<=best<=gain+covered.bit_count()<=(price+2)*gain
    return gain,best


def witness(price):
    # Three host labels, one spare slot. Zero-code rows can enlarge
    # both original dictionaries without altering the coverage problem.
    assert price>=1
    t = price+1
    a = [0]*t+[1]*t+[2]*price
    b = [0]*t+[1]*price+[2]+[0]*price
    result = check([(groups(a),1),(groups(b),1)],price)
    assert result==(1,price+2)
    return result


def main():
    trials,lowest = 0,[Fraction(1)]*4
    for m in range(1,6):
        partitions = [groups(s) for s in product(range(3),repeat=m)]
        for a,b,p in product(partitions,partitions,range(4)):
            got,best = check([(a,1),(b,1)],p)
            if best:
                lowest[p] = min(lowest[p],Fraction(got,best))
            trials += 1
    assert trials==265716 and lowest[1]==Fraction(1,3)
    print("two hosts",trials,"minima",*[str(f) for f in lowest])
    more = 0
    for labels in product(range(3),repeat=6):
        parts = [groups(labels),groups((1,0,2,1,0,1)),groups((0,0,1,2,1,1))]
        for caps,p in product(product((1,2),repeat=3),range(3)):
            check(list(zip(parts,caps,strict=True)),p)
            more += 1
    assert more==17496
    print("three hosts",more)
    for p in range(1,257):
        witness(p)
    print("equality, prices 1..256")
    # The asymptotic family varies the alphabet.
    for t in range(1,129):
        a,b = [0]*t+[1]*t,[0]*t+list(range(1,t+1))
        assert check([(groups(a),1),(groups(b),1)],0)==(t+1,2*t)
    print("unpriced family, t=1..128")


if __name__=="__main__":
    main()
