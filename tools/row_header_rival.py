"""Plan contiguous headerless row strips for the frozen center recipe.

Only early and jump measurements are machine counts. Strip costs are proposed
A32 instruction budgets. No USB, compiler, QEMU or timer is used.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
import csv
from hashlib import sha256
from pathlib import Path
from random import Random
from statistics import median
import struct


ROOT = Path(__file__).resolve().parents[1]
DATA = ROOT / "results/row-order"
WORDS = tuple(17*(w//4) + 5*(w%4) for w in range(9))
PLAIN = tuple(13 + 19*(t//4) + 5*(t%4) for t in range(129))
TRANSLATE = bytes.maketrans(bytes([0,1]), b"01")


def require(ok, label):
    if not ok:
        raise ValueError(label)


def read(path):
    with (DATA/path).open() as f:
        return list(csv.DictReader(f))


def terms(x, masks):
    for i, mask in enumerate(masks):
        if x & mask == mask:
            x ^= mask | (1 << (128+i))
    return x


def inputs():
    plans = {r["case"]:r for r in read("arbor/plans.csv") if r["method"]=="center"}
    recipes = {r["case"]:bytes.fromhex(r["hex"]) for r in read("arbor/recipes.csv")}
    earlier = {(r["case"],r["phase"]):int(r["insns"]) for r in read("bias/arm/counts.csv")
               if r["method"]=="early"}
    jumps = {(r["case"],r["phase"]):r for r in read("quads/arm/counts.csv") if r["method"]=="jump"}
    for row in read("bias/cases.csv"):
        case = row["case"]
        m, plan, recipe = int(row["m"]), plans[case], recipes[case]
        require(sha256(recipe).hexdigest()==row["recipe_sha"], "recipe")
        rec = recipe[544:816]
        d = int(plan["pairs"])
        require(rec[0]==d<=127 and rec[1]==0, "center pair count")
        flip = int.from_bytes(rec[2:18], "little")
        pairs = list(zip(rec[18:18+2*d:2], rec[19:18+2*d:2]))
        require(all(x<y<128+i for i,(x,y) in enumerate(pairs)), "recipe order")
        masks = [(1<<x)|(1<<y) for x,y in pairs]
        buf = (ROOT/"build/row-groups-inputs"/(case+".pmm1")).read_bytes()
        pos = 64 + 128*m
        require(sha256(buf[64:pos+512]).hexdigest()==row["inputs"], "input")
        expected = buf[pos+512:pos+512+16*m]
        require(sha256(expected).hexdigest()==row["answer"], "answer")
        raw = buf[64:pos].translate(TRANSLATE)
        cache = {}
        rows, weights, targets = [], [], []
        for i in range(0,len(raw),128):
            entry = raw[i:i+128]
            if entry not in cache:
                x = flip ^ int(entry[::-1],2)
                cache[entry] = (terms(x,masks),x.bit_count(),x)
            word, weight, target = cache[entry]
            rows.append(word)
            weights.append(weight)
            targets.append(target)
        deg = [v.bit_count() for v in rows]
        total = sum(deg)
        require(total==int(plan["terms"]) and sum(t//2 for t in deg)==int(row["loops"]), "center terms")
        require(17+2*d+total+m==int(plan["left_B"]) and int(plan["work_B"])==8*(129+d), "capacity")
        k = 1607+14*d if d else 1586
        early = k + 13*m + 12*int(row["loops"]) + 5*int(row["tail"])
        require(early==earlier[case,"full"],"early counts")
        jump = jumps[case,"full"]
        require(int(jump["work_read_B"])==16*d+8*(m+total), "jump work reads")
        require(int(jump["work_write_B"])==8*(129+d), "jump table build")
        require(int(jump["left_B"])==((17+2*d+3)&~3)+m+total, "jump left")
        require(int(jump["insns"])==k+(48 if d else 50)+sum(PLAIN[t] for t in deg), "jump counts")
        band = row["band"]
        group = band if band in ("public","columns") else "piece" if band.startswith("piece") else "other"
        yield dict(case=case, group=group, rows=rows, weights=weights, deg=deg, terms=total,
                   m=m, k=k, d=d, flip=flip, pairs=pairs, masks=masks, expected=expected,
                   targets=targets, rhs=buf[pos:pos+512], early=early, setup=earlier[case,"setup"],
                   jump=int(jump["insns"]), jump_setup=int(jumps[case,"setup"]["insns"]))


def solve(rows, degrees, upper, *, direct=False, bounded=False, repeats=True):
    """Minimize scan instructions. The table and recipe never change."""
    m = len(rows)
    require(m and m==len(degrees)==len(upper), "shape")
    extra = 2*int(bounded)
    base = sum(PLAIN[t] for t in degrees)
    best = (base, m+sum(degrees), "base", 0)
    max_t = max(degrees)
    if max_t == 0:
        return dict(scan=5+3*m, payload=0, mode="constant", width=0, segments=[])
    if max_t <= 8 and max_t <= min(upper):
        cost = 8 + WORDS[max_t] - 3*int(direct)
        best = min(best, (m*cost, m*max_t, "fixed", max_t))
    # A matrix containing the original unsigned 128 code can stay on
    # the common scanner. Never send that value to signed dispatch.
    if max_t == 128:
        return dict(scan=base, payload=best[1], mode="base", width=0, segments=[])
    dp, cuts = [(0,0)], []
    streak = 0
    for j in range(1,m+1):
        t = degrees[j-1]
        streak = min(streak+1,255) if j>1 and rows[j-2]==rows[j-1] else 1
        prev, size = dp[-1]
        pick = (prev+PLAIN[t]+extra, size+1+t, j-1, "plain", t)
        lo,hi = 0,8
        for i in range(j-1,max(-1,j-5),-1):
            lo = max(lo,degrees[i])
            hi = min(hi,upper[i])
            if lo > hi:
                break
            w = next((v for v in (2,3,4,8) if lo<=v<=hi),0) if bounded else lo
            if not w:
                continue
            n = j-i
            cost = 8 + n*(6+WORDS[w]) - (3*n-1)*int(direct) + extra
            candidate = (dp[i][0]+cost, dp[i][1]+1+n*w, i, "strip", w)
            if candidate < pick:
                pick = candidate
        if repeats and t<=8 and streak>=2 and (not bounded or t==0):
            i = j-streak
            cost = 14 + WORDS[t] + 3*streak - 2*int(direct and t>0) + extra
            pick = min(pick, (dp[i][0]+cost, dp[i][1]+2+t, i, "repeat", t))
        dp.append(pick[:2])
        cuts.append(pick[2:])
    scan,payload,mode,width = min(best, (*dp[-1],"mixed",0))
    segments = []
    if mode == "mixed":
        j = m
        while j:
            i,kind,w = cuts[j-1]
            segments.append((i,j,kind,w))
            j = i
        segments.reverse()
    return dict(scan=scan,payload=payload,mode=mode,width=width,segments=segments)


def summary(f, decision):
    m, d = f["m"], f["d"]
    prefix = 17 + 2*d
    pad = (-prefix) % 4
    q = sum(t//4 for t in f["deg"])
    r = f["terms"]-4*q
    tail5 = f["k"]+13*m+19*q+5*r
    return dict(m=m, group=f["group"], terms=f["terms"], scan=decision["scan"],
                full=f["k"]+decision["scan"], left=prefix+pad+decision["payload"],
                payload=decision["payload"], mode=decision["mode"], width=decision["width"],
                base_left=prefix+pad+m+f["terms"], work=8*(129+d), early=f["early"],
                tail5=tail5, tail7=tail5+2*r, jump=f["jump"], jump_setup=f["jump_setup"],
                anchored=f["jump"]-tail5+f["k"]+decision["scan"],build_read=16*d)


def report_rows():
    return {f["case"]:summary(f,solve(f["rows"],f["deg"],f["weights"])) for f in inputs()}


def labels(x, count, masks):
    """Open the highest binary parent until count disjoint terms are live."""
    t = x.bit_count()
    require(t<=count, "short width")
    for _ in range(count-t):
        parent = x.bit_length()-1
        require(parent>=128 and not x&masks[parent-128], "not splittable")
        x ^= (1<<parent) | masks[parent-128]
    while x:
        slot = x.bit_length()-1
        yield slot
        x ^= 1<<slot


def segments(f, plan):
    m, mode = f["m"],plan["mode"]
    if mode=="mixed":
        yield from plan["segments"]
    elif mode=="fixed":
        yield 0,m,"fixed",plan["width"]
    elif mode=="base":
        for i,t in enumerate(f["deg"]):
            yield i,i+1,"plain",t
    else:
        require(mode=="constant", "mode")
        yield 0,m,"constant",0


def encode(f, plan, bounded=False, pad_id=None, direct=False):
    words, top = bytearray(),bytearray()
    offset = int(direct and f["flip"]!=0)
    widths = (2,3,4,8) if bounded else range(1,9)
    for i,j,kind,w in segments(f,plan):
        if kind=="plain":
            top.append(w)
        if kind=="strip":
            top.append((-(2+4*widths.index(w)+j-i-1))&255)
        if kind=="repeat":
            top.extend(((-(2+4*len(widths)+w))&255,j-i))
            j = i+1
        for z in range(i,j):
            t = w if pad_id is None else f["deg"][z]
            ids = bytes(offset+v for v in labels(f["rows"][z], t, f["masks"]))
            if t<w:
                ids += bytes([pad_id])*(w-t)
            cut = w//4*4
            words.extend(ids[:cut])
            top.extend(ids[cut:])
    require(len(words)+len(top)==plan["payload"], "payload bytes")
    return words+top[::-1]


def check_stream(f, plan, data, bounded=False, direct=False, pad_id=None):
    """Read both ends with no sentinel. Check exact leaf sets and signed output."""
    slots, sums = [], []
    bias = (0,)*4
    def add(a,b):
        return tuple(x+y for x,y in zip(a,b))
    for j,r in enumerate(struct.iter_unpack("4b", f["rhs"])):
        slots.append(1<<j)
        if f["flip"]>>j&1:
            bias = add(bias,r)
            r = tuple(-x for x in r)
        sums.append(r)
    for x,y in f["pairs"]:
        require(not slots[x]&slots[y],"overlap in recipe")
        slots.append(slots[x]|slots[y])
        sums.append(add(sums[x],sums[y]))
    if pad_id is not None:
        if pad_id==len(slots)+1:
            # The existing bias is between regular labels and the new zero.
            slots.append(0)
            sums.append(bias)
        if pad_id==len(slots):
            slots.append(0)
            sums.append((0,)*4)
        else:
            slots[pad_id],sums[pad_id] = 0,(0,)*4
    shifted = [add(bias, r) for r in sums] if direct else []
    offset = int(direct and f["flip"]!=0)
    require(all(-16384<=v<=16384 for t in sums+shifted for v in t), "range")
    lo,hi,at = 0,len(data),0
    count = loads = reads = 0
    stats = Counter()
    mode,m = plan["mode"],f["m"]
    widths = (2,3,4,8) if bounded else range(1,9)
    while at<m:
        if mode in ("constant","fixed"):
            n,kind,w = m,mode,plan["width"]
        else:
            require(hi>lo,"missing header")
            hi -= 1
            h = data[hi]
            if mode=="base" or h<128:
                require(h<=128, "ordinary count")
                n,kind,w = 1,"plain",h
            else:
                k = 256-h-2
                require(k>=0,"reserved -1")
                if k<4*len(widths):
                    n,kind,w = k%4+1,"strip",widths[k//4]
                else:
                    w = k-4*len(widths)
                    require(w<=(0 if bounded else 8) and hi>lo,"bad repeat")
                    hi -= 1
                    n,kind = data[hi],"repeat"
                    require(n>=2,"short repeat")
            stats["headers"] += 1
        require(at+n<=m, "row overrun")
        stats[kind] += n
        again = kind in ("repeat","constant")
        for i in range(at,at+n):
            if not again or i==at:
                require(lo%4==0 and lo+w<=hi, "read overlap")
                q,r = divmod(w,4)
                ids = data[lo:lo+4*q]+data[hi-r:hi][::-1]
                lo += 4*q
                hi -= r
                used = 0
                a,b,c,d = bias
                shortcut = direct and kind!="plain" and w>0
                for j,encoded in enumerate(ids):
                    slot = encoded-offset
                    require(0<=slot<len(slots) and not used&slots[slot], "bad label")
                    used |= slots[slot]
                    if j==0 and shortcut:
                        a,b,c,d = shifted[slot]
                    else:
                        e,g,h,k = sums[slot]
                        a,b,c,d = a+e,b+g,c+h,d+k
                loads += w
                reads += w + (not shortcut or (kind=="strip" and i==at) or kind=="repeat")
                count += 17*q + 5*r
                stats["opened"] += w-f["deg"][i]
            require(used==f["targets"][i],"left identity")
            require((a,b,c,d)==struct.unpack_from("<4i",f["expected"],16*i),"output")
        if kind=="plain":
            count += 13+2*(w//4)
        elif kind=="strip":
            count += 8+6*n-(3*n-1)*int(direct)
        elif kind=="repeat":
            count += 14+3*n-2*int(direct and w>0)
        elif kind=="fixed":
            count += n*(8-3*int(direct))
        else:
            count += 5+3*n
        if bounded and mode=="mixed":
            count += 2
        at += n
        require((at==m)==(lo==hi),"stream termination")
    require(count==plan["scan"], "instruction reconstruction")
    stats.update(loads=loads,read_B=8*reads)
    return stats


def exhaustive(rows, deg, upper, bounded, direct):
    """Independent small-instance recursion, trying every legal run and width."""
    from functools import lru_cache
    widths = (2,3,4,8) if bounded else range(1,9)
    m = len(rows)
    extra = 2*int(bounded)
    @lru_cache(None)
    def visit(i):
        if i==m:
            return 0
        t = deg[i]
        number = PLAIN[t]+extra+visit(i+1)
        for j in range(i+1,min(i+255,m)+1):
            n = j-i
            if n<=4:
                for w in widths:
                    if max(deg[i:j])<=w<=min(upper[i:j]):
                        number = min(number,8+n*(6+WORDS[w])+extra-(3*n-1)*direct+visit(j))
            if n>=2 and t<=8 and (not bounded or t==0) and len(set(rows[i:j]))==1:
                number = min(number,14+WORDS[t]+3*n+extra-2*(direct and t>0)+visit(j))
        return number
    best = sum(PLAIN[t] for t in deg)
    if max(deg)==0:
        best = min(best,5+3*m)
    for w in range(1,9):
        if max(deg)<=w<=min(upper):
            best = min(best,m*(8+WORDS[w]-3*direct))
    return best if max(deg)==128 else min(best,visit(0))


def edges():
    rng = Random(12842)
    # Mix all residue classes, repeated empty rows, the two upper bounds,
    # and matrices large enough to cross 255-row run boundaries.
    for i in range(256):
        rows = []
        for _ in range(rng.randrange(1,16)):
            rows.append(rows[-1] if rows and rng.randrange(2) else rng.randrange(32))
        deg = [t if t<14 else 0 for t in rows]
        upper = [0 if t==0 else t+rng.randrange(6) for t in deg]
        bounded,direct = bool(i&1),bool(i&2)
        got = solve(rows,deg,upper,bounded=bounded,direct=direct)
        require(got["scan"]==exhaustive(rows,deg,upper,bounded,direct),"short DP")
    def specimen(order):
        rows = [(1<<t)-1 for t in order]
        flip = sum(1<<i for i in range(0,128,3))
        rhs = bytes([128,127,3,255])*128
        expected = b"".join(struct.pack("<4i",-128*n,127*n,3*n,-n)
                            for n in ((r^flip).bit_count() for r in rows))
        return dict(deg=order,weights=order,rows=rows,targets=rows,flip=flip,m=len(rows),
                    rhs=rhs,expected=expected,masks=[],pairs=[])
    for order in (list(range(129)),list(range(128)),[0],[1],[8],[8]*256,
                  [0]*256+[8]*513+[127]+[4]*10+[0]*2, [4,3,2,1]*3):
        f = specimen(order)
        for bounded in (True,False):
            for direct in (True,False):
                p = solve(f["rows"],order,order,bounded=bounded,direct=direct)
                check_stream(f,p,encode(f,p,bounded,direct=direct),bounded,direct)
    # Open the last of 127 nested parents, including shifted ID 255.
    f = specimen([128])
    f["pairs"] = [(0,1)]+[(j+1,127+j) for j in range(1,127)]
    f["masks"] = [(1<<x)|(1<<y) for x,y in f["pairs"]]
    f["deg"], f["rows"] = [1],[1<<254]
    require(terms(f["targets"][0],f["masks"])==1<<254, "deep tree")
    for w in range(1,9):
        p = dict(mode="fixed",width=w,payload=w,scan=5+WORDS[w])
        data = encode(f,p,direct=True)
        require(w!=1 or data==b"\xff", "shifted last label")
        check_stream(f,p,data,direct=True)
    # An occupied dictionary with a nonzero origin needs a separate
    # zero after the initial value. Exercise exact signed extremes.
    f = specimen([1]*128+[0])
    f.update(rows=[1<<i for i in range(128)]+[0],flip=(1<<128)-1,d=0)
    f["targets"] = f["rows"]
    f["expected"] = struct.pack("<4i",-16256,16129,381,-127)*128+struct.pack("<4i",-16384,16256,384,-128)
    require(zero_slot(f)==(129,8,4),"separate zero slot")
    p = dict(mode="fixed",width=1,payload=129,scan=129*13)
    check_stream(f,p,encode(f,p,pad_id=129),pad_id=129)
    f.update(rows=[1<<i for i in range(255)],d=127)
    require(zero_slot(f)==(None,0,0),"no separate zero slot")
    for bounded in (True,False):
        widths = (2,3,4,8) if bounded else range(1,9)
        for kind in ("strip","repeat"):
            for w in widths if kind=="strip" else range(1 if bounded else 9):
                for n in range(1,5) if kind=="strip" else (2,255):
                    f = specimen([w]*n)
                    prefix = 1 if kind=="strip" else 2
                    copies = n if kind=="strip" else 1
                    scan = 8+n*(6+WORDS[w]) if kind=="strip" else 14+WORDS[w]+3*n
                    p = dict(mode="mixed",segments=[(0,n,kind,w)],payload=prefix+w*copies,
                             scan=scan+2*bounded)
                    data = encode(f,p,bounded)
                    check_stream(f,p,data,bounded)
                    for broken in (data[1:],data+b"\xff",data+b"\x81",b"\x01\xde",data+b"\x00"):
                        try:
                            check_stream(f,p,broken,bounded)
                        except ValueError:
                            continue
                        raise ValueError("malformed stream")


def zero_slot(f):
    """(label, extra work bytes, setup per product) under 2048 bytes."""
    d = f["d"]
    if not f["flip"]:
        return 128+d,0,0
    active = 0
    for r in f["rows"]:
        active |= r
    for j in range(128+d):
        if not active>>j&1:
            return j,0,4
    return (129+d,8,4) if d<127 else (None,0,0)


def evaluate(f, check):
    rows,deg,upper = f["rows"],f["deg"],f["weights"]
    p = solve(rows,deg,upper)
    a = summary(f,p)
    k,d,m = f["k"],f["d"],f["m"]
    no_open = solve(rows,deg,deg)
    no_repeat = solve(rows,deg,upper,repeats=False)
    limit = solve(rows,deg,upper,bounded=True)
    direct = solve(rows,deg,upper,direct=True)
    extra = (6*(128+d)+4) if f["flip"] else 0
    wide = direct["scan"]+extra < p["scan"]
    pad_id,add_bytes,add_work = zero_slot(f)
    if pad_id is not None:
        zero = solve(rows,deg,[max(8,t) for t in deg])
        use_zero = zero["scan"]+add_work<no_open["scan"]
    else:
        use_zero = False
    a.update(case=f["case"],k=k,setup=f["setup"],no_open=k+no_open["scan"],
             no_repeat=k+no_repeat["scan"],bounded=k+limit["scan"],
             zero=k+(zero["scan"]+add_work if use_zero else no_open["scan"]),
             zero_extra_B=add_bytes if use_zero else 0,zero_used=use_zero,
             zero_left=a["base_left"]-m-f["terms"]+(zero if use_zero else no_open)["payload"],
             narrow=k+direct["scan"] if not f["flip"] else a["full"],
             wide=k+direct["scan"]+extra if wide else a["full"],
             wide_extra=extra if wide else 0,wide_table=a["work"]+(8*(128+d) if wide and extra else 0))
    if check:
        stats = check_stream(f,p,encode(f,p))
        a.update(stats)
        if wide:
            check_stream(f,direct,encode(f,direct,direct=True),direct=True)
        if use_zero:
            check_stream(f,zero,encode(f,zero,pad_id=pad_id),pad_id=pad_id)
        require(a["work"]<=2048 and a["wide_table"]<=4096 and
                a["work"]+a["zero_extra_B"]<=2048, "work table")
    return a


def report(group, values, check):
    def total(key):
        return sum(v.get(key,0) for v in values)
    def compare(old,new):
        ratios = [v[old]/v[new] for v in values]
        return (round(median(ratios),6),sum(x>1 for x in ratios),
                sum(x==1 for x in ratios),sum(x<1 for x in ratios))
    print(group,len(values),"m",total("m"),Counter(v["mode"] for v in values))
    print("totals", {k:total(k) for k in ("early","tail7","tail5","full","jump","anchored",
          "k","setup","jump_setup","build_read","work","base_left",
          "left","no_open","no_repeat","bounded","zero","zero_left","zero_used","narrow","wide","wide_extra")})
    for key in ("early","tail7","tail5","no_open","no_repeat","zero"):
        print(key,"/ full",compare(key,"full"))
    for key in ("bounded","narrow","wide"):
        print("tail5 /",key,compare("tail5",key))
    print("jump / anchored",compare("jump","anchored"))
    print("wide charged",sum(bool(v["wide_extra"]) for v in values),
          "narrow / wide",compare("narrow","wide"),"max table",max(v["wide_table"] for v in values))
    print("break-even extra S per row", [round((total("tail5")-total("full"))*r/total("m"),3)
                                          for r in (1,16,128)])
    if check:
        print("traffic", {k:total(k) for k in ("terms","loads","headers","plain","strip","repeat",
                                              "constant","fixed","opened","read_B")})


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",help="simulate stored streams and signed outputs")
    cli.add_argument("--cases",action="store_true",help="include individual cases")
    cli.add_argument("--edges",action="store_true",help="only run synthetic checks, no fixture files")
    opts = cli.parse_args()
    if opts.check or opts.edges:
        edges()
        print("edge checks passed")
    if not opts.edges:
        groups = defaultdict(list)
        for f in inputs():
            v = evaluate(f,opts.check)
            if opts.cases:
                print(v)
            groups[v["group"]].append(v)
            groups["all"].append(v)
        require([len(groups[g]) for g in ("public","columns","piece","other","all")]==[14,7,12,9,42],
                "group sizes")
        for group in ("public","columns","piece","other","all"):
            report(group,groups[group],opts.check)
