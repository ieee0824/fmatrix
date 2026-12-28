"""R18. Thirty-two retained bytes per row, two work-table budgets.

All matrix inputs come from the 26 development cases or the small checks.
The A32 estimates below count instruction positions, not cycles.
"""
from argparse import ArgumentParser
from collections import Counter
from functools import lru_cache
from hashlib import sha256
from pathlib import Path
from struct import iter_unpack, pack, unpack_from

from trit_book_review import BOOK, CONTROLS, cost, grouped, rank, tables
from trit_pilot import cases, make, require

NAMES = CONTROLS+BOOK
LIMITS = (2048,4096)
FRAMES = Path(__file__).resolve().parents[1]/"build"/"row-groups-inputs"


def mask_price(m,limit):
    half = limit==2048
    build = 1348 if half else 1342
    code = 25+306*m if half else 7+298*m
    return dict(left=32*m, table=limit, terms=64*m, scan=code, right=build,
                total=build+code,passes=1+half)


def mask_verify(c):
    # Independent encoding and two-nibble reader; retain only one pass table.
    encoded = bytearray()
    for row in c.rows:
        for j in range(0,128,4):
            encoded.append(sum((1 << (h+4*(x<0))) if x else 0
                               for h,x in enumerate(row[j:j+4])))
    require(len(encoded)==32*c.m, "mask size")
    lane = (0,2,1,3)
    for batch in (16,32):
        out = [[0]*4 for _ in c.rows]
        for start in range(0,32,batch):
            work = []
            for g in range(start,start+batch):
                b = c.b[4*g:4*g+4]
                work.append([tuple(sum(b[j][k] for j in range(4) if s>>j&1)
                                   for k in lane) for s in range(16)])
            for i,row in enumerate(out):
                for h,tab in enumerate(work):
                    q = encoded[32*i+start+h]
                    p,n = q&15,q>>4
                    require(not p&n, "disjoint masks")
                    for k in range(4):
                        row[k] += tab[p][k]-tab[n][k]
        require(all(tuple(r[k] for k in lane)==v for r,v in zip(out,c.expected,strict=True)),
                "mask output")


# Full-support special case, all signs. Each pass uses a constant number
# of bits per difference. Its final group is allowed to be shorter.
def signed_build(w):
    s = min(w,3)
    return 2+5*w+2*s+3*(1<<w)+5*((1<<(w-s))-1)


@lru_cache(maxsize=None)
def traversal(widths):
    """A cyclic walk may need one extra bit. Use it if no extra word is needed."""
    g,w = len(widths),widths[0]
    straight = tuple(range(g))
    bits = w+1
    words = (g-1)//(32//bits)+1
    if g==1:
        return w,1,0,straight,False
    cyc_bits = bits+int(g>2)
    if (g-1)//(32//cyc_bits)<words:
        seq = straight[::2]+straight[1::2][::-1]
        return cyc_bits,words,0,seq,True
    return bits,words,1,straight,False


@lru_cache(maxsize=None)
def signed_passes(limit):
    """One routine for each width, a short final group using another call."""
    result = []
    for w in range(1,9):
        for tail in range(1,w+1):
            for g in range(1,129):
                n = (g-1)*w+tail
                size = 8*((g-1)*(1<<w)+(1<<tail))
                per = 32//(w+1)
                words = (g+per-1)//per
                if n>128 or size>limit or words>8:
                    break
                if g==1 and tail!=w:
                    continue
                build = (g-1)*signed_build(w)+signed_build(tail)+4*(1+(w!=tail))
                widths = (w,)*(g-1)+(tail,)
                charge = traversal(widths)[2]
                result.append((n,words,build,widths,charge))
    return tuple(result)


@lru_cache(maxsize=None)
def signed_design(m,limit):
    # Minimize (total instruction positions, retained bytes, passes, widths).
    # The first load and final promotion add 5m independently of pass count.
    dp = [dict() for _ in range(129)]
    dp[0][0] = (5*m,0,())
    for j,states in enumerate(dp[:-1]):
        for n,words,build,widths,charge in signed_passes(limit):
            if n+j>128:
                continue
            dest = dp[j+n]
            add = build+5+(4+charge+4*len(widths)+words)*m
            for prev,(score,p,path) in states.items():
                h = words+prev
                if h<=8:
                    v = score+add,p+1,path+(widths,)
                    if h not in dest or v<dest[h]:
                        dest[h] = v
    return min((score,h,p,path) for h,(score,p,path) in dp[-1].items())


def signed_price(m,path):
    total_g = terms = words = right = peak = resets = 0
    for widths in path:
        w,g = widths[0],len(widths)
        require(all(x==w for x in widths[:-1]) and 1<=widths[-1]<=w<=8,"pass shape")
        total_g += sum(widths)
        terms += g
        _,nw,charge,_,_ = traversal(widths)
        words += nw
        resets += charge
        right += 4*(1+(widths[-1]!=w))+sum(map(signed_build,widths))
        peak = max(peak,8*sum(1<<x for x in widths))
    require(total_g==128 and words<=8,"signed format")
    p = len(path)
    scan = 5*p+(4*terms+words+4*p+resets+5)*m
    return dict(left=4*m*words,table=peak,terms=terms*m,scan=scan,right=right,
                total=right+scan,passes=p,read=8*m*(p-1),write=8*m*(p+1))


def inverse_gray(q):
    x = 0
    while q:
        x ^= q
        q >>= 1
    return x


def signed_pack(rows,path):
    """Pass-major words. Each difference is from the previous vector address."""
    require(all(len(row)==128 and all(x in (-1,1) for x in row) for row in rows),
            "full support only")
    start = 0
    data = bytearray()
    for widths in path:
        bits,_,_,order,cycle = traversal(widths)
        per = 32//bits
        prev = (1<<widths[0]) if cycle else 0
        for row in rows:
            word = 0
            last = prev if cycle else 0
            for g,idx in enumerate(order):
                w = widths[idx]
                j = start+idx*widths[0]
                signs = sum((row[j+t]>0)<<t for t in range(w))
                addr = (idx<<widths[0])+inverse_gray(signs)
                delta = abs(addr-last)
                require(int(g!=0)<=delta<1<<bits,"signed positive displacement")
                word |= delta<<((g%per)*bits)
                if (g+1)%per==0 or g+1==len(widths):
                    data.extend(pack("<I",word))
                    word = 0
                last = addr
            prev = last
        start += sum(widths)
    require(start==128,"all columns")
    return bytes(data)


def signed_verify(c,path,limit):
    """Independent reflected Gray walk, byte reader, and in-place output."""
    data = signed_pack(c.rows,path)
    model = signed_price(c.m,path)
    require(len(data)==model["left"] and model["table"]<=limit,"signed storage")
    lane = (0,2,1,3)
    dst,at,j = bytearray(16*c.m),0,0
    for step,widths in enumerate(path):
        bits,_,_,seq,cycle = traversal(widths)
        per = 32//bits
        tab = []
        start = j
        for w in widths:
            cell = [-sum(t[k] for t in c.b[j:j+w]) for k in lane]
            tab.append(tuple(cell))
            for q in range(1,1<<w):
                digit = (q&-q).bit_length()-1
                s = -2 if q&(2<<digit) else 2
                for t,k in enumerate(lane):
                    cell[t] += s*c.b[j+digit][k]
                tab.append(tuple(cell))
            j += w
        cursor = (1<<widths[0]) if cycle else 0
        for i in range(c.m):
            ptr = 8*(c.m+i)
            acc = list(unpack_from("<4h",dst,ptr)) if step else [0]*4
            if not cycle:
                cursor = 0
            for g,index in enumerate(seq):
                w = widths[index]
                col = start+index*widths[0]
                base = index<<widths[0]
                if g%per==0:
                    word, = unpack_from("<I",data,at)
                    at += 4
                sign = -1 if cycle and not 1<=g<=len(widths)//2 else 1
                cursor += sign*(word&((1<<bits)-1))
                word >>= bits
                require(base<=cursor<base+(1<<w),"signed table address")
                rank0 = cursor-base
                gray = rank0^(rank0>>1)
                require(all(c.rows[i][col+h]==(2*((gray>>h)&1)-1) for h in range(w)),
                        "signed coefficient")
                for k,v in enumerate(tab[cursor]):
                    acc[k] += v
                    require(-16384<=acc[k]<=16384,"signed accumulator")
            require(not word,"word padding")
            if step+1<len(path):
                dst[ptr:ptr+8] = pack("<4h",*acc)
            else:
                require(16*(i+1)<=ptr+8,"do not overwrite next scratch row")
                dst[16*i:16*i+16] = pack("<4i",*(acc[k] for k in lane))
    require(at==len(data) and j==128 and tuple(iter_unpack("<4i",dst))==c.expected,
            "signed outputs")
    return model


def compare(c):
    out = {f"mask{cap//1024}":mask_price(c.m,cap) for cap in LIMITS}
    if all(0 not in row for row in c.rows):
        for cap in LIMITS:
            score,words,passes,path = signed_design(c.m,cap)
            v = signed_price(c.m,path)
            require(v["total"]==score and v["left"]==4*c.m*words and
                    v["passes"]==passes and v["table"]<=cap,"signed DP")
            out[f"sign{cap//1024}"] = v
    return out


def compact_frame(p,items):
    # The only optional input is the exact R16 development frame.
    case,m = p["case"],int(p["m"])
    require(case.startswith("book-") and Path(case).name==case,"frame id")
    raw = (FRAMES/(case+".pmm1")).read_bytes()
    require(sha256(raw).hexdigest()==p["frame"],"R16 frame")
    aux = raw[576+128*m+((16*m+31)&~31):]
    out = {}
    for k in NAMES:
        item = items[k]
        a = int(item["offset"])
        b = a+4*int(item["updates"])
        prog,hint = aux[a:b],aux[b:b+int(item["hints_B"])]
        for obj,field in ((prog,"program_sha"),(hint,"hint_sha")):
            require(sha256(obj).hexdigest()==item[field],"program or hint")
        out[k] = prog,hint
    return out


def bitrows(c):
    return [(sum((v>0)<<j for j,v in enumerate(row)),
             sum((v<0)<<j for j,v in enumerate(row))) for row in c.rows]


def per_row(c,items,frame):
    """Peak local record size; charge shared bytes once in the matrix limit."""
    m = c.m
    bits = bitrows(c)
    nn = [(p|n).bit_count() for p,n in bits]
    cols = [(sum((x!=0)<<j for j,x in enumerate(col)),
             sum((x<0)<<j for j,x in enumerate(col))) for col in zip(*c.rows)]
    def delta(last,row,wide):
        x,y = last[0]^row[0],last[1]^row[1]
        return (x|y).bit_count() if wide else x.bit_count()+y.bit_count()

    peaks = {}
    for key in NAMES:
        prog,hint = frame[key]
        dual = int(items[key]["dual"])
        fixed = len(prog)
        if key in ("dense","csr","raw","half","split"):
            step,header = {"dense":(0,128),"csr":(4,4),"raw":(1,2),
                           "half":(2,1),"split":(2,2)}[key]
            widths = [header+step*n for n in nn]
        elif key.startswith("ref"):
            widths = []
            for i,(d,) in enumerate(iter_unpack("<H",hint)):
                require(0<=d<=min(i,256),"distance")
                t = delta(bits[i-d],bits[i],key.endswith("4")) if d else nn[i]
                widths.append(1+(d!=0)+2*t)
        elif key.startswith("mix"):
            widths = [None]*m
            fixed += 2
            prev = (0,0)
            copy = False
            for code, in iter_unpack("<H",hint):
                j,tag = code&8191,code>>14
                require(j<m and widths[j] is None and tag<3,"position")
                if copy:
                    require(prev==bits[j] and not tag,"same row")
                    widths[j] = 2
                else:
                    src = (prev,prev[::-1],(0,0))[tag]
                    widths[j] = 3+2*delta(src,bits[j],key.endswith("4"))
                    prev = bits[j]
                copy = bool(code&8192)
            require(not copy,"route end")
        elif key.startswith("lut"):
            order = hint[4:132]
            blocks = []
            j = 0
            for w in hint[132:132+hint[0]]:
                blocks.append(sum(1<<k for k in order[j:j+w]))
                j += w
            require(j==128 and sorted(order)==list(range(128)),"block partition")
            widths = [2-dual+2*sum(bool(b&(p|n)) for b in blocks) for p,n in bits]
        else:
            # Signs are significant for a match, including a destructive update.
            lanes = cols+[(0,0)]*384
            widths = [2-dual+2*n for n in nn]
            for command, in iter_unpack("<I",prog):
                i,j,k,s = command&511,(command>>9)&511,command>>23,(command>>19)&1
                if dual:
                    i,j,k,s = i//2,j//2,k//2,j&1
                a,u = lanes[i]
                b,v = lanes[j]
                hit = a&b
                hit &= (u^v) if s else ~(u^v)
                lanes[i],lanes[j] = (a^hit,u),(b^hit,v)
                require(not lanes[k][0],"dead destination")
                lanes[k] = hit,u
                while hit:
                    lo = hit & -hit
                    widths[lo.bit_length()-1] -= 2
                    hit ^= lo
        require(len(widths)==m and min(widths)>=1 and
                sum(widths)+fixed==int(items[key]["left_B"]), "per-row bytes "+key)
        peaks[key] = max(widths)
    return peaks


def escape(c,hint):
    """Short direct/parent rows use one-byte IDs; dense rows self-identify."""
    data = bytearray()
    for i,(d,) in enumerate(iter_unpack("<H",hint)):
        row = c.rows[i]
        require(0<=d<=min(i,256),"parent")
        delta = tuple(x-y for x,y in zip(row,c.rows[i-d])) if d else row
        t = sum(map(abs,delta))
        if t+int(d>0)>31:
            for j in range(0,128,4):
                data.append(sum(1<<(h+4*(x<0)) for h,x in enumerate(row[j:j+4]) if x))
        else:
            data.append(17|((t&7)<<1)|((t&24)<<2)|((d>0)<<7))
            if d:
                data.append(d-1)
            for j,x in enumerate(delta):
                data.extend([2*j+(x<0)]*abs(x))
    at,scan,peak,nref,dense,terms = 0,4,0,0,0,0
    output = []
    for i in range(c.m):
        start = at
        tag = data[at]
        if tag & (tag>>4):
            at += 1
            t = ((tag&14)>>1)|((tag&96)>>2)
            d = 0
            if tag&128:
                d = data[at]+1
                at += 1
            require(tag&17==17 and d<=i and t+bool(d)<=31,"short marker")
            nref += bool(d)
            scan += 21+2*bool(d)+5*t
            acc = list(output[i-d]) if d else [0]*4
            row = list(c.rows[i-d]) if d else [0]*128
            ids = data[at:at+t]
            at += t
        else:
            ids = []
            for g,x in enumerate(data[at:at+32]):
                require(not x&(x>>4),"dense marker")
                for h in range(4):
                    if x&(17<<h):
                        ids.append(8*g+2*h+((x>>(4+h))&1))
            at += 32
            dense += 1
            scan += 813
            acc,row = [0]*4,[0]*128
        terms += len(ids)
        for q in ids:
            j,s = q//2,1-2*(q&1)
            row[j] += s
            require(abs(row[j])<=1,"prefix coefficient")
            for k,value in enumerate(c.b[j]):
                acc[k] += s*value
        output.append(tuple(acc))
        peak = max(peak,at-start)
        require(tuple(row)==c.rows[i] and output[-1]==c.expected[i],"escape decode")
    require(at==len(data) and peak<=32,"escape end")
    return dict(left=at,table=2048,terms=terms,scan=scan,right=616,total=616+scan,
                passes=1,peak=peak,refs=nref,dense=dense)


def reduced_bytes(c,items,base,local):
    """Ablation: keep the literal R16 updates, shorten only left references.

    Each 0..255 number is shifted by three before LDRD. A large single
    dictionary visits two 256-entry banks, each with positive and negative
    lists. Returned estimates are not R16 machine counts.
    """
    out = {}
    for k in ("half","ref2","mix2")+BOOK:
        r = items[k]
        dual,s,t,d = (int(r[field]) for field in ("dual","slots","terms","updates"))
        b = base[k]
        if b["work_B"]>2048 and (dual or k not in BOOK):
            continue
        banks = 2 if s>256 else 1
        headers = 2-dual if k in BOOK else 1
        additional = (banks-1)*2
        n = b["left_B"]-t+additional*c.m
        terms = t
        # A fifth instruction per term requires a skip multiplier of five
        # rather than a single shifted ADD to PC. Charge one ADD per list.
        # A second bank needs two lengths, two checks, two jumps and two
        # base adjustments in addition to those fifth instructions.
        lists = (headers+additional)*int(r["groups"])
        scan = b["scan"]+t+lists+8*(banks-1)*c.m
        peak = None
        if local and k in BOOK+("half",):
            peak = (local[k]-headers)//2+headers+additional
        elif local and k=="mix2":
            peak = (local[k]-3)//2+3
        elif local and k=="ref2":
            # Both possible headers have max byte count floor((peak+2)/2).
            peak = (local[k]+2)//2
        out["u8-"+k] = dict(left=n,table=b["work_B"],terms=terms,scan=scan,right=b["build"],
                            total=b["build"]+scan,passes=1,peak=peak)
    return out


def old_estimate(price,local):
    k = price["method"]
    return dict(left=price["left_B"], table=price["work_B"], total=price["total"],
                scan=price["scan"], right=price["build"], peak=local.get(k))


def covered(v,m,limit,strict):
    if v["table"]>limit or v["left"]>32*m:
        return False
    return not strict or v.get("peak",32) is not None and v.get("peak",32)<=32


def winner(prices,m,limit,strict):
    allowed = [key for key,v in prices.items() if covered(v,m,limit,strict)]
    return min(allowed, key=lambda k:(prices[k]["total"],prices[k]["left"],
                                     prices[k]["table"])) if allowed else None


def joined_panels(c):
    """Use common compare(c) APIs only when explicitly requested."""
    from trit_block_basis import compare as widths
    from trit_block_codec import compare as narrow
    from trit_block_sparse import compare as sparse
    from trit_walk_words import compare as walk
    out = compare(c)
    for provider in (widths,narrow,sparse,walk):
        for name,q in provider(c).items():
            # For the same full four-trit format prefer the counted walk
            # implementation over the independent alternative schedule.
            if name.endswith("big") or name.startswith("full4-"):
                continue
            require(name not in out and q["right"]+q["scan"]==q["total"],"common price")
            out[name] = q.copy()
    return out


def panel_families(c,items,old,local,hint):
    orig = {k:old_estimate(q,local) for k,q in old.items()}
    controls = reduced_bytes(c,items,old,local)
    new = joined_panels(c)
    any_trits = {k:v for k,v in new.items() if not k.startswith("sign")}
    built = {k:v for k,v in new.items() if k.startswith(("walk","mask","skip","tri","delta"))}
    return {"assembled":{**orig,**built},"block":any_trits,"signed":new,
            "prior+block":{**orig,**any_trits},"prior+u8":{**orig,**controls},
            "all":{**orig,**controls,**new,"escape":escape(c,hint)}}


def joined(details=False):
    ps,old = tables()
    by_case = grouped(old)
    require(len(ps)==26,"development only")
    totals = {}
    for p,c in zip(ps,cases(),strict=True):
        require(p["case"]=="book-"+c.name[5:],"case order")
        items = by_case[p["case"]]
        base = {k:cost(p,items[k]) for k in NAMES}
        frame = compact_frame(p,items)
        local = per_row(c,items,frame)
        pools = panel_families(c,items,base,local,frame["ref2"][1])
        if details:
            print("escape",c.name,pools["all"]["escape"])
        for cap in LIMITS:
            for strict in (False,True):
                for name,pool in pools.items():
                    pick = winner(pool,c.m,cap,strict)
                    k = (name,cap,strict)
                    score,wins = totals.setdefault(k,(Counter(),Counter()))
                    if pick is None:
                        require(name=="prior+u8","at least mask available")
                        continue
                    z = pool[pick]
                    score.update(cases=1,total=z["total"],left=z["left"])
                    wins.update([pick])
                    if details:
                        print("join",c.name,cap,int(strict),name,pick,z["total"],z["left"])
    for k,(score,wins) in totals.items():
        print("selected",*k,dict(score),dict(wins))


def checks():
    # Full ternary four-column domain and all sign code ranks of widths 1..8.
    from itertools import product
    small = make("mask-tiny","small",(tuple(r)*32 for r in product((-1,0,1),repeat=4)),0)
    mask_verify(small)
    first = (1,)*128
    rows = [first,first,(-1,)*15+first[15:],(-1,)*16+first[16:]]
    distances = [0,1,1,2]
    for n in range(33):
        rows.append(first[:n]+(0,)*(128-n))
        distances.append(0)
    while len(rows)<257:
        rows.append(first)
        distances.append(len(rows)-1)
    packet = escape(make("escape-edge","small",rows,1),
                    b"".join(pack("<H",d) for d in distances))
    require(packet["peak"]==32 and packet["dense"]==3 and packet["refs"]==222,
            "parent and direct escape limits")
    for w in range(1,9):
        for r in range(1<<w):
            require(inverse_gray(r^(r>>1))==r,"Gray inverse")
    for side in (-1,1):
        edge = make("sign-edge","small",[(side,)*128,(-side,)*128],1)
        require(set((v[2] for v in edge.expected))=={-16384,16384},"endpoints")
        for cap in LIMITS:
            for m in (509,4093):
                signed_verify(edge,signed_design(m,cap)[-1],cap)
    try:
        signed_pack(small.rows,signed_design(small.m,4096)[-1])
    except ValueError:
        pass
    else:
        raise AssertionError("accepted zero in an all-sign plan")
    # A matrix cap need not bound the longest row.
    require(2*5+128<=5*32 and 2+128>32,"sparse counterexample")
    for m in (1,509,4093):
        for cap in LIMITS:
            score,h,p,path = signed_design(m,cap)
            v = signed_price(m,path)
            require(v["total"]==score and v["passes"]==p and
                    v["left"]==4*h*m and h<=8 and v["table"]<=cap,"fixed path")
            print("sign",m,cap,score,h*4,p,v["right"],v["scan"],path)


def fixtures(frames=False,detail=False):
    from trit_mask_words import compare as mask_asm
    ps,old = tables()
    by_case = grouped(old)
    require(len(ps)==26,"development only")
    totals = {cap:Counter() for cap in LIMITS}
    missing = {cap:[] for cap in LIMITS}
    for p,c in zip(ps,cases(),strict=True):
        m = c.m
        require(p["case"]=="book-"+c.name[5:] and m==int(p["m"]),"development order")
        items = by_case[p["case"]]
        base = {k:cost(p,items[k]) for k in NAMES}
        local = per_row(c,items,compact_frame(p,items)) if frames else {}
        v = compare(c)
        mask_verify(c)
        for k,s in mask_asm(c).items():
            require(v[k]==s,"same mask price")
        for cap in LIMITS:
            g = totals[cap]
            s = v[f"mask{cap//1024}"]
            legal = [q for q in base.values() if q["work_B"]<=cap]
            fit = [q for q in legal if q["left_B"]<=32*m]
            strict = [q for q in fit if local.get(q["method"],0)<=32] if frames else []
            pick = min(legal,key=rank)
            orig = min(fit,key=rank) if fit else None
            a = min(strict,key=rank) if strict else None
            if not fit:
                missing[cap].append(c.name)
            require(not orig or pick==orig,"development incumbent")
            require(all(q["total"]<s["total"] for q in fit),"admissible baseline")
            raw = base["raw"]
            g.update(rows=m,price=s["total"],left=s["left"],unbounded=pick["total"],
                     unbounded_B=pick["left_B"],fit=bool(fit),strict=bool(strict),
                     same=bool(strict and orig==a),
                     hybrid=(orig or s)["total"],hybrid_B=orig["left_B"] if orig else s["left"],
                     strict_price=(a or s)["total"],strict_B=a["left_B"] if a else s["left"],
                     vs_raw_i=s["total"]<raw["total"],vs_raw_b=s["left"]<raw["left_B"],
                     vs_raw=s["total"]<raw["total"] and s["left"]<raw["left_B"],
                     vs_pick=s["total"]<pick["total"],smaller=s["left"]<pick["left_B"])
            name = f"sign{cap//1024}"
            if name in v:
                model = signed_verify(c,signed_design(m,cap)[-1],cap)
                require(v[name]==model and model["total"]<pick["total"]
                        and model["left"]<pick["left_B"],"signed model vs unconstrained")
                g.update(sign_gain=s["total"]-model["total"],sign_bytes=s["left"]-model["left"])
            if detail:
                best = lambda w: "-" if w is None else w["method"]
                print(c.name,cap,best(pick),best(orig),best(a),
                      local[orig["method"]] if frames and orig else "-",
                      pick["total"],pick["left_B"],s["total"],s["left"])
    for cap,r in totals.items():
        if not frames:
            for key in ("strict","same","strict_price","strict_B"):
                del r[key]
        print("mask",cap,dict(r))
        print("outside",cap,missing[cap])


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    parser.add_argument("--fixtures",action="store_true")
    parser.add_argument("--frames",action="store_true",help="also audit R16 physical row records")
    parser.add_argument("--detail",action="store_true")
    parser.add_argument("--joined",action="store_true",help="compare R18 providers and estimated byte references")
    opts = parser.parse_args()
    if opts.check:
        checks()
    if opts.joined:
        joined(opts.detail)
    elif opts.fixtures or opts.frames or opts.detail:
        fixtures(opts.frames,opts.detail)
    elif not opts.check:
        parser.print_help()
