"""Width expansion under the original Ribbon stream reservation.

No timers. --check uses small exact comparisons. --fixtures replays the 42
local cases and runs the existing Ribbon decoder on every produced stream.
"""
from argparse import ArgumentParser
from array import array
from collections import Counter, defaultdict
from csv import DictReader
from fractions import Fraction
from hashlib import sha256
from itertools import product
from random import Random

from ribbon_oracle import (Decoder, FIXTURES, LINES, PLAIN, REPEAT, RESULTS,
                           ROOT, decide, pack, require, unpack_frame)


def q(n):
    return (3*n)//4


def used(s):
    return s.w+2 if s.kind=="repeat" else 1+s.n*s.w


def raw(rows):
    return len(rows)+sum(map(len,rows))


def candidates(rows,weights,j,run,policy="free"):
    """Tuples of two-bit action, Ribbon step and signed byte difference."""
    t = len(rows[j-1])
    one = PLAIN[t]
    if 1<=t<=8 and LINES[1,t,True].scan < one.scan:
        one = LINES[1,t,True]
    yield 0,one,0
    if 1<=t<=8:
        upper,w,total = min(8,weights[j-1]),t,t
        for n in range(2,min(j,4)+1):
            x = len(rows[j-n])
            if not 1<=x<=8:
                break
            w = max(w,x)
            upper = min(upper,weights[j-n])
            if w>upper:
                break
            total += x
            d = n*w-total-(n-1)
            if n==2 and run>=2:
                continue  # repeat dominates this same-width pair
            if d>n-1 or (policy=="local" and d>0):
                continue
            yield n-1,LINES[n,w,True],d
    if run>=2 and t<=8:
        yield 1,REPEAT[run,t],2+t-run*(1+t)


def runs(rows,j):
    if len(rows[j-1])>8:
        return 1
    n = 1
    while n<min(255,j) and rows[j-1-n]==rows[j-1]:
        n += 1
    return n


def cheap(rows,weights,policy):
    """One label per prefix. No budget state."""
    m = len(rows)
    costs,back = [0], [None]
    run = 0
    for j in range(1,m+1):
        run = min(255,run+1) if j>1 and rows[j-1]==rows[j-2] else 1
        best = 1<<60
        for _,s,_ in candidates(rows,weights,j,run,policy):
            val = costs[j-s.n]+s.scan
            if val<best:
                best,step = val,s
        costs.append(best)
        back.append(step)
    result = []
    while m:
        s = back[m]
        result.append(s)
        m -= s.n
    return result[::-1]


def budget32(rows,weights,allowance=0):
    """Exact scan minimum for 1..32 rows, allowing raw+allowance bytes.

    Work-array payload is 6*25 uint16 plus 32*25 two-bit actions at L=32.
    This is an array-size bound for a direct port, not Python process RAM.
    """
    L = len(rows)
    require(1<=L<=32 and len(weights)==L and allowance>=0, "budget block")
    if any(len(r)==128 for r in rows):
        return [PLAIN[len(r)] for r in rows]
    inf = 65535
    width = 1+q(L)
    ring = array("H",[inf])*(6*width)
    ring[width-1] = 0
    trace = bytearray((L*width+3)//4)
    run = 0
    for j in range(1,L+1):
        same = j>1 and rows[j-1]==rows[j-2]
        run = run+1 if same else 1
        dst = (j%5)*width
        for u in range(width):
            # The fifth row of a run would overwrite its predecessor.
            if run==5:
                ring[5*width+u] = ring[dst+u]
            ring[dst+u] = inf
        for action,s,d in candidates(rows,weights,j,run):
            i = j-s.n
            src = (5 if s.n>=5 else i%5)*width
            shift = q(L-i)-q(L-j)-d
            cap = q(i)+q(L-i)
            require(shift>=0,"predecessor fell outside the band")
            for u in range(q(j)+q(L-j)+1):
                val = ring[src+min(cap,u+shift)]+s.scan
                if val<ring[dst+u]:
                    ring[dst+u] = val
                    k = (j-1)*width+u
                    b = (k&3)*2
                    trace[k>>2] = (trace[k>>2]&~(3<<b))|(action<<b)

    c = min(allowance,q(L))
    optimum = ring[(L%5)*width+c]
    result = []
    j = L
    while j:
        k = (j-1)*width+c+q(L-j)
        code = (trace[k>>2] >> ((k&3)*2))&3
        run = runs(rows,j)
        action,s,d = next(a for a in candidates(rows,weights,j,run) if a[0]==code)
        result.append(s)
        j -= s.n
        c = min(q(j),c-d)
    require(c==0 and sum(t.scan for t in result)==optimum and
            sum(map(used,result))<=raw(rows)+allowance,"budget trace")
    return result[::-1]


def blocks(rows,weights,width=32,mode="budget",stats=None):
    """Return ribbon_oracle.Step records, preserving the original row order.

    free: ordinary expand. one: open at most one sum per row. local: each
    group fits its own reservation. budget: each block fits. bank: unused
    bytes from preceding blocks can be spent in the current block. bank-one
    and bank-local use the respective one-label policy on a shortfall.
    """
    require(len(rows)==len(weights) and width>=1 and
            mode in ("free","one","local","budget","bank","bank-one","bank-local"),
            "block policy")
    if any(len(r)==128 for r in rows):
        return [PLAIN[len(r)] for r in rows]
    result = []
    bank = 0
    for at in range(0,len(rows),width):
        row = rows[at:at+width]
        w = weights[at:at+width]
        if mode=="one":
            w = [min(len(ids)+1,a) for ids,a in zip(row,w,strict=True)]
        plan = cheap(row,w,"local" if mode=="local" else "free")
        delta = sum(map(used,plan))-raw(row)
        require(delta<=q(len(row)),"free expansion bound")
        if stats is not None:
            stats["blocks"] += 1
            stats["over"] += delta>0
            stats["debit"] += max(delta,0)
            stats["worst"] = max(stats["worst"],delta)
        if (mode=="budget" or mode.startswith("bank")) and delta>bank:
            if stats is not None:
                stats["limited"] += 1
            if mode=="bank-one":
                upper = [min(len(ids)+1,a) for ids,a in zip(row,w,strict=True)]
                plan = cheap(row,upper,"local")
            elif mode=="bank-local":
                plan = cheap(row,w,"local")
            else:
                plan = budget32(row,w,bank)
            delta = sum(map(used,plan))-raw(row)
        if mode!="free":
            require(delta<=bank,"insufficient reservation")
        if mode.startswith("bank"):
            bank -= delta
        result.extend(plan)
    return result


def frontier(rows,weights):
    """Short-block witness paths, discarding states dominated in size and cost."""
    dp = [{0:(0,())}]
    for j in range(1,len(rows)+1):
        labels = {}
        for _,s,_ in candidates(rows,weights,j,runs(rows,j)):
            for size,(score,path) in dp[j-s.n].items():
                b,c = size+used(s),score+s.scan
                if b not in labels or labels[b][0]>c:
                    labels[b] = c,path+(s,)
        kept = {}
        best = 1<<60
        for b in sorted(labels):
            if labels[b][0]<best:
                kept[b] = labels[b]
                best = labels[b][0]
        dp.append(kept)
    # The verification oracle tries all common widths and all repeat lengths.
    brute = exhaustive(rows,weights)
    optimum = {}
    best = 1<<60
    for b in sorted(brute):
        if brute[b]<best:
            optimum[b] = brute[b]
            best = brute[b]
    require(optimum=={b:c for b,(c,path) in dp[-1].items()},"incomplete frontier")
    return dp[-1]


def strict_prefix(rows,weights,width=32,free=None,stats=None):
    """Exact optimum with a raw-size check at every block end, offline.

    Retain only 0..B bytes saved relative to the unrestricted block
    optima. Once B is reached no future shortage is possible.
    """
    if free is None:
        free = blocks(rows,weights,width,"free")
    starts,part,debts = [],[],[]
    debit = k = 0
    for start in range(0,len(rows),width):
        end = min(start+width,len(rows))
        lo = k
        j = start
        while j<end:
            j += free[k].n
            k += 1
        require(j==end,"free plan straddled block")
        u = free[lo:k]
        b = sum(map(used,u))
        c = sum(s.scan for s in u)
        debit += b-raw(rows[start:end])
        part.append((lo,k,b,c))
        starts.append(start)
        debts.append(debit)
    B = max([0]+debts)
    if stats is not None:
        stats["prefix_peak"] = B
        stats["prefix_panels"] = int(B>0)
    if B==0:
        return free

    dp,back = {0:0},[]
    for i in range(debts.index(B)+1):
        start = starts[i]
        _,_,size,scan = part[i]
        paths = frontier(rows[start:start+width],weights[start:start+width])
        next_cost,prev = {},{}
        for b,(c,path) in paths.items():
            require(c>=scan,"free plan not minimal")
            if b>size:
                continue
            for s,base in dp.items():
                saved = min(B,s+size-b)
                value = base+c-scan
                if saved>=debts[i] and value<next_cost.get(saved,1<<60):
                    next_cost[saved] = value
                    prev[saved] = s,path
        dp = next_cost
        back.append(prev)
    require(B in dp,"no stream-feasible plan")
    saved = B
    chosen = []
    for prev in reversed(back):
        saved,path = prev[saved]
        chosen.append(path)
    require(saved==0,"incorrect initial credit")
    chosen.reverse()
    result = []
    debit = 0
    for i,(lo,hi,b,c) in enumerate(part):
        path = chosen[i] if i<len(chosen) else free[lo:hi]
        result.extend(path)
        debit += sum(map(used,path))-b
        require(debts[i]+debit<=0,"strict prefix exceeded")
    require(sum(s.scan for s in result)==sum(s.scan for s in free)+dp[B],
            "strict prefix traceback")
    return result


def records(path):
    with path.open() as f:
        return list(DictReader(f))


def reservation(m,terms,d,free):
    """32-row payload capacity. Include the padded dictionary separately."""
    limit = m+terms+(q(m) if free and d else 0)
    if d or terms<128:
        limit = min(limit,4*terms+2*((m+31)//32))
    return limit


def replay(verbose=False):
    """Join to the same 42 panels used for the physical Raspberry Pi runs."""
    roster = records(RESULTS/"ribbon/cases.csv")
    frozen = {(r["case"],r["method"]):r for r in records(RESULTS/"ribbon/plans.csv")}
    device = {(r["case"],r["method"]):r for r in records(ROOT/"results/zero-ram/ribbon/timings.csv")}
    control = ("plain","greedy","cross","expand")
    experiments = ("free","one","local","budget","bank","bank-one","bank-local","prefix")
    require(len(roster)==42 and len({r["case"] for r in roster})==42,"roster")
    totals = defaultdict(Counter)
    digests = {name:sha256() for name in experiments}
    for rec in roster:
        name = rec["case"]
        p = unpack_frame((FIXTURES/(name+".pmm1")).read_bytes(),rec)
        dec = Decoder(p)
        seen = set()
        band = rec["band"]
        band = "pieces" if band.startswith("piece") else band if band in ("public","columns") else "held"
        reserve = len(p.prefix)+raw(p.rows)
        require(reserve==int(frozen[name,"plain"]["left_B"]), "reservation")
        fixed = int(device[name,"plain"]["insns"])-int(frozen[name,"plain"]["scan"])
        measured = {}
        for method in control+experiments:
            stat = Counter()
            if method in control:
                steps = decide(p.rows,p.weights,method)
            elif method=="prefix":
                steps = strict_prefix(p.rows,p.weights,32,free_steps,stat)
                if stat["prefix_peak"]:
                    print(name,"max prefix overrun",stat["prefix_peak"],"optimal premium",
                          sum(x.scan for x in steps)-measured["free"]["scan"])
            else:
                steps = blocks(p.rows,p.weights,32,method,stat)
                if method=="free":
                    free_steps = steps
            s,b = pack(p,method,steps)
            if method in control:
                base,pi = frozen[name,method],device[name,method]
                require(all(str(v)==base[k] for k,v in s.items()),name+" "+method+" saved plan")
                require(int(pi["insns"])==fixed+s["scan"] and int(pi["left_B"])==len(b)
                        and int(pi["work_B"])==8*(129+len(p.pairs)),name+" device")
            else:
                digests[method].update(name.encode()+b"\x00"+bytes.fromhex(s["sha256"]))
                cap = len(p.prefix)+reservation(len(p.rows),int(rec["hint"]),len(p.pairs),
                                                method=="free")
                require(s["left_B"]<=cap,name+" block reservation")
            if s["sha256"] not in seen:
                dec.check(b,s)
                seen.add(s["sha256"])
            measured[method] = s
            for group in (band,"all"):
                out = totals[group,method]
                out.update({k:s[k] for k in ("left_B","groups","opened","repeats","copies","scan")})
                out.update(cases=1,reserve=reserve,gap=reserve-len(b),insns=fixed+s["scan"],
                           blocks=stat["blocks"],over=stat["over"],debit=stat["debit"],
                           limited=stat["limited"],larger=int(len(b)>reserve))
                out["worst"] = max(out["worst"],stat["worst"])
                if method in experiments:
                    out["capacity"] += cap
        scan = {k:v["scan"] for k,v in measured.items()}
        require(scan["expand"]<=scan["cross"]<=scan["greedy"],"cross bounds")
        require(scan["expand"]<=scan["free"]<=scan["bank"]<=scan["budget"]
                <=scan["local"]<=scan["one"],"block bounds")
        require(scan["free"]<=scan["prefix"]<=min(scan[k] for k in ("bank","bank-local","bank-one")),
                "prefix bounds")
        require(measured["expand"]["left_B"]<=reserve,"unrestricted panel needs more space")
        require(83*scan["local"]<=89*scan["free"],"local approximation")
        if verbose:
            print(name,"global slack",reserve-measured["expand"]["left_B"],"32-row scans",
                  *(scan[k] for k in experiments))
    print("band method left_B groups opened repeats copies scan body_plus_fixed "
          "raw_slack over_panels blocks over_blocks debit_B max_debit_B replanned capacity_B")
    for band in ("public","columns","pieces","held","all"):
        for kind in control+experiments:
            t = totals[band,kind]
            if verbose or band in ("public","all"):
                print(band,kind,*(t[k] for k in ("left_B","groups","opened","repeats",
                      "copies","scan","insns","gap","larger","blocks","over","debit","worst","limited")),
                      t.get("capacity","-"))
    expected = {
        "free":"64555eabd1690ecb43652edaeabdaa67a9e4112680aa415062423e7d31b36b3a",
        "one":"5f60fb650afeed90ddeedd7823f56759ff8554a29760eeefb870507fe750d78e",
        "bank-one":"f25f177deb8b5017878d609fd03e96b0cea12f6c27cf946254c71e6af7e084f2",
    }
    for method,h in expected.items():
        require(digests[method].hexdigest()==h,"Go control digest")
    for kind,h in digests.items():
        print(kind,"case and digest chain",h.hexdigest())
    return totals


def single(t):
    return 13+5*t-t//4


def group(n,w):
    """Formula independent of the step tables."""
    value = n*(5*w-3*(w//4))
    if n*w%4==0:
        value = 17*(n*w//4)
    return 8+6*n+value


def partitions(t):
    """Return (scan, largest local overrun, aggregate overrun).

    No repeats. Every upper endpoint is assumed to reach max(t), so
    all subgroups can use their own smallest common width.
    """
    n = len(t)
    for marker in range(1<<(n-1)):
        price = start = delta = 0
        largest = -100
        for k in range(1,n+1):
            if k<n and not marker>>(k-1)&1:
                continue
            count = k-start
            w = max(t[start:k])
            d = 1+count*w-count-sum(t[start:k])
            c = group(count,w)
            price += min(c,single(w)) if count==1 else c
            largest = max(largest,d)
            delta += d
            start = k
        yield price,largest,delta


def laws():
    """Finite certificates extended to arbitrary lengths by group substitution."""
    saving = min(Fraction(14+5*t-3*(t//4)+3*n,n*(1+t)-2-t)
                 for n in range(2,256) for t in range(9) if n*(1+t)>2+t)
    require(saving==Fraction(813,2285),"credit price")
    for t in range(9):
        for r in range(2,256):
            c = 14+5*t-3*(t//4)+3*r
            shorter = c-3 if r>2 else single(t)
            require(c-shorter>=3 and c==REPEAT[r,t].scan,"repeat shortening")
            if r==2 and t:
                require(c<group(2,t) and 2+t<=1+2*t,"pair domination")
    count = 0
    charged = Fraction(0)
    ratios,over,removal = [],[],[]
    for n in range(1,5):
        for w in range(1,9):
            require(group(n,w)==LINES[n,w,True].scan and
                    (w==8 or group(n,w)<group(n,w+1)),"increasing width")
        worst = exact = Fraction(1)
        peak = 0
        shortest = 1<<20
        for t in product(range(1,9),repeat=n):
            count += 1
            w = max(t)
            c = group(n,w)
            d = 1+n*w-n-sum(t)
            options = tuple(partitions(t))
            local = min(v for v,l,b in options if l<=0)
            capped = min(v for v,l,b in options if b<=0)
            worst = max(worst,Fraction(local,c))
            exact = max(exact,Fraction(capped,c))
            if d>n-1 or 1+n*w>2*sum(t):
                require(local<=c,"undominated large group")
            if local>c:
                peak = max(peak,d)
            if d<=0:
                require(local<=c and c+saving*d>0,"credit lower bound")
                if n>=2:
                    # Removing the last row may require repartitioning;
                    # (2,4,4) reduced to (2,4) is a counterexample.
                    short = min(v for v,l,b in partitions(t[:-1]) if l<=0)
                    shortest = min(shortest,c-short)
            else:
                charged = max(charged,(local-c)/(c+saving*d))
        ratios.append(worst)
        over.append(peak)
        require(exact==worst,"local and block ratio witness")
        if n>=2:
            removal.append(shortest)
    require(count==4680 and over==[0,1,2,3] and removal==[12,11,8],"width bounds")
    require(ratios==[1,Fraction(72,71),Fraction(81,77),Fraction(89,83)],"local ratio")
    require(charged+1==Fraction(102089,95234),"charged local ratio")
    print(count,"width sequences. Largest overruns",over,"deletion savings",removal,
          "local/free",*(str(x) for x in ratios),"local/budget",charged+1)


def exhaustive(rows,weights):
    """Unbanded oracle, trying all repeat lengths and all common widths."""
    dp = [{0:0}]
    for j in range(1,len(rows)+1):
        t = len(rows[j-1])
        moves = [(1,1+t,single(t))]
        low,high = 1,8
        for n in range(1,min(4,j)+1):
            low = max(low,len(rows[j-n]))
            high = min(high,weights[j-n])
            if not len(rows[j-n]):
                break
            for w in range(low,high+1):
                moves.append((n,1+n*w,group(n,w)))
        if t<=8:
            for n in range(2,min(255,j)+1):
                if rows[j-n]!=rows[j-1]:
                    break
                moves.append((n,2+t,14+5*t-3*(t//4)+3*n))
        current = {}
        for n,b,c in moves:
            for length,value in dp[j-n].items():
                p = length+b
                current[p] = min(current.get(p,1<<50),value+c)
        dp.append(current)
    return dp[-1]


def check_short():
    count = 0

    def check(rows,weights):
        costs = exhaustive(rows,weights)
        free = cheap(rows,weights,"free")
        require(sum(s.scan for s in free)==min(costs.values()),"free score")
        require(free==decide(rows,weights,"expand"),"unrestricted tie order")
        for margin in range(q(len(rows))+1):
            limit = raw(rows)+margin
            v = min(c for b,c in costs.items() if b<=limit)
            result = budget32(rows,weights,margin)
            require(sum(s.scan for s in result)==v and sum(map(used,result))<=limit,
                    "budget differs from all-width oracle")

    alphabet = ((b"",0),(b"\0",1),(b"\x81",3),(b"\1\2\3",3),(b"\x81\x83",6))
    for n in range(1,6):
        for parts in product(alphabet,repeat=n):
            rows,weights = zip(*parts)
            check(rows,weights)
            count += 1
    rng = Random(12832)
    for _ in range(300):
        rows,weights = [],[]
        for j in range(rng.randint(1,32)):
            if j>0 and rng.randrange(3)==0:
                rows.append(rows[-1])
                weights.append(weights[-1])
            else:
                t = rng.choice((0,1,2,3,4,5,6,7,8,9,127))
                rows.append(bytes([j])*t)
                # No parent can be opened in an empty row.
                weights.append(rng.randint(t,max(t,8)) if t else 0)
        check(rows,weights)
        count += 1
    for t in (0,1,8):
        check([bytes(t)]*32,[t]*32)
        count += 1
    print(count,"short and 32-row cases agree with the full byte/cost oracle")


def witnesses():
    # Realizable IDs: 128 = 0+1, 129 = 2+128. A and B never repeat
    # consecutively. C is a disjoint set of eight singletons.
    a,b,c = bytes([129]),bytes([3,4,5]),bytes(range(6,14))
    x = [a,b,a,b]
    require(sum(s.scan for s in cheap(x,[3]*4,"free"))==83 and
            sum(s.scan for s in budget32(x,[3]*4))==89,"four-row witness")
    rows = x*2285+[c]*255
    weights = [3]*(4*2285)+[8]*255
    free = cheap(rows,weights,"free")
    local = cheap(rows,weights,"local")
    require(sum(map(used,free))==raw(rows) and sum(s.scan for s in free)==190468 and
            sum(s.scan for s in local)==204178,"charged ratio equality")

    # A different recipe: three two-leaf parents and six other singletons.
    small = bytes([128,129,130])
    large = bytes(range(6,12))
    y = [small,large]*16
    free = cheap(y,[6]*32,"free")
    require(sum(map(used,free))-raw(y)==24 and sum(s.scan for s in free)==8*134,
            "reservation equality")
    require(sum(s.scan for s in budget32(y,[6]*32))==
            min(v for b,v in exhaustive(y,[6]*32).items() if b<=raw(y)),
            "maximal debit block")
    for mode in ("budget","bank","bank-one","bank-local"):
        stats = Counter()
        z = blocks(y*3,[6]*96,32,mode,stats)
        require(stats["limited"]==3 and sum(map(used,z))<=raw(y)*3,"persistent shortfall")
    # A block saving one byte, then two uses of that byte worth 1 and 6
    # instructions, respectively. Spending it at the first offer is suboptimal.
    nine = bytes(range(15,24))
    rows = [b"a",b"b",nine,nine,bytes([6,7,8,129]),bytes(range(9,15)),nine,nine]+x
    weights = [1,1,9,9,6,6,9,9]+[3]*4
    plans = [blocks(rows,weights,4,k) for k in ("free","bank")]
    plans.append(strict_prefix(rows,weights,4))
    baseline,online,offline = (sum(s.scan for s in z) for z in plans)
    require((online-baseline,offline-baseline)==(6,1),"credit must look ahead")
    require(sum(s.scan for s in blocks(rows,weights,4,"bank-local"))==online,
            "local repair is not generally optimal")
    # If one raw row has width 128, the whole matrix stays unsigned.
    fallback = x+[bytes(range(128))]
    for mode in ("budget","bank","local","bank-one","bank-local","one","free"):
        require(blocks(fallback,[3]*4+[128],4,mode)==[PLAIN[len(r)] for r in fallback],
                "width-128 fallback")
    print("equality, repeated shortfall and width-128 cases passed")


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    parser.add_argument("--fixtures",action="store_true")
    parser.add_argument("--verbose",action="store_true")
    args = parser.parse_args()
    if not (args.check or args.fixtures):
        parser.error("specify --check and/or --fixtures")
    if args.check:
        laws()
        check_short()
        witnesses()
    if args.fixtures:
        replay(args.verbose)

