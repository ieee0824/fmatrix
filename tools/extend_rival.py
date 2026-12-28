"""Compare costs of extending a frozen positive byte-ID dictionary.

An occurrence integer has the first output row in bit 0. The ARM costs are
predictions from RIVAL_REVIEW_IV. No changes to old recipes or input files.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from heapq import heapify, heappop, heappush
from itertools import combinations, combinations_with_replacement, product

from arbored_pairs_rival import row_lengths
from multi_origin_rival import raw_terms, row_numbers
from turns_rival_basis import check

METHODS = ("base","weight","group","group_half","loose","repeat","repeat_short","holes","aware")


def lengths(occ,m):
    # row_lengths is MSB-first. Grouping into 256-row tiles needs original order.
    return row_lengths(occ,m)[::-1]


def survey(occ, minimum=4):
    """Initial intersections for independent candidate rankings."""
    if len(occ)!=255:
        return []
    active = [i for i,x in enumerate(occ) if x.bit_count()>=minimum]
    out = []
    for i,j in combinations(active,2):
        h = (occ[i]&occ[j]).bit_count()
        if h>=minimum:
            out.append((i,j,h))
    return out


def select(occ, pool, minimum=11, bonus=None, limit=256, duplicate=None):
    """Only old IDs can be children. Static nonnegative weights preserve lazy upper bounds."""
    def rank(rows,h):
        if bonus is None:
            return h
        value = 4*h+(rows&bonus).bit_count()
        if duplicate is not None:
            short,again,first = duplicate
            value += (18*(rows&again).bit_count()-3*(rows&first).bit_count()
                      -4*(rows&short).bit_count())
        return value

    active = sum(v.bit_count()>=minimum for v in occ)
    tested = active*(active-1)//2 if len(occ)==255 else 0
    heap = [(-rank(occ[i]&occ[j],h),i,j) for i,j,h in pool if h>=minimum]
    heapify(heap)
    stats = dict(offers=tested,initial=len(heap),pops=0)
    out = list(occ)
    pairs = []
    while heap and len(pairs)<limit:
        prev,i,j = heappop(heap)
        stats["pops"] += 1
        hit = out[i]&out[j]
        h = hit.bit_count()
        if h<minimum:
            continue
        score = rank(hit,h)
        if score != -prev:
            check(score < -prev, "non-monotone heap")
            heappush(heap,(-score,i,j))
            continue
        out[i] ^= hit
        out[j] ^= hit
        out.append(hit)
        pairs.append((i,j))
    check(len(out)<=511, "table limit")
    return out,pairs,stats


def charge(t,half):
    if half:
        return 15 if t==0 else 11
    return 17 if t==0 else 13 if t<=2 else 19


def run(t,half):
    return 4*t+(0 if half else (t+2)//3)


def group_plan(lower, upper, half=False):
    """Minimize length-dependent cost exactly for intervals in one tile."""
    freq = Counter(lower)
    limit = {}
    for t,u in zip(lower,upper,strict=True):
        check(0<=t<=u<=128 and (t>0 or u==0), "interval")
        limit[t] = min(limit.get(t,u),u)
    keys = sorted(freq)
    # Lexicographic: cost, then references, then earliest left endpoint.
    dp = [(0,0,-1)]
    for right,dest in enumerate(keys):
        best = None
        count = 0
        for j in range(right,-1,-1):
            src = keys[j]
            if dest>limit[src]:
                break
            # Opening src separately would always be cheaper than going farther.
            if freq[src]*(run(dest,half)-run(src,half))>charge(src,half):
                break
            count += freq[src]
            value = (dp[j][0]+charge(dest,half)+count*run(dest,half),
                     dp[j][1]+count*dest,j)
            if best is None or value<best:
                best = value
        dp.append(best)
    move = {}
    end = len(keys)
    while end:
        start = dp[end][2]
        for k in keys[start:end]:
            move[k] = keys[end-1]
        end = start
    result = bytes(move[t] for t in lower)
    check(sum(result)==dp[-1][1], "references")
    # An upper bound on savings: all groups not kept must move up at least one key.
    bound = 0
    for a,b in zip(keys,keys[1:]):
        if b<=limit[a]:
            bound += max(0,charge(a,half)-freq[a]*(run(b,half)-run(a,half)))
    return result,dp[-1][0],bound


def targets(lower, upper, half):
    out = bytearray()
    score = bound = 0
    for i in range(0,len(lower),256):
        part,cost,cap = group_plan(lower[i:i+256],upper[i:i+256],half)
        out.extend(part)
        score += cost
        bound += cap
    return bytes(out),score,bound


def verify(occ, result, pairs, m, expected, changes=None):
    """Replay a plan and restore every original coefficient by undoing the new pairs."""
    n = len(occ)
    check(len(result)==n+len(pairs), "dictionary length")
    final = result.copy()
    if changes:
        # Process pairs from last to first. A row never needs more than four expansions.
        check(max(changes)<=4, "expansion cap")
        request = [int.from_bytes(b,"little") for b in requests(changes)]
        for k in reversed(range(len(pairs))):
            i,j = pairs[k]
            release = final[n+k]&request[0]
            if release:
                final[n+k] ^= release
                final[i] |= release
                final[j] |= release
                for v in range(len(request)-1):
                    request[v] = (request[v]&~release)|(request[v+1]&release)
        check(not any(request), "unavailable expansion")
    check(lengths(final,m)==expected, "remaining lengths")
    for i,j in reversed(pairs):
        hit = final.pop()
        check(0<=i<j<n and not ((final[i]|final[j])&hit), "conflicting pair")
        final[i] |= hit
        final[j] |= hit
    check(final==list(occ), "wrong coefficient")


def requests(changes):
    planes = [bytearray((len(changes)+7)//8) for _ in range(max(changes)+1)]
    for i,n in enumerate(changes):
        for j in range(n):
            planes[j][i//8] |= 1<<(i%8)
    return planes


def stats(lens, old, added, work):
    m = len(lens)
    tiles = (m+255)//256
    sets = [set(lens[i:i+256]) for i in range(0,m,256)]
    g = sum(map(len,sets))
    g0 = sum(0 in s for s in sets)
    gs = sum((1 in s)+(2 in s) for s in sets)
    t = sum(lens)
    w = sum((x+2)//3 for x in lens)
    short = lens.count(1)+lens.count(2)
    zeros = lens.count(0)
    count = old-128+added
    fixed = 1607+14*count if count else 1586
    common = fixed+10*m-5*zeros+5*tiles
    header = 18+2*count
    return dict(d=added,T=t,W=w,S=short,G=g,Gs=gs,G0=g0,Z=zeros,
                P3=common+4*t+w+19*g-2*g0-6*gs,
                half_zero=common+4*t+11*g+4*g0,
                left=((header+3)&~3)+4*w+m-short+2*g+tiles,
                half_left=header+2*t+m+2*g+tiles,work=8*(129+count),**work)


def repeat_rows(occ,m):
    rows = [bytearray() for _ in range(m)]
    for j,mask in enumerate(occ):
        # Right table slot 0 contains C. Old logical ID 0 is physical slot 1.
        code = ((j+1)*8).to_bytes(2,"little")
        for i in row_numbers(mask,m):
            rows[i].extend(code)
    return rows


def duplicate_plan(rows,upper):
    """Use only equality of row signatures and original lengths."""
    bits = [bytearray((len(rows)+7)//8) for _ in range(3)]
    for a in range(0,len(rows),256):
        at = defaultdict(list)
        for i in range(a,min(a+256,len(rows))):
            if 2<=upper[i]<=4:
                at[bytes(rows[i])].append(i)
        for indices in at.values():
            if len(indices)<2:
                continue
            first = indices[0]
            if upper[first]==4:
                bits[2][first//8] |= 1<<(first%8)
            code = int(upper[first]==4)
            for i in indices[1:]:
                check(upper[first]==upper[i], "duplicate length")
                bits[code][i//8] |= 1<<(i%8)
    return tuple(int.from_bytes(b,"little") for b in bits)


def repeated_cost(occ,m,baseline,short=False,rows=None,holes=False):
    """Estimate extra dispatch for repeated positive rows. Keep the 256-row tiles."""
    if rows is None:
        rows = repeat_rows(occ,m)
    check(sum(map(len,rows))==2*baseline["T"], "repeated references")
    result = {}
    enc = [{"gain":0 if holes else -2*(baseline["G0"]+baseline["Gs"])},
           {"gain":-baseline["G0"]}]
    for e in enc:
        e.update(bytes=0,cap=0,dispatch_cap=0,signatures=0,extra=0,retired=0)
    for i in range(0,m,256):
        positions = defaultdict(bytearray)
        for j,row in enumerate(rows[i:i+256]):
            positions[bytes(row)].append(j)
        classes = defaultdict(list)
        for row,pos in positions.items():
            classes[len(row)//2].append((row,pos))
        for t,items in classes.items():
            if t==0:
                continue
            for half,e in enumerate(enc):
                per = 5+run(t,half)
                e["cap"] += sum(len(pos)-1 for _,pos in items)*per
                if short:
                    if t<=3:
                        # One entire t=3 class can save 19-13-3 beyond plain body sharing.
                        if not half and not holes and t==3 and len(items)==1 and len(items[0][1])>1:
                            e["dispatch_cap"] += 3
                        short_group(e,items,t,half,rows,i,len(occ),holes and not half)
                    continue
                if t>(127 if half else 84):
                    continue
                setup = 15+6*t if half else 16+8*t
                space = 2*t if half else 4*((t+2)//3)-int(t<=2)
                regular = charge(t,half)+(2 if not half and t<=2 else 0)
                # Independent choices unless removing every row closes this length.
                proposals = [(len(pos)*per-setup,len(pos)*space-2*t-2,row,pos)
                             for row,pos in items if len(pos)>1]
                chosen = [p for p in proposals if p[:2]>(0,0)]
                retired = False
                if len(proposals)==len(items):
                    # Compare the one all-repeated option to all independent gains.
                    nonpos = [p for p in proposals if p[:2]<=(0,0)]
                    extra = (regular+sum(p[0] for p in nonpos),2+sum(p[1] for p in nonpos))
                    if extra>(0,0):
                        chosen = proposals
                        retired = True
                        e["gain"] += regular
                        e["bytes"] += 2
                        e["retired"] += 1
                check(retired==(len(chosen)==len(items)), "last signature")
                for gain,space_saved,row,pos in chosen:
                    e["gain"] += gain
                    e["bytes"] += space_saved
                    e["signatures"] += 1
                    e["extra"] += len(pos)-1
                    verify_repeat(rows,i,t,row,pos,half,len(occ))
    for half,e in enumerate(enc):
        check(e["gain"]<=e["cap"]+e["dispatch_cap"], "repeated bound")
        key,space = ("half_zero","half_left") if half else ("P3","left")
        result[key] = baseline[key]-e["gain"]
        result[space] = baseline[space]-e["bytes"]
        for label in ("cap","dispatch_cap","signatures","extra","retired"):
            result[key+"_"+label] = e[label]
    return result


def short_group(e,items,t,half,rows,start,n,holes):
    """Unrolled bodies for t=1,2,3. Open at most one repeat group per length."""
    copies = [(row,pos) for row,pos in items if len(pos)>1]
    if not copies:
        return
    retired = len(copies)==len(items)
    ref = 4*t+int(not half)
    repeats = sum(len(pos)-1 for _,pos in copies)
    # For the first copy in each signature we pay three instructions more.
    gain = repeats*(5+ref)-3*len(copies)-(12 if half else 16 if holes else 13)
    if retired:
        gain += charge(t,half)+(2 if not half and not holes and t<=2 else 0)
    space = 2*t if half else 4-int(t<=2)
    saved = repeats*space-len(copies)-2+2*retired
    if (gain,saved)<=(0,0):
        return
    e["gain"] += gain
    e["bytes"] += saved
    e["signatures"] += len(copies)
    e["extra"] += repeats
    e["retired"] += int(retired)
    verify_short(rows,start,t,copies,half,n,holes)


def verify_short(rows,start,t,copies,half,n,holes=False):
    """Round-trip both streams. A packed one- or two-ID word has a spare count byte."""
    words = bytearray()
    data = bytearray((4*t-1 if holes else (128 if half else 171)+t,len(copies)-1))
    for row,pos in copies:
        if half:
            words.extend(row)
            data.append(len(pos)-1)
        else:
            x = 0 if t==3 else len(pos)-1
            if t==3:
                data.append(len(pos)-1)
            for j in range(t):
                index = int.from_bytes(row[2*j:2*j+2],"little")>>3
                x |= index<<(9*(3-t+j))
            words.extend(x.to_bytes(4,"little"))
        data.extend(pos)
    stream = data[::-1]
    tag = stream.pop()
    k = 1+(tag>>2) if holes else tag-(128 if half else 171)
    check(not holes or tag%4==3, "hole")
    check(1<=k<=3, "short length")
    step = 2*k if half else 4
    index = 0
    seen = set()
    for _ in range(1+stream.pop()):
        x = int.from_bytes(words[index:index+step],"little")
        index += step
        count = 1+(stream.pop() if half or k==3 else x&255)
        check(2<=count<=256, "short copies")
        offsets = bytearray()
        for j in range(k):
            code = ((x>>(16*j))&65535 if half else (x>>(9*(3-k+j)))&511)
            if not half:
                code *= 8
            check(code%8==0 and 8<=code<=8*n, "short table")
            offsets.extend(code.to_bytes(2,"little"))
        for _ in range(count):
            p = stream.pop()
            check(p not in seen and rows[start+p]==offsets, "short target")
            seen.add(p)
    check(index==len(words) and not stream and seen=={p for _,pos in copies for p in pos},
          "short group")


def verify_repeat(rows,start,t,row,pos,half,n):
    """One repeated group. Header and output positions travel on the byte stream."""
    h = 256-t if half else 171+t
    logical = bytes((h,len(pos)-1))+(b"" if half else row)+pos
    stream = logical[::-1]  # The reader moves down in memory.
    h = stream[-1]
    count = stream[-2]+1
    k = 256-h if half else h-171
    check(1<=k<=(127 if half else 84) and 2<=count<=256, "repeat header")
    offsets = row if half else stream[-3:-3-2*k:-1]
    check(len(offsets)==2*k and len(stream)==2+count+(0 if half else 2*k), "repeat size")
    for j in range(0,2*k,2):
        code = offsets[j]+(offsets[j+1]<<8)
        check(code%8==0 and 8<=code<=8*n, "repeat table")
    decoded = stream[:count][::-1]
    check(decoded==pos and all(rows[start+j]==offsets for j in decoded), "repeat rows")


def compare(occ,m,repeat=False):
    """Input 128..255 nonnegative old ID bitsets, bit 0 is row 0."""
    check(m>0 and 128<=len(occ)<=255 and all(x>=0 and x.bit_length()<=m for x in occ),
          "occurrence dimensions")
    upper = lengths(occ,m)
    check(max(upper)<=128, "row bound")
    pool = survey(occ)
    bonus = bytearray((m+7)//8)
    for i,t in enumerate(upper):
        if t%3==1:
            bonus[i//8] |= 1<<(i%8)
    bonus = int.from_bytes(bonus,"little")
    data = {}
    for tag,min_count,weight in (("base",11,None),("weight",11,bonus),("loose",4,None)):
        out,pairs,work = select(occ,pool,min_count,weight)
        lower = lengths(out,m)
        verify(occ,out,pairs,m,lower)
        record = stats(lower,len(occ),len(pairs),work)
        data[tag] = record
        if tag!="base":
            if repeat and tag=="weight" and ref is None:
                ref = record
                result = repeated_cost(out,m,record,True)
            continue
        if repeat:
            rows = repeat_rows(out,m)
            data["repeat"] = repeated_cost(out,m,record,rows=rows)
            data["repeat_short"] = repeated_cost(out,m,record,True,rows)
            data["holes"] = repeated_cost(out,m,record,True,rows,True)
            factors = duplicate_plan(rows,upper)
            if any(factors) and pool:
                other,extra,ops = select(occ,pool,11,bonus,duplicate=factors)
                after = lengths(other,m)
                verify(occ,other,extra,m,after)
                ref = stats(after,len(occ),len(extra),ops)
                result = repeated_cost(other,m,ref,True)
            else:
                ref = result = None
            record["word_cap"] = (sum((-t)%3 for t,u in zip(lower,upper) if u>=2)//3
                                  if len(occ)==255 else 0)
        check(all((t+1)//2<=l<=t for l,t in zip(lower,upper)), "non-recursive length")
        for name,half in (("group",False),("group_half",True)):
            adjusted,body,bound = targets(lower,upper,half)
            delta = bytes(x-y for x,y in zip(adjusted,lower))
            verify(occ,out,pairs,m,adjusted,delta)
            a = data[name] = stats(adjusted,len(occ),len(pairs),work)
            a.update(expanded=sum(delta),changed=m-delta.count(0),bound=bound)
            metric = "half_zero" if half else "P3"
            old_cost = 4*record["T"]+sum(sum(charge(t,half) for t in set(lower[j:j+256]))
                                        for j in range(0,m,256))
            if not half:
                old_cost += record["W"]
            check(0<=old_cost-body<=bound and record[metric]-a[metric]==old_cost-body,
                  "class bound")
    if repeat:
        data["aware"] = {**ref,**result}
    return data


def self_test():
    domains = [(a,b) for a in range(7) for b in range(a,min(6,2*a)+1)]
    checked = 0
    for n in range(1,5):
        for rows in combinations_with_replacement(domains,n):
            lower,upper = zip(*rows)
            options = [range(a,b+1) for a,b in rows]
            for half in (False,True):
                def objective(v):
                    return sum(run(t,half) for t in v)+sum(charge(t,half) for t in set(v)),sum(v)

                got,cost,cap = group_plan(lower,upper,half)
                best = min(map(objective,product(*options)))
                check((cost,sum(got))==objective(got)==best, "group optimum")
                check(0<=objective(lower)[0]-cost<=cap, "group cap")
                checked += 1
    check(group_plan([4,8],[8,8])[0]==bytes([8,8]), "four expansions")
    check(group_plan([2,4],[4,4],True)[0]==bytes([4,4]), "two expansions")

    # A single eligible pair creates a new group in each tile.
    old = [0]*255
    for k in range(258):
        row = [2+b*23+(k%23+b*(k//23))%23 for b in range(5)]
        if k<10 or k==256:
            row[:2] = (0,1)
        for j in row:
            old[j] |= 1<<k
    check(survey(old,11)==[(0,1,11)], "counterexample pair")
    ref = stats(lengths(old,258),255,0,{})
    test = compare(old,258,True)
    check(test["base"]["P3"]-ref["P3"]==8 and test["group"]["P3"]-ref["P3"]==-7
          and test["base"]["half_zero"]-ref["half_zero"]==-8, "tile counterexample")
    check(run(5,False)-run(4,False)==4 and run(4,False)-run(3,False)==5, "increasing marginal")
    # A signature exposing the highest table index, and full 256-row copies.
    for m in (1,2,255,256,257):
        for t in (0,1,2,3,4,84,85,127,128):
            occ = [0]*(511-t)+[(1<<m)-1]*t
            ref = stats(lengths(occ,m),255,256,{})
            rows = repeat_rows(occ,m)
            if t:
                check(rows[0][-2:]==(4088).to_bytes(2,"little"), "last offset")
            for short,holes in ((False,False),(True,False),(True,True)):
                r = repeated_cost(occ,m,ref,short,rows,holes)
                if not t:
                    check(r["P3"]-ref["P3"]==(0 if holes else 2*ref["G0"])
                          and r["half_zero"]-ref["half_zero"]==ref["G0"], "zero overhead")
                if t==3 and m==256 and short and not holes:
                    check(ref["P3"]-r["P3"]==r["P3_cap"]+3, "dispatch saving")
    for m in (1,10,11):
        data = compare([(1<<m)-1]*2+[0]*253,m,True)
        check(data["base"]["d"]==int(m>=11) and data["loose"]["d"]==int(m>=4), "cutoff")
    check(compare([0]*128,3)["base"]["work"]==1032, "empty input rows")
    print("checked",checked,"small interval families plus cutoff, two tiles and packed repeats")


def fixture_report(verbose=False):
    by = defaultdict(list)
    for key,band,m,occ,_,_ in raw_terms():
        data = compare(occ,m,True)
        by[band].append(data)
        by["all"].append(data)
        if verbose:
            print(key,m,*(f"{k}={data[k]['P3']}/{data[k]['half_zero']}" for k in METHODS))
    check([len(by[k]) for k in ("public","columns","pieces","other")]==[14,7,12,9], "case bands")
    totals = {}
    for band in ("public","columns","pieces","other","all"):
        rows = by[band]
        print(band,len(rows),"P3 half_zero left half_left  wins/ties/losses vs base")
        for tag in METHODS:
            s = sum((Counter(x[tag]) for x in rows),Counter())
            if band=="all":
                totals[tag] = s
            comparisons = []
            for k in ("P3","half_zero"):
                smaller = sum(x[tag][k]<x["base"][k] for x in rows)
                larger = sum(x[tag][k]>x["base"][k] for x in rows)
                comparisons.append(f"{smaller}/{len(rows)-smaller-larger}/{larger}")
            print(tag,*(s[k] for k in ("P3","half_zero","left","half_left")),*comparisons)
            if band=="all":
                print("   ",*(f"{k}={s[k]}" for k in sorted(s)
                              if k not in {"P3","half_zero","left","half_left","work"}))
    old = totals["base"]
    check([old[k] for k in ("d","T","P3","half_zero","left","half_left")]==
          [5607,1621812,10142573,9457086,2728781,3573657], "frozen comparison")
    check([totals[k]["P3"] for k in METHODS]==
          [10142573,10139533,10133925,10135303,10135083,10061870,9848804,9848287,9845896],
          "P3 comparisons")
    check([totals[k]["half_zero"] for k in METHODS]==
          [9457086,9454673,9454640,9453897,9450556,9365649,9188043,9188043,9185858],
          "half comparisons")


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true",help="small exact and constructed cases")
    parser.add_argument("--fixtures",action="store_true",help="replay the 42 local center fixtures")
    parser.add_argument("--verbose",action="store_true",help="include per-case predictions")
    args = parser.parse_args()
    if args.check or not args.fixtures:
        self_test()
    if args.fixtures:
        fixture_report(args.verbose)


if __name__=="__main__":
    main()
