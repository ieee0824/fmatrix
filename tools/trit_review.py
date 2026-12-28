"""Ternary pilot: replay the preceding result in registers, not from dst.

No benchmarks or file writes. All instruction prices are hypotheses about A32.
"""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from itertools import product
from types import SimpleNamespace
from struct import iter_unpack, pack, unpack_from

from trit_pilot import KINDS, cases, generated, make, require

# Each option defines (bytes per reference, max magnitude, +/- table).
TYPES = {"raw": (1,1,False), "signed": (2,1,True),
         "double": (2,2,False), "wide": (2,2,True)}


def masks(row):
    p = sum(1 << i for i,x in enumerate(row) if x == 1)
    n = sum(1 << i for i,x in enumerate(row) if x == -1)
    return p, n


def best(scores, available):
    """Parallel maxima in 16-bit fields. Return all tied destinations."""
    peak = 0
    for b in range(8,-1,-1):
        test = available & (scores >> b)
        if test:
            available = test
            peak |= 1 << b
    return peak, available


def route(rows, doubled, opposite=True):
    """Greedy saving over direct cost on one panel. No 2-D distance matrix."""
    data = [masks(r) for r in rows]
    n = len(data)
    ordered = sorted(range(n), key=lambda i: ((data[i][0]|data[i][1]).bit_count(),i))
    entries = defaultdict(int)
    for i, col in enumerate(ordered):
        for j,v in enumerate(rows[col]):
            if v:
                entries[j,v] |= 1 << (16*i)
    avail = ((1 << (16*n))-1)//65535
    mode = 0
    while avail:
        if mode == 0:
            options = avail
        i = ((options & -options).bit_length()-1)//16
        avail ^= 1 << (16*i)
        j = ordered[i]
        yield j, mode
        if not avail:
            return
        v = rows[j]
        same = sum(entries[k,x] for k,x in enumerate(v) if x)
        diff = sum(entries[k,-x] for k,x in enumerate(v) if x)
        a, ai = best(2*same+(diff if doubled else 0), avail)
        b, bi = best(2*diff+(same if doubled else 0), avail) if opposite else (-1,0)
        if max(a,b) <= (data[j][0]|data[j][1]).bit_count():
            mode = 0
        elif a >= b:
            options, mode = ai, 1
        else:
            options, mode = bi, -1


def plan(c, doubled, block=256, opposite=True):
    result = []
    for start in range(0,c.m,block):
        groups = defaultdict(list)
        for i in range(start,min(c.m,start+block)):
            groups[c.rows[i]].append(i)
        rows = list(groups)
        for i, mode in route(rows, doubled, opposite):
            result.append((groups[rows[i]], mode))
    return result


def packet(c, path, typ, repeated):
    """lo -> halfword positions | reversed offsets <- hi | reversed jumps."""
    unit, scale, signed = TYPES[typ]
    pos, ids, skip = bytearray(), bytearray(), bytearray()
    prev = (0,)*c.k
    for destinations, mode in path:
        row = c.rows[destinations[0]]
        for i, place in enumerate(destinations):
            require(0 <= place < 4096, "12-bit destination")
            negate = (mode == -1) if signed else (mode == 1)
            flags = (2 if mode==0 else int(negate)) if i==0 else int(not signed)
            more = repeated and i+1<len(destinations)
            pos.extend(pack("<H",place | (more<<13) | (flags<<14)))
            if repeated and i:
                continue
            if i:
                mode = 1
            bins = [[]] if signed else [[],[]]
            for j, (x,y) in enumerate(zip(prev,row,strict=True)):
                delta = y-mode*x
                if not delta:
                    continue
                size = min(scale,abs(delta))
                index = (scale*j+size-1)*(1+signed)+int(signed and delta<0)
                target = bins[0 if signed or delta<0 else 1]
                for _ in range(abs(delta)//size):
                    target.append(index)
            require(sum(map(len,bins)) <= sum(map(abs,row)) <= 128, "restart")
            for b in bins:
                skip.append(128-len(b))
                for term in b:
                    ids.extend(pack("<H",8*term) if unit==2 else bytes((term,)))
            prev = row
    if unit == 2:
        ids[0::2],ids[1::2] = ids[1::2],ids[0::2]
    return pack('<H',len(skip)) + bytes(pos + ids[::-1] + skip[::-1]), len(skip)


def replay(c, data, jumps, typ, repeated):
    """Check every output position, term, partial coefficient and signed lane."""
    unit, scale, signed = TYPES[typ]
    table = []
    for j,b in enumerate(c.b):
        for step in range(1,scale+1):
            for sign in ((1,-1) if signed else (1,)):
                table.append((j, sign*step, tuple(sign*step*x for x in b)))
    require(unpack_from('<H',data)[0]==jumps, 'jump count')
    lo, hi, end = 2, len(data)-jumps, len(data)
    seen = bytearray(c.m)
    acc = [0]*4
    coeff = [0]*c.k
    stats = Counter()
    while lo < hi:
        code = unpack_from("<H",data,lo)[0]
        stats["groups"] += 1
        if code & 32768:
            stats["reset"] += 1
            coeff = [0]*c.k
            acc = [0]*4
        elif code & 16384:
            acc = [-x for x in acc]
            coeff = [-x for x in coeff]
        for part in range(1 if signed else 2):
            if part:
                acc = [-x for x in acc]
                coeff = [-x for x in coeff]
            end -= 1
            cnt = 128-data[end]
            require(0<=cnt<=128, "jump")
            stats["terms"] += cnt
            for _ in range(cnt):
                hi -= unit
                if unit == 1:
                    offset = data[hi]
                else:
                    offset, = unpack_from("<H",data,hi)
                    require(not offset % 8, "alignment")
                    offset //= 8
                j, delta, b = table[offset]
                coeff[j] += delta
                require(abs(coeff[j])<=1, "non-ternary intermediate")
                for k in range(4):
                    acc[k] += b[k]
        while True:
            dest = unpack_from("<H",data,lo)[0]
            lo += 2
            row = dest & 4095
            require(not seen[row] and tuple(coeff)==c.rows[row] and
                    tuple(acc)==c.expected[row], "row")
            seen[row] = 1
            if not repeated or not dest & 8192:
                break
    require(all(seen) and lo == hi and end == len(data)-jumps, "coverage")
    return stats


def price(c, path, typ, verify=True):
    unit, scale, signed = TYPES[typ]
    base = 16 if signed else 20
    repeated = (base+2)*len(path)+6*(c.m-len(path)) < base*c.m
    data, jumps = packet(c,path,typ,repeated)
    g = len(path) if repeated else c.m
    t, rem = divmod(len(data)-2-jumps-2*c.m,unit)
    require(not rem and jumps==g*(2-signed), "layout")
    if verify:
        stats = replay(c,data,jumps,typ,repeated)
        require((stats["groups"],stats["terms"])==(g,t), "replay")
    # A32, eight columns per loop. One 32-bit load, two SXTB16, one
    # multi-store, two halfword ops for each extra value of a column.
    slots = scale*(1+signed) if unit==2 else 0
    right = (2+2*slots)*c.k + 2*((c.k+7)//8) + 4 if slots else 0
    scan = 8 + (base+2*repeated)*g + 6*(c.m-g) + 4*t
    return dict(left=len(data), table=8*slots*c.k, terms=t, groups=g, right=right,
                scan=scan, total=right+scan, repeated=repeated)


def own(c):
    routes = {double: plan(c,double) for double in (False,True)}
    natural = [([i],0) for i in range(c.m)]
    out = {typ:price(c,routes[scale==2],typ) for typ,(_,scale,_) in TYPES.items()}
    for double, typ in ((False,"signed"),(True,"wide")):
        trial = []
        prev = (0,)*c.k
        for i,row in enumerate(c.rows):
            def dist(s):
                return sum((x*s != y) if double else abs(x*s-y) for x,y in zip(prev,row,strict=True))
            trial.append(([i],min((0,1,-1), key=dist)))
            prev = row
        out[typ+"-input"] = price(c,trial,typ,False)
        out[typ+"-noinv"] = price(c,plan(c,double,opposite=False),typ,False)
        out[typ+"-reset"] = price(c,natural,typ,False)
    return out


def expand_state(s):
    from trit_basis import members
    z = (1<<s.height)-1
    out = [[0]*len(s.columns) for _ in range(s.m)]
    for i,bits in enumerate(s.columns):
        for j in members(bits & z):
            out[j%s.m][i] += 1
        for j in members(bits >> s.height):
            out[j%s.m][i] -= 1
    return out


def post_charge(c, s):
    """Read the state in the signed-pair format, then order its rows."""
    rows = tuple(tuple(v) for v in expand_state(s))
    route_spec = SimpleNamespace(m=c.m,rows=rows)
    path = plan(route_spec,False)
    delta = []
    prev = (0,)*len(rows[0])
    for destinations, mode in path:
        row = rows[destinations[0]]
        delta.append([y-mode*x for x,y in zip(prev,row,strict=True)])
        prev = row
    return combined(c,s,path,delta)


def combined(c,s,path,delta):
    """Read order, signed commands and halfwords; consume only serialized data."""
    head = bytearray(pack("<HH",len(s.program),len(path)))
    for x,y in s.program:
        head.extend(pack("<HH",8*x,8*y))
    pos, ids, skip = bytearray(), bytearray(), bytearray()
    for (rows, mode), steps in zip(path,delta,strict=True):
        require(sum(map(abs,steps))<=128, "overwide delta")
        for i, place in enumerate(rows):
            flags = ((2 if not mode else int(mode==1))<<14) + ((i+1<len(rows))<<13) if not i else (i+1<len(rows))<<13
            pos.extend(pack("<H",place | flags))
        for sign in (-1,1):
            words = [i for i,d in enumerate(steps) for _ in range(d*sign)]
            skip.append(128-len(words))
            for i in words:
                ids.extend(pack("<H",8*i))
    ids[0::2],ids[1::2] = ids[1::2],ids[0::2]
    data = bytes(head+pos+ids[::-1]+skip[::-1])
    table = list(c.b)
    # Add signed columns symbolically and numerically in parallel. The
    # bitsets let us separately check the old and final coefficient support.
    cols = [(1<<j,0) for j in range(c.k)]
    d0, g0 = unpack_from("<HH",data)
    for x,y in iter_unpack("<HH",data[4:4+4*d0]):
        require(x%8==y%8==0 and x!=y, "halfword plan")
        a,b = min(x,y)//8,max(x,y)//8
        sign = 1 if x<y else -1
        table.append(tuple(w+sign*v for w,v in zip(table[a],table[b],strict=True)))
        p,n = cols[a]
        r,t = cols[b][::sign]
        require(not (p|n)&(r|t), "overlap in term")
        cols.append((p|r,n|t))
    # Base four is too small for some transient values. Use base 8 for
    # +/- three in each coefficient of the signed transition.
    packed = [sum(x<<(3*j) for j,x in enumerate(row)) for row in c.rows]
    atoms = [sum(((p>>k&1)-(n>>k&1))<<(3*k) for k in range(c.k)) for p,n in cols]
    lo,hi,end = 4+4*d0,len(data)-2*g0,len(data)
    seen = bytearray(c.m)
    v = [0]*4
    coeff = 0
    while lo<hi:
        flag = unpack_from("<H",data,lo)[0]
        if flag&32768:
            coeff,v = 0,[0]*4
        elif flag&16384:
            coeff,v = -coeff,[-x for x in v]
        for i in range(2):
            if i:
                coeff,v = -coeff,[-x for x in v]
            end -= 1
            for _ in range(128-data[end]):
                hi -= 2
                term, = unpack_from("<H",data,hi)
                require(term%8==0, "offset")
                coeff += atoms[term//8]
                for k,x in enumerate(table[term//8]):
                    v[k] = (v[k]+x+32768)%65536-32768
        while True:
            out, = unpack_from("<H",data,lo)
            lo += 2
            j = out&4095
            require(not seen[j] and coeff==packed[j] and tuple(v)==c.expected[j], "pair walk")
            seen[j] = 1
            if not out&8192:
                break
    require(all(seen) and lo==hi and end==len(data)-len(skip), "pair termination")
    t,g = len(ids)//2,len(path)
    right = 4+4*c.k+2*((c.k+7)//8)+2+12*len(s.program)
    scan = 8+(20 if g==c.m else 22)*g+6*(c.m-g)+4*t
    require(len(data)==4+4*len(s.program)+2*c.m+2*g+2*t,"payload")
    return dict(terms=t, left=len(data), table=8*len(table), right=right, scan=scan,
                groups=g, total=right+scan)


def before_state(c, path):
    from trit_basis import State
    g = len(path)
    cols = [0]*c.k
    prev = (0,)*c.k
    for i,(rows,mode) in enumerate(path):
        row = c.rows[rows[0]]
        for j,(x,y) in enumerate(zip(prev,row,strict=True)):
            d = y-mode*x
            if d:
                cols[j] |= 1 << (i+2*g*(d<0))
                if abs(d)==2:
                    cols[j] |= 1 << (i+g+2*g*(d<0))
        prev = row
    return State(g,c.k,2*g,tuple(cols),(),(),())


def shared(c):
    from trit_basis import grow, original
    out = {}
    path = plan(c,False)
    for cap,s in zip((2,4),grow(before_state(c,path)),strict=True):
        out["pre"+str(cap)] = combined(c,s,path,expand_state(s))
    for cap,s in zip((2,4),grow(original(c)),strict=True):
        out["post"+str(cap)] = post_charge(c,s)
    return out




def literal(c, signed):
    """A strong control: group identical rows globally, no difference at all."""
    groups = defaultdict(list)
    for i,row in enumerate(c.rows):
        groups[row].append(i)
    path = [(dest,0) for dest in groups.values()]
    typ = "signed" if signed else "raw"
    data, jumps = packet(c,path,typ,True)
    # Direct mode is always reset, so use the continuation bit and ignore
    # the two mode bits. Keep the same high count stream for both readers.
    stats = replay(c,data,jumps,typ,True)
    g,t = len(groups),stats["terms"]
    require(t==sum(sum(map(abs,row)) for row in groups), "literal counts")
    right = 4+6*c.k+2*((c.k+7)//8) if signed else 0
    # Carry bit 13 is isolated by LSLS #19. Each position costs LDRH,
    # LSLS, ADD, STM and BCS. The first accumulator starts from zero.
    scan = 8+(10 if signed else 14)*g+5*c.m+4*t
    return dict(terms=t,groups=g,left=len(data),table=16*c.k if signed else 0,
                right=right,scan=scan,total=right+scan)


def checks():
    from itertools import combinations
    pool = list(product((-1,0,1),repeat=2))
    # Compare greedy parallel scoring to direct row subtraction.
    trials = 0
    for rows in combinations(pool,4):
        case = make("small","probe",rows,31)
        for double in (False,True):
            walk = list(route(rows,double))
            rest = set(range(len(rows)))
            previous = (0,)*2
            for i,mode in walk:
                def delta(j,s):
                    return sum((x*s!=y) if double else abs(x*s-y)
                               for x,y in zip(previous,rows[j],strict=True))
                def gain(j,s):
                    return delta(j,0)-delta(j,s)
                require(gain(i,mode)==max(gain(j,s) for j in rest for s in (0,1,-1)),
                        "greedy choice")
                previous = rows[i]
                rest.remove(i)
            for typ in (("double","wide") if double else ("raw","signed")):
                price(case,plan(case,double),typ)
                trials += 1
    # The maximum score of 256 actually needs nine separate bit positions.
    v = (1,)*128
    opposite = (-1,)*128
    tests = [v]*256+[opposite]*256+[(0,)*128]*3584
    large = make("sign","probe",tests,70)
    require(list(route((v,opposite),True)) == [(0,0),(1,-1)],"mirror")
    for typ,(_,scale,_) in TYPES.items():
        p = plan(large,scale==2)
        price(large,p,typ)
        packet_data,n = packet(large,p,typ,False)
        replay(large,packet_data,n,typ,False)
    for sign in (False, True):
        literal(large,sign)
    # A source change from minus to plus needs two copies, or one doubled
    # signed term. A one-column flip is cheaper than starting afresh.
    for typ in TYPES:
        c = make("edge","probe",(v,(-1,)+v[1:]),11)
        cost = price(c,[([0],0),([1],1)],typ)
        require(cost["terms"]==128+(2 if TYPES[typ][1]==1 else 1),"flip sign")
    print("checked",trials,"small streams plus 4096-row, flip and mirror edges")

def joint(c):
    """Replay the five competing sources. Keep the declared fixed costs."""
    import trit_basis as basis
    import trit_codec as codec
    import trit_sparse as sparse
    import trit_theory as theory
    import trit_pipe as pipe
    prices = {}
    z = sum(sum(map(abs,row)) for row in c.rows)

    def add(key, terms, left, table, right, scan, total):
        require(terms >= 0 and left >= 0 and 0<=table<=4096 and
                0<=right and 0<scan and total==right+scan, key)
        prices[key] = dict(terms=terms,left=left,table=table,right=right,scan=scan,total=total)

    for k,s in pipe.estimates(c).items():
        add("dense/"+k,s.terms,s.left,s.table,s.right,s.scan,s.cost)
    near = sparse.nearest(c.rows)
    for method in sparse.METHODS:
        if method.name in ("raw","split","half","half-ref","wide-ref","mag-ref","levels","prev"):
            s = sparse.measure(c,method,near)
            add("sparse/"+method.name,s.terms,s.left,s.table,s.build,s.insns-s.build,s.insns)
    for cap in (2048,4096):
        name, estimate = sparse.select(c.rows, near, cap)
        q = prices["sparse/"+name]
        require((estimate.insns,estimate.left)==(q["total"],q["left"]), "sparse selector")
        prices["sparse/choice"+str(cap//1024)] = q
    for k,s in basis.compare(c).items():
        add("basis/"+k,*[s[j] for j in ("terms","left","table","right","scan","total")])
    options = list(codec.evaluate(c))
    for cap in (256,512):
        b = codec.choose(options,cap)[0]
        require(b["total"]==min(s["total"] for s in options if s["cap"]<=cap),"codec choice")
        for s in [v for v in options if v["cap"]==cap]+[dict(b,method="choice")]:
            add("lut/"+s["method"]+str(cap//128),s["terms"],s["left_B"],s["work_B"],
                s["fixed"]+s["build"],s["scan"],s["total"])
    d = theory.prepare(c.rows)
    center, _ = theory.search(d)
    for cap in (256,257):
        for name,p in (("zero",theory.baseline(d,cap)),("turn",theory.fit(d,center,cap))):
            s = theory.check_case(c,d,p)
            add("center/"+name+("2" if cap==256 else "4"),s["terms"],s["left"],s["right"],
                s["rhs"]+s["setup"],s["scan"],s["total"])
    s = theory.check_dual(c,d,center)
    add("center/dual4",s["terms"],s["left"],s["right"],
        s["rhs"]+s["setup"],s["scan"],s["total"])
    for key in ("dense/raw","sparse/raw","sparse/half","basis/plain","lut/direct2","center/zero2"):
        require(prices[key]["terms"]==z, "nonzeros "+key)
    require(prices["sparse/raw"]["total"]==4+15*c.m+4*z and
            prices["dense/raw"]["total"]==5+15*c.m+4*z and
            prices["lut/direct2"]["total"]==10+15*c.m+4*z,"direct prices")
    return prices


def samples(extra):
    yield from cases()
    if extra:
        for i,kind in enumerate(KINDS):
            yield make("probe-"+kind,"probe",generated(kind,509,910039+37*i),70100+i)


def run(all_teams=False, detail=False, extra=False):
    counts = defaultdict(Counter)
    for c in samples(extra):
        choices = own(c)
        choices.update(shared(c))
        prices = {"walk/"+k:v for k,v in choices.items()}
        prices["literal/raw"] = literal(c,False)
        prices["literal/signed"] = literal(c,True)
        if all_teams:
            prices.update(joint(c))
        for cap in (2048,4096):
            eligible = {key:v for key,v in prices.items()
                        if v["table"]<=cap and not key.startswith("best")
                        and not key.endswith(("-input","-reset","-noinv"))
                        and not (cap == 2048 and key.endswith("4"))}
            winners = {}
            for family in sorted({k.split("/")[0] for k in eligible} | {"pick"}):
                winner = min((k for k in eligible if family=="pick" or k.startswith(family+"/")),
                             key=lambda k:(eligible[k]["total"],eligible[k]["left"],k))
                winners["best"+str(cap//1024)+"/"+family] = eligible[winner]
            if detail:
                print("choice",c.name,cap,
                      min(eligible,key=lambda k:(eligible[k]["total"],eligible[k]["left"],k)),
                      winners["best"+str(cap//1024)+"/pick"]["total"],flush=True)
            prices.update(winners)
        for method,s in prices.items():
            for band in ((c.band,) if c.band=="probe" else ("all",c.band)):
                a = counts[band,method]
                a.update(cases=1,**{k:s[k] for k in ("terms","left","right","scan","total")})
                a["peak"] = max(a["peak"],s["table"])
            if detail:
                print("case",c.name,method,s["total"],s["left"],s["terms"])
    print("band method cases terms left peak right scan total")
    for (band,method),a in sorted(counts.items()):
        if band in ("all","probe","difference") or method.startswith("best"):
            print(band,method,*(a[k] for k in ("cases","terms","left","peak","right","scan","total")))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--fixtures",action="store_true")
    cli.add_argument("--joint",action="store_true")
    cli.add_argument("--detail",action="store_true")
    cli.add_argument("--extra",action="store_true")
    args = cli.parse_args()
    if args.check or not (args.fixtures or args.joint):
        checks()
    if args.fixtures or args.joint:
        run(args.joint,args.detail,args.extra)
