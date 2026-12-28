"""A-only choice and independent audit of the development book streams.

No host or target timing.  Only --fixtures imports the dictionary planners.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from hashlib import sha256
from pathlib import Path
from struct import iter_unpack, unpack_from

ROOT = Path(__file__).resolve().parents[1] / "results" / "row-order" / "book"
CONTROLS = ("dense", "csr", "raw", "split", "half", "ref2", "ref4", "mix2", "mix4")
BOOK = ("plain2", "plain4", "pdual2", "pdual4", "lut2", "lut4", "lut4dual")
TILES = dict(zip(("tile2", "tile4", "tdual2", "tdual4"), BOOK))
NAMES = CONTROLS + BOOK + tuple(TILES)
DUAL = ("pdual2", "pdual4", "lut4dual")
SCOPES = dict(book=BOOK, control=CONTROLS, all=CONTROLS + BOOK)


def require(condition, why):
    if not condition:
        raise ValueError(why)


def tables():
    def read(name):
        with (ROOT / name).open(encoding="utf8", newline="") as f:
            return list(DictReader(f))
    return read("cases.csv"), read("plans.csv")


def updates(d, dual):
    require(0 <= d <= 4096, "command count")
    return 0 if not d else 10 + int(dual) + 11*d + 2*((d+7)//8)


def cost(panel, plan):
    """Kernel-only estimate. Does not read times, right-hand entries or answers."""
    name = plan["method"]
    key = TILES.get(name, name)
    m, nz = int(panel["m"]), int(panel["nnz"])
    z, f = int(plan["zero"]), int(panel["fours"])
    t, d, g, h = (int(plan[k]) for k in ("terms", "updates", "groups", "refs"))
    require(panel["case"] == plan["case"] and key in SCOPES["all"], "plan name")
    require(int(panel["k"]) == 128 and 0 < m <= 4096 and 0 <= z <= m
            and 0 <= t <= 128*m and 0 <= nz-4*f <= 3*m, "dimensions")
    if key in BOOK:
        dual = key in DUAL
        slots = int(plan["slots"])
        require(int(plan["dual"]) == dual and 128 <= slots <= 512//(1+dual)
                and t <= nz and h == 0 and g == m, "dictionary")
        build = (616 if dual else 315) + updates(d, dual)
        scan = 4 + 4*t + (11*m-z if dual else 15*m)
        left, work = 4*d + 2*t + (2-dual)*m, 8*slots*(1+dual)
    elif key == "dense":
        build, scan = 676, 8+444*m
        left, work = 128*m, 1024
    elif key == "csr":
        build, scan = 0, 13 + 21*m - 4*z + 35*f + 11*(nz-4*f)
        left, work = 4*(m+nz), 0
    elif key == "raw":
        build, scan = 0, 4 + 17*m + 4*nz
        left, work = 2*m+nz, 0
    elif key == "split":
        build, scan = 315, 4 + 15*m + 4*nz
        left, work = 2*m+2*nz, 1024
    elif key == "half":
        build, scan = 616, 4 + 11*m-z + 4*nz
        left, work = m+2*nz, 2048
    else:
        wide = key.endswith("4")
        build, work = (1203,4096) if wide else (616,2048)
        if key.startswith("mix"):
            require(1 <= g <= m, "representatives")
            scan, left = 7 + 14*g + 5*m + 4*t, 2 + 2*m + g + 2*t
        else:
            require(0 <= h <= m, "references")
            scan, left = 4 + 13*m + 5*h + 4*t, m + h + 2*t
    require(left == int(plan["left_B"]) and work == int(plan["work_B"]), "byte size "+name)
    return dict(method=name, build=build, scan=scan, total=build+scan, left_B=left, work_B=work)


def named_cap(method):
    key = TILES.get(method, method)
    if key in BOOK:
        return 2048 if key.endswith("2") else 4096
    return 4096 if key in ("mix4", "ref4") else 2048


def rank(record):
    return (record["total"], record["left_B"], record["work_B"], NAMES.index(record["method"]))


def grouped(plans):
    by_case = defaultdict(dict)
    for p in plans:
        case, key = p["case"], p["method"]
        require(key in NAMES and key not in by_case[case], "duplicate or unknown method")
        by_case[case][key] = p
    return by_case


def selections(panels, plans):
    """Consume the two DictReader iterables. Return 12 decisions per panel.

    cap_B=2048/4096, scope=book/control/all, limit=named/actual.
    Ties use retained bytes, actual right table, and the declared method order.
    Tile preparations are negative controls, not extra product candidates.
    """
    index = grouped(plans)
    out = []
    for p in panels:
        case = p["case"]
        rows = index.pop(case)
        costs = {key: cost(p, rows[key]) for key in SCOPES["all"]}
        for cap in (2048, 4096):
            for scope, names in SCOPES.items():
                for limit in ("named", "actual"):
                    eligible = (costs[k] for k in names if costs[k]["work_B"] <= cap
                                and (limit == "actual" or named_cap(k) <= cap))
                    out.append(dict(case=case, cap_B=cap, scope=scope, limit=limit,
                                    **min(eligible, key=rank)))
    require(not index, "extra plans")
    return out


# SHA-256 of the seven selected methods in the completed previous
# trit_joint_review.py --detail run. No measured times enter these data.
R15 = "6aa62c7f59d40996511e7a7c7a3231acdd0ec9d049c6c68310b22172ddc4954f"


def metadata(panels, plans, detail=False):
    """Check every previous estimate and the competing control formulas."""
    from trit_build_words import update_cost
    from trit_table_words import table_cost

    src = grouped(plans)
    totals, lines = defaultdict(Counter), []
    for dual in (False,True):
        for d in range(4097):
            require(updates(d,dual) == update_cost(d,dual), "batch prices")
    require([table_cost(i) for i in range(3)] == [315,616,1203], "right prices")
    for p in panels:
        case = p["case"]
        m = int(p["m"])
        specs = src[case]
        require(tuple(specs) == NAMES, "method roster")
        entries = {k:cost(p, v) for k, v in specs.items()}
        for k in NAMES:
            v, r = entries[k], specs[k]
            d, t = int(r["updates"]), int(r["terms"])
            require(v["work_B"] <= named_cap(k), "nominal cap")
            totals[k].update(right=v["build"], scan=v["scan"], total=v["total"],
                             left=v["left_B"], hints=int(r["hints_B"]), commands=d, terms=t)
            if k in BOOK:
                numbers = (v["total"],v["left_B"],v["work_B"],v["build"],v["scan"],t,d)
                lines.append(" ".join(map(str,(case[5:], k, *numbers))))
            if k in TILES:
                base = TILES[k]
                require(all(r[f] == specs[base][f] for f in r if f not in ("method","offset"))
                        and v["total"] == entries[base]["total"], "tile equivalence")
            if detail:
                print("price", case, k, d, t, v["build"], v["scan"], v["total"],
                      v["left_B"], v["work_B"], r["hints_B"])
        z = int(specs["half"]["zero"])
        require(entries["raw"]["total"]-entries["split"]["total"] == 2*m-315
                and entries["split"]["total"]-entries["half"]["total"] == 4*m+z-301,
                "raw split half")
        for x,y in (("plain2","pdual4"), ("lut2","lut4dual")):
            d = int(specs[x]["updates"])
            require(all(specs[x][f] == specs[y][f] for f in ("updates","terms","slots","hint_sha"))
                    and entries[x]["total"]-entries[y]["total"] == 4*m+z-301-int(d>0)
                    and entries[x]["left_B"]-entries[y]["left_B"] == m,"same dictionary")
    require(len(panels) == 26 and len(plans) == 520 and len(lines) == 182, "development only")
    require(sha256(("\n".join(sorted(lines))+"\n").encode()).hexdigest() == R15,
            "previous per-case prices")
    for k,s in totals.items():
        print("sum", k, *(s[f] for f in ("commands","terms","right","scan","total","left","hints")))
    out = selections(panels,plans)
    for cap in (2048,4096):
        for scope in SCOPES:
            choices = [s for s in out if s["cap_B"] == cap and s["scope"] == scope]
            require(all(x["method"] == y["method"] for x,y in zip(choices[::2], choices[1::2])),
                    "observed actual and nominal choices")
            chosen = choices[::2]
            print("pick", cap, scope, *(sum(v[f] for v in chosen)
                  for f in ("build","scan","total","left_B")),dict(Counter(v["method"] for v in chosen)))


def program(c, name, dual, slots, raw):
    """Execute physical slots on 128 exact coefficients and ordered 16-bit lanes."""
    require(len(raw)%4 == 0 and 0 <= len(raw)//4 <= 4096,"command bytes")
    width = slots * (1+dual)
    require(128 <= slots and 8*width <= named_cap(name), "logical bound")
    def store(v):
        plus = minus = 0
        for j,x in enumerate(v[:128]):
            if x == 1:
                plus |= 1 << j
            elif x == -1:
                minus |= 1 << j
            elif x:
                plus = minus = -1
                break
        return v,plus,minus

    states = []
    for j,(a,b,d,e) in enumerate(c.b):
        v = (0,)*j + (1,) + (0,)*(127-j) + (a,d,b,e)
        states.append(store(v))
        if dual:
            states.append(store(tuple(-x for x in v)))
    stats = Counter()
    trace = []
    for (word,) in iter_unpack("<I",raw):
        # Extract ARM byte offsets before reducing to logical IDs.
        x = ((word << 3) & 4088)//8
        y = ((word >> 6) & 4088)//8
        z, pad = divmod(word >> 20,8)
        neg = (word >> 19) & 1
        require(not pad and not word & 0x40000 and max(x,y) < len(states)
                and z <= len(states) and z+dual < width, "initialized operands")
        if dual:
            require(not (x%2 or z%2 or neg),"mirrored destinations")
        logical = (x//(1+dual), y//(1+dual), y%2 if dual else neg, z//(1+dual))
        trace.append(logical)
        stats["overwrite"] += z < len(states)
        stats["alias"] += logical[-1] in logical[:2]
        stats["double"] += logical[0] == logical[1]
        a,b = states[x][0],states[y][0]
        w = tuple(i-j if neg else i+j for i,j in zip(a,b,strict=True))
        # Supports the temporary 2X in the three-command paired sum/difference.
        # l1*128 also bounds the negated table entry for arbitrary signed int8 B.
        require(sum(map(abs,w[:128])) <= 255 and max(map(abs,w[128:])) <= 32640,
                "16-bit table")
        pair = [store(w)]
        if dual:
            pair.append(store(tuple(-x for x in w)))
        states[z:z+1+dual] = pair
    require(len(states) == width,"actual table high water")
    return states, tuple(trace), stats


def layout(hints, used, states, dual):
    """Recover every positive root from its final support and check its probe chain."""
    num,shift,size = unpack_from("<BBH",hints)
    perm = hints[4:132]
    widths = hints[132:132+num]
    start = 132+num+(num%2)
    require(sorted(perm) == list(range(128)) and sum(widths) == 128 and min(widths)>0
            and max(widths) <= 8 and len(hints) == start+2*size,"LUT layout")
    entries = unpack_from(f"<{size}H",hints,start)
    require({v-1 for v in entries if v} == used and sum(bool(v) for v in entries)==len(used),
            "root slots")
    base,region,idx = 0,{},0
    for i,w in enumerate(widths):
        cols = perm[idx:idx+w]
        for j in cols:
            region[j] = i,base,cols
        base += (3**w-1)//2
        idx += w
    require((not shift and size == base) or (22<=shift<=31 and size==1<<(32-shift)
            and 2*len(used)<=size), "directory shape")
    seen = set()
    for slot in used:
        coeff,p,n = states[slot*(1+dual)]
        z = p|n
        require(z>0,"nonzero root")
        block,first,cols = region[(z&-z).bit_length()-1]
        key = 0
        for j in cols:
            key = 3*key + coeff[j]
            z &= ~(1<<j)
        require(not z and key>0 and (block,key) not in seen,"unique oriented root")
        seen.add((block,key))
        if shift:
            loc = (((4096*block+key)*0x9e3779b1) % (1<<32)) >> shift
            while entries[loc] and entries[loc]!=slot+1:
                loc = (loc+1)%size
        else:
            loc = first + key - 1
        require(entries[loc]==slot+1,"exact root or valid hash chain")


def decode(c, name, bundle, rec):
    """Independent body reader. Each signed root must cover disjoint literal columns."""
    from trit_half_words import scan_cost as half
    from trit_split_words import scan_cost as split

    dual,slots,raw,hints,body = bundle
    require(dual == (name in DUAL) and slots==int(rec["slots"])
            and len(raw)==4*int(rec["updates"]) and len(hints)==int(rec["hints_B"]),
            "metadata")
    for raw_bytes,field in ((raw,"program_sha"),(hints,"hint_sha"),(raw+body,"left_sha")):
        require(sha256(raw_bytes).hexdigest()==rec[field],field)
    states,trace,stats = program(c,name,dual,slots,raw)
    lo,hi = 0,len(body)
    hist = []
    records = sha256()
    used = set()
    for i,(row,answer) in enumerate(zip(c.rows,c.expected,strict=True)):
        p = n = 0
        a = b = d = e = 0
        lengths,terms = [],[]
        for sign in ((1,) if dual else (1,-1)):
            hi -= 1
            t = 128-body[hi]
            require(0 <= t <= 128 and lo+2*t <= hi,"bounded tail skip")
            lengths.append(t)
            for _ in range(t):
                slot,extra = divmod(body[lo] + 256*body[lo+1],8)
                lo += 2
                require(not extra and slot<len(states), "physical ID")
                v,r,s = states[slot]
                require(r>=0 and r|s and not (p|n)&(r|s), "disjoint ternary terms")
                if sign<0:
                    r,s = s,r
                p |= r
                n |= s
                a += sign*v[128]
                d += sign*v[129]
                b += sign*v[130]
                e += sign*v[131]
                logical,rev = divmod(slot, 1+dual)
                used.add(logical)
                terms.append((logical+1)*sign*(-1 if rev else 1))
        # Since each prefix partitions a subset of the 128 columns, every
        # intermediate lane has magnitude at most 128*128, for all int8 B.
        require((a,b,d,e) == answer and len(terms)<=128, "all four outputs in source order")
        require(all(v == ((p>>j)&1)-((n>>j)&1) for j,v in enumerate(row)),"128 coefficients")
        hist.append((lengths[0],False) if dual else tuple(reversed(lengths)))
        records.update(bytes((len(terms),)))
        for x in sorted(terms):
            records.update(x.to_bytes(2,"little",signed=True))
    require(lo==hi and sum(t+u for t,u in hist)==int(rec["terms"]), "final cursors")
    if name.startswith("lut"):
        layout(hints,used,states,dual)
    else:
        require(not hints,"basis hint")
    return trace,records.digest(),stats,(half(hist) if dual else split(hist))


def fixtures(panels, plans):
    from trit_pilot import cases
    from trit_book_basis import plans as basis
    from trit_book_lut import plans as lut
    specs = grouped(plans)
    aggregate = defaultdict(Counter)
    count = 0
    for c,p in zip(cases(),panels,strict=True):
        require(p["case"]=="book-"+c.name[5:] and int(p["m"])==c.m,"roster")
        nz = [sum(v!=0 for v in row) for row in c.rows]
        require(sum(nz)==int(p["nnz"]) and sum(t//4 for t in nz)==int(p["fours"]),"weights")
        check = {}
        for key,bundle in (basis(c)|lut(c)).items():
            row = specs[p["case"]][key]
            trace,seq,stats,scan = decode(c,key,bundle,row)
            require(cost(p,row)["scan"]==scan, "independent reader")
            aggregate[key].update(stats)
            check[key] = trace,seq
            count += 4*c.m
        require(check["plain2"]==check["pdual4"] and check["lut2"]==check["lut4dual"],
                "logical program and signed terms by row")
        print("decoded",c.name,flush=True)
    require(count == 138952*7,"seven complete sets")
    for key,stats in aggregate.items():
        print("writes",key,dict(stats))
    print("ok",count,"output values")


def block_bounds(c, sample=128):
    """Relaxed lower bounds for the *current* eight-column interval planner.

    Build the same column permutation. A subset of the rows suffices for
    counting required roots. Nonempty group reads are counted on ALL rows.
    """
    from functools import lru_cache
    from trit_codec import MAX_WIDTH, neighbors
    require(MAX_WIDTH == 8, "interval model changed")
    columns = tuple(zip(*c.rows))
    order = neighbors(columns)
    support = [int.from_bytes(bytes(map(bool,col)), "little") for col in columns]
    require(sample>=1,"positive sample size")
    n = min(c.m,sample)
    take = tuple(j*c.m//n for j in range(n))
    groups = [[] for _ in range(128)]
    # d0[(i,j)] is the minimum number of additions in the local binary tree.
    d0 = {}
    for i in range(127,-1,-1):
        mask = 0
        x = [0]*n
        for j in range(i+1,min(i+8,128)+1):
            k = order[j-1]
            mask |= support[k]
            x = [3*v+columns[k][r] for v,r in zip(x,take)]
            keys = set(map(abs,x))
            keys.discard(0)
            d = None
            for cut in range(i+1,j):
                radix = 3**(j-cut)
                crossing = sum(q>radix//2 and q%radix!=0 for q in keys)
                cand = crossing + d0[i,cut]+d0[cut,j]
                d = cand if d is None else min(d,cand)
            d0[i,j] = d or 0
            groups[i].append((j,len(keys),16*mask.bit_count()+45*(d or 0)))
    @lru_cache(maxsize=None)
    def shortest(mu):
        dp = [(0,0)]*129
        for i in range(127,-1,-1):
            dp[i] = min((dp[j][0]+cost+mu*r,dp[j][1]+r) for j,r,cost in groups[i])
        return dp[0]

    nz = sum(u.bit_count() for u in support)
    zeros = sum(not any(row) for row in c.rows)
    def lower(slots, dual):
        a,b = 0,1
        bound, count = shortest(0)
        while count>slots:
            val,count = shortest(b)
            bound = max(bound,val-b*slots)
            if count<=slots:
                break
            a,b = b,2*b
        while b>a+1:
            mid = (a+b)//2
            val,count = shortest(mid)
            bound = max(bound,val-mid*slots)
            if count>slots:
                a = mid
            else:
                b = mid
        base = 620+11*c.m-zeros if dual else 319+15*c.m
        return base+min(4*nz, (bound+3)//4+10+dual)

    return lower(256,False),lower(512,False),lower(256,True),lower(128,True)


def cheap(c):
    """Lower bounds for other families before doing a parent or route search."""
    recent, kinds = {}, set()
    body, nz, z = 0,0,0
    perblock = 0
    for i,row in enumerate(c.rows):
        width = sum(v!=0 for v in row)
        nz += width
        z += not width
        perblock += (width+7)//8
        body += min(4*width,5+4*(i-recent.get(row,-257)>256))
        recent[row] = i
        if width:
            kinds.add(min(row,tuple(-x for x in row)))
    low = min(319+15*c.m,620+11*c.m-z)
    return (620+13*c.m+body,623+5*c.m+14*len(recent)+4*len(kinds),
            low+min(4*nz,10+4*perblock))


def screen(panels, plans, sample, detail=False):
    """Certify which searches cannot improve a known A-only incumbent."""
    from trit_pilot import cases
    src = grouped(plans)
    counts = defaultdict(Counter)
    for c,p in zip(cases(),panels,strict=True):
        costs = {k:cost(p,r) for k,r in src[p["case"]].items() if k not in TILES}
        ref,mix,lut0 = cheap(c)
        a,b,d,h = block_bounds(c,sample)
        for cap in (2048,4096):
            for scope in ("book","all"):
                cols = {k:r["total"] for k,r in costs.items()
                        if k in SCOPES[scope] and named_cap(k)<=cap}
                lut = a if cap==2048 else min(a,b,d)
                actual = min(a,h) if cap==2048 else min(a,b,d)
                eligible = [v["total"] for k,v in costs.items()
                            if k.startswith("lut") and v["work_B"]<=cap]
                require(actual <= min(eligible), "actual LUT lower bound")
                require(lut0<=min(v for k,v in cols.items() if k.startswith("lut"))
                        and lut<=min(v for k,v in cols.items() if k.startswith("lut")),
                        "LUT lower bound")
                first = min(v for k,v in cols.items() if k in BOOK[:4])
                limit = min(v for k,v in cols.items() if not k.startswith("lut"))
                ctr = counts[cap,scope]
                ctr.update(lut_baseline=lut0>limit, lut=lut>limit, actual=actual>limit, lut_first=lut>first,
                           allowed=min(v for k,v in cols.items() if k.startswith("lut"))>limit)
                if scope=="all":
                    require(ref<=cols["ref2"] and mix<=cols["mix2"],"row lower bounds")
                    if cap==4096:
                        require(ref+587<=cols["ref4"] and mix+587<=cols["mix4"],"large bounds")
                    ctr.update(ref=ref>first, mix=mix>first)
                if detail:
                    print("bound",c.name,cap,scope,first,limit,lut0,lut,ref,mix)
    for k,v in counts.items():
        print("screen",sample,*k,dict(v))


def reports(panels, plans):
    """The comparison units are panels, even when product bytes coincide."""
    src = grouped(plans)
    rows = {p["case"]:{k:cost(p,v) for k,v in src[p["case"]].items()}
            for p in panels}
    # Tied positive lengths have the same relative price in both layouts.
    # Only exact break-even against no updates can split the two prefixes.
    exceptions = []
    for d in range(1,641):
        q,r = divmod(updates(d,False),4)
        if not r and q>=3*d:
            exceptions.append((d,q))
    require(exceptions==[(4,14),(8,25),(10,31),(14,42)],"prefix ties")
    print("possible empty-prefix ties", exceptions)
    for a,b in (("plain2","split"),("plain4","plain2"),("pdual2","half"),
                ("pdual4","pdual2"),("pdual4","plain2"),("lut2","split"),
                ("lut4","lut2"),("lut4dual","lut2"),("lut2","plain2"),
                ("lut4","plain4"),("lut4dual","pdual4"),
                ("plain2","half"),("plain4","half"),("plain2","ref2"),("plain4","ref4"),
                ("lut2","ref2"),("lut4","ref4")):
        dif = [r[b]["total"]-r[a]["total"] for r in rows.values()]
        both = sum(r[a]["total"]<r[b]["total"] and r[a]["left_B"]<r[b]["left_B"]
                   for r in rows.values())
        print("compare",a,b,sum(v>0 for v in dif),dif.count(0),sum(v<0 for v in dif),sum(dif),both)
    for cap in (2048,4096):
        for scope, pool in SCOPES.items():
            eligible = [k for k in pool if named_cap(k)<=cap]
            stats = Counter()
            for key,r in rows.items():
                ordered = sorted((r[k] for k in eligible),key=rank)
                win = ordered[0]
                runner = next(v for v in ordered if rank(v)[:3]!=rank(win)[:3])
                gap = runner["total"]-win["total"]
                p = src[key][win["method"]]
                stats.update(tied=win["total"]==ordered[1]["total"],
                             near1=100*gap<=win["total"], near5=20*gap<=win["total"],
                             hints=int(p["hints_B"]), extra=int(p["hints_B"])+4*int(p["updates"]))
            print("sensitivity",cap,scope,dict(stats))


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--detail",action="store_true",help="print per-case costs and bounds")
    cli.add_argument("--fixtures",action="store_true",help="rebuild and read all seven encodings")
    cli.add_argument("--screen",nargs="+",type=int,help="row counts for optional LUT lower bounds")
    args = cli.parse_args()
    panels,plans = tables()
    metadata(panels,plans,args.detail)
    reports(panels,plans)
    if args.fixtures:
        fixtures(panels,plans)
    for n in args.screen or ():
        screen(panels,plans,n,args.detail)


if __name__ == "__main__":
    main()
