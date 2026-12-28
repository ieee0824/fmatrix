"""Use a few terms in the initial value instead of adding each term separately.

The planner only uses bit planes of the final positive terms of each saved
center recipe. Predictions are not elapsed times. No files are written.
"""
from argparse import ArgumentParser
from collections import Counter
from heapq import heapify, heappop, heappush, nlargest
from itertools import combinations
from statistics import median

import arbor_sample as source
from base_sample import modes
from turns_rival_basis import SET, check, columns


def term_cost(t, z=5):
    return 19*(t//4)+z*(t%4)


def profile(uses, m):
    """Rows grouped by residual length mod 4. Also return total and nonempty rows."""
    low = high = present = count = 0
    for x in uses:
        count += x.bit_count()
        high ^= low&x
        low ^= x
        present |= x
    live = (1<<m)-1
    bands = (live&~(low|high),low&~high,high&~low,low&high)
    check((count-low.bit_count()-2*high.bit_count())%4==0, "tail")
    return bands,count,present


def metrics(uses, m, z):
    bands,total,_ = profile(uses,m)
    rest = sum(i*rows.bit_count() for i,rows in enumerate(bands))
    return total,rest,19*((total-rest)//4)+z*rest


def by_gain(ids, rows, bands, z):
    n = len(ids)
    check(1<=n<=4, "origin size")
    out = {}
    for r,mask in enumerate(bands):
        g = term_cost(4+r,z)-term_cost(4+r-n,z)
        if g>0 and mask&rows:
            out[g] = out.get(g,0)|(mask&rows)
    return tuple(out.items())


def candidates(uses):
    """All active singletons, 256 most frequent pairs and greedy extensions."""
    live = [i for i,x in enumerate(uses) if x]
    out = {(i,):uses[i] for i in live}
    pairs = nlargest(256,((n,-i,-j) for i,j in combinations(live,2)
                         if (n:=(uses[i]&uses[j]).bit_count())>=2))
    for pos,(_,a,b) in enumerate(pairs):
        seq = (-a,-b)
        hit = uses[-a]&uses[-b]
        out[seq] = hit
        if pos>=64:
            continue
        while len(seq)<4:
            freq,key = max((((uses[i]&hit).bit_count(),-i) for i in live if i not in seq),
                           default=(0,0))
            if freq<2:
                break
            hit &= uses[-key]
            seq = tuple(sorted((*seq,-key)))
            out[seq] = hit
    return out


def price(ids):
    # A count and destination byte, then the IDs of all source terms.
    return 7+7*len(ids)


def direct(uses, bands, no_bias, z):
    """Reference the original table directly when C is identically zero."""
    claimed = []
    covered = 0
    if no_bias:
        for i,rows in enumerate(uses):
            for gain,hit in by_gain((i,),rows&~covered,bands,z):
                claimed.append(((i,),hit,gain))
                covered |= hit
    return claimed


def overlay(uses, bands, no_bias, z):
    """Change final values in place, forcing each affected row to use exactly one."""
    if no_bias:
        return direct(uses,bands,True,z),[]
    ranked = []
    for i,x in enumerate(uses):
        if not x:
            continue
        gain = sum((term_cost(4+r,z)-term_cost(3+r,z))*(x&y).bit_count()
                   for r,y in enumerate(bands))
        if gain>price((i,)):
            ranked.append((-gain,i))
    chosen,recipes = [],[]
    used = 0
    for _,i in sorted(ranked):
        rows = uses[i]
        if rows&used:
            continue
        for r,y in enumerate(bands):
            if rows&y:
                chosen.append(((i,),rows&y,term_cost(4+r,z)-term_cost(3+r,z)))
        recipes.append((i,))
        used |= rows
    return chosen,recipes


def sequence(pool, bands, m, z, budget, initial=()):
    """Lazy greedy maximization of gross row savings for nested codebooks."""
    scores = {0:(1<<m)-1}
    for _,rows,gain in initial:
        scores[0] &= ~rows
        scores[gain] = scores.get(gain,0)|rows
    options = {ids:by_gain(ids,rows,bands,z) for ids,rows in pool.items()}

    def benefit(ids):
        return sum((g-current)*(hits&rows).bit_count() for g,hits in options[ids]
                   for current,rows in scores.items() if g>current)

    todo = [(-benefit(ids),ids) for ids in pool]
    heapify(todo)
    picked = []
    while todo and len(picked)<budget:
        old,ids = heappop(todo)
        if not old:
            break
        g = benefit(ids)
        if g != -old:
            check(g < -old, "greedy bound")
            if g:
                heappush(todo,(-g,ids))
            continue
        claims = []
        for target,hits in options[ids]:
            assigned = 0
            for current,rows in scores.items():
                if target>current:
                    assigned |= hits&rows
                    scores[current] = rows&~hits
            scores[target] = scores.get(target,0)|assigned
            if assigned:
                claims.append((ids,assigned,target))
        picked.append((ids,g,claims))
    return picked


def prefix(seq, initial, m, limit, separate):
    """Pick one nested prefix including descriptor work and origin addressing."""
    spent = 0
    gain = sum(g*rows.bit_count() for _,rows,g in initial)
    best = (10**20,0)
    for n in range(min(limit,len(seq))+1):
        if n:
            ids,delta,_ = seq[n-1]
            spent += price(ids)
            gain += delta
        decode = 1 if separate and n<=31 else 2
        net = decode*m+spent+16*(n>0)-gain
        best = min(best,(net,n))
    n = best[1]
    claims = list(initial)
    for _,_,added in seq[:n]:
        claims.extend(added)
    return claims,[ids for ids,_,_ in seq[:n]]


def assess(name, plan, uses, no_bias, m, z, reference, trace=None):
    """Validate in-place lifetimes, reconstruct every original ID and compute costs."""
    claims,recipes = plan
    bias = len(uses)
    separate = name in ("single","wide")
    if name=="overlay":
        targets = [ids[0] for ids in recipes]
    elif separate:
        targets = list(range(bias+1,bias+1+len(recipes)))
    else:
        targets = [i for i in range(256) if i!=bias and (i>bias or not uses[i])][:len(recipes)]
    check(len(targets)==len(recipes)<=255, "origin allocation")
    physical = dict(zip(recipes,targets,strict=True))
    changed = {}
    for ids,target in physical.items():
        check(all(i<len(uses) and uses[i] and i not in changed for i in ids), "source clobbered")
        check(target!=bias and target not in changed, "target collision")
        changed[target] = ids
    work = 8*(1+max([bias,*targets]))
    check(work <= (4096 if separate else 2048), "work budget")
    decode = 1 if separate and len(recipes)<=31 else 2
    left = list(uses)
    restored = [0]*bias
    used = score = removed = 0
    for ids,rows,gain in reversed(claims):
        hit = rows&~used
        used |= hit
        if not hit:
            continue
        if ids in physical:
            target = physical[ids]
            if separate:
                selector = target-bias
                check(1<=selector<=255 and (decode!=1 or 8*selector<256), "selector")
                if trace is not None:
                    trace["origins"][selector] |= hit
            source_ids = changed[target]
        else:
            check(no_bias and not separate and len(ids)==1 and ids[0] not in changed,
                  "original entry as seed")
            source_ids = ids
        for i in ids:
            check(hit&left[i]==hit, "unavailable occurrence")
            left[i] ^= hit
        for i in source_ids:
            restored[i] |= hit
        score += gain*hit.bit_count()
        removed += len(ids)*hit.bit_count()
    for i,original in enumerate(uses):
        check(not (left[i]&restored[i]) and (left[i]|restored[i])==original, "changed row")
        check(i not in changed or not left[i], "overwritten term remains")
    if trace is not None:
        check(separate, "trace uses a separate table")
        trace["origins"][0] = ((1<<m)-1)^used
        trace["left"] = left
    remaining,tail,body = metrics(left,m,z)
    check(reference["terms"]==remaining+removed and reference["body"]==body+score,
          "residual or predicted gain")
    n = len(recipes)
    sources = sum(map(len,recipes))
    extra = 16*(n>0)+sum(map(price,recipes))
    raw = reference["count"]+decode*m+extra-score
    size = reference["left"]+m+1+2*n+sources-removed
    header = reference["header"]+1+2*n+sources
    read = reference["read"]+8*(sources+n-removed)
    return dict(count=raw, terms=remaining, tail=tail, body=body, work=work, left=size,
                read=read, written=reference["written"]+8*n, origins=n,
                sources=sources, coverage=used.bit_count(), extra=extra, decode=decode,
                header=header, aligned=size+(-header%4))


def baseline_for(uses, m, z):
    d = len(uses)-128
    fixed = 1607+14*d if d else 1586
    total,tail,body = metrics(uses,m,z)
    header = 17+2*d
    return dict(count=fixed+13*m+body,terms=total,tail=tail,body=body,
                header=header,aligned=header+(-header%4)+m+total,
                work=8*(129+d),left=17+2*d+m+total,read=8*(m+total+2*d),
                written=8*(129+d),origins=0,sources=0,coverage=0,extra=0,decode=0)


def compare(uses, no_bias, m, z=5):
    bands,_,_ = profile(uses,m)
    baseline = baseline_for(uses,m,z)
    pool = candidates(uses)
    free = 255-sum(bool(x) for x in uses)
    initial = direct(uses,bands,no_bias,z)
    full = sequence(pool,bands,m,z,255)
    small = sequence(pool,bands,m,z,free,initial) if initial else full
    singles = []
    for i,x in enumerate(uses):
        if x:
            singles.extend(((i,),rows,g) for g,rows in by_gain((i,),x,bands,z))
    plans = {
        "overlay":overlay(uses,bands,no_bias,z),
        "holes":prefix(small,initial,m,free,False),
        "single":(singles,[ids for ids in pool if len(ids)==1]),
        "wide":prefix(full,[],m,255,True),
    }
    results = {"base":baseline}
    for key,plan in plans.items():
        results[key] = assess(key,plan,uses,no_bias,m,z,baseline)
    for label,choices in (("small",("base","overlay","holes")),
                          ("large",("small","single","wide"))):
        winner = min(choices,key=lambda k:results[k]["count"])
        results[label] = dict(results[winner],winner=results[winner].get("winner",winner))
    return results


def raw_terms():
    # Neither B nor the expected output selects the plan.
    recipes = source.old_recipes()
    for r,rows in source.inputs():
        key = r["case"]
        n = len(rows)
        book = recipes[key,"C"]
        col = columns(rows,128)
        _,final = source.scan(col,book,"C",n)
        source.reverse(final,col,book)
        check(not any(b for _,b in final), "non-positive final row")
        uses = [a for a,_ in final]
        band = r["band"]
        if band.startswith("piece"):
            band = "pieces"
        elif band in ("few","cloud","iid"):
            band = "other"
        yield key,band,n,uses,book[1]==0,[x for x,_ in col]


def row_numbers(bits, m):
    for pos,byte in enumerate(bits.to_bytes((m+7)//8,"little")):
        for off in SET[byte]:
            yield 8*pos+off


def wide_inputs(z=5):
    """Yield case, band, m, metrics, logical origin IDs and residual lengths."""
    for key,band,m,uses,no_bias,_ in raw_terms():
        bands,_,_ = profile(uses,m)
        seq = sequence(candidates(uses),bands,m,z,255)
        plan = prefix(seq,[],m,255,True)
        trace = {"origins":[0]*(len(plan[1])+1)}
        stats = assess("wide",plan,uses,no_bias,m,z,baseline_for(uses,m,z),trace)
        stats["pairs"] = len(uses)-128
        origins = bytearray(m)
        lengths = bytearray(m)
        for j,hit in enumerate(trace["origins"]):
            for i in row_numbers(hit,m):
                origins[i] = j
        for hit in trace["left"]:
            for i in row_numbers(hit,m):
                lengths[i] += 1
        check(sum(lengths)==stats["terms"] and sum(term_cost(t,z) for t in lengths)==stats["body"],
              "length export")
        yield key,band,m,stats,origins,lengths


def fixed_groups(col, m, width):
    """All origin patterns on a small prefix, complete positive subsets elsewhere."""
    groups = (3,)*24+(2,)*27 if width==2 else (3,)*30+(2,)*15
    check(sum(groups)+width==len(col)==128, "group dimensions")
    entries = sum((1<<n)-1 for n in groups)
    check(entries<=256 and entries+(1<<width) in (253,511), "group budget")
    ref = modes(col[width:],m,groups)<<width
    first = width
    total = 0
    for n in groups:
        rows = 0
        for j in range(first,first+n):
            rows |= col[j]^(((1<<m)-1) if ref>>j&1 else 0)
        total += rows.bit_count()
        first += n
    return total


def fixtures(z=5):
    early = {r["case"]:r for r in source.records("../bias/arm/counts")
             if r["phase"]=="full" and r["method"]=="early"}
    for key,band,n,uses,no_bias,ones in raw_terms():
        result = compare(uses,no_bias,n,z)
        base = result["base"]
        t = base["terms"]
        bands,_,_ = profile(uses,n)
        odd = (bands[1]|bands[3]).bit_count()
        measured = early[key]
        original = base["count"]-base["body"]+6*t-odd
        check(original==int(measured["insns"]), (key,"early cost"))
        for a,b in (("left","left_B"),("work","work_B"),("read","work_read_B"),
                    ("written","work_write_B")):
            check(base[a]==int(measured[b]), (key,a,base[a],measured[b]))
        yield dict(case=key,band=band,m=n,early=original,free=255-sum(bool(x) for x in uses),
                   zero=no_bias, fixed2=fixed_groups(ones,n,2), fixed8=fixed_groups(ones,n,8),
                   results=result)


def checks():
    for z in (5,7):
        # Exhaustive tail arithmetic, including non-monotone decisions at z=7.
        for n in range(129):
            masks = tuple(int(j==n%4) for j in range(4))
            for a in range(1,min(n,4)+1):
                options = by_gain(tuple(range(a)),1,masks,z)
                check(sum(g for g,_ in options)==max(0,term_cost(n,z)-term_cost(n-a,z)),
                      "tail reduction")
        # Every possible singleton length, with the empty and full rows included.
        raw = [(1<<n)-1 for n in range(129)]
        m = len(raw)
        flip = ((1<<128)-1)//3
        uses = [x for x,_ in columns([row^flip for row in raw],128)]
        bands,_,_ = profile(uses,m)
        seq = sequence(candidates(uses),bands,m,z,255)
        plan = prefix(seq,[],m,255,True)
        trace = {"origins":[0]*(len(plan[1])+1)}
        assess("wide",plan,uses,False,m,z,baseline_for(uses,m,z),trace)
        # Explicit scalar products check the signs separately from coefficient recovery.
        for rhs in ([-128]*128,[127]*128,[-128,127]*64):
            bias = sum(x for j,x in enumerate(rhs) if (flip>>j)&1)
            table = [-x if (flip>>j)&1 else x for j,x in enumerate(rhs)]
            seeds = [bias]+[bias+sum(table[j] for j in ids) for ids in plan[1]]
            for i,row in enumerate(raw):
                seed, = [v for v,hit in zip(seeds,trace["origins"],strict=True) if hit>>i&1]
                value = seed+sum(x for x,hit in zip(table,trace["left"],strict=True) if hit>>i&1)
                check(value==sum(x for j,x in enumerate(rhs) if row>>j&1), "numeric product")

        rows = [1,3,7,11,14,15]
        uses = [x for x,_ in columns(rows,4)]
        bands,_,_ = profile(uses,len(rows))
        pool = candidates(uses)
        selected = sequence(pool,bands,len(rows),z,3)
        for k in (1,2,3):
            best = max(sum(max([0]+[term_cost(x.bit_count(),z)-
                      term_cost(x.bit_count()-len(ids),z) for ids in group if pool[ids]>>i&1])
                      for i,x in enumerate(rows)) for group in combinations(pool,k))
            gross = sum(delta for _,delta,_ in selected[:k])
            check(gross*k**k >= best*(k**k-(k-1)**k), "coverage bound")
    # A legal overlay can be worse than a different pair of nonintersecting entries.
    rows = [3]*10+[5]*10+[2]*9+[4]*9+[0]*2
    uses = [x for x,_ in columns(rows,128)]
    bands,_,_ = profile(uses,len(rows))
    check(overlay(uses,bands,False,5)[1]==[(0,)], "overlay example")
    ref = baseline_for(uses,len(rows),5)
    greedy = assess("overlay",overlay(uses,bands,False,5),uses,False,len(rows),5,ref)
    alt = ([((j,),uses[j],5) for j in (1,2)],[(1,),(2,)])
    better = assess("overlay",alt,uses,False,len(rows),5,ref)
    check(greedy["count"]==ref["count"]+10 and better["count"]==ref["count"]-66,
          "overlay failure")
    invalid = ([((j,),uses[j],5) for j in (0,1)],[(0,),(1,)])
    try:
        assess("overlay",invalid,uses,False,len(rows),5,ref)
    except ValueError as error:
        check(str(error)=="overwritten term remains", "wrong rejection")
    else:
        raise ValueError("accepted clobbered term")
    check(4*128-5*51==257 and 4*120-5*44==260, "generator thresholds")
    for width,groups in ((2,(3,)*24+(2,)*27),(8,(3,)*30+(2,)*15)):
        check(len(groups)==(51 if width==2 else 45), "worst residual length")
        check(fixed_groups([0]*128,1,width)==0, "empty residual")
        check(fixed_groups([1]*128,2,width)==len(groups), "all groups differ")
    check(compare([0]*128,True,5)["large"]["winner"]=="base", "all zero")


def report(label, items):
    m = sum(x["m"] for x in items)
    print(f"\n{label} cases={len(items)} rows={m} early={sum(x['early'] for x in items)}",
          "fixed 2,8",sum(x["fixed2"] for x in items),sum(x["fixed8"] for x in items))
    print("method predicted fewer more median terms left pad4 read written max-work",
          "extra-setup decode origins source-terms covered setup-margin/row")
    totals = {}
    for name in items[0]["results"]:
        base = [x["results"]["base"]["count"] for x in items]
        rows = [x["results"][name] for x in items]
        counts = [r["count"] for r in rows]
        totals[name] = sum(counts)
        ratios = [a/b for a,b in zip(base,counts,strict=True)]
        def total(k):
            return sum(r[k] for r in rows)
        decode = sum(x["m"]*r["decode"] for x,r in zip(items,rows,strict=True))
        print(name,sum(counts),sum(x>1 for x in ratios),sum(x<1 for x in ratios),
              round(median(ratios),5),total("terms"),total("left"),
              total("aligned"),total("read"),total("written"),
              max(r["work"] for r in rows),total("extra"),decode,total("origins"),
              total("sources"),total("coverage"),round((sum(base)-sum(counts))/m,4))
        if "winner" in rows[0]:
            print("   chosen",dict(Counter(r["winner"] for r in rows)))
    return totals


def calibrated(items, z):
    """Adjust the common call overhead only. No additional origins were run in QEMU."""
    method = "jump" if z==5 else "hide"
    observed = {(r["case"],r["method"]):r for r in source.records("../quads/arm/counts")
                if r["phase"]=="full"}
    for r in source.records("arm/counts"):
        if r["phase"]=="full" and r["method"]=="direct-or-csr":
            observed[r["case"],r["method"]] = r
    adjustments = []
    for x in items:
        b = x["results"]["base"]
        row = observed[x["case"],method]
        delta = 50 if b["header"]==17 else 48
        check(int(row["insns"])==b["count"]+delta, "calibrated control")
        for key,field in (("left_B","aligned"),("work_B","work"),
                          ("work_read_B","read"),("work_write_B","written")):
            check(int(row[key])==b[field], (x["case"],key))
        adjustments.append(delta)
    controls = (method,"early","index","word4","word-rot","direct-or-csr")
    print("\nquads overhead, total/public and comparisons with",*controls)
    for name in ("base","small","wide","large"):
        values = [x["results"][name]["count"]+d for x,d in zip(items,adjustments,strict=True)]
        wins = [sum(n<int(observed[x["case"],k]["insns"]) for x,n in zip(items,values,strict=True))
                for k in controls]
        public = sum(n for x,n in zip(items,values,strict=True) if x["band"]=="public")
        print(name,sum(values),public,*wins)


def main(args):
    if args.check:
        checks()
        print("passed numeric, tail, coverage, allocation and group checks")
    if not args.fixtures:
        return
    items = list(fixtures(args.tail))
    if args.verbose:
        for x in items:
            for k,r in x["results"].items():
                print(x["case"],x["m"],x["free"],k,r.get("winner",k),
                      r["count"],r["terms"],r["origins"],r["left"],r["work"])
    totals = report("all",items)
    for band in ("public","columns","pieces","other"):
        report(band,[x for x in items if x["band"]==band])
    if args.quads:
        calibrated(items,args.tail)
    if args.check:
        expected = {5:(15005114,14625142,14184074,14436396,13012580,13986264,12979139),
                    7:(15842630,15367799,14739394,15138640,13541767,14556815,13511156)}
        check(len(items)==42 and sum(x["early"] for x in items)==17666246, "early inventory")
        check(tuple(totals.values())==expected[args.tail], "origin totals")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--tail",type=int,choices=(5,7),default=5)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--fixtures",action="store_true")
    cli.add_argument("--quads",action="store_true",help="compare to saved four-term controls")
    cli.add_argument("--verbose",action="store_true")
    main(cli.parse_args())
