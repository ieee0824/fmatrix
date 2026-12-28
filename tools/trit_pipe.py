"""Exact ternary products via normalized sign tables. Static ARMv6 estimates only."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from dataclasses import dataclass
from functools import lru_cache
from itertools import product
from struct import pack, unpack_from

from trit_pilot import cases, make, require


@dataclass(frozen=True)
class Estimate:
    name: str
    left: int
    table: int
    right: int
    scan: int
    code: int
    terms: int
    groups: int = 0
    mixed: bool = False
    permuted: bool = False

    @property
    def cost(self):
        return self.right+self.scan


def number(values):
    return sum(x<<(32*j) for j,x in enumerate(values))


def lanes(z):
    out = []
    for _ in range(4):
        x = ((z+(1<<31))&0xffffffff)-(1<<31)
        require(-32768<=x<=32767,"signed halfword overflow")
        out.append(x)
        z = (z-x)>>32
    require(not z,"extra lane")
    return tuple(out)


def widths(k,cap):
    pattern = (4,) if cap==2048 else (6,5,5)
    out = []
    while k:
        w = min(k,pattern[len(out)%len(pattern)])
        out.append(w)
        k -= w
    return tuple(out)


def support(c):
    masks = [0]*c.k
    for i,row in enumerate(c.rows):
        bit = 1<<i
        for j,x in enumerate(row):
            if x:
                masks[j] |= bit
    return masks


def cluster(masks,ws):
    """Greedily minimize the exact additional reads of the current group."""
    pending = set(range(len(masks)))
    order = []
    for w in ws:
        col = min(pending)
        either = both = masks[col]
        pending.remove(col)
        order.append(col)
        for _ in range(1,w):
            col = min(pending,key=lambda j:(2*(either|masks[j]).bit_count()
                                           -(both&masks[j]).bit_count(),j))
            either |= masks[col]
            both &= masks[col]
            pending.remove(col)
            order.append(col)
    return tuple(order)


def group_terms(masks,order,ws):
    start = terms = 0
    for w in ws:
        either = both = masks[order[start]]
        for col in order[start+1:start+w]:
            either |= masks[col]
            both &= masks[col]
        terms += 2*either.bit_count()-both.bit_count()
        start += w
    return terms


@lru_cache(None)
def labels(w):
    """Gray-order position of each representative. Only the first sign is fixed."""
    return {(1,)+tuple(-1 if ((i^(i>>1))>>bit)&1 else 1 for bit in range(w-1)):i
            for i in range(1<<(w-1))}


@lru_cache(None)
def symbols(w):
    """Segments 0/1 are averaged, 2/3 are added directly. Even segments add."""
    out = {}
    for a in product((-1,0,1),repeat=w):
        signs = []
        if 0 not in a:
            signs = [(2,a)]
        elif any(a):
            signs = [(0,tuple(x if x else v for x in a)) for v in (1,-1)]
        ids = []
        restored = [0]*w
        for part,s in signs:
            normalized = tuple(s[0]*v for v in s)
            segment = part+int(s[0]<0)
            ids.append((segment,labels(w)[normalized]))
            for j,z in enumerate(normalized):
                restored[j] += s[0]*z*(2 if part else 1)
        require(restored==[2*x for x in a],"sign decomposition")
        out[a] = tuple(ids)
    return out


def gray_table(b,order,ws):
    """Start at all +, toggling a single nonleading column in every step."""
    vals = [number(v) for v in b]
    table = []
    begin = 0
    for w in ws:
        a = [vals[j] for j in order[begin:begin+w]]
        z = sum(a)
        for i in range(1<<(w-1)):
            if i:
                j = (i&-i).bit_length()
                z += (-2 if ((i^(i>>1))>>(j-1))&1 else 2)*a[j]
            table.append(z)
        for s,i in labels(w).items():
            require(table[-len(labels(w))+i]==sum(x*y for x,y in zip(a,s)),"Gray delta")
        begin += w
    return table


def right_cost(k,cap,perm):
    """Instruction positions in a width-specialized table builder."""
    def body(w):
        # Keep up to three doubled columns. If w>4 the third pair is scratch
        # for higher Gray bits, reloaded only at multiples of four.
        n = 1<<(w-1)
        keep = w-1 if w<=4 else 2
        refresh = 0 if w<=4 else (n-1)//4
        return (3+perm)*w+4*keep+1+3*(n-1)+(5+perm)*refresh

    ws = widths(k,cap)
    size = 8 if cap==2048 else 16
    loops = k//size
    period = 2 if cap==2048 else 3
    total = sum(map(body,ws))
    # ADD/LDM arguments, optional MOV count, SUBS/BNE, RET.
    executed = 3+int(bool(loops))+2*loops+total
    emitted = executed-max(0,loops-1)*(sum(map(body,ws[:period]))+2)
    return executed,emitted


def encode(c,order,ws):
    books = []
    offset = begin = 0
    for w in ws:
        books.append((order[begin:begin+w],symbols(w),offset))
        offset += 1<<(w-1)
        begin += w
    encoded = []
    mixed = False
    for row in c.rows:
        parts = [[],[],[],[]]
        for columns,book,base in books:
            for seg,label in book[tuple(row[j] for j in columns)]:
                parts[seg].append(base+label)
        mixed |= bool(parts[0] or parts[1])
        encoded.append(parts)
    if not mixed:
        return [p[2:] for p in encoded],False
    return encoded,True


def capacities(ws,mixed,d):
    g = len(ws)
    limits = (2*g,2*g,g,g) if mixed else (g,g)
    return tuple(((n+d-1)//d)*d for n in limits)


def wire(order,encoded,limits,d,perm):
    """Low: optional column order, IDs, guard. High: descending segment headers."""
    prefix = bytes(order)+bytes(-len(order)%4) if perm else b""
    lo,hi = bytearray(prefix),bytearray()
    for parts in encoded:
        for ids,limit in zip(parts,limits,strict=True):
            skip = limit-len(ids)
            if d==1:
                hi.append(skip)
                for v in ids:
                    lo.extend(pack("<H",8*v))
            else:
                # Byte address of the first live extraction. A 4-byte read
                # follows each d-th ID, including the last ID of a segment.
                hi.extend(pack(">H",4*(4*skip+skip//d)))
                padded = [0]*(-len(ids)%d)+ids
                for j in range(0,len(padded),d):
                    word = sum(v<<(s*(8 if d==4 else 9)) for s,v in enumerate(padded[j:j+d]))
                    lo.extend(pack("<I",word))
    lo.extend(bytes(2 if d==1 else 4))
    return bytes(lo+hi[::-1])


def check_wire(c,raw,table,limits,d,perm):
    """Interpret the two cursors and all output rows, without the chosen IDs."""
    lo,hi = ((c.k+3)&~3 if perm else 0),len(raw)
    bits = 8 if d==4 else 9
    mask = (1<<bits)-1
    loads = terms = 0
    disp = {n:{4*(4*s+s//d):s for s in range(n+1)} for n in limits}
    if d==1:
        word = unpack_from("<H",raw,lo)[0]
        lo += 2
    else:
        word = unpack_from("<I",raw,lo)[0]
        lo += 4
    for wanted in c.expected:
        v = 0
        for i,n in enumerate(limits):
            if d==1:
                hi -= 1
                skip = raw[hi]
            else:
                hi -= 2
                skip = disp[n][unpack_from("<H",raw,hi)[0]]
            require(0<=skip<=n,"computed entry")
            terms += n-skip
            for slot in range(skip,n):
                if d==1:
                    require(not word%8,"alignment")
                    idx = word>>3
                    word = unpack_from("<H",raw,lo)[0]
                    lo += 2
                else:
                    idx = (word>>((slot%d)*bits))&mask
                    if slot%d==d-1:
                        word = unpack_from("<I",raw,lo)[0]
                        lo += 4
                        loads += 1
                v += -table[idx] if i&1 else table[idx]
            if i==1 and len(limits)==4:
                require(not any(x&1 for x in lanes(v)),"odd mixed sum")
                v //= 2
        require(lanes(v)==wanted and lo<=hi,"decoded product or boundary")
    require(lo==hi and not word,"final guard")
    return terms,loads


def trial(c,cap,masks,perm):
    ws = widths(c.k,cap)
    order = cluster(masks,ws) if perm else tuple(range(c.k))
    table = gray_table(c.b,order,ws)
    encoded,mixed = encode(c,order,ws)
    expected_terms = group_terms(masks,order,ws)
    work = 8*len(table)
    require(work<=cap,"right budget")
    setup,builder = right_cost(c.k,cap,perm)
    for d in (1,4 if cap==2048 else 3):
        limits = capacities(ws,mixed,d)
        raw = wire(order,encoded,limits,d,perm)
        require(not perm or tuple(raw[:c.k])==order,"permutation prefix")
        terms,loads = check_wire(c,raw,table,limits,d,perm)
        require(terms==expected_terms,"support price")
        initial = 5+int(mixed)+2*(d!=1)
        row = 19 if mixed else 13
        scan = initial+row*c.m+4*terms+loads
        payload = (2*terms+2 if d==1 else 4*loads+4)
        meta = (1 if d==1 else 2)*len(limits)*c.m
        require(len(raw)==payload+meta+(((c.k+3)&~3) if perm else 0),"left count")
        slots = sum(limits)
        code = 4*(builder+initial+row+len(limits)+4*slots+(slots//d if d>1 else 0))
        label = ("half" if d==1 else "packed")+str(cap//1024)+("-order" if perm else "")
        yield Estimate(label,len(raw),work,setup,scan,code,terms,len(ws),mixed,perm)


def controls(c):
    """Signed CSR from the raw B and two unrolled SMLAD layouts, in output order."""
    negpos = bytearray()
    tags = bytearray()
    vals = tuple(map(number,c.b))
    padded = (c.k+3)&~3
    pairs = padded//2
    right = c.b+((0,0,0,0),)*(padded-c.k)
    # Packed right words hold the two signed halfwords for a destination.
    right_pair = tuple(tuple((a&65535)|((b&65535)<<16) for a,b in zip(right[i],right[i+1]))
                       for i in range(0,padded,2))
    ab = bytearray()
    ah = bytearray()
    for row in c.rows:
        for s in (-1,1):
            start = len(negpos)
            negpos.extend(i for i,x in enumerate(row) if x==s)
            tags.append(c.k-(len(negpos)-start))
        a = row+(0,)*(padded-c.k)
        ah.extend(pack("<%dh"%padded,*a))
        for i in range(0,padded,4):
            ab.extend((a[i]&255,a[i+2]&255,a[i+1]&255,a[i+3]&255))
    raw = negpos+tags[::-1]
    lo,hi = 0,len(raw)
    for j,want in enumerate(c.expected):
        value = 0
        for s in (-1,1):
            hi -= 1
            stop = lo+c.k-raw[hi]
            value += sum(vals[i] for i in raw[lo:stop])
            lo = stop
            value *= s
        require(lanes(value)==want,"CSR direct")
        output = [0]*4
        for i,r in enumerate(right_pair):
            x,y = unpack_from("<hh",ah,2*j*padded+4*i)
            start = j*padded+4*(i//2)+(i&1)
            require(x==(ab[start]^128)-128 and y==(ab[start+2]^128)-128,"SXTB16")
            for l,v in enumerate(r):
                output[l] += x*(((v&65535)^32768)-32768)+y*(((v>>16)^32768)-32768)
        require(tuple(output)==want,"SMLAD")
    require(lo==hi,"CSR cursor")
    yield Estimate("raw",len(raw),0,0,5+15*c.m+4*lo,4*(5+15+2+8*c.k),lo)
    # Straight-line bodies for the given k. Pad B by signed zero rows only
    # through the next multiple of 4, never by reading beyond the source.
    loops = c.k//8
    odd = (padded-c.k+1)//2
    right_cost = 3+int(bool(loops))+2*loops+8*pairs+odd
    builder = right_cost-max(0,loops-1)*34
    for name,left,row in (("mac8",ab,9+13*padded//4),("mac16",ah,8+6*pairs)):
        yield Estimate(name,len(left),16*pairs,right_cost,4+c.m*row,
                       4*(builder+4+row),padded*c.m)


def estimates(c):
    """Return per-layout charges, without adding any hypothetical fallback path."""
    out = list(controls(c))
    masks = support(c)
    for cap in (2048,4096):
        for perm in (False,True):
            out.extend(trial(c,cap,masks,perm))
    return {q.name:q for q in out}


def singleton(c,cap,masks,perm,threshold):
    """Optional variant. The upper cursor also supplies raw column numbers.

    Compute the mixed contribution with opposite sign. Then add both kinds
    of negative item, negate the whole accumulator, and add positive items.
    Two raw terms can replace two table lookups at the same instruction count.
    """
    require(threshold in (1,2),"raw threshold")
    ws = widths(c.k,cap)
    order = cluster(masks,ws) if perm else tuple(range(c.k))
    table = gray_table(c.b,order,ws)
    vals = tuple(map(number,c.b))
    groups = []
    start = base = 0
    for w in ws:
        groups.append((order[start:start+w],symbols(w),base))
        start += w
        base += 1<<(w-1)
    # Parts 0/1 are inverted mixed, 2/3 are direct negative and raw
    # negative, 4/5 are raw positive and direct positive.
    g = len(ws)
    limits = (2*g,2*g,g,threshold*g,threshold*g,g)
    lo = bytearray(bytes(order)+bytes(-c.k%4) if perm else b"")
    hi = bytearray()
    mixed = False
    singles = 0
    for row in c.rows:
        parts = [[],[],[],[],[],[]]
        for cols,book,start in groups:
            a = tuple(row[j] for j in cols)
            n = len(a)-a.count(0)
            if n<len(a) and 0<n<=threshold:
                singles += n==1
                for j,x in zip(cols,a):
                    if x:
                        parts[3+int(x>0)].append(j)
            else:
                for seg,label in book[a]:
                    parts[(1,0,5,2)[seg]].append(start+label)
        mixed |= bool(parts[0] or parts[1])
        for i,part in enumerate(parts):
            hi.append(limits[i]-len(part))
            if i in (3,4):
                hi.extend(part)
            else:
                for v in part:
                    lo.extend(pack("<H",8*v))
    # Always keep six headings until we know which entries are reachable.
    # If no mixed blocks remain, strip both empty headings for every row.
    if not mixed:
        cur = 0
        slim = bytearray()
        for _ in c.rows:
            cur += 2
            for i in range(2,6):
                size = 1+(limits[i]-hi[cur] if i in (3,4) else 0)
                slim.extend(hi[cur:cur+size])
                cur += size
        require(cur==len(hi),"raw header compaction")
        hi = slim
    data = bytes(lo+b"\0\0"+hi[::-1])
    prefix = (c.k+3)&~3 if perm else 0
    require(not perm or tuple(data[:c.k])==order,"raw order")
    cur,top = prefix+2,len(data)
    word = unpack_from("<H",data,prefix)[0]
    table_terms = raw_terms = 0
    first = 0 if mixed else 2
    for want in c.expected:
        z = 0
        for i in range(first,6):
            top -= 1
            n = limits[i]-data[top]
            require(0<=n<=limits[i],"raw dispatch")
            if i in (3,4):
                for _ in range(n):
                    top -= 1
                    z += vals[data[top]]
                raw_terms += n
            else:
                for _ in range(n):
                    require(not word%8,"raw table address")
                    z += -table[word//8] if i==1 else table[word//8]
                    word = unpack_from("<H",data,cur)[0]
                    cur += 2
                table_terms += n
            if i==1:
                require(not any(x&1 for x in lanes(z)),"raw odd mixed sum")
                z //= 2
            if i==3:
                z = -z
        require(lanes(z)==want and cur<=top,"raw fallback product")
    require(cur==top and not word,"raw guard")
    terms = table_terms+raw_terms
    require(terms==group_terms(masks,order,ws)-singles,"raw support correction")
    require(len(data)==prefix+2+2*table_terms+raw_terms+(6-first)*c.m,"raw size")
    setup,builder = right_cost(c.k,cap,perm)
    row = 19+6*int(mixed)
    code = 4*(builder+6+row+6-first+4*sum(limits[first:]))
    name = ("one" if threshold==1 else "two")+str(cap//1024)+("-order" if perm else "")
    return Estimate(name,len(data),len(table)*8,setup,6+row*c.m+4*terms,code,
                    terms,g,mixed,perm)


def fallbacks(c):
    masks = support(c)
    return [singleton(c,cap,masks,perm,t) for cap in (2048,4096)
            for perm in (False,True) for t in (1,2)]


def small():
    for w in range(1,7):
        require(len(symbols(w))==3**w and len(labels(w))==1<<(w-1),"coverage")
    for k in (1,2,3,4,5,6,7,11,15,16,17,63,125,126,127,128):
        rows = [(v,)*k for v in (-1,0,1)]
        rows += [tuple(((i+j)%3)-1 for i in range(k)) for j in range(3)]
        rows += [(-1,)*(k-1)+(0,),(0,)+(-1,)*(k-1)]
        c = make("edges","edges",rows,143+k)
        estimates(c)
        estimates(make("sign","edges",rows[:3],343+k))
        fallbacks(c)
        fallbacks(make("rare","edges",rows[:3]+[(1,)+(0,)*(k-1)],543+k))
    # For 128 columns, no distribution of one representative per sign
    # class can improve on 32 and 24 groups at these capacities.
    for cap in (2048,4096):
        n = len(widths(128,cap))
        for g in (n-1,n):
            s,r = divmod(128,g)
            minimum = (g-r)*(1<<(s-1))+r*(1<<s)
            require((minimum*8<=cap)==(g==n),"convex width budget")


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--verbose",action="store_true")
    ap.add_argument("--edges",action="store_true",help="only run finite and boundary checks")
    ap.add_argument("--single",action="store_true",help="include raw single/pair escapes in selection")
    args = ap.parse_args()
    small()
    if args.edges:
        print("all sign classes, ternary patterns and irregular widths OK")
        return
    totals = defaultdict(Counter)
    count = 0
    for c in cases():
        count += 1
        charges = estimates(c)
        if args.single:
            charges.update((p.name,p) for p in fallbacks(c))
        choices = list(charges.values())
        for cap in (2048,4096):
            allowed = [p for p in charges.values() if p.table<=cap]
            p = min(allowed,key=lambda x:(x.cost,x.left))
            choices.append(Estimate("best"+str(cap//1024),p.left,p.table,p.right,p.scan,
                                    p.code,p.terms,p.groups,p.mixed,p.permuted))
        for p in choices:
            for group in (c.band,"all"):
                q = totals[group,p.name]
                q.update(left=p.left,right=p.right,scan=p.scan,cost=p.cost,terms=p.terms,
                         wins_raw=p.cost<charges["raw"].cost,wins_mac=p.cost<charges["mac16"].cost)
                q["code"] = max(q["code"],p.code)
                q["work"] = max(q["work"],p.table)
            if args.verbose:
                print("case",c.name,p)
    require(count==26,"cases")
    print("band method left work right scan cost terms code_max wins_raw wins_mac")
    for (band,name),q in sorted(totals.items()):
        print(band,name,*(q[k] for k in "left work right scan cost terms code wins_raw wins_mac".split()))


if __name__=="__main__":
    main()
