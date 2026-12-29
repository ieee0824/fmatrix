"""Capacity of disjoint full sign tables, one lookup per group, no spill.

The first passes may use the unused half of the output. The last
cannot borrow any output. One entry is four signed halfword sums.
These are sizes of logical tables, not modeled cycles or cache misses.
"""
from functools import lru_cache


def need(bits, count, mirror=False):
    """Smallest entry count for count nonempty groups totaling bits."""
    if bits < count or count <= 0:
        raise ValueError("nonempty groups")
    w, extra = divmod(bits, count)
    return (count + extra) << (w - int(mirror))


def sizes(bits, count):
    if bits < count or count <= 0:
        raise ValueError("nonempty groups")
    w, r = divmod(bits, count)
    return (w+1,)*r + (w,)*(count-r)


def width(entries, count, mirror=False):
    """Largest bit width at fixed number of groups. None means impossible."""
    if count <= 0 or entries < count << (1-int(mirror)):
        return None
    per = entries // count
    power = per.bit_length()-1
    return count*(power+int(mirror)) + (entries >> power) - count


def optimum(rows, passes=4, budget=4096, max_lookups=20, mirror=False):
    """Maximum covered bits and a witness for each exact number of reads.

    All passes must be nonempty. Capacities are in whole slots of 8 B.
    Group sizes in this abstract model need not be byte aligned.
    """
    if min(rows,budget)<0 or min(passes,max_lookups)<1:
        raise ValueError("invalid capacity")
    state = {0:(0,())}
    for i in range(passes):
        cap = budget//8 + (rows if i < passes-1 else 0)
        nxt = {}
        for old,(covered,used) in state.items():
            for c in range(1,max_lookups-old+1):
                add = width(cap,c,mirror)
                if add is None:
                    break
                score = covered+add
                if old+c not in nxt or score>nxt[old+c][0]:
                    nxt[old+c] = score,used+(sizes(add,c),)
        state = nxt
    return state


def witness(groups,target=128):
    """Drop surplus bits while keeping every group nonempty."""
    if sum(map(len,groups))>target or sum(map(sum,groups))<target:
        raise ValueError("surplus")
    extra = sum(map(sum,groups))-target
    out = []
    for g in groups:
        bits = sum(g)
        drop = min(extra,bits-len(g))
        out.append(sizes(bits-drop,len(g)))
        extra -= drop
    return tuple(out)


def validate(groups,rows,budget=4096,target=128,mirror=False):
    if not groups or any(not g or min(g)<1 for g in groups):
        raise ValueError("invalid groups")
    for i,g in enumerate(groups):
        cap = budget//8 + (rows if i<len(groups)-1 else 0)
        if sum(1<<(w-int(mirror)) for w in g)>cap:
            raise ValueError("capacity")
    if sum(map(sum,groups))!=target:
        raise ValueError("bit count")


@lru_cache(None)
def brute_need(bits,count,mirror):
    # Independent enumeration of every first group width, for testing
    # the balancing proof without the closed form.
    if count==1:
        return 1<<(bits-int(mirror))
    return min((1<<(w-int(mirror)))+brute_need(bits-w,count-1,mirror)
               for w in range(1,bits-count+2))


def verify(rows,passes,count,mirror=False):
    now = optimum(rows,passes,max_lookups=count,mirror=mirror)
    covered,parts = now[count]
    if covered<128 or any(w>=128 for n,(w,_) in now.items() if n<count):
        raise ValueError("unexpected attainable bound")
    before = "-"
    if rows:
        prev = optimum(rows-1,passes,max_lookups=count,mirror=mirror)
        before = max(w for w,_ in prev.values())
        if before>=128:
            raise ValueError("smaller row count suffices")
    groups = witness(parts)
    validate(groups, rows, mirror=mirror)
    if sum(map(len,groups))!=count:
        raise ValueError("bad witness")
    print("half" if mirror else "full", passes,count,rows,before,
          " ".join("+".join(map(str,g)) for g in groups))


def check():
    for half in (False,True):
        for h in range(1,21):
            for k in range(h,129):
                cap = brute_need(k,h,half)
                if (need(k,h,half)!=cap or width(cap,h,half)!=k or
                    width(cap-1,h,half)!=(k-1 if k>h else None)):
                    raise ValueError("inverse mismatch")
    print("tables passes reads rows previous_bits groups")
    for n,threshold in enumerate((3584,2048,1280,768,512,256,64,0),13):
        verify(threshold,4,n)
    for p,r in ((2,3072),(3,1280),(5,512),(6,256)):
        verify(r,p,16)
    # Lower bound throughout the supported 1..4096 row interval.
    if max(w for w,_ in optimum(4096,max_lookups=12).values())>=128:
        raise ValueError("unexpected 12-read plan")
    verify(0,4,16,True)
    # Two useful witnesses: globally cheapest 17 groups, all-byte 16 groups.
    direct17 = ((8,)*4,(8,)*4,(8,7,7,7,7),(7,)*4)
    direct16 = ((8,)*5,(8,)*5,(8,)*4,(8,)*2)
    for g,r,n in ((direct17,512,17),(direct16,768,16)):
        validate(g,r)
        if sum(1<<w for p in g for w in p)!=need(128,n):
            raise ValueError("unbalanced direct witness")


if __name__=="__main__":
    check()
