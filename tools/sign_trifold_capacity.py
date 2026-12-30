"""Exact width capacity with fixed sign-table addresses and origin shifts."""
from itertools import combinations_with_replacement, product
from trit_signs import require


def least(bits, groups):
    """Minimum unmerged cells at fixed sum, each width positive."""
    if not groups <= bits:
        raise ValueError("zero width")
    q, r = divmod(bits, groups)
    return (groups+r) << q


def capacity(groups, cells, mode):
    # "pairs" needs a local unpaired table. "carry" can defer the
    # combined translation to an unpaired table of another sweep.
    # "path" is tight for any fixed incidence forest with an odd
    # component available somewhere. Here the total is 21 tables.
    discount = {"plain":0, "pairs":(groups-1)//2, "carry":groups//2, "path":groups-1}[mode]
    bits = groups-1
    while least(bits+1,groups)-discount <= cells:
        bits += 1
    return bits


def book(cells, mode):
    return {g:capacity(g,cells,mode) for g in range(1,20)}


def maximum(cells, mode):
    cap = book(cells,mode)
    return max(sum(cap[g] for g in p) for p in combinations_with_replacement(cap,3)
               if sum(p)==21)


def witnesses(cells, mode):
    cap = book(cells,mode)
    out = set()
    for counts in combinations_with_replacement(cap,3):
        if sum(counts)!=21 or sum(cap[g] for g in counts)<128:
            continue
        for widths in product(*(range(g,cap[g]+1) for g in counts)):
            if sum(widths)!=128:
                continue
            if all(a<b or x<=y for a,b,x,y in zip(counts,counts[1:],widths,widths[1:])):
                out.add((counts,widths))
    return out


def check():
    require(least(128,20)==1792,"20-way expansion")
    require(all(least(128,g)-g+3>3*512 for g in range(3,21)),"20 lookup lower bound")
    for mode,peak,ways in (("plain",512,9),("pairs",509,3),("carry",508,1),("path",505,1)):
        require(maximum(peak-1,mode)<128<=maximum(peak,mode), "minimax peak")
        opts = witnesses(peak,mode)
        require(len(opts)==ways,"optimal count")
        if mode=="pairs":
            require(opts=={((5,8,8),(32,48,48)),((6,7,8),(37,43,48)),
                           ((7,7,7),(42,43,43))},"all pair optima")
        if mode in ("carry","path"):
            require(opts=={((5,8,8),(32,48,48))},f"unique {peak}-slot split")
        print(mode,peak,maximum(peak-1,mode),maximum(peak,mode),len(opts))


if __name__=="__main__":
    check()
