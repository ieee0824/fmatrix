"""Bound and certify the number of free table slots using observed rows."""
from argparse import ArgumentParser
from hashlib import sha256
from itertools import combinations

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_strips_arm import DATA, MASKS

ROOT = DATA/"address-rank"
REVERSE = {row:i for i,row in enumerate(MASKS)}


def put(basis,x):
    while x:
        i = x.bit_length()-1
        if i not in basis:
            basis[i] = x
            return True
        x ^= basis[i]
    return False


def pair_bound(columns,sizes):
    # One integer relation per connected component, signed oppositely
    # on its two shores. Mod 2 independence proves integer independence.
    basis = {}
    starts = [sum(sizes[:i]) for i in range(len(sizes))]
    for i,j in combinations(range(len(sizes)),2):
        q,r = sizes[i],sizes[j]
        links = list(range(q+r))
        count = q+r
        def root(x):
            while x!=links[x]:
                links[x] = links[links[x]]
                x = links[x]
            return x
        for x,y in zip(columns[i],columns[j],strict=True):
            a,b = root(x),root(q+y)
            if a!=b:
                links[a] = b
                count -= 1
                if count==1:
                    break
        parts = {}
        for k in range(q+r):
            at = starts[i]+k if k<q else starts[j]+k-q
            c = root(k)
            parts[c] = parts.get(c,0)|(1<<at)
        require(count==len(parts),"components")
        for w in parts.values():
            put(basis,w)
    require(len(basis)>=len(sizes)-1,"missing constants")
    return basis


def inputs():
    archived = {r["case"]:r for r in read(DATA/"corpus128/cases.csv")}
    public = {(p["case"],p["method"]):p for p in read(DATA/"corpus128/plans.csv")}
    wide = {(p["case"],p["cap"]):p for p in read(DATA/"widekeys/plans.csv") if p["mode"]=="ops"}
    for r in archived.values():
        case = r["case"]
        a = public[case,"active1"]
        yield r,"active1",a["parts"],int(a["keys"])
        for d,name in (("3","active3"),("16","wide")):
            p = wide[case,d]
            if d=="3":
                require(p["fee"]==public[case,name]["ops"],"cap 3 differs")
            yield r,name,p["cover"],int(p["keys"])
    for r in read(DATA/"bases/cases.csv"):
        tag = "prior" if not r["case"].startswith("bases-") else (
            "split" if r["profile"] in ("full","stair","locked") else "kept")
        yield r,tag," ".join(f"{i}+{i+1}" for i in range(0,16,2)),sum(map(int,r["pair_sizes"].split()))


def encode(rec,cover,expected):
    m = int(rec["m"])
    case = rec["case"]
    src = (FIXTURES/(case+".pmm1")).read_bytes()[64:64+m*128+512]
    require(sha256(src).hexdigest()==rec["inputs"],"input "+case)
    raw = bytes(REVERSE[src[i:i+8]] for i in range(0,m*128,8))
    used = [int(v) for part in cover.split() for v in part.split("+")]
    require(len(set(used))==len(used) and max(used)<16 and min(used)>=0,"disjoint")
    require(all(not any(raw[j::16]) for j in range(16) if j not in used),"uncovered column")
    cols,sizes = [],[]
    for part in cover.split():
        group = [raw[int(j)::16] for j in part.split("+")]
        data = list(zip(*group,strict=True))
        ranks = {k:i for i,k in enumerate(sorted(set(data)))}
        cols.append(bytes(ranks[k] for k in data))
        sizes.append(len(ranks))
    require(sum(sizes)==expected and max(sizes)<=256,"key count")
    return cols,sizes


def rows_of(cols,sizes):
    bits = [[1<<(sum(sizes[:j])+i) for i in range(q)] for j,q in enumerate(sizes)]
    return list(dict.fromkeys(sum(row) for row in zip(*([b[c] for c in col]
              for col,b in zip(cols,bits,strict=True)),strict=True)))


def bounds(cols,sizes):
    rows = rows_of(cols,sizes)
    n,g = sum(sizes),len(cols)
    basis = {}
    for x in rows:
        put(basis,x)
    const = n-g+1
    kernel = pair_bound(cols,sizes)
    pair = n-len(kernel)
    lower,upper = len(basis),min(pair,len(rows))
    require(1<=lower<=upper<=pair<=const,"rank bounds")
    return rows,kernel,dict(groups=g,keys=n,unique=len(rows),constant=const,pair=pair,rank2=lower,upper=upper)


def factor(rows):
    # Reduce binary rows together with their expressions in the
    # independent original rows. The latter index residual equations.
    basis,selected = {},[]
    for i,row in enumerate(rows):
        x,history = row,0
        while x:
            j = x.bit_length()-1
            if j not in basis:
                basis[j] = (x, history^(1<<len(selected)))
                selected.append(i)
                break
            b,h = basis[j]
            x ^= b
            history ^= h
    return sorted((k,x,h) for k,(x,h) in basis.items()),selected


def extra_kernel(echelon,n,known):
    # Binary coordinates beyond the proven integer relations.
    pivots = {k for k,_,_ in echelon}
    algebra = dict(known)
    for free in range(n):
        if free in pivots:
            continue
        v = 1<<free
        for k,x,_ in echelon:
            if (x&v).bit_count()&1:
                v |= 1<<k
        if put(algebra,v):
            yield v
    require(len(algebra)==n-len(pivots),"basis does not span")


def bits(x):
    while x:
        u = x&-x
        yield u.bit_length()-1
        x ^= u


def rank16(rows,n,known):
    echelon,selected = factor(rows)
    extra = list(extra_kernel(echelon,n,known))
    sparse = [tuple(bits(x)) for x in rows]
    def equations(v):
        return [sum(v[i] for i in xs) for xs in sparse]

    # An invertible change of columns starts with the unit vectors
    # at pivots, then the known kernel, then these extra dependencies.
    # For a surviving column Mv divisible by 2^t, remove its leading
    # digit in pivot rows and then in all earlier obstruction columns.
    failures = {}
    lifts = [[int(s>>i&1) for i in range(n)] for s in extra]
    # Process *all* vectors at a given precision before the next
    # bit. A direction appearing first at bit u cannot cancel t<u.
    for t in range(1,16):
        live = []
        for v in lifts:
            z = equations(v)
            require(all(x%(1<<t)==0 for x in z),"invalid lift")
            target = sum(((z[i]>>t)&1)<<j for j,i in enumerate(selected))
            y = 0
            for k,x,h in echelon:
                if ((x&y).bit_count()+(h&target).bit_count())&1:
                    y |= 1<<k
            for i in bits(y):
                v[i] += 1<<t
            residual = sum((((a>>t)+(x&y).bit_count())&1)<<i
                           for i,(a,x) in enumerate(zip(z,rows,strict=True)))
            require(all(not (residual>>i&1) for i in selected),"leading pivot")
            while residual:
                j = residual.bit_length()-1
                if j not in failures:
                    break
                h,u,w = failures[j]
                require(u<=t,"using a higher-order obstruction")
                residual ^= h
                v = [(a+(b<<(t-u)))%65536 for a,b in zip(v,w,strict=True)]
            if residual:
                e = equations(v)
                require(all(x%(1<<t)==0 for x in e) and
                        sum(((x>>t)&1)<<i for i,x in enumerate(e))==residual,"residual mismatch")
                failures[j] = (residual,t,v)
            else:
                live.append(v)
        lifts = live
    solutions = []
    for v in lifts:
        require(all(x%65536==0 for x in equations(v)),"not a lifted relation")
        solutions.append(sum((x&1)<<i for i,x in enumerate(v)))
    # Verify the lifted kernel and independent leading image directions.
    basis = dict(known)
    for x in solutions:
        require(put(basis,x),"dependent solution")
    obstructions = {}
    for x,_,_ in failures.values():
        require(put(obstructions,x),"dependent obstruction")
    require(len(basis)+len(failures)+len(selected)==n,"rank-nullity of reduced directions")
    return len(selected)+len(failures),sorted(t for _,t,_ in failures.values())


def evaluate(item):
    rec,method,cover,expected = item
    cols,sizes = encode(rec,cover,expected)
    rows,known,d = bounds(cols,sizes)
    if d["rank2"]==d["upper"]:
        rank,obstructions = d["rank2"],[]
    else:
        rank,obstructions = rank16(rows,sum(sizes),known)
    # An independent quick check of the binary rank by inserting
    # columns (not rows) and retaining an explicit address assignment.
    layout = make_layout(cols,sizes,d["rank2"]) if d["rank2"]==rank else None
    words = rank+int(len(sizes)%2==0)
    return dict(case=rec["case"],method=method,m=int(rec["m"]),**d,rank16=rank,
                levels=" ".join(map(str,obstructions)),words=words,saved=expected-words,
                layout=layout or "")


def make_layout(cols,sizes,rank):
    # If the binary and 16-bit ranks agree, binary pivots suffice.
    # Odd g lets one pivot absorb all nonpivots; even g requires a
    # separate common address. Verify MP by adding columns mod 2.
    m = len(cols[0])
    unit = (1<<m)-1
    source = []
    for col,q in zip(cols,sizes,strict=True):
        group = [0]*q
        for i,x in enumerate(col):
            group[x] |= 1<<i
        require(sum(group)==unit,"not a partition")
        source.extend(group)
    basis,keys = {},[]
    for j,x in enumerate(source):
        if put(basis,x):
            keys.append(j)
    require(len(keys)==rank,"column rank differs")
    even = len(sizes)%2==0
    labels = [rank]*len(source)
    for j,k in enumerate(keys):
        labels[k] = j
    if not even:
        # First group: q independent columns whose sum is the all-ones vector.
        # Work in that basis. With an odd group count, replacing any one of
        # these q columns by itself plus all omitted columns remains invertible.
        target = 0
        require(all(keys[i]==i for i in range(sizes[0])),"first group")
        labels = [target if i==rank else i for i in labels]
    check = [0]*(rank+int(even))
    for x,j in zip(source,labels,strict=True):
        check[j] ^= x
    combined_basis = {}
    for x in check:
        put(combined_basis,x)
    require(len(combined_basis)==rank and len(set(labels))==len(check),"assignment not spanning")
    return sha256(b"".join(i.to_bytes(2,"little") for i in labels)).hexdigest()


def validate(results):
    seen = set()
    for item,row in zip(inputs(),results,strict=True):
        rec,method,cover,n = item
        require(row["case"]==rec["case"] and method==row["method"],"changed case")
        seen.add((row["case"],method))
        d = {k:int(v) for k,v in row.items() if k not in ("case","method","levels","layout")}
        g = d["groups"]
        require(len(cover.split())==g and d["keys"]==n and d["m"]==int(rec["m"]),"shape")
        require(1<=d["rank2"]<=d["rank16"]<=d["upper"]==min(d["unique"],d["pair"])
                and d["unique"]<=d["m"] and d["pair"]<=d["constant"]==n-g+1,"bounds")
        levels = list(map(int,row["levels"].split()))
        require(len(levels)==d["rank16"]-d["rank2"] and all(1<=x<16 for x in levels),"lifts")
        require(d["words"]==d["rank16"]+int(g%2==0) and d["saved"]==n-d["words"]>=0,"slots")
        digest = row["layout"]
        require((not digest if levels else len(digest)==64) and
                all(x in "0123456789abcdef" for x in digest),"layout digest")
    require(len(seen)==len(results)==72,"coverage")


def main(args):
    if args.offline:
        require(args.check,"--offline requires --check")
    path = ROOT/"counts.csv"
    results = read(path) if args.offline else [evaluate(item) for item in inputs()]
    validate(results)
    output(path,results,args.check)
    print(len(results),"layouts",
          sum(int(x["rank2"])==int(x["upper"]) for x in results),"met at bounds",
          sum(int(x["rank2"])==int(x["rank16"]) for x in results),"equal binary and 16-bit ranks")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--offline",action="store_true")
    main(cli.parse_args())
