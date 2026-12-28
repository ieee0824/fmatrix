"""Address differences for contiguous ternary tables. No timings or target runs.

The default checks finite path bounds and small arbitrary alphabets.
--fixtures additionally inspects only the 26 development matrices.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from dataclasses import dataclass
from itertools import combinations_with_replacement, permutations, product

from trit_pilot import cases, make, require


def bits(n):
    return (n-1).bit_length()


def zigzag(n):
    return tuple(range(0,n,2)) + tuple(reversed(range(1,n,2)))


def edge(sizes, a, b):
    return sum(sizes[min(a,b):max(a,b)+1])


def passes(sizes, bound=256):
    """Minimum number of paths after reordering, ignoring the total slot limit."""
    seq = sorted(range(len(sizes)), key=sizes.__getitem__)
    require(seq and min(sizes) > 0 and max(sizes) <= bound, "sizes")
    lo, hi = 1, len(seq)
    while lo < hi:
        mid = (lo+hi)//2
        k = len(seq)+1-mid
        if all(sizes[seq[i]] + sizes[seq[k-i-1]] <= bound for i in range(k//2)):
            hi = mid
        else:
            lo = mid+1
    k = len(seq)+1-lo
    path = tuple(seq[k-1-i//2] if i%2 == 0 else seq[i//2] for i in range(k))
    return (path,)+tuple((i,) for i in seq[k:])


def closed_ok(sizes, bound=256):
    if len(sizes) == 2:
        return sum(sizes) <= bound
    return len(sizes) >= 3 and all(sum(sizes[i:i+3]) <= bound
                                   for i in range(len(sizes)-2))


def path_bound(cap):
    """Maximum N - 2*(bits-2*N) over all open paths, including biased edges."""
    dp = {}
    for i in range(1,6):
        dp[3**i,i] = (5*i-2*bits(3**i), (i,))
    for used in range(1, cap+1):
        for i in range(1,6):
            if (used,i) not in dp:
                continue
            value, path = dp[used,i]
            for j in range(1,6):
                slots = used + 3**j
                q = bits(3**i+3**j-1)
                if q > 8 or slots > cap:
                    continue
                dp[slots,j] = max(dp.get((slots,j),(-1000,())),
                                  (value+5*j-2*q, path+(j,)))
    return max(dp.values())


def closed_shape(widths):
    if len(widths) <= 2:
        return len(widths) == 2 and set(widths) <= {3,4}
    return all(x == 4 for x in widths) or (
        widths[0] == widths[-1] == 4 and len(widths) <= 5 and
        all(x == 3 for x in widths[1:-1]))


def min_cycle(widths):
    """Small independent exhaustive tour with the first node fixed."""
    size = tuple(3**w for w in widths)
    for tail in permutations(range(1,len(size))):
        path = (0,)+tail
        if all(bits(edge(size,i,j)) <= min(8,widths[i]+widths[j])
               for i,j in zip(path,tail+(0,))):
            return True
    return False


def schedules():
    """Construct each of the 128-column full-pattern schedules in the text."""
    for cap in (256,512):
        small = cap == 256
        only4 = ((4,)*3,)*10+((4,4),) if small else ((4,)*6,)*5+((4,4),)
        mixed = (((4,3,3,3,4),)*6 + ((4,3,3,4), (4,4,4))) if small else only4
        offset = (((4,4),)+((3,)*8,)*5 if small else ((4,)*5,)+((3,)*18,)*2)
        reset = (((2,)+(3,)*9, (3,)*9) + ((3,)*8,)*3 if small
                 else ((2,)+(3,)*10,) + ((3,)*16,)*2)
        for mode,paths in (("fixed",only4),("shared",mixed),("bias",offset),("open",reset)):
            budget = 0
            for widths in paths:
                sizes = tuple(3**i for i in widths)
                require(sum(sizes)<=cap, "full plan slots")
                if mode in ("fixed","shared"):
                    order = zigzag(len(sizes))
                    if len(sizes)>=3 and len(set(widths))>1:
                        order = tuple(range(len(sizes)))
                else:
                    order = tuple(range(len(sizes)))
                for t,j in enumerate(order):
                    if not t and mode == "open":
                        q = bits(sizes[j])
                    else:
                        i = order[t-1]
                        span = edge(sizes,i,j)
                        if not t and mode == "bias":
                            span -= sum(sizes[1:-1])
                        q = bits(span)
                    require(q<=8 and (mode=="shared" or q<=2*widths[j]), "full edge")
                    budget += q
            require(budget<=256 and sum(map(sum,paths))==128, "full path bits")
        print("full schedules", cap, tuple(map(len,(only4,mixed,offset,reset))))


def finite():
    for i,j in product(range(1,6), repeat=2):
        t = 3**i + 3**j
        require(bits(t) == bits(t-1), "distance bias")
        if bits(t) <= 8:
            require(bits(t) >= i+j and ((bits(t) == i+j) == ({i,j} <= {3,4})),
                    "endpoint bit bound")
    for cap, expected in ((256,30),(512,57)):
        value, path = path_bound(cap)
        require(value == expected, "path bound")
        witness = (1,2)+(3,)*(9 if cap == 256 else 18)
        require(sum(witness) == value and sum(3**i for i in witness) <= cap and
                all(bits(3**i+3**j) <= min(8,2*j) for i,j in zip(witness,witness[1:])),
                "path attaining bound")
        print("open",cap,"bound",value,"example",path,"exact local",witness)
    count = 0
    for n in range(2,8):
        for widths in product((3,4),repeat=n):
            require(min_cycle(widths) == closed_shape(widths), "cyclic classification")
            count += 1
    print("full cycles",count)

    fixed = free = 0
    for n in range(2,7):
        tours = tuple((0,)+p for p in permutations(range(1,n)))
        for sizes in product(range(1,4),repeat=n):
            found = any(all(edge(sizes,i,j) <= 6 for i,j in zip(t,t[1:]+(0,)))
                        for t in tours)
            order = zigzag(n)
            witness = all(edge(sizes,i,j) <= 6 for i,j in zip(order,order[1:]+(0,)))
            require(found == closed_ok(sizes,6) == witness, "three consecutive groups")
            fixed += 1
        orders = tuple(permutations(range(n)))
        for sizes in combinations_with_replacement(range(1,6),n):
            result = passes(sizes,5)
            best = min(1+sum(sizes[i]+sizes[j]>5 for i,j in zip(t,t[1:])) for t in orders)
            require(best == len(result) and sorted(x for p in result for x in p) == list(range(n))
                    and all(sizes[i]+sizes[j]<=5 for p in result for i,j in zip(p,p[1:])),
                    "reordering and resets")
            free += 1
    print("alphabet cycles",fixed,"path covers",free)


@dataclass(frozen=True)
class Block:
    start: int
    width: int
    size: int
    full: bool

    def header(self):
        return 2 + (0 if self.full else self.size*((self.width+3)//4))


def alphabet(rows):
    """Trit digits 00,01,10 stand for 0,+1,-1 respectively."""
    masks = [sum((a if a>=0 else 2) << (2*j) for j,a in enumerate(row)) for row in rows]
    values = {}
    choices = defaultdict(list)
    cols = len(rows[0])
    for i in range(cols):
        for w in range(4, min(8,cols-i)+1):
            if w <= 5:
                choices[i].append(Block(i,w,3**w,True))
            mask = (1 << (2*w))-1
            seen = set()
            for v in masks:
                seen.add((v >> (2*i)) & mask)
                if len(seen) > 256:
                    break
            if len(seen) <= 256 and len(seen) < 3**w:
                values[i,w] = tuple(sorted(seen))
                choices[i].append(Block(i,w,len(seen),False))
    return masks, values, choices


def frontier(choices,m,cap,cols=128):
    """Natural contiguous groups, one label byte, one reset per sweep."""
    # At a fixed end and last size, a smaller number of passes dominates
    # independent of used slots. With equal passes, use fewer slots first.
    require(cols % 4 == 0 and cols <= 128 and cap in (256,512), "planner shape")
    budget = cols//4*m
    states = [defaultdict(dict) for _ in range(cols+1)]
    states[0][0][0,0] = (1,())
    total = 0
    for start in range(cols):
        for prev, group in states[start].items():
            floor = budget+1
            for count, used in sorted(group):
                cost, path = group[count,used]
                if cost >= floor:
                    continue
                floor = cost
                total += 1
                for g in choices[start]:
                    stop = start+g.width
                    extra = cost + g.header() + m
                    if extra + ((cols-stop+7)//8)*(2+m) > budget:
                        continue
                    cut = not count or prev+g.size > 256 or used+g.size > cap
                    key = (count+int(cut),g.size if cut else used+g.size)
                    dest = states[stop][g.size]
                    if key not in dest or extra < dest[key][0]:
                        dest[key] = extra, path+((g,cut),)
        states[start].clear()
    # Fixed 4-column full tables do not need a matrix-dependent descriptor.
    per = cap//81
    fixed = tuple((Block(i*4,4,81,True), i%per == 0) for i in range(cols//4))
    fixed_count = (len(fixed)+per-1)//per
    best = (fixed_count,budget,fixed,True)
    for group in states[cols].values():
        for (count,_), (cost, plan) in group.items():
            if (count,cost) < best[:2]:
                best = count,cost,plan,False
    return best,total


def all_patterns(w):
    return tuple(sum(d*4**j for j,d in enumerate(reversed(row)))
                 for row in product(range(3),repeat=w))


def encode(masks, values, plan, fixed):
    """In fixed mode the first absolute rank is below 81 and has bit 7 clear."""
    header, body = bytearray(), bytearray()
    groups = []
    if not fixed:
        header.append(128 | len(plan))
    for b, cut in plan:
        if cut:
            groups.append([])
        labels = all_patterns(b.width) if b.full else values[b.start,b.width]
        require(len(labels)==b.size, "alphabet size")
        if not fixed:
            header.extend((b.width-1 + (b.full << 3) + (cut << 4), b.size-1))
            if not b.full:
                for code in labels:
                    header.extend(code.to_bytes((b.width+3)//4,"little"))
        groups[-1].append((b,{a:j for j,a in enumerate(labels)}))
    for blocks in groups:
        for row in masks:
            pos = 0
            for b,index in blocks:
                key = (row >> (2*b.start)) & ((1 << (2*b.width))-1)
                rank = index[key]
                body.append(pos+rank)
                pos = b.size-rank
    return bytes(header+body)


def verify(c, cap, data):
    """Decode the descriptor and all deltas. Validate symbols and numeric outputs."""
    groups = []
    start = lo = 0
    fixed = not data[0] & 128
    if fixed:
        count = c.k//4
    else:
        count = data[0] & 127
        lo = 1
    right = 64
    for i in range(count):
        if fixed:
            w,n,full,cut = 4,81,True,i%(cap//81) == 0
        else:
            a,d = data[lo:lo+2]
            lo += 2
            w,n,full,cut = (a & 7)+1,d+1,bool(a&8),bool(a&16)
            require(not a&224 and 4<=w<=8, "header")
        if cut:
            groups.append([])
        if full:
            labels = all_patterns(w)
        else:
            width = (w+3)//4
            labels = tuple(int.from_bytes(data[j:j+width],"little")
                           for j in range(lo,lo+width*n,width))
            lo += width*n
        require(len(set(labels))==len(labels)==n and all(t < 4**w for t in labels), "set")
        groups[-1].append((start,w,labels))
        right += 80+n*(12*w+20)
        start += w
    require(start==c.k, "column coverage")
    # This Python verifier retains symbolic tuples for the oracle.
    # The machine only needs the four halfword results of each cell.
    partial = [(0,0,0,0)]*c.m
    peak = 0
    for stage in groups:
        table = []
        prev = 0
        for i,(j,w,labels) in enumerate(stage):
            require(prev+len(labels) <= 256, "byte range")
            prev = len(labels)
            for key in labels:
                coef = tuple((0,1,-1)[(key >> (2*k)) & 3] for k in range(w))
                vec = tuple(sum(a*c.b[j+k][lane] for k,a in enumerate(coef)) for lane in range(4))
                table.append((i,coef,vec))
        peak = max(peak,len(table))
        for r,row in enumerate(c.rows):
            cursor = 0
            value = partial[r]
            for i,(j,w,_) in enumerate(stage):
                cursor += data[lo]
                lo += 1
                owner, coeff, vec = table[cursor]
                require(owner==i and coeff==row[j:j+w], "coefficient round trip")
                value = tuple(x+y for x,y in zip(value,vec))
            require(all(abs(v)<=16384 for v in value), "halfword")
            partial[r] = value
    require(tuple(partial)==c.expected and lo==len(data)<=c.k//4*c.m and peak<=cap,
            "product and limits")
    p = len(groups)
    right += 96*p
    scan = c.m*(7*count+6*p+5)
    return dict(left=len(data),table=8*peak,terms=count*c.m,right=right,scan=scan,
                total=right+scan,passes=p,fixed=int(fixed),groups=count,header=lo-count*c.m)


def compare(c):
    masks, values, choices = alphabet(c.rows)
    stats = {}
    for cap in (256,512):
        (stages,nbytes,plan,fixed), nstates = frontier(choices,c.m,cap,c.k)
        data = encode(masks,values,plan,fixed)
        require(len(data) == nbytes, "left price")
        stats[cap] = verify(c,cap,data)
        require(stats[cap]["passes"] == stages and stats[cap]["fixed"] == fixed,
                "greedy cuts and in-band mode")
        stats[cap]["states"] = nstates
    return {"blockplan2":stats[256],"blockplan4":stats[512]}


def small_plans():
    """Enumerate every natural segmentation, dictionary type and reset in 16 columns."""
    from random import Random
    rng = Random(51772)
    trials = []
    for m in (1,19,127,509):
        trials.append([(0,)*16]*m)
        trials.append([tuple(rng.choice((-1,0,1)) if j%4 != 1 else 0 for j in range(16))
                       for _ in range(m)])
        trials.append([tuple(rng.choice((-1,0,1)) for _ in range(16)) for _ in range(m)])
    for rows in trials:
        c = make("tiny","toy",rows,519)
        got = compare(c)
        possible = defaultdict(list)
        for start in range(c.k):
            for w in range(4,min(8,c.k-start)+1):
                size = len({r[start:start+w] for r in rows})
                if size<=256:
                    possible[start].append((w,size,2+c.m+size*(1+(w>4))))
                if w<=5:
                    possible[start].append((w,3**w,2+c.m))
        for name, cap in (("blockplan2",256),("blockplan4",512)):
            best = (2 if cap==256 else 1, 4*c.m)
            def search(start, old, used, sweeps, cost):
                nonlocal best
                if cost > 4*c.m:
                    return
                if start == c.k:
                    best = min(best, (sweeps,cost))
                    return
                for w,n,h in possible[start]:
                    search(start+w,n,n,sweeps+1,cost+h)
                    if used and old+n<=256 and used+n<=cap:
                        search(start+w,n,used+n,sweeps,cost+h)
            search(0,0,0,0,1)
            require((got[name]["passes"],got[name]["left"])==best, "all cuts and widths")
    print("tiny plans",2*len(trials))


def fixtures():
    totals = defaultdict(Counter)
    for c in cases():
        plans = compare(c)
        print(c.name, *(f"{a['passes']}/{a['groups']}/{a['left']}" for a in plans.values()))
        for name, a in plans.items():
            total = totals[name]
            total.update({k:v for k,v in a.items() if k != "table"})
            total["peak"] = max(total["peak"],a["table"])
            total["rows"] += c.m
            total["panels"] += 1
            total["beats4"] += a["passes"] < (11 if name.endswith("2") else 6)
            other = 5 if name.endswith("2") else 3
            total["beats3"] += a["passes"] < other
            total["ties3"] += a["passes"] == other
            total["sweep_rows"] += a["passes"]*c.m
            total["one"] += a["passes"] == 1
    for name,a in totals.items():
        require(a["panels"]==26 and a["rows"]==34738, "development set")
        print(name,dict(a))


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true")
    opt = cli.parse_args()
    finite()
    schedules()
    small_plans()
    if opt.fixtures:
        fixtures()
