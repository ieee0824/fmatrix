"""Compare position streams on exactly the same emitted rows, slots and stops.

Only the Python encoder/decoder runs. Instruction counts describe proposed
A32 paths from the shared phase_values accounting, not a timed kernel.
"""

from argparse import ArgumentParser
from collections import Counter, defaultdict
from itertools import groupby
from math import comb, prod
from struct import iter_unpack

from emit_fixed import cases, require, solve
from reclaim_table_words import table_cost


MODES = ("reference", "wide", "tile", "gap", "pair", "small")


def count_partitions(counts):
    """m! / product(n!), evaluated exactly with small binomial factors."""
    choices, total = 1, 0
    for n in counts:
        choices *= comb(total+n, n)
        total += n
    return choices


def multibits(counts):
    """Ceiling of log2(m! / product(n!)), including the single-choice case."""
    return (count_partitions(counts)-1).bit_length()


def groups(rows, limit):
    """Maximum 256 records. A positive limit bounds adjacent row distance."""
    start = 0
    for i in range(1, len(rows)):
        if i-start == 256 or limit and rows[i][0]-rows[i-1][0] > limit:
            yield rows[start:i]
            start = i
    if rows:
        yield rows[start:]


def reach(t):
    return 65536 if t == 1 else 4096 if t == 2 else 256


def row_charge(t, mode):
    if t >= 4:
        return 10+4*t+(t+3)//4
    if mode == "reference":
        return (5, 15, 20, 24)[t]
    if mode == "wide":
        return (5, 14, 19, 23)[t]
    return (5, 14, 18, 23)[t]


def group_charge(t):
    return 15 if not t else 12 if t <= 3 else 13


def by_width(rows):
    widths = defaultdict(list)
    for i, ids in rows:
        widths[len(ids)].append((i, ids))
    return widths


def blocks(rows, mode):
    """Yield (scanner, list of (width, ascending rows)) in program order.

    Commands before the logical stage belong only to its first scanner.
    Gap and absolute scans can share a stage because output rows are disjoint.
    """
    if mode == "tile":
        out = []
        for _, rr in groupby(rows, key=lambda e:e[0]//256):
            out.extend(sorted(by_width(rr).items()))
        yield mode, out
        return
    widths = by_width(rows)
    streams = defaultdict(list)
    for t, rr in sorted(widths.items()):
        regular = list(groups(rr, 0))
        if mode in ("reference", "wide"):
            streams[mode].extend((t, g) for g in regular)
        elif mode == "gap":
            streams[mode].extend((t, g) for g in groups(rr, reach(t)))
        elif mode == "pair" or (mode=="small" and t==2):
            # R14 is free in the short branch. Keep R0, the original
            # group boundaries and the exact destination order intact.
            for g in regular:
                relative = t==2 and all(g[k][0]-g[k-1][0]<=4096 for k in range(1,len(g)))
                key = 129+g[0][0]//4096 if relative else t
                streams["pair"].append((key,g))
        elif mode == "small":
            # Local byte comparison, without amortizing extra scanner
            # headers. An even-alignment byte is charged when serialized.
            relative = list(groups(rr, reach(t)))
            saving = (2 if t == 3 else int(t == 0 or t >= 4))*len(rr)
            if 3*len(relative) < 2*len(regular)+saving:
                streams["gap"].extend((t, g) for g in relative)
            else:
                streams["pair"].extend((t, g) for g in regular)
        else:
            raise ValueError(mode)
    for scanner, out in sorted(streams.items(), reverse=True):
        limit = 127 if mode == "small" else 255
        for j in range(0, len(out), limit):
            yield scanner, out[j:j+limit]


def put_row(low, high, ids, pos, scanner):
    """high is built in descending *read* order, then reversed once."""
    t = len(ids)
    if scanner == "reference" and t <= 2:
        if t:
            high.extend(ids)
            if t == 1:
                high.append(0)
    elif 1 <= t <= 2:
        if scanner == "tile":
            word = (pos<<24) | (ids[-1]<<9) | (ids[0] if t == 2 else 0)
        else:
            shift = 20 if scanner in ("gap", "pair") and t == 2 else 16
            word = (pos<<shift) | int.from_bytes(ids, "little")
        low.extend(word.to_bytes(4, "little"))
        return
    elif t:
        if t == 3 and scanner in ("gap", "tile"):
            low.append(pos)
            low.extend(ids)
            return
        low.extend(bytes((-t)&3))
        low.extend(ids)
    if scanner in ("wide", "reference"):
        high.extend(pos.to_bytes(2, "big"))
    else:
        high.append(pos)


def encode(c, p, mode):
    """One immutable buffer. Program fragments and all low reads are aligned."""
    require(1 <= c.m <= 32640 and len(p.program)==p.n, "shape")
    low = bytearray(c.d.to_bytes(2, "little")+c.origin.to_bytes(16, "little"))
    for x,y in c.base:
        low.extend((x-1,y-1))
    low.extend(bytes((-len(low))&3))
    high = bytearray(2)
    stats = Counter(prefix=len(low), rows=c.m, stages=len(p.stages))
    prev = 0
    for stage in p.stages:
        require(stage.rows and 0 <= stage.stop-prev <= 254, "stage size")
        for scanner, gs in blocks(stage.rows, mode):
            n = stage.stop-prev
            for x,y,z in p.program[prev:stage.stop]:
                low.extend((x,y,z))
            pad = (-len(low))&3
            low.extend(bytes(pad))
            stats.update(commands=n, pad=pad, table=table_cost(n), blocks=1, calls=int(n>0),
                         scan=13+3*(mode=="small"))
            prev = stage.stop
            count = len(gs)
            if mode == "tile":
                count = len({rr[0][0]//256 for _,rr in gs})
                stats.update(tiles=count, scan=1+8*count)
            require(0 < count <= (127 if mode=="small" else 255), "block header")
            high.extend((n,count + 128*(mode=="small" and scanner=="gap")))
            if mode == "tile":
                tables = [(page, list(rr)) for page,rr in groupby(gs, key=lambda g:g[1][0][0]//256)]
            else:
                tables = [(0,gs)]
            for page, bucket in tables:
                if mode == "tile":
                    high.extend((page,len(bucket)))
                for key, rr in bucket:
                    pair = scanner == "pair" and key >= 129
                    kind = "wide" if scanner=="pair" and not pair else scanner
                    t = 2 if pair else key
                    high.extend((key if pair else 128-t, len(rr)-1))
                    base = 0
                    if kind == "gap":
                        base = rr[0][0]&~255
                        high.append(base//256)
                    elif pair:
                        base = (key-129)*4096
                    elif kind == "tile":
                        base = page*256
                    charge = group_charge(t)+3*(kind=="gap")
                    stats.update(scan=charge+len(rr)*row_charge(t,kind),
                                 groups=1, pair_groups=int(pair), pair_rows=len(rr)*pair,
                                 fallback_rows=len(rr)*(kind=="wide" and t==2), gap_groups=int(kind=="gap"))
                    for i, ids in rr:
                        require(len(ids)==t and 0 <= i < c.m, "width")
                        put_row(low,high,ids,i-base,kind)
                        if kind in ("gap", "pair"):
                            base = i+1
            if mode == "small" and scanner == "gap":
                stats["scan"] += 1  # BIC #1 on the high cursor
                if len(high)&1:
                    high.append(0)
                    stats["pad"] += 1
    require(prev == p.n and stats["commands"]==p.n and stats["blocks"]<=c.m, "all commands")
    high[0:2] = stats["blocks"].to_bytes(2, "big")
    if len(high)&1:
        high.append(0)   # physical low end of upper stream, never read
        stats["pad"] += 1
    work = stats["scan"]+stats["table"]
    stats.update(size=len(low)+len(high), high=len(high), work=work,
                 dispatched=work+7+13*stats["calls"])
    return bytes(low+high[::-1]), stats


def expected(c, p):
    """One independent list of logical row memberships and four-lane answers."""
    known = [None]*c.m
    for stage in p.stages:
        for i, ids in stage.rows:
            require(0 <= i < c.m and known[i] is None, "duplicate planned destination")
            known[i] = (stage.stop, ids)
    require(all(x is not None for x in known), "missing planned destination")
    # A balanced base-2^20 number. Individual sums cannot exceed 16384
    # in absolute value, so agreement implies equality in all four lanes.
    def number(xs):
        return sum(v << (20*j) for j,v in enumerate(xs))
    right = [number(row) for row in iter_unpack("<4b", c.right)]
    answer = [number(row) for row in iter_unpack("<4i", c.answer)]
    masks = [sum(1<<x for x in row) for row in c.old]
    return known, right, answer, masks


def verify(c, p, mode, data, oracle):
    """Decode the actual byte streams, not the encoder's group definitions."""
    known, right, answer, old = oracle
    d = int.from_bytes(data[:2], "little")
    flip = int.from_bytes(data[2:18], "little")
    require(d==c.d and c.origin==flip and 0<=d<=127, "base header")
    bias = sum(v for j,v in enumerate(right) if flip>>j&1)
    table = [bias]+[-v if flip>>j&1 else v for j,v in enumerate(right)]
    for j in range(d):
        x,y = data[18+2*j:20+2*j]
        require((x+1,y+1)==c.base[j], "old sum")
        table.append(table[x+1]+table[y+1])
    table.extend([0]*(256-len(table)))
    support = [0]+[1<<i for i in range(1,256)]
    lo = (18+2*d+3)&~3
    hi = len(data)
    require(hi%2==0 and lo <= hi-2 and not any(data[18+2*d:lo]), "prefix alignment")

    def pop():
        nonlocal hi
        hi -= 1
        require(hi >= lo, "exhausted high end")
        return data[hi]

    def half():
        nonlocal hi
        hi -= 2
        require(hi>=lo and hi%2==0, "halfword boundary")
        return data[hi] | data[hi+1]<<8

    count = half()
    require(1<=count<=c.m, "substage count")
    seen = bytearray(c.m)
    order = []
    stop = 0
    for _ in range(count):
        n, ng = pop(), pop()
        scanner = mode
        if mode == "small":
            scanner = "gap" if ng&128 else "pair"
            ng &= 127
        require(ng and n<=254 and stop+n<=p.n and lo%4==0 and lo+3*n<=hi, "substage")
        for _ in range(n):
            x,y,z = data[lo:lo+3]
            require((x,y,z)==p.program[stop] and 1<=x<y<=255 and z and
                    support[x]==1<<x and support[y]==1<<y, "overwritten child")
            table[z] = table[x]+table[y]
            support[z] = support[x]|support[y]
            lo += 3
            stop += 1
        nxt = (lo+3)&~3
        require(nxt <= hi and not any(data[lo:nxt]), "instruction padding")
        lo = nxt
        is_tile = scanner=="tile"
        for _ in range(ng if is_tile else 1):
            page, k = (pop(), pop()) if is_tile else (0,ng)
            require(page < 128 and k, "empty tile")
            for _ in range(k):
                tag = pop()
                size = pop()+1
                pair = scanner=="pair" and tag>=129
                if pair:
                    require(tag<=136, "bad pair page")
                else:
                    require(tag<=128, "invalid ordinary group")
                kind = "wide" if scanner=="pair" and not pair else scanner
                t = 2 if pair else 128-tag
                base = (tag-129)*4096 if pair else page*256
                if kind=="gap":
                    base = pop()*256
                for _ in range(size):
                    pos = None
                    ids = b""
                    if t and kind=="reference" and t<3:
                        ids = bytes(pop() for _ in range(t))
                        if t==1:
                            require(pop()==0, "short padding")
                    elif t:
                        size4 = (t+3)&~3
                        require(lo%4==0 and lo+size4<=hi, "unaligned/truncated words")
                        chunk = data[lo:lo+size4]
                        lo += size4
                        if t<3:
                            word = int.from_bytes(chunk, "little")
                            if kind=="tile":
                                require(not word&0xfe0100 and (t==2 or not word&255), "top padding")
                                pos = word>>24
                                ids = (chunk[:1] if t==2 else b"")+bytes([(word>>9)&255])
                            else:
                                ids = chunk[:t]
                                if kind in ("gap","pair") and t==2:
                                    require(not word&0xf0000, "twelve-bit padding")
                                    pos = word>>20
                                else:
                                    require(t!=1 or not chunk[1], "short ID padding")
                                    pos = word>>16
                        else:
                            ids = chunk[-t:]
                            if t==3 and kind in ("gap","tile"):
                                pos = chunk[0]
                            else:
                                require(not any(chunk[:-t]), "P4 padding")
                    if pos is None:
                        pos = half() if kind in ("wide","reference") else pop()
                    i = base+pos
                    require(0<=i<c.m and not seen[i], "invalid or duplicate store")
                    seen[i] = 1
                    order.append(i)
                    if kind in ("gap","pair"):
                        base = i+1
                    require(known[i]==(stop,ids), "stage or physical IDs changed")
                    mask = 0
                    val = table[0]
                    for x in ids:
                        require(x and not mask&support[x], "duplicate original contribution")
                        mask |= support[x]
                        val += table[x]
                    require(mask==old[i] and val==answer[i], "old terms or output differ")
        if mode=="small" and scanner=="gap" and hi&1:
            require(pop()==0, "halfword padding")
    require(stop==p.n and all(seen), "lost destination or command")
    require(hi==lo or (hi==lo+1 and data[lo]==0), "unexpected trailing data")
    return order


def lower(c, p):
    """The global cost when only widths and stage sizes are given.

    A smaller conditional cost applies if counts per output tile are
    supplied too. Neither bound allocates space for any of the counts.
    """
    bins = Counter()
    per_page = defaultdict(Counter)
    for j,s in enumerate(p.stages):
        for i, ids in s.rows:
            bins[j,len(ids)] += 1
            per_page[i//256][j,len(ids)] += 1
    require(sum(bins.values())==c.m, "row population")
    tile_choices = [count_partitions(g.values()) for g in per_page.values()]
    return Counter(bits=multibits(bins.values()),
                   tile_bits=(prod(tile_choices)-1).bit_length(),
                   separate_tile_bits=sum((v-1).bit_length() for v in tile_choices))


def scalar_price(c, p):
    """Independent cost expression shared with the phase_values control."""
    from reclaim_review import phase_charge
    size, work, prev = ((18+2*c.d+3)&~3)+2,0,0
    for s in p.stages:
        hist = Counter(len(ids) for _,ids in s.rows)
        n = s.stop-prev
        work += phase_charge(hist)+table_cost(n)
        size += 2+((3*n+3)&~3)
        size += sum(2*((v+255)//256)+v*((2,4,4)[t] if t<3 else 2+4*((t+3)//4))
                    for t,v in hist.items())
        prev = s.stop
    return work,size


def span(order):
    """Rank gap between adjacent output partners sharing an aligned 32 B line."""
    rank = [0]*len(order)
    for j, i in enumerate(order):
        rank[i] = j
    return sum(abs(rank[i]-rank[i-1]) for i in range(1,len(rank),2))


def fixtures(solver=solve, verbose=False):
    totals = defaultdict(Counter)
    floors = defaultdict(Counter)
    for c in cases():
        p = solver(c)
        ref = scalar_price(c, p)
        oracle = expected(c, p)
        bounds = lower(c, p)
        for band in (c.band,"all"):
            floors[band].update(bounds)
        samples = {}
        for mode in MODES:
            data, stat = encode(c, p, mode)
            order = verify(c, p, mode, data, oracle)
            stat.update(span=span(order), cases=1, terms=p.terms)
            samples[mode] = stat
            if mode=="reference":
                require((stat["work"],len(data))==ref, "phase_values control")
            if mode=="pair":
                wide = samples["wide"]
                require(stat["size"]==wide["size"] and stat["groups"]==wide["groups"] and
                        stat["work"]+stat["pair_rows"]==wide["work"] and order==wide_order,
                        "pair fallback")
            if mode=="wide":
                wide_order = order
            elif mode not in ("reference", "wide"):
                wide = samples["wide"]
                stat.update(faster=int(stat["work"] < wide["work"]),
                            slower=int(stat["work"] > wide["work"]),
                            smaller=int(stat["size"] < wide["size"]),
                            larger=int(stat["size"] > wide["size"]))
            for band in (c.band,"all"):
                totals[band,mode].update(stat)
        if verbose:
            print(c.name, c.m, p.n, len(p.stages), bounds["bits"],
                  *(f"{k}={v['work']}/{v['size']}" for k,v in samples.items()))
    require(totals["all","wide"]["cases"]==42, "fixture roster")
    for band in ("public","columns","pieces","held","all"):
        print(band, "position lower bounds", dict(floors[band]))
        for mode in MODES:
            print(band,mode,dict(totals[band,mode]))
    return totals


def synthetic(widths):
    from types import SimpleNamespace
    from struct import pack
    from emit_fixed import Plan, Stage
    m = len(widths)
    rows = tuple(bytes(range(1,w+1)) for w in widths)
    right = pack("<4b",1,-1,127,-128)*128
    answer = b"".join(pack("<4i",w,-w,127*w,-128*w) for w in widths)
    c = SimpleNamespace(m=m, d=0, origin=0, base=(), old=rows, right=right, answer=answer)
    p = Plan(128,0,128,sum(widths),(),(Stage(0,tuple(enumerate(rows))),))
    return c,p


def checks():
    from functools import lru_cache
    from itertools import combinations
    require(multibits([3])==0 and multibits([2,2])==3, "multinomial")
    count = 0
    for n in range(1,10):
        for seq in combinations((0,1,255,256,257,512,513,4096,4097),n):
            @lru_cache(None)
            def dp(i):
                if i==len(seq):
                    return 0
                return 1+min(dp(j) for j in range(i+1,len(seq)+1)
                             if all(seq[k]-seq[k-1]<=256 for k in range(i+1,j)))
            rows = [(i,b"") for i in seq]
            require(len(list(groups(rows,256)))==dp(0), "gap optimum")
            count += 1
    for distance in (256,4096):
        for delta in (distance-1,distance,distance+1):
            require(len(list(groups(((0,b""),(delta,b"")),distance)))==1+(delta>distance),
                    "endpoint distance")
    for n in (255,256,257,511,512,513):
        require(len(list(groups([(i,b"") for i in range(n)],256)))==(n+255)//256, "group size")
    # Every legal width. Force 255/127 group splitting with isolated
    # occurrences and include the final physical destination at 32639.
    for widths in ([0], [1,1], [2]*257, [0]+[1]*256+[0], list(range(129)),
                   [1+i%260 if i%260<128 else 0 for i in range(1560)],
                   [2]+[0]*4096+[2], [0]*28672+[2]*3968):
        c,p = synthetic(widths)
        oracle = expected(c,p)
        records = {}
        for mode in MODES:
            wire,s = encode(c,p,mode)
            verify(c,p,mode,wire,oracle)
            records[mode] = s
            if len(widths)==1560 and mode=="gap":
                require(s["blocks"]>1,"did not split a long scan")
            if len(widths)==32640 and mode=="pair":
                require(s["pair_groups"],"last page")
            if len(widths)==4098 and mode=="pair":
                require(s["fallback_rows"]==2, "overlong jump fallback")
            if len(widths)==2 and mode=="wide":
                bad = bytearray(wire)
                # First 20 B are the aligned empty dictionary. Change
                # the second word's absolute position from one to zero.
                bad[26:28] = bytes(2)
                try:
                    verify(c,p,mode,bad,oracle)
                except ValueError as exc:
                    require("duplicate" in str(exc), "duplicate detection")
                else:
                    raise ValueError("corrupted duplicate accepted")
        if len(widths)==258:
            a,b = records["wide"],records["gap"]
            require((b["work"]-a["work"], b["size"]-a["size"])==(24,4), "gap counterexample")
            print("gap counterexample",a["work"],a["size"],b["work"],b["size"])
    print("verified",count,"small gap optima, endpoints, plan splits and a duplicate store")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--fixtures",action="store_true")
    cli.add_argument("--drop",action="store_true",help="also use the four-slot release schedule")
    cli.add_argument("--verbose",action="store_true")
    args = cli.parse_args()
    if args.check or not (args.fixtures or args.drop):
        checks()
    if args.fixtures:
        fixtures(verbose=args.verbose)
    if args.drop:
        from emit_drop import plan
        fixtures(plan,args.verbose)
