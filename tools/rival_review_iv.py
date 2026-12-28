"""Compare fixed center recipes with length-bucketed reads on ARM1176.

All new counts are analytical; this script only reads local files. --fixtures
checks the packed streams against each of the original binary matrices.
--join imports results from the other designs with matching input keys.
"""
from argparse import ArgumentParser
from collections import defaultdict
from csv import DictReader
from hashlib import sha256
from pathlib import Path
from statistics import median

ROOT = Path(__file__).resolve().parents[1]
BIAS = ROOT / "results/row-order/bias"
RAW = ROOT / "build/row-groups-inputs"


def require(x, msg):
    if not x:
        raise ValueError(msg)


def read(filename):
    with (BIAS / filename).open() as f:
        return list(DictReader(f))


def fixed(d):
    return 1607+14*d if d else 1586


def measures(lengths):
    return (sum(lengths), sum(n//4 for n in lengths),
            sum(n%4 for n in lengths), sum(n%2 for n in lengths))


def score(t, z=5):
    return 19*(t//4)+z*(t%4)


def center(frame, rec):
    """Encode with the saved positive pair order. Verify every coefficient."""
    m = int(rec["m"])
    end = 64+128*m
    require(sha256(frame[64:end+512]).hexdigest()==rec["inputs"], "input digest")
    at = end+512+((16*m+31)&~31)+2*272
    recipe = frame[at:at+272]
    d = recipe[0]
    base = int.from_bytes(recipe[2:18],"little")
    require(recipe[1] == 0 and d <= 127, "center")
    coeff = [0]+[1<<i for i in range(128)]
    updates = []
    for i in range(d):
        x,y = recipe[18+2*i:20+2*i]
        require(x < y < 128+i,"positive pair")
        mask = (1<<x)|(1<<y)
        updates.append((mask, mask|(1<<(128+i))))
        require(not coeff[x+1] & coeff[y+1],"overlapping columns")
        coeff.append(coeff[x+1] | coeff[y+1])
    chars = frame[64:end].translate(bytes([48,49])+bytes([63])*254)
    require(63 not in chars, "invalid A")
    cache = {}
    keys, rows = [], []
    for start in range(0,len(chars),128):
        x = int(chars[start:start+128][::-1],2)
        keys.append(x)
        if x not in cache:
            v = x^base
            for mask,update in updates:
                if mask & v == mask:
                    v ^= update
            out = bytearray()
            covered = 0
            while v:
                j = (v & -v).bit_length()
                require(not covered & coeff[j], "duplicate coefficient")
                covered |= coeff[j]
                out.append(j)
                v &= v-1
            require(covered ^ base == x, "coefficient")
            cache[x] = bytes(out)
        rows.append(cache[x])
    return d,keys,rows,coeff[1:]


def bucket(rows, repeat=False):
    """Forward stream of aligned quartets. Read the byte stream backwards."""
    words, info = bytearray(), bytearray()
    for start in range(0,len(rows),256):
        by_length = defaultdict(list)
        tile = rows[start:start+256]
        if repeat:
            groups = defaultdict(list)
            for pos,row in enumerate(tile):
                groups[row].append(pos)
            for row,positions in groups.items():
                by_length[len(row)].append((row,positions))
        else:
            for pos,row in enumerate(tile):
                by_length[len(row)].append((row,[pos]))
        info.append(len(by_length))
        for t,items in sorted(by_length.items()):
            require(0 <= t <= 128, "length")
            info.extend((t,len(items)-1))
            cut = t & ~3
            for data,positions in items:
                words.extend(data[:cut])
                info.extend(data[cut:])
                if repeat:
                    info.append(len(positions)-1)
                info.extend(positions)
    return bytes(words + info[::-1])


def unpack(data, m, repeat=False):
    """Symbolic check of the two jump targets and the packed group counter."""
    front,end = 0,len(data)
    result = [None]*m
    def byte():
        nonlocal end
        require(front<end, "byte underflow")
        end -= 1
        return data[end]

    for i in range(0,m,256):
        live = byte()
        require(1 <= live <= 129, "class count")
        for _ in range(live):
            t = byte()
            n_minus_one = byte()
            require(t <= 128, "invalid length")
            code = 131-t
            skip = (code & ~3)*17
            packed = 64*n_minus_one + 20*(code & 3)
            while packed >= 0:
                require(skip%68==0 and 0<=skip<=2176, "quartet jump")
                q = 32-skip//68
                tail = packed & 60
                require(tail in (0,20,40,60), "tail jump")
                r = 3-tail//20
                require(4*q+r==t and front%4==0 and front+4*q <= end,"word bounds")
                row = data[front:front+4*q]
                front += 4*q
                row += bytes(byte() for _ in range(r))
                count = byte()+1 if repeat else 1
                for _ in range(count):
                    pos = i+byte()
                    require(pos<m and result[pos] is None, "destination")
                    result[pos] = row
                packed -= 64
    require(front==end and all(v is not None for v in result),"stream boundary")
    return result


def classes(rows, lengths):
    """Sufficient statistics. Equal binary inputs have identical encodings."""
    groups = distinct = unique_terms = unique_words = unique_tail = 0
    for j in range(0,len(rows),256):
        index = {}
        for x,t in zip(rows[j:j+256],lengths[j:j+256]):
            require(t==index.setdefault(x,t),"inconsistent duplicate")
        groups += len(set(index.values()))
        distinct += len(index)
        u,q,r,_ = measures(index.values())
        unique_terms += u
        unique_words += q
        unique_tail += r
    return groups,distinct,unique_terms,unique_words,unique_tail


def costs(rows, lengths, d, extra=0, decode=0):
    """decode is the incremental cost of loading one row-specific origin."""
    m = len(rows)
    tiles = (m+255)//256
    terms,q,r,odd = measures(lengths)
    g,u,ut,uq,ur = classes(rows,lengths)
    setup = fixed(d)+extra
    # Each orientation selector needs a byte, even for the unshifted bias.
    h = int(decode != 0)
    tailcost = setup+(13+decode)*m+19*q+5*r
    bucketcost = setup+(12+decode)*m+17*q+5*r+(18+decode)*g+5*tiles
    repcost = setup+(10+decode)*u+5*m+17*uq+5*ur+(18+decode)*g+5*tiles
    size = terms+(1+h)*m
    return dict(g=g,u=u,t=terms,q=q,r=r,odd=odd,ut=ut,uq=uq,ur=ur,
                five=tailcost, seven=tailcost+2*r, sorted=bucketcost, repeat=repcost,
                raw=size, bucket_bytes=size+2*g+tiles,
                repeat_bytes=ut+(1+h)*u+m+2*g+tiles)




def entry(t,w):
    """Coding of t. Width 4 has 8-bit IDs, width 3 has 9-bit IDs."""
    require(w in (3,4) and 0<=t<=128,"packed length")
    if t==0:
        return 171 if w==3 else 128
    q,r = divmod(t-1,w)
    return 4*(127//w-q)+w-1-r


def pack_words(rows,w):
    bits = 12-w
    data,info = bytearray(),bytearray()
    for start in range(0,len(rows),256):
        by_length = defaultdict(list)
        for j,row in enumerate(rows[start:start+256]):
            by_length[len(row)].append((j,row))
        info.append(len(by_length))
        for t,items in sorted(by_length.items()):
            info.extend((entry(t,w),len(items)-1))
            for pos,row in items:
                if w==4 and t<=2:
                    info.extend(row)
                    info.append(pos)
                    continue
                if t==0 or t>=w:
                    info.append(pos)
                slots = [0]*(-t%w)+list(row)
                if 0<t<w:
                    slots[0] = pos  # Unused low byte of a short word.
                for i in range(0,len(slots),w):
                    word = sum(slots[i+j]<<(bits*j) for j in range(w))
                    data.extend(word.to_bytes(4,"little"))
    return bytes(data+info[::-1])


def unpack_words(data,m,w):
    """Check every PC in the suffix and restore destinations in input order."""
    lo,hi = 0,len(data)
    result = [None]*m
    bits = 12-w
    stride = 4*w+1
    last = 4*w+stride*(127//w)
    stop = entry(0,w)
    def byte():
        nonlocal hi
        require(lo<hi,"packed byte overrun")
        hi -= 1
        return data[hi]

    def word():
        nonlocal lo
        require(lo%4==0 and lo+4<=hi,"packed word overrun")
        lo += 4
        return int.from_bytes(data[lo-4:lo],"little")

    for start in range(0,m,256):
        live = byte()
        require(1<=live<=129,"packed classes")
        for _ in range(live):
            h,n = byte(),byte()
            if w==3:
                require(h==stop or (1<=h<stop and h%4!=3),"triad code")
                jump = 13*(h&~3)+16*(h&3)
            else:
                require(h<=stop,"quartet code")
                jump = 16*h+(h&~3)
            for _ in range(n+1):
                if h==stop:
                    row,pos = [],byte()
                elif w==4 and h>=126:
                    row,pos = [byte() for _ in range(128-h)],byte()
                else:
                    pc = jump//4
                    val = word()
                    row = []
                    require(jump%4==0 and 0<=pc<last,"entry")
                    while pc<last:
                        if pc<4*w:
                            require(pc%4==0,"first slot")
                            slot = pc//4
                        else:
                            step = (pc-4*w)%stride
                            if step==0:
                                val = word()
                                pc += 1
                                continue
                            require(step%4==1,"branch into a slot")
                            slot = (step-1)//4
                        off = ((val<<3)>>(bits*slot)) & ((1<<bits)-1)*8
                        require(8<=off<8*(1<<bits) and off%8==0,"table address")
                        row.append(off//8)
                        pc += 4
                    require(pc==last and entry(len(row),w)==h,"wrong exit")
                    pos = (val&255) if len(row)<w else byte()
                idx = start+pos
                require(idx<m and result[idx] is None,"packed destination")
                result[idx] = row
    require(lo==hi and all(r is not None for r in result),"stream boundary")
    return result


def packed_stats(rows,w,d):
    m = len(rows)
    lengths = list(map(len,rows))
    t = sum(lengths)
    tiles = (m+255)//256
    classes = [v for i in range(0,m,256) for v in set(lengths[i:i+256])]
    g = len(classes)
    g0 = classes.count(0)
    gs = sum(0<v<w for v in classes)
    z = lengths.count(0)
    words = sum((v+w-1)//w for v in lengths)
    small = sum(0<v<w for v in lengths)
    body = 10*(m-z)+5*z+4*t+words+5*tiles
    size = 4*words+m-small+2*g+tiles
    if w==4:
        # A 1- or 2-item row goes in the byte stream. The second ID costs
        # an extra instruction. Charge the longest short-group branch path.
        size -= 2*lengths.count(1)+lengths.count(2)
        body += lengths.count(2)+17*g0+14*(g-g0)
    else:
        body += 17*g0+13*gs+19*(g-gs-g0)
    buf = pack_words(rows,w)
    require(len(buf)==size and unpack_words(buf,m,w)==[list(row) for row in rows],
            "packed round trip")
    return dict(ops=fixed(d)+body,left=pad((17 if w==4 else 18)+2*d)+size,
                m=m,t=t,z=z,g=g,g0=g0,gs=gs,w=words,tiles=tiles,small=small)

def extend_direct(rows,coeff):
    """Call the rival's direct extension on *our* original-order incidence sets."""
    import arbored_pairs_rival as sparse
    m = len(rows)
    size = (m+7)//8
    old = [bytearray(size) for _ in coeff]
    for i,row in enumerate(rows):
        for j in row:
            old[j-1][i//8] |= 1<<(i%8)
    occ = [int.from_bytes(data,"little") for data in old]
    extended,masks,_ = sparse.extend(occ,coeff)
    def union(ids, supports):
        parts = [0]*128
        for v,s in zip(ids,supports):
            for j in sparse.bits(s):
                require(not parts[j]&v,"extension overlap")
                parts[j] |= v
        return parts
    require(union(occ,coeff)==union(extended,masks),"extension coefficients")
    converted = [[] for _ in rows]
    indices = [tuple(sparse.bits(i)) for i in range(256)]
    for j,v in enumerate(extended,1):
        for offset,b in enumerate(v.to_bytes(size,"little")):
            for delta in indices[b]:
                converted[8*offset+delta].append(j)
    require(128<=len(masks)<=511,"dictionary limit")
    return converted,len(masks)-128


def extra_stats(rows,coeff):
    import arbored_pairs_rival as sparse
    extended,d = extend_direct(rows,coeff)
    m = len(rows)
    lengths = list(map(len,extended))
    t = sum(lengths)
    q = sum(n//3 for n in lengths)
    r = t-3*q
    short = sum(n%3!=0 for n in lengths)
    tiles = (m+255)//256
    g = sum(len(set(lengths[i:i+256])) for i in range(0,m,256))
    p = packed_stats(extended,3,d)
    require((t,q+short,g)==(p["t"],p["w"],p["g"]),"packed counts")
    raw = {"rows":m,"pairs":d,"terms":t,"left":18+2*d+2*t+m}
    sparse.tiled(raw,lengths)
    v = fixed(d)+10*m+4*t+12*g+5*tiles
    require(v==raw["tile_ops"] and g==raw["groups"],"halfword check")
    return dict(d3=d,t3=t,q3=q,r3=r,g3=g,short3=short,work3=8*(129+d),
                triple=p["ops"],triple_B=p["left"],z3=p["z"],g03=p["g0"],gs3=p["gs"],
                half=v,half_B=raw["tile_left"],half_zero=v-5*p["z"]-g+4*p["g0"],
                half_zero_B=raw["tile_left"],
                serial=fixed(d)+13*m+sum(18*(n//4)+4*(n%4) for n in lengths),
                serial_B=raw["left"])



def tile_bound(w,a=1,b=1):
    """Lower bound for a*jump - b*packed per tile before the common K."""
    diff = []
    for t in range(129):
        row = 10+4*t+(t+w-1)//w+(w==4 and t==2) if t else 5
        first = 17 if not t else 14 if w==4 else 13 if t<3 else 19
        diff.append((a*(13+score(t))-b*row, b*first))
    lo = min(v for v,_ in diff)
    penalty = sorted((max(0,f-v+lo) for v,f in diff),reverse=True)
    bound = [0]+[s*lo-5*b-sum(penalty[:s]) for s in range(1,257)]
    print("width",w,"ratio",b,a,"base",lo,"deficit",sum(penalty),
          "first positive",next((s for s,v in enumerate(bound) if v>0),None),
          "tail minimum",min(bound),"full",bound[256])
    return bound


def bounds_test():
    for w,first,n in ((4,70,27),(3,143,45)):
        lower = tile_bound(w)
        require(min(lower[first:])>0 and min(lower)+lower[256]>0,"large m")
        # Full-length examples that a majority + >10-occurrences learner can emit.
        # No column is used more than nine times, and all basis pairs are absent.
        rows = []
        start = 0
        for t in list(range(n))+[1]*(first-1-n):
            rows.append([(start+i)%128+1 for i in range(t)])
            start += t
        require((start+127)//128<=9,"no eligible pair")
        model = packed_stats(rows,w,0)
        gap = fixed(0)+sum(13+score(len(row)) for row in rows)-model["ops"]
        require(gap==lower[first-1]<=0,"short counterexample")
        print("counterexample width",w,"m",len(rows),"difference",gap)
    lower = tile_bound(4,20,21)
    residual = [2*lower[256]+lower[s]-fixed(127) for s in range(257)]
    require(residual[117]<=0 and min(residual[118:])>0 and
            3*lower[256]+min(lower)>fixed(127),"five percent threshold")
    print("20J-21P4 lower bound at m=629,630",residual[117:119])


def self_test():
    patterns = [bytes(range(1,t+1)) for t in range(129)]
    tested = 0
    for n in (1,2,127,128,129,255,256,257,509,511,512,513):
        for rows in ([b""]*n, [patterns[128]]*n,
                     [patterns[(j*17)%129] for j in range(n)],
                     [patterns[(j*j)%13] for j in range(n)]):
            lengths = list(map(len,rows))
            c = costs(rows,lengths,127)
            for repeat,key in ((False,"bucket_bytes"),(True,"repeat_bytes")):
                payload = bucket(rows,repeat)
                require(len(payload)==c[key] and unpack(payload,len(rows),repeat)==rows,
                        (n,repeat))
                tested += n
    all_lengths = [[(i*17+t)%511+1 for i in range(t)] for t in range(129)]
    for rows in (all_lengths, [[511]]*256, [[]]*256, all_lengths*3):
        packed_stats(rows,3,383)
        packed_stats([[(y-1)%255+1 for y in row] for row in rows],4,127)
    # Damaged selectors, destinations and truncated streams must not round-trip.
    for width in (3,4):
        data = bytearray(pack_words([[1]*9,[1]*9],width))
        damaged = [data[1:],data[:-1],b"\0"+data]
        bad_dest = data.copy()
        bad_dest[-5] = bad_dest[-4]
        damaged.append(bad_dest)
        legal = {entry(t,width) for t in range(129)}
        for h in range(256):
            if h in legal:
                continue
            bad = data.copy()
            bad[-2] = h
            damaged.append(bad)
        for buf in damaged:
            try:
                unpack_words(buf,2,width)
            except ValueError:
                continue
            raise ValueError("undetected packed corruption")
    print("edge-case round trips",tested,"triad codes",len(all_lengths))


def pad(n):
    return (n+3)&~3


def fixtures(join=False):
    plans = {r["case"]:r for r in read("../arbor/plans.csv") if r["method"]=="center"}
    baseline = {r["case"]:r for r in read("arm/counts.csv")
                if r["method"]=="early" and r["phase"]=="full"}
    quads = {(r["case"],r["phase"],r["method"]):r for r in read("../quads/arm/counts.csv")}
    others = {}
    if join:
        import multi_origin_rival as origins
        import row_header_rival as header
        other_heads = header.report_rows()
        others = {row[0]:row[2:] for row in origins.wide_inputs()}
        require(set(others)==set(other_heads)==set(baseline),"other inputs")
    for r in read("cases.csv"):
        x = r["case"]
        m = int(r["m"])
        d,keys,rows,coeff = center((RAW/(x+".pmm1")).read_bytes(),r)
        a = costs(keys,list(map(len,rows)),d)
        original = fixed(d)+13*m+6*a["t"]-a["odd"]
        require(original == int(baseline[x]["insns"]) and
                a["t"] == int(plans[x]["terms"]) and
                a["odd"] == int(r["tail"]) and d == int(plans[x]["pairs"]),
                (x,"baseline"))
        pre = 17+2*d
        a.update(early=original,m=m,work=8*(129+d),orig=pre+a["raw"],
                 five_B=pad(pre)+a["raw"], sorted_B=pad(pre)+a["bucket_bytes"],
                 repeat_B=pad(pre)+a["repeat_bytes"], tiles=(m+255)//256)
        p = packed_stats(rows,4,d)
        a.update(four=p["ops"],four_B=p["left"],z4=p["z"],g04=p["g0"])
        diff = 48 if d else 50
        qj = quads[x,"full","jump"]
        a.update(jump=int(qj["insns"]),jump_B=int(qj["left_B"]),
                 prep_jump=int(quads[x,"setup","jump"]["insns"]),
                 prep_early=int(quads[x,"setup","early"]["insns"]))
        require(a["jump"]==a["five"]+diff and a["jump_B"]==a["five_B"] and
                int(quads[x,"full","early"]["insns"])==original and
                int(quads[x,"full","plain"]["insns"])==a["seven"]+diff,
                (x,"quads"))
        for rep,key in ((False,"bucket_bytes"), (True,"repeat_bytes")):
            data = bucket(rows,rep)
            require(len(data)==a[key] and unpack(data,m,rep)==rows,(x,rep,"roundtrip"))
        if join:
            oh = other_heads[x]
            require(oh["m"]==m and oh["terms"]==a["t"] and
                    oh["base_left"]==a["five_B"] and oh["tail5"]==a["five"] and oh["early"]==original,(x,"row order"))
            n,stats,selected,lengths = others[x]
            require(n==m and stats["pairs"]==d and stats["work"] <= 4096,(x,"origins"))
            # A repeated row can be reused only if it chose the same origin.
            pairs = list(zip(keys,selected))
            b = costs(pairs,lengths,d,stats["extra"],stats["decode"])
            require(stats["count"]==b["five"] and stats["terms"]==b["t"],
                    (x,"origin cost"))
            prefix = stats["left"]-b["raw"]
            require(prefix>=pre and stats["header"]==prefix and
                    stats["aligned"]==pad(prefix)+b["raw"],"header")
            a.update(order=oh["full"],order_B=oh["left"],wide=b["five"],
                     wide_B=stats["aligned"],wide_work=stats["work"],
                     wide_sorted=b["sorted"],wide_sorted_B=pad(prefix)+b["bucket_bytes"],
                     wide_repeat=b["repeat"],wide_repeat_B=pad(prefix)+b["repeat_bytes"])
            a.update(extra_stats(rows,coeff))
        band = r["band"]
        if band.startswith("piece"):
            band = "pieces"
        elif band in ("iid","cloud","few"):
            band = "other"
        yield band,x,a


def report(values,detail):
    require(len(values)==42,"roster")
    join = "wide" in values[0][2]
    names = ["jump","five","sorted","repeat","four"]
    if join:
        names.extend(("order","wide","wide_sorted","wide_repeat","serial","triple","half","half_zero"))
    if detail:
        for _,x,a in values:
            print(x,"m/g/u/early",a["m"],a["g"],a["u"],a["early"],
                  " ".join(f"{k}={a[k]}" for k in names))
    for group in ("public","columns","pieces","other","all"):
        c = [a for label,_,a in values if group in ("all",label)]
        def total(k):
            return sum(a[k] for a in c)
        keys = ("m","g","u","tiles","t","q","r","early","orig","seven")
        keys += ("prep_early","prep_jump")
        if join:
            keys += ("d3","t3","q3","r3","short3","g3","z3","g03","gs3","z4","g04")
        print(group,len(c),dict((k,total(k)) for k in keys))
        setup_crossings = []
        for a in c:
            saved = a["early"]-a["jump"]
            if saved>0:
                setup_crossings.append(max(1,(a["prep_jump"]-a["prep_early"])//saved+1))
        print("strict setup crossover vs early",len(setup_crossings),
              median(setup_crossings) if setup_crossings else None,
              [sum(v<=n for v in setup_crossings) for n in (1,16,128)])
        for key in names:
            reference = "wide" if key.startswith("wide_") else "five"
            delta = total(reference)-total(key)
            cmp = [a[reference]/a[key] for a in c]
            cmp_early = [a["early"]/a[key] for a in c]
            print(key,total(key),total(key+"_B"),"vs",reference,
                  sum(v>1 for v in cmp),sum(v>1.05 for v in cmp),round(median(cmp),5),
                  "early",sum(v>1 for v in cmp_early),round(median(cmp_early),5),
                  "extra per row", [round(delta*r/total("m"),3) for r in (1,16,128)])
        if join:
            for a,b in (("sorted","order"),("repeat","order"),("wide_sorted","order"),
                        ("four","order"),("triple","serial"),("triple","wide_sorted"),("half_zero","triple"),("triple","four")):
                print(a,"vs",b,sum(row[a]<row[b] for row in c),
                      round(median(row[b]/row[a] for row in c),5),
                      "left<=",sum(row[a+"_B"]<=row[b+"_B"] for row in c))


if __name__=="__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("--fixtures",action="store_true")
    p.add_argument("--join",action="store_true")
    p.add_argument("--detail",action="store_true")
    opt = p.parse_args()
    self_test()
    bounds_test()
    if opt.fixtures or opt.join:
        report(list(fixtures(opt.join)),opt.detail)
