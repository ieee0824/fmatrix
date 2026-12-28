"""Exhaust small shared-origin dictionaries without the structural lemmas.

The lower-bound check labels an entry first by an ordinary support if
available, otherwise by its initial support. It then checks *all* binary
role assignments in parallel. The positive test builds dictionaries whose
minimum number of actually dual-use entries is known.
"""
from argparse import ArgumentParser
from functools import lru_cache
from itertools import product


def require(value, message):
    if not value:
        raise ValueError(message)


def subsets(mask):
    original = mask
    while True:
        yield mask
        if mask == 0:
            return
        mask = (mask-1) & original


def points(mask):
    while mask:
        p = mask & -mask
        yield p
        mask ^= p


@lru_cache(None)
def prefixes(cell):
    out = [(0,0)]
    size = prefix = 0
    for point in points(cell):
        size += 1
        prefix |= point
        out.append((size,prefix))
    return out


@lru_cache(None)
def split(cells,least):
    """Representatives under permutations preserving each membership cell."""
    out = []
    for choices in product(*(prefixes(c) for c in cells)):
        k = sum(n for n,_ in choices)
        if k < least:
            continue
        mask = sum(a for _,a in choices)
        parts = tuple(v for c,(_,p) in zip(cells,choices) for v in (p,c^p) if v)
        out.append((k,mask,parts))
    return out


@lru_cache(None)
def palette(count):
    """Bit j stands for a complete assignment to count physical entries."""
    full = (1 << (1<<count))-1
    normal = tuple((full//((1 << (1<<i))+1)) << (1<<i) for i in range(count))
    return full,normal


def roles(q,n,b,entries):
    """Return assignments reaching EVERY residual, not one per residual."""
    full,normal = palette(len(entries))
    origins = {0:full}
    universe = (1<<n)-1
    sums = {}
    for h,role in zip(entries,normal):
        sums[h] = sums.get(h,0) | role
        origins[h] = origins.get(h,0) | (full^role)
        if h&b == 0:  # The physical value of this normal is also an origin.
            origins[h|b] = origins.get(h|b,0) | role
    reachable = [0]*(1<<n)
    reachable[0] = full
    for _ in range(q-1):
        prev = reachable
        reachable = prev.copy()
        for h,options in sums.items():
            for t in subsets(universe^h):
                if prev[t]:
                    reachable[h|t] |= prev[t]&options
    live = full
    for x in range(universe,0,-1):
        ok = 0
        for d,options in origins.items():
            if d&x == d:
                ok |= options&reachable[x^d]
        live &= ok
        if not live:
            break
    return live


def audit(n,q,ordered=False):
    """Try to realize the predicted optimum minus one physical entry."""
    universe = (1<<n)-1
    singles = tuple(points(universe))
    all_rows = (1 << (1<<n))-1
    long_rows = sum(1<<x for x in range(1<<n) if x.bit_count()==q+1)
    avoid = [sum(1<<x for x in range(1<<n) if not x&h) for h in range(1<<n)]
    no_piece = [long_rows&~(avoid[h]<<h) if h.bit_count()>=2 else long_rows
                for h in range(1<<n)]
    limit = max(n,2*n-q,4*n-5*q)
    shapes = first = second = calls = 0

    def visit(cells,left,least,chosen,missing):
        nonlocal shapes,first,second,calls
        if left:
            for k,h,parts in split(cells,least):
                if ordered:
                    # Among equal sizes, choose the smallest attainable next
                    # mask across the remaining permutations and supports.
                    if k==least and chosen and h<chosen[-1]:
                        continue
                    if k>q+1 and least<=q+1 and all(missing&avoid[p] for p in singles):
                        # Later supports are all too large to help these rows.
                        continue
                visit(parts,left-1,k,chosen+(h,),missing&no_piece[h])
            return
        shapes += 1
        if all(missing&avoid[p] for p in singles):
            return
        first += 1
        entries = singles+chosen
        # Ignore the roles, and any use of a normal as an origin. A row
        # unreachable under this relaxation must contain every point of B.
        seen = 1
        for _ in range(q):
            prev = seen
            for h in entries:
                seen |= (prev&avoid[h]) << h
        bad = all_rows^seen
        possible = sum(p for p in singles if not bad&avoid[p])
        if not possible and bad:
            return
        second += 1
        for b in subsets(possible):
            if not b and bad:
                continue
            calls += 1
            live = roles(q,n,b,entries)
            require(not live,(n,q,b,entries,(live&-live).bit_length()-1))

    visit((universe,),limit-1-n,1,(),long_rows)
    print("n,q,slots",n,q,limit,"cases",shapes,first,second,calls,
          "assignments",calls << (limit-1))
    split.cache_clear()
    return shapes,first,second,calls


def balanced(n,q):
    a,r = divmod(n,q)
    return [a+1]*r+[a]*(q-r)


def dictionary(widths):
    groups = []
    start = 0
    for w in widths:
        groups.append(((1<<w)-1)<<start)
        start += w
    b,*others = groups
    p = b & -b
    target = min(others,key=int.bit_count)
    slots = {(0,b^d) for d in subsets(b) if d!=b}
    slots.add((p,0))
    for h in others:
        slots.update((x,0) for x in subsets(h) if x)
    return b,p,others,target,slots


def witness(widths,rows):
    """Check the replacement of the zero entry by a positive singleton."""
    b,p,others,target,slots = dictionary(widths)
    primary = set()
    ordinary = set()
    count = 0
    for x in rows:
        pieces = [x&h for h in others if x&h]
        if x&b != b:
            d = x&b
        elif len(pieces)<len(others):
            d = b^p
            pieces.append(p)
        else:
            picked = (x&target)&-(x&target)
            d = b|picked
            pieces = [a&~picked for a in pieces if a&~picked]
        origin = (d&~b,b&~d)
        primary.add(origin)
        require(origin in slots and len(pieces)<len(widths),"origin or length")
        seen = d
        for s in pieces:
            ordinary.add((s,0))
            require(s and not s&seen and (s,0) in slots,"support")
            seen |= s
        require(seen==x,"missing coefficient")
        count += 1
    require(primary&ordinary=={(i,0) for i in points(target)},"dual use")
    require(len(slots)==1+sum((1<<w)-1 for w in widths),"physical size")
    return count,len(slots),len(primary&ordinary)


def construction():
    count = layouts = 0
    for n in range(2,9):
        for cuts in range(1,1<<(n-1)):
            boundaries = [0]+[i+1 for i in range(n-1) if cuts>>i&1]+[n]
            widths = [y-x for x,y in zip(boundaries,boundaries[1:])]
            count += witness(widths,range(1<<n))[0]
            layouts += 1
    print("all compositions n=2..8",layouts,"rows",count)
    for q in (51,52):
        widths = balanced(128,q)
        b,p,others,target,_ = dictionary(widths)
        universe = (1<<128)-1
        # Include each tested group pattern in a row forcing all q groups.
        rows = {0,b,universe,universe^b}
        for h in [b,*others]:
            for x in subsets(h):
                y = (universe^h)|x
                rows.update((y,y&~b))
        rows.update(b|c|sum(h&-h for h in others if h!=target)
                    for c in points(target))
        checked,slots,shared = witness(widths,rows)
        require(slots==1+4*128-5*q and shared==2,"width 128")
        print("n=128 q",q,"selected rows",checked,"slots",slots,"dual",shared)


def small_dual():
    # n=3, B={a,b}. This checks physical vectors without using primary labels.
    b = 3
    values = [(0,3),(1,0),(0,1),(4,0),(0,2)]
    for x in range(8):
        ways = []
        for d in subsets(x):
            origin = (d&~b,b&~d)
            rem = x^d
            if origin in values and (not rem or (rem,0) in values):
                ways.append(d)
        require(ways,"tiny witness")
        if x==4:
            require(ways==[0],"ordinary Vc must be used")
        if x==7:
            require(ways==[7],"initial Vc must be used")
    require(roles(2,3,b,(1,2,4,1)) & (1<<5),"positive role test")


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--six",action="store_true",help="also enumerate n=6, q=2")
    options = parser.parse_args()
    small_dual()
    construction()
    audit(4,2)
    require(audit(5,2)==(1754,441,424,708),"five-column counts")
    require(audit(7,3)==(497879,5019,4573,6141),"seven-column counts")
    if options.six:
        require(audit(6,2,ordered=True)==(705843,114272,14874,15624),"six-column counts")
