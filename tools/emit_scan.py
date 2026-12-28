"""Charged layouts on the fixed-order pressure schedule. Static, no timing."""
from argparse import ArgumentParser
from collections import Counter, defaultdict, deque
from functools import lru_cache
from itertools import groupby, product
from struct import iter_unpack, pack, unpack_from

from emit_fixed import SAVED, Case, Plan, Stage, assignment, cases, members, records, require, solve
from fourtop_words import scan_cost as top8
from pairs512_review import p4
from reclaim_review import phase_charge, schedule
from reclaim_table_words import table_cost

# A = packed 4x8 with absolute destination, B = same with a contiguous run.
# C = halfword offsets with absolute destination, D = same with a run.
MODES = "ABCD"


def align(n):
    return (n+3)&~3


@lru_cache(None)
def rates(t, mode):
    """Group instructions, bytes, per-row instructions, bytes."""
    run = mode in "BD"
    if mode in "AB":
        g = 15 if not t else 12 if t<=3 else 13
        f = (5,14,19,23)[t] if t<=3 else 10+4*t+(t+3)//4
        b = 4*((t+3)//4) + 2*(t not in (1,2))
        if run:
            f = 3 if not t else 8+4*t+(t+3)//4
            b = 4*((t+3)//4)
    else:
        g = 11+(not t)
        f = (5 if not t else 10+4*t)-2*run
        b = 2*(t+1-run)
    return g+3*run,2+2*run,f,b


def fixed_groups(rows, mode):
    return [(mode, rows[i:i+256]) for i in range(0,len(rows),256)]


def split(rows, weight, modes=MODES, page=False):
    """Exact scalarized group+row objective for one sorted width, no block fees."""
    a,b = weight
    t = len(rows[0][1])
    choices = []
    for mode in modes:
        g,h,f,s = rates(t,mode)
        if page:
            require(mode in "CD","page direct only")
            h -= mode=="D"
            s -= mode=="C"
        choices.append((mode,mode in "BD",a*g+b*h,a*f+b*s,deque()))
    # A queue contains (D[j]-j*row_price,j) for still admissible starts j.
    dp = [0]
    back = [None]
    for j,(pos,_) in enumerate(rows):
        gap = j and pos != rows[j-1][0]+1
        best = None
        for mode,run,g,f,q in choices:
            if run and gap:
                q.clear()
            if q and q[0][1]<=j-256:
                q.popleft()
            key = dp[j]-f*j
            while q and q[-1][0]>key:
                q.pop()
            q.append((key,j))
            value = q[0][0]+g+(j+1)*f
            if best is None or value<best:
                best = value
                previous = (mode,q[0][1])
        dp.append(best)
        back.append(previous)
    out = []
    j = len(rows)
    while j:
        mode,i = back[j]
        out.append((mode,rows[i:j]))
        j = i
    return out[::-1]


def stages(p, policy):
    for s in p.stages:
        by_t = defaultdict(list)
        for row in s.rows:
            by_t[len(row[1])].append(row)
        blocks = defaultdict(list)
        for t,rows in sorted(by_t.items()):
            groups = (fixed_groups(rows,policy) if isinstance(policy,str)
                      else split(rows,policy[:2],*policy[2:]))
            for mode,part in groups:
                blocks[mode].append((t,part))
        yield s.stop,[(mode,gs[i:i+255]) for mode,gs in sorted(blocks.items())
                      for i in range(0,len(gs),255)]


def layout(c,p,policy):
    """Charge both ends, program alignment, additional blocks and the last group."""
    mixed = not isinstance(policy,str)
    size = align(18+2*c.d)+2
    cost = prev = 0
    for stop,blocks in stages(p,policy):
        delta = stop-prev
        prev = stop
        require(0<=delta<=254 and len(blocks)<=255,"stage")
        require(mixed or len(blocks)==1,"single-mode group count")
        cost += table_cost(delta)
        size += align(3*delta)+2
        tail = 0
        for mode,groups in blocks:
            # 13 per scanner plus load mode and group count, dispatch and return
            # to the block loop (five if the mixed header is present).
            cost += 13 + 5*mixed
            size += 2*mixed
            for t,rows in groups:
                g,h,f,b = rates(t,mode)
                cost += g + len(rows)*f
                size += h + len(rows)*b
                if mode in "CD":
                    tail += 2*t*len(rows)
        # Only rounded between stages (the next program is 4-byte aligned).
        if stop<p.n and (mixed or policy=="C"):
            size += align(tail)-tail
            cost += 2
    return cost,size


def wire(c,p,policy):
    """Ascending dictionary, program and operands. Descending fields in read order."""
    mixed = not isinstance(policy,str)
    lo = bytearray(pack("<H",c.d)+c.origin.to_bytes(16,"little"))
    for x,y in c.base:
        lo.extend((x-1,y-1))
    lo.extend(bytes(-len(lo)%4))
    hi = bytearray(pack(">H",len(p.stages)))
    prev = 0
    for stop,blocks in stages(p,policy):
        hi.extend((stop-prev,len(blocks) if mixed else len(blocks[0][1])))
        for triple in p.program[prev:stop]:
            lo.extend(triple)
        prev = stop
        lo.extend(bytes(-len(lo)%4))
        for mode,groups in blocks:
            if mixed:
                hi.extend((MODES.index(mode),len(groups)))
            for t,rows in groups:
                hi.extend((128-t if mode in "AB" else t,len(rows)-1))
                start = rows[0][0]
                if mode in "BD":
                    hi.extend(pack(">H",start))
                for j,(pos,ids) in enumerate(rows):
                    if mode in "BD":
                        require(pos==start+j,"nonconsecutive")
                    elif mode!="A" or t not in (1,2):
                        hi.extend(pack(">H",pos))
                    if mode=="A" and t in (1,2):
                        lo.extend(ids+bytes(2-t)+pack("<H",pos))
                    elif mode in "AB":
                        lo.extend(bytes(-t%4)+ids)
                    else:
                        for v in ids:
                            lo.extend(pack("<H",v*8))
        if stop<p.n:
            lo.extend(bytes(-len(lo)%4))
    return bytes(lo+hi[::-1])


def check_wire(c,p,policy,size):
    """Decode the real two-ended stream and re-evaluate all four signed lanes."""
    raw = wire(c,p,policy)
    require(len(raw)==size and size%2==0,"charged size")
    def number(values):
        return sum(x<<(20*j) for j,x in enumerate(values))
    answer = [number(v) for v in iter_unpack("<4i",c.answer)]
    right = [number(v) for v in iter_unpack("<4b",c.right)]
    d = unpack_from("<H",raw)[0]
    center = int.from_bytes(raw[2:18],"little")
    bias = sum(x for j,x in enumerate(right) if center>>j&1)
    table = [bias]+[-x if center>>j&1 else x for j,x in enumerate(right)]
    for x,y in iter_unpack("BB",raw[18:18+2*d]):
        table.append(table[x+1]+table[y+1])
    table += [None]*(256-len(table))
    lo,hi = align(18+2*d),len(raw)
    def pos16():
        nonlocal hi
        require(hi>=lo+2 and not hi%2,"position alignment")
        hi -= 2
        return unpack_from("<H",raw,hi)[0]
    count = pos16()
    require(count==len(p.stages),"stage count")
    for si in range(count):
        n,k = divmod(pos16(),256)
        require(lo%4==0 and n<=254,"command alignment")
        for x,y,z in iter_unpack("BBB",raw[lo:lo+3*n]):
            table[z] = table[x]+table[y]
        lo = align(lo+3*n)
        todo = dict(p.stages[si].rows)
        mixed = not isinstance(policy,str)
        for _ in range(k if mixed else 1):
            if mixed:
                index,groups = divmod(pos16(),256)
                mode = MODES[index]
            else:
                mode,groups = policy,k
            for _ in range(groups):
                tag,last = divmod(pos16(),256)
                t = 128-tag if mode in "AB" else tag
                if mode in "BD":
                    start = pos16()
                for j in range(last+1):
                    if mode in "AB":
                        require(not lo%4,"word alignment")
                    if mode=="A" and t in (1,2):
                        word = unpack_from("<I",raw,lo)[0]
                        pos = word>>16
                        require(t==2 or (word>>12)==16*pos,"single shift")
                        ids = raw[lo:lo+t]
                        lo += 4
                    else:
                        pos = start+j if mode in "BD" else pos16()
                        if mode in "AB":
                            lo += align(t)
                            ids = raw[lo-t:lo]
                        else:
                            require(not lo%2,"halfword alignment")
                            ids = bytes(v>>3 for v, in iter_unpack("<H",raw[lo:lo+2*t])
                                        if 8<=v<=2040 and v%8==0)
                            lo += 2*t
                    require(lo<=hi and len(ids)==t and todo.pop(pos)==ids,"row bytes")
                    require(bias+sum(table[x] for x in ids)==answer[pos],"answer")
        require(not todo,"incomplete stage")
        if si<count-1:
            lo = align(lo)
    require(lo==hi,"trailing data")


def common(c,p):
    """Original 16-bit prediction, keeping P4 word storage for widths 1 and 2."""
    cost = prev = 0
    size = align(18+2*c.d)+2
    for s in p.stages:
        h = Counter(len(ids) for _,ids in s.rows)
        n = s.stop-prev
        prev = s.stop
        cost += table_cost(n)+phase_charge(h)
        size += align(3*n)+2
        size += sum(2*((k+255)//256)+k*rates(t,"A")[3] for t,k in h.items())
    return cost,size


def gains(width):
    """Two bounds on the total reduction due to contiguous output."""
    pair = windows = 0
    for _,run in groupby(width):
        n = sum(1 for _ in run)
        pair += max(0,2*n-3)
        windows += max(0,n-7)
    return pair,windows


def insert_gain(width,j):
    """Extra gain from the center bridging (possibly empty) left and right runs."""
    l = r = 0
    while l<7 and l<j and width[j-1-l]==width[j]:
        l += 1
    while r<7 and j+r+1<len(width) and width[j+1+r]==width[j]:
        r += 1
    return (max(0,2*(l+r)-1)-max(0,2*l-3)-max(0,2*r-3),max(0,l+r-6))


def floors(c,p):
    """All prefixes, optimistic group coalescing across stops, no mixing overhead."""
    old = len(schedule(c.masks,c.edges))
    require(old<=p.n,"original schedule infeasible")
    width = bytearray(map(len,c.old))
    h = Counter(width)
    best = [10**20]*4
    pair,windows = gains(width)
    _,hits = assignment(c.masks,c.edges[:p.n])
    for n in range(p.n+1):
        if n:
            for j in members(hits[n-1]):
                a0,b0 = insert_gain(width,j)
                h[width[j]] -= 1
                width[j] -= 1
                h[width[j]] += 1
                a1,b1 = insert_gain(width,j)
                pair += a1-a0
                windows += b1-b0
        if n==old:
            original = bytes(width)
        a = x = r = base = 13+table_cost(n)
        for t,k in h.items():
            if k:
                z = (k+255)//256
                g,_,f,_ = rates(t,"A")
                a += z*g+k*(f-(t==2))  # allow 12-bit positions everywhere
                g,_,f,_ = rates(t,"C")
                x += z*g+k*f
                r += z*g+k*(f-2)
                base += k*f
        stronger = max(x-pair,base-2*windows)
        require(r<=stronger<=x,"run floor order")
        best = [min(l,v) for l,v in zip(best,(a,x,r,stronger))]
    require(sum(width)==p.terms,"prefix mismatch")
    require((pair,windows)==gains(width),"local run updates")
    return old,original,best


def tiled(c,ref):
    """Same opportunity for runs on the 4 KiB reference, keeping u8 positions."""
    width = bytearray(map(len,c.old))
    _,hits = assignment(c.masks,c.edges)
    for mask in hits:
        for j in members(mask):
            width[j] -= 1
    cost = 7+14*len(c.edges)
    size = 18+2*(c.d+len(c.edges))
    base,raw = cost,size
    for first in range(0,c.m,256):
        buckets = defaultdict(list)
        for i,t in enumerate(width[first:first+256]):
            buckets[t].append((i,bytes(t)))
        cost += 9
        size += 2
        base += 4
        raw += 1
        counts = Counter()
        for t,rows in buckets.items():
            g,h,f,b = rates(t,"C")
            base += g+len(rows)*f
            raw += h+len(rows)*(b-1)
            for mode,part in split(rows,(1,1),"CD",True):
                counts[mode] += 1
                g,h,f,b = rates(t,mode)
                cost += g+len(part)*f
                size += h-(mode=="D")+len(part)*(b-(mode=="C"))
        require(max(counts.values())<=255,"tiled mode count")
    require((base,raw)==ref,"tiled reference")
    # A second control uses absolute positions without tiles, as for 2 KiB.
    # Only the lengths affect splitting. 4 KiB IDs still fit offset halfwords.
    seq = tuple((i,bytes(t)) for i,t in enumerate(width))
    mock = Plan(0,0,0,sum(width),(),(Stage(0,seq),))
    go,gb = layout(c,mock,(1,1,"CD"))
    io,ib = layout(c,mock,"C")
    wide = len(c.edges)
    diff = align(18+2*(c.d+wide))-align(18+2*c.d)
    return (cost,size),(go+14*wide,gb+diff),(io+14*wide,ib+diff)


def evaluate(c,p,ref,weights,dropping=False):
    low = []
    costs = {}
    costs["half"] = int(ref["scan"])+14*len(c.edges),int(ref["left_B"])
    costs["halfRun"],costs["halfGlobal"],costs["halfAbs"] = tiled(c,costs["half"])
    if not dropping:
        old,width,low = floors(c,p)
        for name,price in (("H4",p4),("Htop",top8)):
            cost,size = price(width)
            costs[name] = cost+table_cost(old),size+align(18+2*c.d+3*old)
    costs["phase"] = common(c,p)
    costs["A"] = layout(c,p,"A")
    costs["C"] = layout(c,p,"C")
    costs["CD"] = layout(c,p,(1,1,"CD"))
    short = sum(1<=len(ids)<=3 for s in p.stages for _,ids in s.rows)
    require(costs["A"]==(costs["phase"][0]-short,costs["phase"][1]),"short charge")
    for w in weights:
        costs["mix%d.%d"%w] = layout(c,p,w)
    if low:
        require(low[0]<=costs["A"][0] and low[1]<=costs["C"][0] and
                low[3]<=min(v[0] for k,v in costs.items() if k.startswith("mix") or k=="CD"),
                "floor above candidate")
    return costs,low


def report(data):
    for group in ("all","public","columns","pieces","held","full"):
        part = [x for x in data if group in ("all",x[1]) or group=="full" and x[2]==127]
        print(group,len(part))
        for k in part[0][3]:
            vals = [x[3][k] for x in part]
            base = [x[3]["half"] for x in part]
            runs = [x[3]["halfRun"] for x in part]
            glob = [x[3]["halfGlobal"] for x in part]
            print(k,sum(v[0] for v in vals),sum(v[1] for v in vals),
                  sum(v[0]<b[0] for v,b in zip(vals,base)),
                  sum(v[1]<b[1] for v,b in zip(vals,base)),
                  sum(v[0]<b[0] and v[1]<b[1] for v,b in zip(vals,base)),
                  sum(v[0]<min(b[0],r[0]) and v[1]<min(b[1],r[1])
                      for v,b,r in zip(vals,base,runs)),
                  sum(v[0]<min(b[0],r[0],q[0]) and v[1]<min(b[1],r[1],q[1])
                      for v,b,r,q in zip(vals,base,runs,glob)))
        for i in range(len(part[0][4])):
            d = sorted((lo[i]-v["half"][0],name) for name,_,_,v,lo in part)
            strict = sum(lo[i]>v["halfGlobal"][0] for _,_,_,v,lo in part)
            print("floor",i,sum(a>0 for a,_ in d),strict,next((x for x in d if x[0]>0),None))


def small():
    """Independent short DP, run-gain changes, high selectors and cursor tails."""
    for v in product((1,2),repeat=9):
        g = gains(v)
        for j in range(len(v)):
            w = v[:j]+(3-v[j],)+v[j+1:]
            r = tuple(x-y+z for x,y,z in zip(g,insert_gain(v,j),insert_gain(w,j)))
            require(gains(w)==r,"local change")
    for t in (0,1,2,3,4,5,128):
        for gap in product((1,2),repeat=5):
            rows = [(sum(gap[:j]),bytes(t)) for j in range(len(gap)+1)]
            for a,b in ((1,0),(1,1),(0,1)):
                def price(mode,n):
                    g,h,f,s = rates(t,mode)
                    return a*(g+n*f)+b*(h+n*s)
                dp = [0]
                for i in range(1,len(rows)+1):
                    dp.append(min(dp[j]+price(mode,i-j) for j in range(i)
                                  for mode in MODES if mode in "AC" or
                                  rows[i-1][0]-rows[j][0]==i-1-j))
                out = split(rows,(a,b))
                require(dp[-1]==sum(price(mode,len(r)) for mode,r in out),"short DP")
    rows = [(i,b"") for i in range(257)]
    rows += [(len(rows)+j,bytes(range(256-t,256))) for j,t in enumerate(range(1,129))]
    rows += [(32639,b"\xff")]
    c = Case("edges","test",32640,127,(),(),(),tuple((1,j) for j in range(2,129)),
             0,bytes(512),bytes(16*32640))
    p = Plan(255,1,255,0,((1,2,1),),(Stage(0,tuple(rows[:258])),Stage(1,tuple(rows[258:]))))
    for policy in ("A","C",(1,1),(1,1,"CD")):
        check_wire(c,p,policy,layout(c,p,policy)[1])


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--mix",action="store_true")
    ap.add_argument("--verbose",action="store_true")
    ap.add_argument("--check",action="store_true",help="round-trip both cursors and signed products")
    ap.add_argument("--drop",action="store_true",help="use emit_drop.plan, without fixed-prefix bounds")
    args = ap.parse_args()
    if args.check:
        small()
    refs = {r["case"]:r for r in records(SAVED/"plans.csv") if r["method"]=="half"}
    data = []
    solver = solve
    if args.drop:
        from emit_drop import plan
        solver = plan
    for c in cases():
        p = solver(c)
        vals,lo = evaluate(c,p,refs[c.name],[(1,0),(1,1),(0,1)] if args.mix else [],args.drop)
        if args.check:
            for mode in ("A","C"):
                check_wire(c,p,mode,vals[mode][1])
            check_wire(c,p,(1,1,"CD"),vals["CD"][1])
            if args.mix:
                check_wire(c,p,(1,1),vals["mix1.1"][1])
        data.append((c.name,c.band,c.d,vals,lo))
        if args.verbose:
            print(c.name,p.n,len(p.stages),*(q-vals["half"][0] for q in lo),vals)
    report(data)


if __name__=="__main__":
    main()
