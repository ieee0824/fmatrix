"""Check R28 trit projections, lower bounds and the saved R26 comparisons.

No measurement, device access, compiler invocation or new result files.
Run python3 -B tools/trit_review_28.py --chains --archives --peers
"""
import argparse
from collections import Counter, defaultdict
from itertools import product
from pathlib import Path
import re
from statistics import median

ROOT = Path(__file__).resolve().parents[1]
CUBE = tuple(product((-1, 0, 1), repeat=5))
KMAX = 65408


def s8(x):
    return (x + 128) % 256 - 128


def s32(x):
    return (x + (1 << 31)) % (1 << 32) - (1 << 31)


def dot(x, y):
    return sum(a*b for a, b in zip(x, y, strict=True))


def weights(prefix=(), bits=1):
    """Ternary sums shifted to nonnegative exponents, all sums distinct."""
    left = 5 - len(prefix)
    if not left:
        assert bits.bit_count() == 243
        yield prefix
        return
    high = (127-sum(prefix)-left*(left-1)//2)//left
    low = prefix[-1]+1 if prefix else 1
    for u in range(low, high+1):
        middle = bits << u
        last = middle << u
        if not (bits & (middle | last)):
            yield from weights(prefix+(u,), bits | middle | last)


def affine():
    """Witness a two-edge collision for every affine restriction to corners."""
    counts = Counter()
    mult = defaultdict(set)
    distances = [128]*7
    pset = set(weights())
    assert len(pset) == 25
    for p in sorted(pset):
        assert len({dot(p, x) for x in CUBE}) == 243
        j = 2 if p[3] == 27 else 1
        counts[p[3]] += 1
        for a in range(-128, 128):
            r = tuple(s8(a*x) for x in p)
            if sum(map(abs, r)) > 127:
                continue
            assert 3*r[j] == r[j+1], (p, a, r)
            if a:
                assert a & 1 and tuple(sorted(map(abs, r))) in pset
                mult[p[3]].add(abs(a))
        for i in range(7):
            q = 1 << (i+1)
            distances[i] = min(distances[i], sum(min(x % q, -x % q) for x in p))
    assert counts == {27:20, 28:4, 29:1}
    assert mult == {27:{1, 3, 57, 85}, 28:{1, 3, 9}, 29:{1, 3, 9}}
    assert distances == [3, 3, 8, 17, 27, 57, 81]
    assert all(d >= 1 << j for j, d in enumerate(distances))
    print("corner patterns", sorted(counts.items()), "shift obstructions", distances)


def bitwise():
    """Exclude fixed per-byte bit maps and binary logical instructions."""
    from itertools import combinations
    # Columns are 1, five trits and eight bits of an affine injection.
    # A rank-13 minor mod 257 excludes another rational relation.
    def full_rank(f):
        pivots = {}
        for x,w in zip(CUBE, f):
            row = [1,*x,*[(w>>j)&1 for j in range(8)]]
            for j in range(14):
                h = row[j] % 257
                if not h:
                    continue
                if j not in pivots:
                    s = pow(h,-1,257)
                    pivots[j] = [s*z%257 for z in row]
                    break
                row = [(z-h*q)%257 for z,q in zip(row,pivots[j])]
            if len(pivots)==13:
                return True
        return False

    # Complementing a byte reverses its slopes and changes the bias.
    # Binary Boolean gates modulo output complementation give five cases.
    logic = (lambda a,b:a&b, lambda a,b:a|b, lambda a,b:a^b,
             lambda a,b:a&~b, lambda a,b:~a&b)
    unit = [CUBE.index(tuple(int(j==i) for j in range(5))) for i in range(5)]
    def is_affine(y):
        c = y[CUBE.index((0,)*5)]
        p = [y[i]-c for i in unit]
        if sum(map(abs,p))+max(c,-1-c)>127:
            return False
        return all(dot(p,x)+c==v for x,v in zip(CUBE,y))

    single = pairs = 0
    for p in weights():
        signals = []
        dom = set()
        for t in range(1,128):
            r = tuple(s8(t*x) for x in p)
            h = sum(map(abs,r))
            if h>127:
                continue
            ix = max(range(5),key=lambda j:abs(r[j]))
            assert abs(r[ix])>=81 and ix not in dom
            dom.add(ix)
            for bias in range(h-128,128-h):
                v = [dot(r,x)+bias for x in CUBE]
                signals.append((t,v))
                if t==1:
                    assert full_rank(v)
                    single += 1
        assert len(dom)<=3
        for (t,f),(u,g) in combinations(signals,2):
            if t!=u:
                for op in logic:
                    assert not is_affine([op(a,b) for a,b in zip(f,g)])
                pairs += 1
    assert (single,pairs)==(146,968)
    print("unary bit ranks",single,"binary logical maps",pairs*len(logic))


def recovery(v):
    p, a, t, c, b = v
    z = s32(4*p - 7*t)
    numerators = (s32(z + 3*b), s32(b + 3*c), s32(c + 7*z), s32(a + 3*p))
    assert not (t % 16 or any(q % 256 for q in numerators))
    x, y, r, e = (s >> 8 for s in numerators)
    return x, y, r, (t >> 4)-3*e, e


def projections():
    # Infer all required table entries from the nine equal-sized fibres.
    tab = [None] * 65
    forms = ((1, -3, 9, 28, 84), (-3, 9, -27, -84, 4), (0, 0, 0, 16, 48),
             (-28, 84, 4, 0, 0), (84, 4, -12, 0, 0))
    assert [sum(map(abs, f)) for f in forms] == [125, 127, 64, 116, 100]
    used, fail, mixtures = set(), [], []
    for x in CUBE:
        p, a, t, c, b = v = tuple(dot(f, x) for f in forms)
        assert p not in used
        used.add(p)
        idx = ((p % 256)+2)//4
        if tab[idx] is None:
            tab[idx] = t
        assert tab[idx] == t
        h = (p+2)//4
        assert h == 7*(t//16) + ((x[0]-3*x[1]+9*x[2]+2)//4)
        assert 16*((h + h//8 + 4)//8) == t
        if 16*((h + (h+4)//8 + 4)//8) != t:
            fail.append(p)
        assert (s8(-3*p), s8(t-28*p), s8(-3*c)) == (a, c, b)
        for rhs in range(-128,128):
            for k in (1, 128, KMAX):
                d = k*rhs
                assert recovery(tuple(d*j for j in v)) == tuple(d*j for j in x)
        mixtures.append((v, x))
    assert tab[64] == 0 and tab[32] is None and tab.count(None) == 1
    tab[32] = 0
    src = (ROOT/"internal/tritcarry/radix28.go").read_text()
    data = src.split("var table28 = [64]int8{", 1)[1].split("}", 1)[0]
    assert tab[:64] == [int(v) for v in re.findall(r"-?\d+", data)]
    # One accumulation with every left pattern and all signed right values.
    accum, want = [0]*5, [0]*5
    for i in range(KMAX):
        v, x = mixtures[i%243]
        b = i%256-128
        for j in range(5):
            accum[j] = s32(accum[j]+b*v[j])
            want[j] += b*x[j]
    assert recovery(accum) == tuple(want)
    assert -18 in fail
    wrong = recovery(tuple(dot(f,(-1,)*5)*(-128*65536) for f in forms))
    assert wrong[0] == -8388608
    print("lookup and shift",len(used)*256*3,"rounded second step failures",sorted(fail))
    print("K=65536 out of contract", wrong)


def index_lower_bound():
    # Each table index must be assigned to exactly one of nine T values.
    feasible = []
    for rounded, shift, regs in product((False, True), range(9), range(1, 5)):
        off = (1 << shift)//2 if rounded else 0
        cap = 16*regs
        bins = Counter((p + off) >> shift for p in range(256))
        start = sum(w for i,w in bins.items() if i >= cap)
        full = sum(w == 1 << shift for i,w in bins.items() if i < cap)
        small = [w for i,w in bins.items() if i < cap and w < 1 << shift]
        assert len(small) <= 2
        ok = False
        for alloc in product(range(9), repeat=len(small)):
            sizes = [start] + [0]*8
            for j,w in zip(alloc, small):
                sizes[j] += w
            need = sum((max(0, 27-w)+(1 << shift)-1) >> shift for w in sizes)
            ok |= need <= full
        if ok:
            feasible.append((rounded, shift, regs))
    assert feasible == [(False,2,4),(True,2,4)]
    print("possible unsigned index capacities", feasible)


def pair_support():
    """Alternative K=2 test by parity on differences, retaining class sizes."""
    cases = (
        ((1,3,9,27,81),(0,)*5,(0,19,38,57,76,98,117,136,155,177,196,215,234)),
        ((117,119,121,101,113),(10,3,7,21,16),(1,4,6,8,10,125,127,130,132,248,250,252,254)),
        ((1,123,115,106,124),(1,5,7,22,2),(1,3,6,10,25,32,34,50,65,68,223,232,252)),
        ((1,2,2,1,3),(0,0,2,18,21),tuple(range(114,127))))
    signatures = []
    for weights_,bias,holes in cases:
        used = [tuple((a*q+b)%256 for a,b in zip(weights_,bias)) for q in range(256) if q not in holes]
        edges, pivots = {}, {}
        def constrain(mask):
            while mask:
                j = mask.bit_length()-1
                if j not in pivots:
                    pivots[j] = mask
                    return
                mask ^= pivots[j]

        for i,p in enumerate(used):
            for j,q in enumerate(used[:i]):
                key = tuple(a-b for a,b in zip(p,q))
                if key < (0,)*5:
                    key = tuple(-a for a in key)
                edge = (1<<i)|(1<<j)
                constrain(edge ^ edges.setdefault(key,edge))
        dim = len(used)-len(pivots)
        for key,edge in edges.items():
            if tuple(2*a for a in key) in edges:
                constrain(edges[tuple(2*a for a in key)])

        # Express each symbol as a linear form in the free bits.
        cells = []
        for i in range(len(used)):
            row = pivots.get(i,0) ^ (1 << i)
            form = 0
            while row:
                j = row.bit_length()-1
                form ^= cells[j] if j<i else 1<<i
                row ^= 1<<j
            cells.append(form)
        freq = Counter(cells)
        # Every non-empty subset of the five true support bits is a codeword.
        # Weight counts must dominate those of all 31 required words.
        assert len(used)-len(pivots)<=7  # only the four fixed examples
        words = [0]
        for i in range(len(used)):
            if i not in pivots:
                column = sum(((v>>i)&1)<<j for j,v in enumerate(cells))
                words += [w^column for w in words]
        weights_seen = Counter(x.bit_count() for x in words)
        required = Counter({162:5,108:10,126:10,120:5,122:1})
        assert required-weights_seen
        print("required words absent",dict(required-weights_seen))
        signatures.append((dim,len(used)-len(pivots),len(freq),sum(c%2 for c in freq.values()),max(freq.values())))
    print("K2 parity signatures",signatures)
    assert signatures==[(6,6,32,9,25),(6,6,32,17,17),(6,6,32,13,12),(7,7,14,9,40)]


def chains():
    """Check the multiplier chain by pruning from axes 81 and 27."""
    m = (1, 3, 9, 27, 81)
    xs = range(-128,128)

    def starts(a, z, d):
        return sum(1 << (q+128) for q in xs if -128 <= s8(q*a+z)+d < 128)

    def residues(a, z):
        parts = [0]*3
        for q in xs:
            parts[s8(q*a+z)%3] |= 1 << (q+128)
        return parts

    def boxes(a, d):
        return [common(starts(a, z+r, d) for r in range(16)) for z in range(0,256,16)]

    def common(seq):
        v = -1
        for u in seq:
            v &= u
        return v

    d1, d85 = m, (85,-1,-3,-9,-27)
    d86, d171 = (86,2,6,18,54), (171,1,3,9,27)
    assert tuple(x+y for x,y in zip(d1,d85)) == d86
    assert tuple(x+y for x,y in zip(d86,d85)) == d171
    for edge in (d1, d85, d86, d171):
        assert all((d-edge[0]*a)%256==0 for a,d in zip(m,edge))
    assert 256-sum(d1)-26 > 108
    assert 256-sum(max(0,x,y)-min(0,x,y) for x,y in zip(d1,d86)) > 39
    bias = range(256)

    def losses(d, size):
        return [max(size-(((1<<size)-1)&starts(a,z,t)).bit_count() for z in bias)
                for a,t in zip(m[1:],d[1:])]
    assert losses(d85,171) == losses(d86,85) == [1,3,9,19]
    assert 171-32-26 > 108 and 85-32-39 > 0
    caps = losses(d171,85)
    assert caps == [1,2,5,11]
    thirds = {}
    for step in range(1,86):
        d = tuple(s8(step*a) for a in m)
        if max(map(abs,d)) > 85:
            continue
        part = [boxes(a, t) for a,t in zip(m[1:],d[1:])]
        begin = starts(1,0,step)
        low = min((begin&x&y&v&w).bit_count() for x,y,v,w in product(*part))
        assert low > 26
        thirds[step] = low
    assert len(thirds)==19 and min(thirds.values())==29

    # Preserve a partition of 256 symbols by their residues mod 3.
    # Each part must leave room for every possible suffix residue.
    options = {j:[(z, starts(m[j],z,d171[j]),residues(m[j],z)) for z in bias]
               for j in (1,2,3,4)}
    visited, survivors = Counter(), []
    def visit(zs, positions, groups):
        j = 4-len(zs)
        if not j:
            assert positions.bit_count() <= 67 and len(groups)==243
            forced = sum(g for g in groups if g.bit_count()==1)
            sure = (positions & forced & (forced >> 171)).bit_count()
            assert sure > 54
            survivors.append((tuple(reversed(zs)), sure))
            return
        for z, edge, res in options[j]:
            starts_left = positions & edge
            if starts_left.bit_count() > 67+sum(caps[:j-1]):
                continue
            nxt = []
            target = 3**(j-1)
            for u in groups:
                pieces = (u&res[0],u&res[1],u&res[2])
                if min(pieces[0].bit_count(),pieces[1].bit_count(),pieces[2].bit_count()) < target:
                    break
                nxt.extend(pieces)
            else:
                visited[j] += 1
                visit(zs+(z,),starts_left,nxt)
    visit((),(1<<85)-1,residues(1,0))
    freq = Counter(x for _,x in survivors)
    assert visited=={4:69,3:128,2:726,1:30} and freq == {59:2,60:10,61:14,62:4}
    print("thirds",thirds,"reverse biases",dict(visited),"forced",dict(freq))


def core(m, k, n, rows, table):
    """Count one call, from 8-depth groups and operand load widths."""
    if (m < 1 or not 128 <= k <= KMAX or k%128 or n not in (1,2,4,6,8)
            or rows not in ((10,30,40) if n <= 2 else (10,))):
        raise ValueError("invalid stream")
    g, r = divmod(m,10)
    u = k//32
    w = max(1, n//2)
    count = 4*u*g
    products = 5*count*w
    cost = products + count*(5 if table else 7)
    tile = rows//10
    big, small = divmod(g, tile) if tile > 1 else (0, g)
    if n > 2:
        fixed = 8 + 2*table
        cost += g*(11+18*w)
        # Transposed right handled separately. At width eight the four
        # packed left registers no longer fit with the table.
        aload = 4 if table and n==8 else 1
        bload = 2 if n==4 else 4
        cost += g*u*(aload+bload+2)
    elif rows == 40:
        fixed = 10 + 2*table + int(big>0)
        cost += big*(75 if n==1 else 91) + small*(31 if n==1 else 26)
        # Lookup halves the depth per inner loop. Two-column LD2/ZIP is unchanged.
        cost += u*(g*(2 if table else 1) + (big+small)*
                   ((2 if table else 1)*(2+(n==1)) + 6*(n==2)))
    else:
        fixed = 11+2*table
        cost += big*(66 if n==1 else 69) + small*(31 if n==1 else 26)
        cost += u*(g+(big+small)*(3+5*(n-1)))
    return dict(total=cost+(fixed if g else 0), left=2*g*k+r*k//4, a_read=2*g*k,
                b_read=(big+small)*k*n, write=g*40*n, mac=products,
                table=n*k if n>2 and g else 0, lut=64 if table and g else 0,
                tbl=count if table else 0)


def threshold():
    from trit_review_26 import price
    from trit_wide_five import price as wide
    print("K128 m240. n rows lookup shift Half87 TBL_count break_even")
    for n in (1,2,4,6,8):
        for r in (10,30,40) if n<=2 else (10,):
            m,k = 240,128
            a,b = (core(m,k,n,r,t) for t in (True,False))
            gap = 1+(b["total"]-a["total"])/a["tbl"]
            ref = (wide(m,k,n)["total"] if n>2 else "-" if r==30 else
                   price(m,k,n,"five",r).instructions)
            print(n,r,a["total"],b["total"],ref,a["tbl"],round(gap,4))


def peers():
    import trit_radix28s as short, trit_radix28h as tall, trit_radix28w as wide
    count = 0
    for m,k,n,t in product((*range(1,242),509,4096),(128,256,1024,12288,65408),
                            (1,2,4,6,8),(False,True)):
        for rows in (10,30,40) if n<=2 else (10,):
            a = core(m,k,n,rows,t)
            b = (wide.price(m,k,n,t) if n>2 else tall.price(m,k,n,t) if rows==40
                 else short.price(m,k,n,rows,t))
            if "lookup" in b:
                b["lut"] = b["lookup"]
            assert all(b[x]==v for x,v in a.items()), (m,k,n,rows,t,a,b)
            count += 1
    print("R28 reader checks", count)



def replay(suite, count):
    """Reconstruct each R26 comparison from preserved observations."""
    from trit_review_23 import ROOT as directory, runs, load, verify, rate
    from trit_review_25 import bounds, filtered, second
    path = directory/suite
    hashes, sizes, groups, checks = {}, {}, defaultdict(list), defaultdict(list)
    totals = Counter()
    for phase,series,reps in (("mul",3,8),("pack",2,6)):
        for i in range(1,series+1):
            batch,num,flags = runs(path,phase,i,count,reps,hashes,sizes)
            totals["samples"] += num
            totals["flagged"] += flags["flagged"]
            for case,obs in batch.items():
                groups[phase,case].append(obs)
            for shape,x in bounds(suite,phase,i).items():
                checks[phase,shape].append(x)
    assert len(hashes)==count
    for (shape,method),(left,work) in sizes.items():
        m,k,n = shape
        assert k%128==0 and 128<=k<=KMAX and n in (1,2)
        if method in ("b48","b16","same48"):
            assert (left,work)==(m*k//4,0)
        if method in ("f40","f10","s30","s10","o30","o40"):
            g,r = divmod(m,10)
            tail = 2*k if method.startswith("o") and g and r>=8 else r*k//4
            assert (left,work)==(2*g*k+tail,0)
    keys = ("phase","case","method","reference")
    paired = set()
    for x in load(path,"paired"):
        phase,c,a,b = key = tuple(x[f] for f in keys)
        assert key not in paired
        verify(x,**rate(groups[phase,c],a,b))
        paired.add(key)
    scores, seen = {}, set()
    for x in load(path,"stability"):
        phase,c,a,b = key = tuple(x[f] for f in keys)
        assert key not in seen and (b=="best8" or key in paired)
        seen.add(key)
        shape = tuple(map(int,c.split("-")[-1].split("x")))
        refs = ("dense",second(shape)) if b=="best8" else (b,)
        primary,local,common,cnt = filtered(groups[phase,c], checks[phase,shape], a, refs)
        verify(x, raw=primary["raw"], series_result=primary["result"],series=primary["clean"],
               local_result=local["result"],local=local["clean"],
               common_result=common["result"],common=common["clean"],
               both=cnt[True,True],series_only=cnt[True,False],local_only=cnt[False,True],
               excluded=cnt[False,False])
        if phase=="mul":
            scores[shape,a,b] = primary,local,common
    assert paired <= seen
    print(suite,dict(totals),"paired",len(paired),"stability",len(seen))
    return hashes, scores



def challenge(data):
    """Reject an instruction-plus-logical-byte model before applying to R28."""
    from trit_review_26 import price
    labels = {"b48":("base",48),"s30":("six",30),"f40":("five",40)}
    for n in (1,2):
        for a,b in (("s30","b48"),("f40","b48"),("f40","s30")):
            raw,out,low,brave = [],[],[],[]
            for ((m,k,j),left,right),(x,*_) in data.items():
                if (m,j,left,right)!=(240,n,a,b):
                    continue
                u,v = [price(m,k,n,*labels[c]) for c in (a,b)]
                lo,hi = sorted((v.instructions/u.instructions,(v.left+v.reads)/(u.left+u.reads)))
                raw.append(float(x["raw"]))
                if raw[-1] < lo-1e-6 or raw[-1] > hi+1e-6:
                    out.append(k)
                if x["clean"] and (float(x["max_ratio"]) < lo-1e-6 or float(x["min_ratio"]) > hi+1e-6):
                    brave.append(k)
                if a=="f40" and x["clean"]:
                    low.append((k,1.05/float(x["min_ratio"]),
                                u.instructions/core(m,k,n,40,True)["total"]))
            assert len(raw)==28
            print("m240 n",n,a,b,"median",round(median(raw),5),"outside",len(out),
                  "same side all clocks",len(brave),brave)
            if low:
                print("  eligible",len(low),"required median",round(median(y for _,y,_ in low),5),
                      "instruction-only median",round(median(z for _,_,z in low),5),
                      "clears 5%",[k for k,y,z in sorted(low) if z>y])


def archives():
    from trit_review_23 import summary
    h1,a = replay("strips",100)
    h2,b = replay("stripedge",72)
    joint = set(h1)&set(h2)
    assert all(h1[x]==h2[x] for x in joint)
    print("shared shapes with matching input",len(joint))
    def report(scores,x,y,select=lambda m:True):
        for n in (1,2):
            rows = [v for ((m,k,j),l,r),v in scores.items()
                    if j==n and l==x and r==y and select(m)]
            if rows:
                print(n,x,y,len(rows),summary([v[0] for v in rows]),
                      "local/common wins",*[sum(v[i]["result"]=="faster" for v in rows)
                                             for i in (1,2)])
    print("strips n method ref N all kept clean faster slower held insufficient")
    for x,y in (("alias","auto"),("same48","b48"),("s30","b48"),("f40","s30"),
                ("f40","b48"),("s30","s10"),("f40","f10"),("s30","best8"),
                ("b48","best8"),("f40","best8")):
        report(a,x,y)
    print("stripedge, only r=8,9")
    for x,y in (("o30","s30"),("o40","f40"),("o40","o30"),("o40","b48")):
        report(b,x,y,lambda m:m%10>=8)
    challenge(a)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    for name in ("chains","peers","archives"):
        cli.add_argument("--"+name,action="store_true")
    args = cli.parse_args()
    affine()
    bitwise()
    projections()
    index_lower_bound()
    threshold()
    if args.chains:
        pair_support()
        chains()
    if args.peers:
        peers()
    if args.archives:
        archives()

