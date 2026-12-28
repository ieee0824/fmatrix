"""Apply the Frein--Lévêque--Sebő small-ratio theorem and optimize ordered blocks."""
from argparse import ArgumentParser
from functools import lru_cache
from itertools import product
from random import Random

from armprobe.report import require
from row_compact import read
from row_order import output
from turns_rival_basis import ROOT, columns, read_fixture

SOURCE = ROOT/"results/row-order/arbor"
DEST = SOURCE.parent/"byte-sum"
WIDTHS = (3,)*24+(2,)*28
CAP = 255


def lower(n,q):
    """Exact minimum size of an (n,q)-generator when q <= n <= 3q."""
    require(1<=q<=n<=3*q,"outside the theorem used here")
    d,r = divmod(n,q)
    return ((1<<d)-1)*q + (1<<d)*r


def price(ws):
    return sum((1<<w)-1 for w in ws)


def histogram(words,n):
    """Record the frequency of each local symbol using row bit planes."""
    m = len(words)
    cols = columns(words,n)
    book = {}
    for i in range(n):
        matches = [(1<<m)-1]
        for w in range(1,min(8,n-i)+1):
            yes,no = cols[i+w-1]
            matches = [x&no for x in matches]+[x&yes for x in matches]
            freq = tuple(x.bit_count() for x in matches)
            top = max(freq)
            book[i,w] = (m-top,freq.index(top))
    return book


def best52(book):
    # Two admissible multisets. One width 1 costs two of the three
    # remaining slots, and one width 4 would cost four.
    @lru_cache(None)
    def visit(a,b,c):
        if a+b+c==0:
            return 0,()
        i = 128-a-2*b-3*c
        candidates = []
        for w,count in enumerate((a,b,c),1):
            if count:
                v,rest = visit(a-(w==1),b-(w==2),c-(w==3))
                candidates.append((v+book[i,w][0],(w,)+rest))
        return min(candidates)
    try:
        return min((visit(0,28,24),visit(1,26,25)),key=lambda z:(z[0],price(z[1]),z[1]))
    finally:
        visit.cache_clear()


def unconstrained(book,n,capacity):
    # For fixed column and exact cost, minimize terms, number of groups,
    # then widths in lexicographic order. No loss from the prefix cutoff:
    # each unseen column still needs its singleton.
    cells = [{} for _ in range(n+1)]
    cells[0][0] = (0,0,())
    for i in range(n):
        for spent,(total,q,ws) in cells[i].items():
            for w in range(1,min(n-i,8)+1):
                new = spent+(1<<w)-1
                if new+n-i-w>capacity:
                    break
                v = total+book[i,w][0],q+1,ws+(w,)
                if new not in cells[i+w] or v<cells[i+w][new]:
                    cells[i+w][new] = v
    total,_,_,ws = min((t,q,p,ws) for p,(t,q,ws) in cells[n].items())
    return total,ws


def anchor(book,ws):
    mask = i = 0
    for w in ws:
        mask |= book[i,w][1]<<i
        i += w
    return mask


def lanes(vec):
    return sum(x<<(32*j) for j,x in enumerate(vec))


def verify(words,rhs,answers,ws,mask):
    """Low 128 bits reconstruct the residual, upper bits the signed product.

    The group supports are disjoint. Even differences of two possible
    output components are smaller in magnitude than 2**32, so equality
    of this integer is equivalent to equality of all four components.
    """
    values = [lanes(v) for v in rhs]
    origin = sum(x for j,x in enumerate(values) if mask>>j&1)<<128
    slots = []
    i = 0
    for w in ws:
        table = [0]
        for j in range(i,i+w):
            col = values[j] * (-1 if mask>>j&1 else 1)
            value = (col<<128)+(1<<j)
            table += [x+value for x in table]
        slots.append((i,(1<<w)-1,table))
        i += w
    require(i==128 and price(ws)<=CAP,"size")
    hist = [0]*(1+len(ws))
    for x,z in zip(words,answers,strict=True):
        active = x^mask
        decoded = origin
        n = 0
        for shift,m,t in slots:
            v = (active>>shift)&m
            if v:
                n += 1
                decoded += t[v]
        require(decoded==(lanes(z)<<128)+active,"wrong product or residual")
        hist[n] += 1
    return hist


def solve(row,prev):
    c = row["case"]
    words,rhs,answers = read_fixture(dict(row,case=row["source"]))
    m = len(words)
    book = histogram(words,128)
    majority = anchor(book,(1,)*128)
    choices = {}
    for label,ws in (("front",WIDTHS),("back",WIDTHS[::-1])):
        for how,z in (("zero",0),("majority",majority),("mode",anchor(book,ws))):
            choices[label+"-"+how] = ws,z,None
    for label,(n,ws) in (("limit",best52(book)),("free",unconstrained(book,128,CAP))):
        choices[label] = ws,anchor(book,ws),n
    cache = {}
    for name,(ws,z,target) in choices.items():
        if (ws,z) not in cache:
            cache[ws,z] = verify(words,rhs,answers,ws,z)
        h = cache[ws,z]
        terms = sum(i*q for i,q in enumerate(h))
        require(target is None or terms==target,"optimizer mismatch")
        # Flexible plans store one byte per group. Column positions are
        # cumulative. The base occupies 16 bytes, except for implicit zero.
        info = (len(ws) if target is not None else 0)+(0 if name.endswith("-zero") else 16)
        yield dict(case=c,band=row["band"],m=m,method=name,
                   groups=len(ws),entries=price(ws),terms=terms,peak=max(i for i,x in enumerate(h) if x),
                   odd=sum(h[1::2]),left_B=info+m+terms,work_B=8*(1+price(ws)),
                   index_terms=row["nnz"],center_terms=prev["terms"],
                   widths="".join(map(str,ws)),base=f"{z:032x}",hist=" ".join(map(str,h)))


def sanity():
    require(lower(128,51)==257 and lower(128,52)==252,"wrong threshold")
    require(price(WIDTHS)==252 and sum(WIDTHS)==128,"full dictionary")
    # Exhaustive independent enumeration of all cuts and all base
    # symbols for small synthetic inputs, including zero and ties.
    rng = Random(1628128)
    tested = 0
    for n in range(1,10):
        for sample in range(6):
            xs = [rng.getrandbits(n) for _ in range(1+3*sample)]
            book = histogram(xs,n)
            for (i,w),(count,z) in book.items():
                require((count,z)==min((sum((a>>i)&((1<<w)-1)!=b for a in xs),b)
                                       for b in range(1<<w)),"base not minimal")
            for capacity in sorted({n,2*n-1,3*n+2}):
                opts = []
                for cuts in product((0,1),repeat=n-1):
                    last = 0
                    cost = 0
                    ws = []
                    for j,split in enumerate(cuts+(1,),1):
                        if split:
                            w = j-last
                            if w>8:
                                break
                            cost += book[last,w][0]
                            ws.append(w)
                            last = j
                    if last==n and price(ws)<=capacity:
                        opts.append((cost,len(ws),price(ws),tuple(ws)))
                t,_,_,ws = min(opts)
                require((t,ws)==unconstrained(book,n,capacity),"missed optimum")
                tested += 1
    # A second, forward shortest-path calculation for q=52, keeping the
    # exact price instead of assuming the two analytically derived families.
    for trial in range(5):
        xs = [rng.getrandbits(128) for _ in range(3+trial*7)]
        book = histogram(xs,128)
        cells = {(0,0):(0,())}
        for q in range(52):
            nxt = {}
            remaining = 51-q
            for (i,spent),(t,prev) in cells.items():
                for w in range(1,min(8,128-i)+1):
                    left = 128-i-w
                    p = spent+(1<<w)-1
                    if not remaining<=left<=remaining*8:
                        continue
                    # Discrete convexity: balanced widths minimize the
                    # remaining cost. Valid even beyond the theorem.
                    if remaining:
                        d,r = divmod(left,remaining)
                        if p+remaining*((1<<d)-1)+r*(1<<d)>CAP:
                            continue
                    if p>CAP:
                        continue
                    cand = (t+book[i,w][0],prev+(w,))
                    if (i+w,p) not in nxt or cand<nxt[i+w,p]:
                        nxt[i+w,p] = cand
            cells = nxt
        require(set(cells)=={(128,252),(128,254)},"unexpected feasible price")
        best,cost,ws = min((t,c,ws) for (i,c),(t,ws) in cells.items())
        require((best,ws)==best52(book) and price(ws)==cost,"constrained optimizer")

    # The worst-case row is obtained by choosing any nonempty symbol
    # in each group, independently of the base.
    b = (1<<128)//7
    for widths in (WIDTHS,WIDTHS[::-1],(1,)+(2,)*26+(3,)*25):
        x = b
        i = 0
        for w in widths:
            x ^= 1<<i
            i += w
        rhs = [(-128,127,-128 if j%2 else 127,j-64) for j in range(128)]
        dst = [tuple(sum(r[d] for j,r in enumerate(rhs) if t>>j&1) for d in range(4))
               for t in (b,x)]
        h = verify([b,x],rhs,dst,widths,b)
        require(len(h)==53 and h[0]==h[-1]==1,"missing worst-case witness")
        try:
            verify([b,x],rhs,list(reversed(dst)),widths,b)
        except ValueError:
            pass
        else:
            raise ValueError("wrong answers not detected")
    print("checked",tested,"small instances, five full constrained DPs and three 52-term witnesses")


def audit(rows):
    inputs = read(SOURCE/"cases.csv")
    old = {r["case"]:int(r["terms"]) for r in read(SOURCE/"plans.csv") if r["method"]=="center"}
    require(len(rows)==8*len(inputs)==336,"snapshot coverage")
    for i,r in enumerate(inputs):
        group = rows[8*i:8*i+8]
        expected = ("front-zero","front-majority","front-mode","back-zero",
                    "back-majority","back-mode","limit","free")
        require(tuple(x["method"] for x in group)==expected,"order")
        values = {}
        for x in group:
            v = lambda key:int(x[key])
            require(x["case"]==r["case"] and x["band"]==r["band"] and v("m")==int(r["m"]),"case")
            require(v("center_terms")==old[r["case"]] and v("index_terms")==int(r["nnz"]),"reference")
            name = x["method"]
            ws = tuple(map(int,x["widths"]))
            h = list(map(int,x["hist"].split()))
            require(sum(ws)==128 and min(ws)>=1 and len(ws)==v("groups") and
                    price(ws)==v("entries")<=CAP,"budget")
            require(len(h)==len(ws)+1 and min(h)>=0 and sum(h)==v("m") and
                    sum(j*count for j,count in enumerate(h))==v("terms") and
                    max(j for j,count in enumerate(h) if count)==v("peak") and
                    sum(h[1::2])==v("odd"),"term counts")
            zero = name.endswith("-zero")
            extra = 0 if zero else 16
            if name in ("limit","free"):
                extra += len(ws)
            else:
                require(ws==(WIDTHS if name.startswith("front") else WIDTHS[::-1]),"frozen widths")
            require(name=="free" or len(ws)==52,"worst case")
            require(v("left_B")==v("m")+v("terms")+extra and v("work_B")==8*(1+price(ws)),"storage")
            require(len(x["base"])==32 and 0<=int(x["base"],16)<1<<128 and
                    (not zero or not int(x["base"],16)),"base")
            values[name] = v("terms")
        for start in ("front-","back-"):
            require(values["free"]<=values["limit"]<=values[start+"mode"]<=
                    min(values[start+"zero"],values[start+"majority"]),"optimization")
    for band in ("public","columns","piece","held","all"):
        def member(t):
            return (band in ("all",t) or band=="piece" and t.startswith("piece") or
                    band=="held" and t in ("few","cloud","iid"))
        group = [r for r in rows if member(r["band"])]
        totals = [sum(int(r["terms"]) for r in group if r["method"]==name) for name in expected]
        print(band,len(group)//8,totals)


def main():
    p = ArgumentParser(description=__doc__)
    p.add_argument("--fixtures",action="store_true")
    p.add_argument("--write",action="store_true")
    args = p.parse_args()
    require(not args.write or args.fixtures,"--write requires --fixtures")
    sanity()
    path = DEST/"plans.csv"
    if args.fixtures:
        old = {r["case"]:r for r in read(SOURCE/"plans.csv") if r["method"]=="center"}
        rows = [x for row in read(SOURCE/"cases.csv") for x in solve(row,old[row["case"]])]
        audit(rows)
        output(path,rows,not args.write)
    else:
        audit(read(path))


if __name__=="__main__":
    main()
