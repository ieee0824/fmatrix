"""R17: development-only sharing and exact eliminations before host planning.

Uses A for the bounds. The previous fixed choices are taken from existing
planning metadata solely for validation. No target timings are read.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from functools import lru_cache
from itertools import product

from trit_book_review import BOOK, CONTROLS, cost, grouped, named_cap, rank, tables
from trit_codec import MAX_WIDTH, mask_pair, neighbors
from trit_pilot import cases, require
from trit_routes import bitrows


def row_screen(rows):
    """Dictionary lower bound and a cheap upper bound for the existing mix2."""
    distinct, classes = set(), Counter()
    direct = zeros = 0
    for p,n in rows:
        w = (p|n).bit_count()
        zeros += w == 0
        if (p,n) not in distinct:
            direct += w
            distinct.add((p,n))
        if w >= 2:
            key = (p,n) if p<n else (n,p)
            classes[key] = min(3,classes[key]+1)
    m = len(rows)
    base = min(319+15*m,620+11*m-zeros)
    extra = sum(min(16*f,45) for f in classes.values())
    return base+4*(m-zeros)+(extra+3)//4, 623+5*m+14*len(distinct)+4*direct


def dist_table(masks):
    """Both signs must be counted before dropping rare matches."""
    w = [(p|n).bit_count() for p,n in masks]
    dist,small,one = [],[],[]
    for y,(b,v) in enumerate(masks):
        for x in range(y):
            a,u = masks[x]
            e = ((a & b) | (u & v)).bit_count()
            f = ((a & v) | (u & b)).bit_count()
            d = w[x]+w[y]-e-f-max(e,f)
            require(d == ((a|u)^(b|v)).bit_count()+min(e,f), "distance")
            require(len(dist)==y*(y-1)//2+x, "triangle layout")
            dist.append(d)
            # Deliberately incorrect summaries, both detected by tiny tests.
            one.append(w[x]+w[y]-2*max(e,f))
            e,f = e if e>=3 else 0, f if f>=3 else 0
            small.append(w[x]+w[y]-e-f-max(e,f))
    return (dist,small,one),sum(k>=3 for k in w)


def order(dist, k):
    todo = set(range(1,k))
    path = [0]
    while todo:
        def score(j):
            x,y = sorted((j,path[-1]))
            return dist[y*(y-1)//2+x], j
        nxt = min(todo,key=score)
        todo.remove(nxt)
        path.append(nxt)
    return tuple(path)


def short_keys(cols, start, width):
    """All observed projections with exactly one or two nonzeros, modulo sign."""
    one = two = three = 0
    out = []
    for j in range(start,start+width):
        active = cols[j][0]
        three |= two & active
        two |= one & active
        one |= active
        singles,pairs = one^two, two^three
        keys = set()
        for x in range(start,j+1):
            a,p = cols[x]
            q = 3**(j-x)
            if a & singles:
                keys.add(q)
            hit = a & pairs
            if not hit:
                continue
            for y in range(x+1,j+1):
                b,v = cols[y]
                both = hit & b
                if both & (p^v):
                    keys.add(q-3**(j-y))
                if both & ~(p^v):
                    keys.add(q+3**(j-y))
        out.append((one.bit_count(), keys))
    return out


def windows(cols):
    return [short_keys(cols,i,min(MAX_WIDTH,len(cols)-i)) for i in range(len(cols))]


def intervals(rows, permutation, data, sample, extra):
    """Sample only the longest window and project its signed classes down."""
    nr = min(sample,len(rows))
    idx = tuple(j*len(rows)//nr for j in range(nr))
    out = [[] for _ in data]
    adds = {}
    for i in reversed(range(len(data))):
        w = len(data[i])
        seen = set()
        for r in idx:
            q = 0
            for col in permutation[i:i+w]:
                q = q*3+rows[r][col]
            if q:
                seen.add(abs(q))
        projected = {}
        for width in reversed(range(1,w+1)):
            projected[width] = seen
            seen = {(q+1)//3 for q in seen if q>=2}
        for width,(t,exact_short) in enumerate(data[i],1):
            keys = projected[width]
            if extra:
                keys |= exact_short
            j = i+width
            # A root that is nonzero on both sides of the cut costs at
            # least one addition. Suffix zero iff key is divisible by radix.
            d = None
            for mid in range(i+1,j):
                radix = 3**(j-mid)
                crossing = sum(q>radix//2 and q%radix!=0 for q in keys)
                value = crossing + adds[i,mid] + adds[mid,j]
                d = value if d is None else min(d,value)
            adds[i,j] = d or 0
            out[i].append((j,len(keys),16*t+45*(d or 0)))
    return out


def certified(groups, m, z, nz):
    """Lagrangian lower bounds on kernel commands. K counts logical slots."""
    @lru_cache(maxsize=None)
    def dp(mu):
        best = [(0,0)]*(len(groups)+1)
        for i in reversed(range(len(groups))):
            best[i] = min((best[j][0]+base+mu*r, best[j][1]+r)
                          for j,r,base in groups[i])
        return best[0]

    def bound(k, dual):
        low,high = 0,1
        best,n = dp(0)
        while n>k:
            v,n = dp(high)
            best = max(best,v-high*k)
            if n<=k:
                break
            low,high = high,2*high
        while high>low+1:
            mid = (low+high)//2
            v,n = dp(mid)
            best = max(best,v-mid*k)
            if n>k:
                low = mid
            else:
                high = mid
        base = 620+11*m-z if dual else 319+15*m
        positive = base+10+dual+(best+3)//4
        return min(base+4*nz, positive), positive

    def pool(*items):
        return tuple(min(x) for x in zip(*items))

    little = bound(256,False)
    large = pool(little,bound(512,False),bound(256,True))
    actual = pool(little,bound(128,True))
    dp.cache_clear()
    return {(2048,"named"):little, (2048,"actual"):actual,
            (4096,"named"):large,(4096,"actual"):large}


def zero_cases():
    """Ties keep the R16 winner, even when the right table grows."""
    from trit_book_basis import plans
    from trit_pilot import make
    rows = [tuple(int(j==i) for j in range(128)) for i in range(128)]
    for i,n in enumerate((5,3,3,3)):
        rows += [tuple(int(j//2==i) for j in range(128))]*n
    c = make("zero-tie","small",rows,0)
    generated = plans(c)
    for method,other in (("plain2","lut2"),("pdual2","lut4dual")):
        b,slots,program,_,body = generated[method]
        d = len(program)//4
        t = (len(body)-(2-b)*c.m)//2
        def score(name,s,d,t):
            meta = dict(case=c.name,k=128,m=c.m,nnz=156,fours=0)
            item = dict(case=c.name,method=name,terms=t,updates=d,groups=c.m,zero=0,
                        refs=0,dual=int(b),slots=s,left_B=4*d+2*t+(2-b)*c.m,work_B=8*(1+b)*s)
            return rank(cost(meta,item))
        kept, direct = score(method,slots,d,t), score(other,128,0,156)
        require(kept<direct and kept[0]==direct[0],"zero command tie")
        if b:
            require(not d and kept[:3]==direct[:3],"method order tie")
        else:
            require(kept[:3]==(3073,584,1056) and direct[:3]==(3073,596,1024),"left before work")


def checks():
    zero_cases()
    # Sparse columns discarded by the heap can be closest in the LUT order.
    # Keeping only the larger sign count can also change a deterministic tie.
    for cols,bad in ((((1,1,1),(1,0,0),(1,1,0)),1),
                     (((1,1,1),(1,1,-1),(1,1,0)),2)):
        variants,_ = dist_table([mask_pair(v) for v in cols])
        require(order(variants[0],3)==tuple(neighbors(cols))!=order(variants[bad],3),
                "negative distance control")
    # Two disjoint pairs. Treating opposite orientations as different roots
    # incorrectly charges 45 instead of the attainable 34 commands.
    rows = [(3,0),(0,3),(12,0),(0,12)]*4
    low,_ = row_screen(rows)
    achievable = 319+15*16+4*16+34
    require(low<=achievable<319+15*16+4*16+45, "root sign normalization")
    checked = 0
    for w in range(1,9):
        # Every ternary window, in three interleaved slices. Compare all
        # shorter intervals, including low degree after a projection.
        raw = tuple(product((-1,0,1),repeat=w))
        for off in range(3):
            part = raw[off::3]
            masks = [mask_pair(v) for v in zip(*part)]
            plane = tuple((p|n,p) for p,n in masks)
            local = windows(plane)
            projected = intervals(part,tuple(range(w)),local,len(part),False)
            independent = {}
            for i in reversed(range(w)):
                group = local[i]
                for n,(count,keys) in enumerate(group,1):
                    direct = Counter()
                    for row in part:
                        x = row[i:i+n]
                        if any(x):
                            direct[x] += 1
                    expected = {abs(sum(a*3**j for j,a in enumerate(reversed(x))))
                                for x in direct if sum(v!=0 for v in x)<=2}
                    require(keys==expected and count==sum(direct.values()),"short pattern check")
                    roots = {x if x > tuple(-a for a in x) else tuple(-a for a in x)
                             for x in direct}
                    j = i+n
                    cuts = (independent[i,h]+independent[h,j]+sum(
                                any(x[:h-i]) and any(x[h-i:]) for x in roots)
                            for h in range(i+1,j))
                    independent[i,j] = min(cuts,default=0)
                    require(projected[i][n-1]==(j,len(roots),16*count+45*independent[i,j]),
                            "full ternary projection")
                    checked += 1
    print("checked",checked,"local projections and negative controls")


def audit(samples, details=False):
    panels,plans = tables()
    by_case = grouped(plans)
    distances = Counter()
    outcomes = defaultdict(Counter)
    methods = CONTROLS+BOOK
    require(MAX_WIDTH==8 and len(panels)==26 and samples and min(samples)>=0,"development setup")
    for c,p in zip(cases(),panels,strict=True):
        require(p["case"]=="book-"+c.name[5:] and int(p["m"])==c.m, "development only")
        specs = by_case[p["case"]]
        prices = {k:cost(p,specs[k]) for k in methods}
        rows = bitrows(c)
        low,upper = row_screen(rows)
        require(prices["mix2"]["total"]<=upper
                and low<=min(prices[k]["total"] for k in BOOK),"screen endpoint")
        for left,right in (("plain2","split"),("pdual2","half")):
            v,w = rank(prices[left]),rank(prices[right])
            require(v[:3]<=w[:3],"zero prefix offered")
            if v[0]==w[0] and int(specs[left]["updates"]):
                require(v[1]<=w[1]-2*int(specs[left]["updates"]),"positive tie beats empty")
        columns = tuple(zip(*c.rows))
        masks = tuple(map(mask_pair,columns))
        variants,active = dist_table(masks)
        ids,threshold,sign = (order(table,128) for table in variants)
        require(ids==tuple(neighbors(columns)) and max(variants[0])<=c.m,"shared order")
        batches = (c.m+63)//64
        a,b = 8128*batches,active*(active-1)//2*batches
        distances.update(pairs=len(variants[0]),threshold=ids!=threshold,sign=ids!=sign,
                         reused=2*a,separate=3*a+2*b,early=low>upper)
        if details:
            print("row",c.name,low,upper,prices["mix2"]["total"],active,
                  ids!=threshold,ids!=sign)
        plane = tuple((masks[j][0]|masks[j][1],masks[j][0]) for j in ids)
        data = windows(plane)
        z = sum(pair==(0,0) for pair in rows)
        nz = sum((a|b).bit_count() for a,b in rows)
        require(nz==int(p["nnz"]) and z==int(specs["half"]["zero"]),"nonzeros")
        for sample in samples:
            loose,tight = (certified(intervals(c.rows,ids,data,sample,extra),c.m,z,nz)
                           for extra in (False,True))
            for (cap,limit),(floor,positive) in tight.items():
                eligible = [k for k in methods if prices[k]["work_B"]<=cap and
                            (limit=="actual" or named_cap(k)<=cap)]
                books = [k for k in eligible if k in BOOK]
                plain = [k for k in books if not k.startswith("lut")]
                control = [k for k in eligible if k in CONTROLS]
                luts = [k for k in books if k.startswith("lut")]
                lut = min(prices[k]["total"] for k in luts)
                before,prepositive = loose[cap,limit]
                require(before<=floor<=lut and prepositive<=positive,"valid interval estimates")
                for k in luts:
                    if int(specs[k]["updates"]):
                        require(positive<=prices[k]["total"],"positive bound")
                    else:
                        # A zero-length prefix is always available in the pair family.
                        k0 = "pdual2" if k=="lut4dual" else "plain2"
                        direct = "half" if k=="lut4dual" else "split"
                        require(rank(prices[k0])<rank(prices[k]) and
                                rank(prices[direct])<rank(prices[k]),"dominated zero-update LUT")
                for group in ("book","all"):
                    choices = books if group=="book" else eligible
                    start = control if group=="all" else []
                    incumbent = min((prices[k]["total"] for k in start),default=10**18)
                    skip = low>incumbent
                    baseline = min(incumbent,min(prices[k]["total"] for k in plain))
                    candidates = list(start)
                    if not skip:
                        candidates += plain
                        if positive<=baseline:
                            candidates += [k for k in books if k.startswith("lut")]
                    choose = lambda pool: min(pool,key=lambda k:rank(prices[k]))
                    require(choose(choices)==choose(candidates),"same fixed selection")
                    stats = outcomes[cap,limit,group,sample]
                    stats.update(all_book=skip,loose=prepositive>baseline,
                                 tight=positive>baseline,strict=floor>baseline,
                                 possible=choose(choices) not in luts,avoided=skip or positive>baseline)
                    if details and limit=="named":
                        print("bound",c.name,cap,group,sample,prepositive,positive,
                              baseline,lut,choose(candidates),skip)
    print("shared", dict(distances))
    for key,values in sorted(outcomes.items()):
        print("summary",*key,dict(values))


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--fixtures",action="store_true")
    cli.add_argument("--detail",action="store_true")
    cli.add_argument("--samples",nargs="+",type=int,default=[256])
    args = cli.parse_args()
    if args.check:
        checks()
    if args.fixtures or args.detail:
        audit(args.samples,args.detail)
    elif not args.check:
        cli.print_help()


if __name__=="__main__":
    main()
