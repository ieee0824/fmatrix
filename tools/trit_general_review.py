"""Independent checks for the 128 by 4 ternary-panel wrapper.

Only arithmetic, synthetic witnesses and (with --fixtures) the development 26.
The A32 model counts instruction positions, not cycles or host work.
"""
from argparse import ArgumentParser
from collections import deque
from dataclasses import dataclass
from itertools import product

MAX_K = ((1 << 31) - 1) // 128


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def ceil_div(x, d):
    return x // d + (x % d != 0)


@dataclass(frozen=True)
class Layout:
    rows: int
    blocks: int
    groups: int
    calls: int
    budget: int
    b_reads: int
    b_writes: int
    tmp_writes: int
    tmp_reads: int
    out_reads: int
    out_writes: int

    @property
    def io(self):
        return self.tmp_writes+self.tmp_reads+self.out_reads+self.out_writes


def layout(m, k, n, chunk=4096, *, first_direct=True, gather_once=True):
    """Reference schedule with a padded B tile and separate result for each call.

    Counts only caller traffic plus kernel result stores. For n == 4 assume
    direct views of B, otherwise gather each slab at the indicated frequency.
    """
    require(m > 0 and 0 < k <= MAX_K and n > 0 and 1 <= chunk <= 4096, "shape")
    r, b, u = ceil_div(m, chunk), ceil_div(k, 128), ceil_div(n, 4)
    direct = int(first_direct and n == 4)
    copies = (1 if gather_once else r) * int(n != 4)
    return Layout(r, b, u, r*b*u, m*ceil_div(k, 4),
                  copies*k*n, copies*k*4*u,
                  16*m*u*(b-direct), 4*m*n*(b-direct),
                  4*m*n*(b-1), 4*m*n*b)


def replay(rows, right, chunk, *, first_direct=False, gather_once=True):
    """Deliberately tiled scalar replayer with independent row-major oracle."""
    m, k, n = len(rows), len(right), len(right[0])
    # Dense schedule: charge every tile, including any zero special cases.
    fields = [0]*6
    calls = 0
    out = [[None]*n for _ in rows]
    budget = 0
    for j in range(0, n, 4):
        live = min(n-j, 4)
        for h in range(0, k, 128):
            stop = min(h+128, k)
            for start in range(0, m, chunk):
                end = min(start+chunk, m)
                if not j:
                    budget += (end-start)*ceil_div(stop-h, 4)
                calls += 1
                if n == 4:
                    tile = right[h:stop]
                elif start == 0 or not gather_once:
                    tile = [r[j:j+live]+[0]*(4-live) for r in right[h:stop]]
                    fields[0] += live*len(tile)
                    fields[1] += 4*len(tile)
                for i in range(start, end):
                    tmp = [sum(x*v[lane] for x, v in zip(rows[i][h:stop], tile, strict=True))
                           for lane in range(4)]
                    require(max(map(abs,tmp)) <= 16384 and not any(tmp[live:]), "valid partial")
                    if not (n == 4 and first_direct and h == 0):
                        fields[2] += 16
                        fields[3] += 4*live
                    for a in range(live):
                        if h:
                            fields[4] += 4
                            out[i][j+a] += tmp[a]
                        else:
                            out[i][j+a] = tmp[a]
                        fields[5] += 4
    require(out == [[sum(x*y for x,y in zip(r,c,strict=True)) for c in zip(*right)]
                    for r in rows], "reference product")
    q = layout(m,k,n,chunk,first_direct=first_direct,gather_once=gather_once)
    require(q == Layout(q.rows,q.blocks,q.groups,calls,budget,*fields), "traffic")
    return q


def boundary_checks():
    require(MAX_K == 16777215 and 128*(MAX_K+1) == 1<<31, "int32")
    plans = 0
    for m,k,n in product((1,3,5), (1,2,3,4,5,125,126,127,128,129,255,256,257),
                         (1,2,3,4,5,7,8,9)):
        rows = [[((i+1)*j+2*i)%3-1 for j in range(k)] for i in range(m)]
        right = [[(-128,-1,0,1,127)[(t+3*j)%5] for j in range(n)] for t in range(k)]
        for first,once in ((False,True),(True,False),(True,True)):
            q = replay(rows,right,2,first_direct=first,gather_once=once)
            if first and n == 4:
                require(layout(m,k,n,2,first_direct=False).io-q.io == 32*m, "first direct")
            plans += 1
    # Ref2 would use a zero-difference parent on the second full panel.
    rows = [[int(j in (0,128,129)) for j in range(256)],
            [int(j in (128,129)) for j in range(256)]]
    first = [sum(r[:128]) for r in rows]
    second = [sum(r[128:]) for r in rows]
    out = [sum(r) for r in rows]
    require(out == [3,2] and second == [2,2] and first[1]+out[0] != out[1], "wrong parent")
    # One extra full (-1)*(-128) panel after the signed-16 limit.
    require(128*128 == 16384 and 2*128*128 == 32768, "join in 32 bits")
    print("shape checks",plans,"k max",MAX_K,"wrong parent",out,[3,3])



def staging(heights, widths, active, n):
    """Closed form for leading, intermediate and trailing zero blocks.

    Return kernel calls, right traffic, output traffic and two workspace
    sizes in bytes. Table bytes and extra passes inside a kernel are separate.
    """
    u = ceil_div(n,4)
    hits = list(map(sum,active))
    live = [w for w,col in zip(widths,zip(*active),strict=True) if any(col)]
    h = sum(r*t for r,t in zip(heights,hits))
    first = sum(r for r,t in zip(heights,hits) if t)
    staged = h-first*(n==4)
    right_bytes = (n+4*u)*sum(live) if n!=4 else 0
    io = (16*u+4*n)*staged+4*n*(2*(h-first)+sum(heights))
    right_cap = 4*max(live,default=0) if n!=4 else 0
    output_cap = 16*max((r for r,t in zip(heights,hits) if t>(n==4)),default=0)
    return u*sum(hits),right_bytes,io,right_cap,output_cap


def zero_checks():
    heights,widths = (2,2,1),(128,128,1)
    tests = 0
    for bits in product((0,1),repeat=9):
        active = [bits[j:j+3] for j in (0,3,6)]
        for n in (1,2,3,4,5,7,8,9):
            calls = reads = moved = right_cap = output_cap = 0
            for j in range(0,n,4):
                cols = min(4,n-j)
                seen = [False]*len(heights)
                for t,width in enumerate(widths):
                    copied = False
                    for i,r in enumerate(heights):
                        if not active[i][t]:
                            continue
                        calls += 1
                        if not copied and n!=4:
                            reads += width*(cols+4)
                            right_cap = max(right_cap,4*width)
                            copied = True
                        if seen[i] or n!=4:
                            moved += r*(16+4*cols)
                            output_cap = max(output_cap,16*r)
                        moved += 4*r*cols*(1+int(seen[i]))
                        seen[i] = True
                moved += sum(4*cols*r for i,r in enumerate(heights) if not seen[i])
            ref = staging(heights,widths,active,n)
            require(ref==(calls,reads,moved,right_cap,output_cap),"zero-aware schedule")
            if all(bits):
                dense = layout(5,257,n,2)
                require(ref[:3]==(dense.calls,dense.b_reads+dense.b_writes,dense.io),
                        "dense special case")
            tests += 1
    print("zero schedules",tests,"single tail",staging((509,),widths,((0,0,1),),5))


def examples():
    print("m k n row_tiles blocks groups calls left B_gather C_io")
    for m,k,n in ((509,128,1),(509,128,4),(509,128,5),(509,129,1),(509,129,4),
                  (509,129,5),(509,256,4),(509,256,8),(4097,257,9)):
        a = layout(m,k,n)
        print(m,k,n,a.rows,a.blocks,a.groups,a.calls,a.budget,a.b_reads+a.b_writes,a.io)


def least_slots(k, t):
    """One complete ternary table per group. Share one physical zero."""
    q, r = divmod(k,t)
    return 1+t*(3**q-1)+2*r*3**q


def balanced(k, cap):
    for t in range(1,k+1):
        if least_slots(k,t) <= cap//8:
            q,r = divmod(k,t)
            return (q+1,)*r+(q,)*(t-r)
    return ()


def tail_checks():
    # The independent recurrence appends every possible nonempty last group.
    peak = [[10**100]*129 for _ in range(129)]
    peak[0][0] = 1
    for k in range(1,129):
        for t in range(1,k+1):
            peak[k][t] = min(peak[k-w][t-1]+3**w-1 for w in range(1,k-t+2))
            require(peak[k][t] == least_slots(k,t), "complete-table lower bound")
    for cap in (2048,4096):
        for k in range(1,129):
            widths = balanced(k,cap)
            if not widths:
                require(cap==2048 and k==128, "infeasible one-pass")
                continue
            b = [(-128,127,(i*29)%256-128,37) for i in range(k)]
            w = [(0,0,0,0)]
            code = used = 0
            row = []
            for j,size in enumerate(widths):
                words = b[len(row):len(row)+size]
                for x in product((0,1,-1),repeat=size):
                    if any(x):
                        w.append(tuple(sum(a*c for a,c in zip(x,lane)) for lane in zip(*words)))
                trits = tuple((j+2*z+k)%3 for z in range(size))
                row.extend((0,1,-1)[v] for v in trits)
                value = sum(x*3**(size-1-i) for i,x in enumerate(trits))
                code |= value<<used
                used += (3**size-1).bit_length()
            buf = code.to_bytes(ceil_div(k,4),"little")
            require(len(w) == least_slots(k,len(widths)) and 8*len(w)<=cap and used<=2*k,
                    "absolute-offset table")
            bits,base,total = int.from_bytes(buf,"little"),0,[0]*4
            for size in widths:
                length = (3**size-1).bit_length()
                num = bits&((1<<length)-1)
                require(num<3**size,"valid ternary code")
                bits >>= length
                for a,v in enumerate(w[base+num if num else 0]):
                    total[a] += v
                base += 3**size-1
            require(not bits and total==[sum(a*c for a,c in zip(row,col)) for col in zip(*b)],
                    "terminal table result")
        for k in (1,4,8,12,14,15,16,24,27,28,32,64,96,127,128):
            t = len(balanced(k,cap))
            print("complete",cap,k,t,least_slots(k,t) if t else "-")


@dataclass(frozen=True)
class Mode:
    name: str
    fixed: int
    per: int
    length: int
    remainder: int=0
    setup: int=0

    def tail(self,m):
        q,r = divmod(m,8)
        return self.remainder*r+self.setup*((q!=0)+(r!=0))


def kinds(cap):
    require(cap in (2048,4096),"work bytes")
    small = (
        Mode("mask2",1373,306,32), Mode("tri2",3249,246,30),
        Mode("delta2",3250,217,32), Mode("walk2",7287,204,32),
        Mode("five2",16383,148,26,87,176), Mode("signs42",2543,173,16),
        Mode("signs672",6148,116,20), Mode("skip2",1367,0,0),
        Mode("escape",621,0,0))
    if cap==2048:
        return small
    return small+(
        Mode("mask4",1349,298,32), Mode("tri4",3221,234,30),
        Mode("delta4",3210,198,32), Mode("walk4",7123,169,32),
        Mode("five4",16101,133,26,37,120), Mode("signs44",2521,169,16),
        Mode("signs674",6052,102,20), Mode("skip4",1349,0,0))


def features(row):
    nz = sum(x!=0 for x in row)
    counts = [sum(s in row[j:j+4] for j in range(start,start+64,4))
              for start in (0,64) for s in (1,-1)]
    slots = sum(counts)
    two = length = 0
    for i in range(2):
        t = counts[2*i]+counts[2*i+1]
        two += (19+3*i+5*t) if t<=14 else (151+9*i)
        length += 4*ceil_div(2+t,4) if t<=14 else 16
    four = 32+5*slots if max(counts)<=15 and slots<=29 else 301
    return nz==128,{
        "raw": (17+4*nz,2+nz),
        "escape": (16+5*nz if nz<=31 else 54+7*nz, min(32,1+nz)),
        "skip2": (two,length),
        "skip4": (four,4*ceil_div(3+slots,4) if four!=301 else 32)}


def prefixes(data, mode):
    """Prefix sums of variable price and left size, and last forbidden row."""
    costs, sizes, first = [0], [0], [0]
    for i,(signed,row) in enumerate(data,1):
        v,n = row.get(mode.name,(mode.per,mode.length))
        costs.append(costs[-1]+v)
        sizes.append(sizes[-1]+n)
        forbidden = (mode.name.startswith("signs") and not signed) or (
                     mode.name=="zero" and row["escape"][1]!=1)
        first.append(i if forbidden else first[-1])
    return costs,sizes,first



class RawRange:
    """Sliding suffix minimum: start j is usable iff z[j] >= z[end]."""

    def __init__(self,size):
        n = len(size)
        z = [s-32*i for i,s in enumerate(size)]
        self.rank = [0]*n
        self.bound = [0]*n
        previous = None
        for a,j in enumerate(sorted(range(n),key=z.__getitem__)):
            if previous!=z[j]:
                lower = a
                previous = z[j]
            self.bound[j],self.rank[j] = lower,a
        self.offset = 1<<(n-1).bit_length()
        self.inf = (float("inf"),)
        self.tree = [self.inf]*(2*self.offset)

    def set(self,j,value):
        pos = self.offset+self.rank[j]
        self.tree[pos] = value
        while pos>1:
            pos //= 2
            self.tree[pos] = min(self.tree[pos*2],self.tree[pos*2+1])

    def starts(self,i,limit,key):
        self.set(i-1,key)
        if i>limit:
            self.set(i-1-limit,self.inf)
        lo = self.offset+self.bound[i]
        hi = 2*self.offset
        answer = self.inf
        while lo<hi:
            if lo%2:
                answer = min(answer,self.tree[lo])
                lo += 1
            lo,hi = lo//2,hi//2
        return [answer[-1]] if answer!=self.inf else []


def segments(data,cap,limit=4096,fee=0,policy="dynamic",fixed_menu=True):
    """Exact segmentation of a fixed 128-column panel, with independent tile costs.

    Return (charged positions, left bytes, tile count) and the chosen ends.
    Fixed and brute are negative controls. No parent crosses a boundary here.
    """
    m = len(data)
    require(m>0 and fee>=0 and 1<=limit<=4096, "segmentation")
    modes = kinds(cap)
    if fixed_menu:
        modes = tuple(v for v in modes if v.name!="escape")+(Mode("raw",4,0,0),Mode("zero",0,0,0))
    records = [(v,*prefixes(data,v),[deque() for _ in range(8 if v.setup else 1)])
               for v in modes]
    if fixed_menu and policy=="dynamic":
        raw = RawRange(next(b for v,c,b,f,q in records if v.name=="raw"))
    best = [(0,0,0)]+[None]*m
    back = [None]*(m+1)
    visits = (list(range(limit,m,limit))+[m]) if policy=="fixed" else range(1,m+1)
    for i in visits:
        for v,c,b,first,queues in records:
            lower = max(i-limit,first[i])
            if lower>=i:
                continue
            if policy=="fixed":
                j = (i-1)//limit*limit
                starts = (j,) if j>=lower else ()
            elif policy=="brute":
                starts = range(lower,i)
            elif v.name=="raw":
                j = i-1
                starts = raw.starts(i,limit,(best[j][0]-c[j],best[j][1]-b[j],best[j][2],j))
            else:
                lag = len(queues)
                j = i-lag
                if j>=lower:
                    p = queues[j%lag]
                    value = (best[j][0]-c[j],best[j][1]-b[j],best[j][2],j)
                    while p and p[-1]>=value:
                        p.pop()
                    p.append(value)
                starts = list(range(max(i-lag+1,lower),i))
                for p in queues:
                    while p and p[0][-1]<lower:
                        p.popleft()
                    if p:
                        starts.append(p[0][-1])
            for j in starts:
                if v.name=="raw" and b[i]-b[j]>32*(i-j):
                    continue
                candidate = (best[j][0]+v.fixed+fee+c[i]-c[j]+v.tail(i-j),
                             best[j][1]+b[i]-b[j],best[j][2]+1)
                if best[i] is None or candidate < best[i]:
                    best[i] = candidate
                    back[i] = j,v.name
    plan = []
    i = m
    while i:
        j,name = back[i]
        plan.append((name,i-j))
        i = j
    require(best[m][1]<=32*m and best[m][2]==len(plan) and sum(n for _,n in plan)==m,
            "segment reconstruction")
    return best[m],list(reversed(plan))


def segment_checks():
    sign = features((1,-1)*64)
    zero = features((0,)*128)
    general = features((1,-1,0,1)*32)
    n = 0
    for cap in (2048,4096):
        for m in range(1,35):
            for seq in ([sign]*m, [general]*m,
                        [(sign,general,zero)[(i*i+2*i//3)%3] for i in range(m)]):
                for limit in (5,9,24):
                    fee = (13*m+limit)%100
                    a = segments(seq,cap,limit,fee,fixed_menu=m%2==0)[0]
                    b = segments(seq,cap,limit,fee,policy="brute",fixed_menu=m%2==0)[0]
                    require(a==b,"segmentation vs quadratic DP")
                    n += 1
        # Exercise a nontrivial switch to the eight-row path.
        for size in (199,200,211):
            seq = [general]*size+[zero]*3
            a = segments(seq,cap)[0]
            b = segments(seq,cap,policy="brute")[0]
            require(a==b,"eight-row transition")
            n += 1
        for size in (4096,4097):
            for where in (0,size//2):
                seq = [sign]*size
                seq[where] = zero
                base,old = segments(seq,cap,policy="fixed")
                best,new = segments(seq,cap)
                require(best[0]<base[0] and best[1]<base[1],"a zero row invalidates signs")
                print("zero",cap,size,where,base,old,best,new)
                seq[where] = features((1,)+(0,)*127)
                spike,choice = segments(seq,cap,fixed_menu=True)
                require(spike[0]<base[0] and spike[1]<base[1],"one nonzero coefficient")
                print("spike",cap,size,where,spike,choice)
    print("independent DP comparisons",n)




def pair_choices(c):
    """The R19 roster reconstructed from the 26 development inputs only."""
    from trit_book_review import tables, grouped, cost
    from trit_block_review import NAMES
    from trit_bytebook import compare as bytebook
    from trit_escape import compare as escape
    key = "book-"+c.name[5:]
    panels, rows = tables()
    require(len(panels)==26 and len(rows)==520, "development book roster")
    p = next(x for x in panels if x["case"]==key)
    source = grouped(rows)[key]
    result = {}
    for name in NAMES:
        v = cost(p,source[name])
        result[name] = v["total"],v["left_B"],v["work_B"]
    for name,v in {**bytebook(c),**escape(c)}.items():
        result[name] = v["total"],v["left"],v["table"]
    return result


def pooled_witness(pair):
    parent = {"byte2":"plain2","byte4":"plain4","bytedual2":"pdual2","bytedual4":"pdual4"}
    a,b = pair["trit-corpus-uci-connect"],pair["trit-middle-509"]
    budget = 509*64
    require(a["bytedual2"]==(13833,1773,2048) and a["pdual2"]==(10873,2689,2048),
            "same right program")
    def allowed(row,drop,excludes):
        return [(i,n,k) for k,(i,n,t) in row.items() if t<=4096 and k not in excludes
                and not (drop and k in parent and row[parent[k]][1]<=budget//2)]
    def best(drop,excludes=()):
        return min((u+v,h+j,x,y) for u,h,x in allowed(a,drop,excludes)
                   for v,j,y in allowed(b,drop,excludes) if h+j<=budget)
    full,restricted = best(False),best(True)
    require(full==(82481,32509,"bytedual2","plain4") and
            restricted==(94777,16657,"mix2","five4"), "unsafe local pruning")
    print("pooled",budget,full,restricted)
    dropped = ("mix2","mix4","csr","dense","half","split")
    narrowed = best(True,dropped)
    require(best(False,dropped)==full and narrowed==(95065,15867,"pdual4","five4"),"Go roster")
    print("Go candidates",full,narrowed)




def raw_boundary():
    """When raw fits, can a five-digit kernel still beat its worst price?"""
    from trit_five import price
    winners = {2048: [], 4096: []}
    x = tuple(int(j%4==0 and (j//4)%16!=15) for j in range(128))
    sign,row = features(x)
    require(not sign and row["raw"]==(137,32) and row["skip2"]==(311,32)
            and row["skip4"]==(301,32), "isolated 30 coefficients")
    for m in range(1,4097):
        for cap in winners:
            five = "five"+str(cap//1024)
            actual = price(five,m)["total"]
            if actual < 4+137*m:
                winners[cap].append(m)
            pool = [v.fixed+row.get(v.name,(v.per,None))[0]*m+v.tail(m)
                    for v in kinds(cap) if not v.name.startswith("signs") and v.name!="escape"]
            require(min([4+137*m]+pool)==min(4+137*m,actual), "fixed candidates")
    require(winners[2048]==[] and winners[4096]==list(range(4056,4097,8)), "raw boundary")
    print("five beats eligible raw",winners)


def vector_reads():
    from trit_vector import price
    # Count B traversals when the available ARM64 row heights are 8,4,2,1.
    def g(m):
        return m//8+(m%8).bit_count()

    for m in range(1,4097):
        require(g(m)==min(g(m-c)+1 for c in (1,2,4,8) if c<=m), "SMMLA passes")
        require(price(m)["b_read"]==512*g(m) and
                price(m,"mulDot")["b_read"]==price(m,"mulNEON")["b_read"]==512*ceil_div(m,2),
                "right traffic")
    require(g(7)==3 and g(8)==1, "8-row boundary")
    for m in (7,8,509,512,4093,4096):
        print("right traversals",m,g(m),ceil_div(m,2))


def fixtures(detail):
    """Cross-check whole-tile figures in the development roster, then allow cuts."""
    from trit_pilot import cases
    from trit_five import price as five
    from trit_signs import price as sign
    from trit_block_codec import price as digit
    from trit_mask_words import compare as masks
    from trit_walk_words import compare as walk
    from trit_block_sparse import compare as skip
    from trit_escape import compare as escape
    groups = {}
    count = shown = 0
    pair = {}
    for c in cases():
        count += 1
        data = [features(row) for row in c.rows]
        check = {**masks(c),**walk(c),**skip(c),"escape":escape(c)["escape"]}
        for suffix in ("2","4"):
            for stem in ("tri","delta"):
                check[stem+suffix] = digit(stem+suffix,c.m)
            check["five"+suffix] = five("five"+suffix,c.m)
        if all(yes for yes,row in data):
            for i,key in enumerate(("signs42","signs44","signs672","signs674")):
                check[key] = sign(c.m,i)
        if c.name in ("trit-corpus-uci-connect","trit-middle-509"):
            pair[c.name] = pair_choices(c)
            for k,v in check.items():
                if k!="walkbig":
                    pair[c.name][k] = v["total"],v["left"],v["table"]
        for mode in kinds(4096):
            p,b,f = prefixes(data,mode)
            if f[-1]:
                continue
            v = check[mode.name]
            require((v["total"],v["left"])==(p[-1]+mode.fixed+mode.tail(c.m),b[-1]),
                    "R18/R19 kernel price "+c.name+" "+mode.name)
            shown += 1
        for cap in (2048,4096):
            for charge,menu in ((0,False),(0,True),(256,True),(4096,True)):
                fixed,old = segments(data,cap,policy="fixed",fixed_menu=menu)
                best,new = segments(data,cap,fee=charge,fixed_menu=menu)
                require(best[0]<=fixed[0]+charge,"can retain the uncut plan")
                totals = groups.setdefault((cap,charge,menu),[0]*8)
                changed = fixed[0]+charge>best[0]
                more = best[2]-1
                for j,x in enumerate((fixed[0],best[0]-charge*best[2],fixed[1],best[1],
                                      more,int(changed),int(best[1]>fixed[1]),
                                      fixed[0]+charge-best[0])):
                    totals[j] += x
                if detail and changed:
                    print("cut",c.name,cap,charge,menu,fixed,old,best,len(new),new[:10])
    require(count==26,"development inputs")
    print("verified",count,shown)
    pooled_witness(pair)
    print("cap fee fixed_menu fixed dynamic fixed_left dynamic_left extra_calls wins left_up net_saving")
    for (cap,charge,menu),totals in groups.items():
        print(cap,charge,menu,*totals)


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--fixtures",action="store_true")
    cli.add_argument("--detail",action="store_true")
    args = cli.parse_args()
    if args.check:
        boundary_checks()
        examples()
        zero_checks()
        tail_checks()
        segment_checks()
        vector_reads()
        raw_boundary()
    if args.fixtures:
        fixtures(args.detail)
    if not (args.fixtures or args.check):
        cli.print_help()
