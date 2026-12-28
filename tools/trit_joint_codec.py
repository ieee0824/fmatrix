"""Column intervals and signed two-layer row changes. Development panels only."""
from argparse import ArgumentParser
from collections import Counter
from dataclasses import dataclass
from functools import cache
from heapq import heapify, heappop, heappush
from itertools import product
from struct import iter_unpack, pack, unpack_from

from trit_codec import MAX_WIDTH, digits, intervals, mask_pair, neighbors, packed_columns
from trit_joint_review import path
from trit_pilot import cases, make, require


@dataclass
class Layers:
    steps: tuple               # ((original destinations, ...), sign of previous)
    rows: tuple                # dense ternary layers, including all nonzero second layers
    owner: tuple               # layer -> representative number


@dataclass
class Program:
    steps: tuple
    ids: list                  # signed one-based logical selectors per representative
    commands: list             # physical (x,y,subtract,z), zero-based
    slots: int                 # peak, including all starting columns
    roots: int
    widths: tuple
    retries: int = 0
    butterflies: int = 0
    doubles: int = 0


def layers(c, steps):
    out, owner = [], []
    previous = (0,)*c.k
    for i, (dst, mode) in enumerate(steps):
        row = c.rows[dst[0]]
        delta = tuple(y-mode*x for x,y in zip(previous,row,strict=True))
        require(sum(map(abs, delta)) <= 128, "use the fixed L1 route")
        out.append(tuple((x > 0) - (x < 0) for x in delta))
        owner.append(i)
        if 2 in delta or -2 in delta:
            out.append(tuple((x == 2) - (x == -2) for x in delta))
            owner.append(i)
        previous = row
    return Layers(tuple(steps), tuple(out), tuple(owner))


def single(panel):
    k = len(panel.rows[0])
    ids = [[] for _ in panel.steps]
    for i, row in zip(panel.owner,panel.rows,strict=True):
        ids[i].extend((j+1)*x for j,x in enumerate(row) if x)
    return Program(panel.steps, ids, [], k, k, (1,)*k)


@cache
def span(key):
    trits = digits(key)
    return abs(trits[-1]), abs(trits[0])


def analyze(bits, order, count, width=MAX_WIDTH):
    """Return (number of roots, terms, commands, split) for each interval.

    Restricting all observed classes to a child and removing zero gives
    exactly its observed classes. A root crossing the cut needs one command.
    """
    stats = {}
    for i in reversed(range(len(order))):
        for j, (values, mid) in enumerate(intervals(bits, order, i, count, width), i+1):
            hist = Counter(values)
            keys = {abs(x-mid) for x in hist if x != mid}
            if len(keys) > 512:
                break
            turns = [0]*(j-i+1)
            for key in keys:
                first, last = span(key)
                turns[j-i-first+1] += 1
                turns[j-i-last+1] -= 1
            cross = 0
            best = None
            for cut in range(i+1,j):
                cross += turns[cut-i]
                candidate = (cross+stats[i,cut][2]+stats[cut,j][2], cut)
                if best is None or candidate < best:
                    best = candidate
            commands, cut = best or (0, None)
            stats[i,j] = (len(keys), count-hist[mid], commands, cut)
    return stats


def partition(stats, k, width=MAX_WIDTH):
    """Pareto frontier for 16*terms+45*commands, counting output roots only."""
    dp = [None]*k + [{0:(0,0,k,0)}]
    for i in reversed(range(k)):
        best = {}
        for j in range(i+1,min(k,i+width)+1):
            if (i,j) not in stats:
                break
            r,t,d,_ = stats[i,j]
            for suffix, (price,size,_,_) in dp[j].items():
                if r+suffix > 512:
                    break
                cand = (price+16*t+45*d, size+2*t+4*d, j, suffix)
                if r+suffix not in best or cand < best[r+suffix]:
                    best[r+suffix] = cand
        keep = {}
        minimum = None
        for roots, item in sorted(best.items()):
            if minimum is None or item[:2] < minimum:
                keep[roots] = item
                minimum = item[:2]
        dp[i] = keep
    return dp


def split_key(key, shift):
    b = 3**shift
    left = (key+b//2)//b
    return left, key-left*b


def allocate(blocks, roots, k, compact=0):
    """Process independently generated trees. Recycle only after last use."""
    counts = Counter(roots)
    for block in blocks:
        for x,y,_,_ in block:
            counts[x] += 1
            counts[y] += 1

    def priority(block):
        # A child may be used by many parents. Count only the final release.
        left = {v:counts[v] for x,y,_,_ in block for v in (x,y)}
        net = peak = 0
        for x,y,_,_ in block:
            net += 1
            for v in (x,y):
                left[v] -= 1
                net -= left[v] == 0
            peak = max(peak, net)
        return (0,peak) if net <= 0 else (1,net-peak)

    free = [x for x in range(k) if not counts[x]]
    heapify(free)
    where = {x:x for x in range(k)}
    high = k
    physical = []
    for block in sorted(blocks,key=priority):
        at = 0
        while at < len(block):
            x,y,sub,z = block[at]
            at += 1
            a,b = where[x],where[y]
            require(a != b and counts[x] > 0 and counts[y] > 0, "dead child")
            if (compact and high == compact and not free and not sub and
                counts[x] == counts[y] == 2 and at < len(block) and
                block[at][:3] == (x,y,1)):
                # Keep the two slots: B=A+B, A=2*A, A=A-B.
                # Both old values die at the paired sum/difference.
                physical.extend(((a,b,0,b), (a,a,0,a), (a,b,1,a)))
                where[z],where[block[at][3]] = b,a
                del where[x], where[y]
                counts[x] = counts[y] = 0
                at += 1
                continue
            for v in (x,y):
                counts[v] -= 1
                if not counts[v]:
                    heappush(free, where.pop(v))
            if not free:
                heappush(free, high)
                high += 1
            where[z] = heappop(free)
            physical.append((a,b,sub,where[z]))
    require(len({where[i] for i in roots}) == len(roots), "root alias")
    return where, physical, high


def compile_plan(panel, bits, order, stats, dp, r, compact=0):
    """Emit only the chosen trees. Their roots form disjoint column intervals."""
    k = len(order)
    next_id = k
    roots = set()
    ids = [[] for _ in panel.steps]
    blocks, widths = [], []
    expected, expected_bytes = dp[0][r][:2]

    def tree(i,j,keys,ops):
        nonlocal next_id
        if j == i+1:
            return {1:order[i]} if keys else {}
        mid = stats[i,j][3]
        pairs = {v:split_key(v,j-mid) for v in sorted(keys)}
        left = tree(i,mid,{x for x,_ in pairs.values() if x},ops)
        right = tree(mid,j,{abs(y) for _,y in pairs.values() if y},ops)
        result = {}
        sequence = pairs.items()
        if compact:
            sequence = sorted(sequence, key=lambda z: (z[1][0],abs(z[1][1]),z[1][1] < 0))
        for v,(x,y) in sequence:
            if not x:
                result[v] = right[y]
            elif not y:
                result[v] = left[x]
            else:
                result[v] = next_id
                ops.append((left[x],right[abs(y)],int(y < 0),next_id))
                next_id += 1
        return result

    i, remaining = 0, r
    while i < k:
        _,_,j,remaining = dp[i][remaining]
        widths.append(j-i)
        values, mid = list(intervals(bits,order,i,len(panel.rows),j-i))[-1]
        keys = {abs(q-mid) for q in values if q != mid}
        ops = []
        lut = tree(i,j,keys,ops)
        require(len(ops) == stats[i,j][2], "binary tree recurrence")
        roots.update(lut.values())
        blocks.append(ops)
        for owner,q in zip(panel.owner,values,strict=True):
            if q != mid:
                label = lut[abs(q-mid)] + 1
                ids[owner].append(label if q > mid else -label)
        i = j
    require(len(roots) == r and not remaining, "root count")
    where, commands, peak = allocate(blocks, roots, k, compact)
    t = sum(map(len, ids))
    d = sum(map(len,blocks))
    require(16*t+45*d == expected and 2*t+4*d == expected_bytes,
            "partition price")
    for row in ids:
        for j,v in enumerate(row):
            row[j] = (where[abs(v)-1] + 1)*(1 if v > 0 else -1)
    return Program(panel.steps, ids, commands, peak, r, tuple(widths),
                   butterflies=len(commands)-d)


def optimize(panel):
    columns = tuple(zip(*panel.rows, strict=True))
    bits = packed_columns(columns)
    order = neighbors(columns)
    stats = analyze(bits, order, len(panel.rows))
    dp = partition(stats, len(order))
    for limit in (256,512):
        retries = 0
        for r in reversed(dp[0]):
            if r > limit:
                continue
            chosen = compile_plan(panel, bits, order, stats, dp, r)
            if chosen.slots <= limit:
                break
            chosen = compile_plan(panel, bits, order, stats, dp, r, limit)
            if chosen.slots <= limit:
                break
            retries += 1
            if retries == 8:
                chosen = single(panel)
                break
        else:
            chosen = single(panel)
        chosen.retries = retries
        yield chosen


def doubled(p, limit):
    """Materialize a literal twice only if its two identical reads can be merged."""
    from trit_joint_pipe import update_cost

    uses, hits = Counter(),Counter()
    for row in p.ids:
        seen = set()
        for v in row:
            uses[abs(v)-1] += 1
            if v in seen:
                hits[abs(v)-1] += 1
            seen.add(v)
        require(len(seen) == len(set(map(abs,row))), "opposite signs in one block")
    free = [i for i in reversed(range(limit)) if not uses[i]]
    trials = []
    for x,f in sorted(hits.items(),key=lambda item: (-item[1],item[0])):
        if f < 3:
            break
        if uses[x] == 2*f:
            trials.append((x,x,f))
        elif free:
            trials.append((x,free.pop(),f))
    best, length, gain = 0,0,0
    d = len(p.commands)
    for i,(_,_,f) in enumerate(trials,1):
        gain += 4*f
        save = gain+update_cost(d)-update_cost(d+i)
        if save > best:
            best, length = save, i
    if not length:
        return p
    target = {x:z for x,z,_ in trials[:length]}
    commands = p.commands + [(x,x,0,z) for x,z in target.items()]
    updated = []
    for row in p.ids:
        first = {}
        ids = []
        for v in row:
            x = abs(v)-1
            if x in target and v in first:
                ids[first.pop(v)] = (target[x]+1)*(1 if v > 0 else -1)
            else:
                first[v] = len(ids)
                ids.append(v)
        updated.append(ids)
    roots = len({abs(v) for row in updated for v in row})
    return Program(p.steps,updated,commands,max(p.slots,max(target.values())+1),
                   roots,p.widths,p.retries,p.butterflies,length)


def wire(p, route, dual):
    """Commands, positions, selectors and counts, including all final copies."""
    data, ids, jumps = bytearray(), [], bytearray()
    for x,y,sub,z in p.commands:
        if dual:
            x,y,sub,z = 2*x,2*y+sub,0,2*z
        data.extend(pack("<I", x | (y << 9) | (sub << 19) | (z << 23)))
    if route:
        data.extend(pack("<H",len(p.steps)))
    for i, ((dest,mode), row) in enumerate(zip(p.steps,p.ids,strict=True)):
        if route:
            init = {0:0x8000, -1:0x4000, 1:0}[mode]
            for j,at in enumerate(dest):
                data.extend(pack("<H", at | ((j+1<len(dest)) << 13) | (0 if j else init)))
        else:
            require(dest == (i,) and mode == 0, "plain order")
        require(len(row) <= 128, "split bound")
        if dual:
            jumps.append(128-len(row))
            ids.extend(8*(2*(abs(v)-1)+(v < 0)) for v in row)
        else:
            pos = [8*(v-1) for v in row if v > 0]
            neg = [8*(-v-1) for v in row if v < 0]
            jumps.extend((128-len(pos),128-len(neg)))
            ids.extend(pos)
            ids.extend(neg)
    if route:
        ids.reverse()
    data.extend(pack(f"<{len(ids)}H", *ids))
    data.extend(jumps[::-1])
    return bytes(data)


def inverse(value):
    p,n,scale,a,b,c,d = value
    return n,p,scale,-a,-b,-c,-d


def right(b, words, slots, dual):
    """Construct from original B. Each value carries two independent sign masks."""
    table = [None]*(slots*(1+dual))
    for i,(x,y,z,w) in enumerate(b):
        item = (1 << i, 0, 1, x,z,y,w)
        table[i*(1+dual)] = item
        if dual:
            table[2*i+1] = inverse(item)
    for word, in iter_unpack("<I",words):
        x,y,sub,z = word & 511, (word >> 9) & 511, (word >> 19) & 1, word >> 23
        require(not word & 0x740000 and max(x,y,z) < len(table), "recipe fields")
        require(not dual or not (x & 1 or z & 1 or sub), "dual operand")
        require(table[x] is not None and table[y] is not None, "unavailable source")
        p,n,u,a0,a2,a1,a3 = table[x]
        s,t,v,b0,b2,b1,b3 = inverse(table[y]) if sub else table[y]
        require(v == 1, "unplanned doubled operand")
        if x == y:
            require(not sub and u == 1, "doubling")
            plus,minus,scale = p,n,2
        elif u == 2:
            # Independent dense arithmetic for the exceptional in-place
            # identity 2X-(X+Y). Final coefficients must be ternary again.
            coeff = [2*(((p>>j)&1)-((n>>j)&1))+((s>>j)&1)-((t>>j)&1)
                     for j in range(len(b))]
            require(all(abs(a) <= 1 for a in coeff), "paired difference")
            plus,minus = mask_pair(coeff)
            scale = 1
        else:
            require(not (p|n) & (s|t), "overlapping subintervals")
            plus,minus,scale = p|s,n|t,1
        item = plus,minus,scale,a0+b0,a2+b2,a1+b1,a3+b3
        require(max(map(abs, item[3:])) <= 256*MAX_WIDTH, "right range")
        table[z] = item
        if dual:
            table[z+1] = inverse(item)
    return table


def replay(c, data, count, slots, route, dual):
    """The saved bytes alone specify the physical operations and output order."""
    at = 4*count
    table = right(c.b, data[:at], slots, dual)
    if route:
        groups, = unpack_from("<H",data,at)
        at += 2
    else:
        groups = c.m
    hi = len(data)-(2-dual)*groups
    low = at+2*c.m if route else at
    require(1 <= groups <= c.m and low <= hi and not hi & 1, "selector range")
    seen = bytearray(c.m)
    info = []
    p = n = a = b = d = e = 0
    end = len(data)
    for i in range(groups):
        mode = 0
        if route:
            prefix = unpack_from("<H",data,at)[0] >> 14
            require(prefix < 3 and (i or prefix == 2), "initial sign")
            mode = (1,-1,0)[prefix]
        if not mode:
            p = n = a = b = d = e = 0
        elif mode == -1:
            p,n,a,b,d,e = n,p,-a,-b,-d,-e
        pos = neg = 0
        for subtract in range(2-dual):
            end -= 1
            t = 128-data[end]
            require(0 <= t <= 128 and low+2*t <= hi, "selector count")
            for _ in range(t):
                if route:
                    hi -= 2
                    offset, = unpack_from("<H",data,hi)
                else:
                    offset, = unpack_from("<H",data,low)
                    low += 2
                j = offset >> 3
                require(offset == 8*j and j < len(table) and table[j] is not None,
                        "missing table entry")
                s,r,scale,x,z,y,w = inverse(table[j]) if subtract else table[j]
                neg += bool(j & 1) if dual else subtract
                pos += int(not (j & 1)) if dual else 1-subtract
                # Adding to a like-signed digit would leave {-1,0,1}.
                require(not ((s & p) | (r & n)), "intermediate coefficient")
                if scale == 2:
                    require(s & n == s and r & p == r, "non-monotone double")
                    p,n = (p & ~r) | s, (n & ~s) | r
                else:
                    p,n = (p & ~r) | (s & ~n), (n & ~s) | (r & ~p)
                a,b,d,e = a+x,b+y,d+z,e+w
                require(-16384 <= min(a,b,d,e) and max(a,b,d,e) <= 16384, "lane bound")
        copies = 0
        while True:
            if route:
                word, = unpack_from("<H",data,at)
                at += 2
                require(not copies or word < 0x4000, "copy flag")
                j = word & 0x1fff
            else:
                word,j = 0,i
            require(j < c.m and not seen[j] and (p,n) == mask_pair(c.rows[j]) and
                    (a,b,d,e) == c.expected[j], "wrong coefficient, output, or position")
            seen[j] = 1
            copies += 1
            if not word & 0x2000:
                break
        require(pos+neg <= 128, "total row width")
        info.append((pos,neg,mode,copies))
    require(all(seen) and low == hi and (not route or at == hi)
            and end == len(data)-(2-dual)*groups, "final cursor")
    return info


def inspect(c, p, route, dual=False):
    from trit_joint_pipe import price

    data = wire(p, route, dual)
    info = replay(c, data, len(p.commands), p.slots, route, dual)
    for (positive,negative,mode,copies), (dest,sign), row in zip(info,p.steps,p.ids,strict=True):
        require(positive == sum(v > 0 for v in row) and positive+negative == len(row)
                and mode == sign and copies == len(dest), "decoded controls")
    result = price(info,len(p.commands),source="route" if route else "plain",
                   slots=p.slots,dual=dual)
    require(len(data) == result["left"], "retained left")
    result.update(g=len(info), t=result["terms"], roots=p.roots, retries=p.retries,
                  butterflies=p.butterflies, doubles=p.doubles,
                  slots=p.slots, peak_slack=p.slots-p.roots,
                  updates=sum(z == x or z == y for x,y,_,z in p.commands),
                  headers=(2-dual)*len(info)+(2+2*c.m if route else 0))
    return result


def compare(c):
    require(c.k == 128 and 1 <= c.m <= 4096, "panel dimensions")
    steps = path(c)
    natural = layers(c,tuple(((i,),0) for i in range(c.m)))
    shared = layers(c,tuple((dst,0) for dst,_ in steps))
    joint = layers(c,steps)
    row = single(joint)
    reports = dict(direct=inspect(c,single(natural),False),
                   share=inspect(c,single(shared),True),
                   row=inspect(c,row,True), rowdual=inspect(c,row,True,True))
    for name,panel,route in (("lut",natural,False), ("joint",joint,True)):
        small,large = optimize(panel)
        reports[name+"2"] = inspect(c,small,route)
        reports[name+"4"] = inspect(c,large,route)
        reports[name+"4dual"] = inspect(c,small,route,True)
        if route:
            for suffix,plan,cap,dual in (("2",small,256,False), ("4",large,512,False),
                                         ("4dual",small,256,True)):
                new = doubled(plan,cap)
                reports["double"+suffix] = (reports[name+suffix].copy() if new is plan
                                             else inspect(c,new,True,dual))
    return reports


def brute(layers, width):
    """All signed tuple restrictions and binary trees, only for tiny examples."""
    keys = set()
    for row in layers:
        if any(row):
            keys.add(max(row,tuple(-v for v in row)))
    if width == 1:
        return len(keys), 0
    costs = []
    for j in range(1,width):
        _,left = brute([r[:j] for r in layers], j)
        _,right = brute([r[j:] for r in layers], width-j)
        cost = left+right+sum(any(v[:j]) and any(v[j:]) for v in keys)
        costs.append(cost)
    return len(keys),min(costs)


def check_full_sign(widths, operations):
    """All normalized signs per block, with an imposed partition and no spare."""
    limit = sum(1 << (w-1) for w in widths)
    rows = [tuple(1 if j == 0 or i & (1 << (j-1)) else -1
                  for w in widths for j in range(w))
            for i in range(1 << (max(widths)-1))]
    c = make("full-sign","tiny",rows,801)
    panel = layers(c,tuple(((i,),0) for i in range(c.m)))
    bits = packed_columns(tuple(zip(*rows)))
    order = tuple(range(128))
    stats = analyze(bits,order,len(rows))
    dp = [{} for _ in range(128)]
    r = t = d = 0
    j = 128
    for w in reversed(widths):
        i = j-w
        dr,dt,dd,_ = stats[i,j]
        suffix = r
        r,t,d = r+dr,t+dt,d+dd
        dp[i][r] = (16*t+45*d,2*t+4*d,j,suffix)
        j = i
    require(r == limit and d+1 == operations, "full sign stock")
    ordinary = compile_plan(panel,bits,order,stats,dp,r)
    compact = compile_plan(panel,bits,order,stats,dp,r,limit)
    require((ordinary.slots,compact.slots,compact.butterflies,len(compact.commands)) ==
            (limit+1,limit,1,operations), "full sign peak")
    inspect(c,compact,False)
    if limit <= 256:
        inspect(c,compact,False,True)


def selftest():
    # All signed previous-row transitions in three coordinates. Force both
    # modes even if an optimizer would normally start again from zero.
    patterns = [v+(0,)*125 for v in product((-1,0,1),repeat=3)]
    samples,steps = [],[]
    for x,y in product(patterns,repeat=2):
        for mode in (1,-1):
            i = len(samples)
            samples.extend((x,y))
            steps.extend((((i,),0), ((i+1,),mode)))
    c = make("three","tiny",samples,812)
    panel = layers(c,steps)
    for plan in optimize(panel):
        for dual in (False,True):
            inspect(c,plan,True,dual)
            inspect(c,doubled(plan,256),True,dual)
    for v in (tuple(r[:5] for r in panel.rows[:23]), tuple(product((-1,0,1), repeat=5))):
        stats = analyze(packed_columns(tuple(zip(*v))),tuple(range(5)),len(v))
        for i in range(5):
            for j in range(i+1,6):
                roots,commands = brute([r[i:j] for r in v], j-i)
                require((roots,commands) == stats[i,j][::2], "local exhaustive tree")
    # With no free slot, two distinct last results need an extra
    # operation. Verify both physical variants of this overwrite.
    block = [[(0,1,0,128),(0,1,1,129)]]
    roots = set(range(2,130))
    _,cmds,peak = allocate(block,roots,128)
    require((peak,len(cmds)) == (129,2), "ordinary last pair")
    mapping,cmds,peak = allocate(block,roots,128,128)
    require((peak,len(cmds)) == (128,3), "in-place last pair")
    s = make("last","tiny",[(1,1)+(0,)*126,(1,-1)+(0,)*126],133)
    p = Program((((0,),0),((1,),0)), [[mapping[128]+1],[mapping[129]+1]],
                cmds,peak,len(roots),(2,))
    for dual in (False,True):
        inspect(s,p,False,dual)
    # Alternate -1 and +1 in both columns after a direct pair lookup.
    seq = [(1,1)+(0,)*126,(-1,-1)+(0,)*126]*6
    c = make("twice","tiny",seq,57)
    p = Program(tuple(((i,),int(i>0)) for i in range(len(seq))),
                [[129]] + [[1,1,2,2] if i%2==0 else [-1,-1,-2,-2] for i in range(1,len(seq))],
                [(0,1,0,128)],129,3,(2,))
    # Direct row uses the pair, so both children can double in place.
    d = doubled(p,129)
    require(d.doubles == 2 and d.slots == 129, "final doubles")
    inspect(c,d,True)
    inspect(c,d,True,True)
    # Now the direct row also needs the original singletons. Place
    # doubled values in other dead slots, leaving both originals intact.
    p.ids[0] = [1,2]
    d = doubled(p,129)
    require(d.doubles == 2 and d.slots == 129, "unused final slots")
    inspect(c,d,True)
    inspect(c,d,True,True)
    # In a full sign table the live operands are the incident vertices
    # of the remaining bipartite graph. Test every nonempty 3 by 3 graph.
    for mask in range(1,1 << 9):
        edges = [divmod(i,3) for i in range(9) if mask >> i & 1]
        left,right = (Counter(e[j] for e in edges) for j in (0,1))
        free = 2*len(edges)-len(left)-len(right)
        require(all(free >= (left[x]>1)+(right[y]>1) for x,y in edges), "live pairs")
    check_full_sign((4,)*32,385)
    check_full_sign((6,5,5)*8,737)
    # The partition objective omits the first-command setup. Three
    # occurrences suffice in the surrogate, but lose eleven positions.
    c = make("setup","tiny",[(1,1)+(0,)*126]*3,926)
    trial = compare(c)
    require(trial["lut2"]["total"]-trial["direct"]["total"] == 11, "fixed setup")


def totals(detail):
    roster = []
    for c in cases():
        reports = compare(c)
        if detail and not roster:
            print("case",*reports)
        roster.append((c.name,c.band,reports))
        if detail:
            print(c.name, *(r["total"] for r in reports.values()), flush=True)
    require(len(roster) == 26, "development cases")
    methods = list(roster[0][2])
    sums = ("right","scan","total","terms","commands","left","updates","doubles",
            "butterflies","retries")
    print("method",*sums,"table_max")
    for key in methods:
        values = [r[key] for _,_,r in roster]
        print(key, *(sum(row[k] for row in values) for k in sums),
              max(row["table"] for row in values))
    print("band",*methods)
    for band in dict.fromkeys(b for _,b,_ in roster):
        print(band,*(sum(r[key]["total"] for _,b,r in roster if b == band) for key in methods))
    for budget in (2048,4096):
        winners = []
        for _,_,r in roster:
            allowed = [k for k in methods if r[k]["table"] <= budget]
            chosen = min(allowed,key=lambda k: (r[k]["total"],r[k]["left"],k))
            winners.append((chosen,r[chosen]))
        print("select",budget,dict(Counter(k for k,_ in winners)),
              {k:sum(row[k] for _,row in winners) for k in sums})


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--selftest", action="store_true", help="small generated cases only")
    cli.add_argument("--detail", action="store_true", help="one price row per panel")
    args = cli.parse_args()
    selftest()
    print("tiny signed transitions, trees, overwrite and doubles OK")
    if not args.selftest:
        totals(args.detail)
