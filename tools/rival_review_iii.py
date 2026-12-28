"""Exact choices of a binary baseline and a positive interval-sum tree.

No timing, no device, no file output. Optional --fixtures only reads existing
arbor input frames and bias CSVs. Column zero is the least significant bit.
"""
from argparse import ArgumentParser
from collections import Counter
from csv import DictReader
from functools import cache
from hashlib import sha256
from itertools import combinations_with_replacement
from pathlib import Path
from statistics import median

ROOT = Path(__file__).resolve().parents[1]
K = 128


def check(test, message):
    if not test:
        raise ValueError(message)


def splits(i, j, kind):
    n = j-i
    if kind == "ordered":
        return range(i+1, j)
    if kind == "eight" and 2 < n <= 8:
        # Keep adjacent leaves in pairs. Optimize the order of joining
        # four pairs, with a fixed balanced tree above the 8-column blocks.
        return range(i+2, j, 2)
    check(kind in ("dyadic", "eight") and n % 2 == 0, "split")
    return (i+n//2,)


def choose(rows, k, kind):
    """Minimize the total number of positive terms before pricing odd tails.

    An observed x on interval I supplies a constrained state for base ~x on I.
    The other state is the unrestricted best. A leaf stores the cost of a
    single mismatch. For an internal node subtract its count of full matches.
    """
    check(rows and k >= 1, "no observations")
    states = {}

    def visit(i, j):
        if (i,j) in states:
            return states[i,j]
        span = (1 << j) - (1 << i)
        histogram = Counter(x & span for x in rows)
        if j-i == 1:
            prescribed = {x:(n, None) for x,n in histogram.items()}
            best = min((histogram[span],0,None), (histogram[0],span,None))
        else:
            cuts = [(h, (1 << h) - (1 << i), visit(i,h), visit(h,j))
                    for h in splits(i,j,kind)]
            best = min((l[0][0]+r[0][0], l[0][1] | r[0][1], h)
                       for h,_,l,r in cuts)
            prescribed = {}
            for x,n in histogram.items():
                cost,h = min((l[1][x & mask][0] + r[1][x & ~mask][0] - n, z)
                             for z,mask,l,r in cuts)
                prescribed[x] = cost,h
                best = min(best,(cost,span ^ x,h))
        states[i,j] = best, prescribed
        return best, prescribed

    value,base,_ = visit(0,k)[0]

    def recover(i,j):
        if j-i == 1:
            return i
        best, prescribed = states[i,j]
        pattern = ((1 << j) - (1 << i)) & ~base
        # If this pattern occurs, the conditioned subproblem must attain
        # whatever value the selected baseline has in this interval.
        h = prescribed[pattern][1] if pattern in prescribed else best[2]
        return recover(i,h), recover(h,j)

    return value, base, recover(0,k)


def balanced(i,j):
    if j-i == 1:
        return i
    h = (i+j)//2
    return balanced(i,h), balanced(h,j)


def measure(cols, mask, base, shape):
    """All rows in parallel, using one selected bit per left-row position."""
    bits = [c ^ (mask if (base >> i)&1 else 0) for i,c in enumerate(cols)]
    parity = terms = 0

    def take(v, sign=1):
        nonlocal parity, terms
        parity ^= v
        terms += sign*v.bit_count()
        return v

    def subtree(t):
        if isinstance(t,int):
            return take(bits[t])
        return take(subtree(t[0]) & subtree(t[1]), -1)

    if shape == "adjacent":
        pending = 0
        for v in bits:
            pending = take(v & ~pending)
    elif shape == "groups":
        for i in range(0,72,3):
            take(bits[i] | bits[i+1] | bits[i+2])
        for i in range(72,128,2):
            take(bits[i] | bits[i+1])
    elif shape == "triangles":
        for i in range(0,126,3):
            a,b,c = bits[i:i+3]
            take(a | b | c)
            take(a & b & c)
        take(bits[126] | bits[127])
    else:
        subtree(shape)
    return terms, parity.bit_count()


def majority(cols, m):
    return sum(1 << j for j,c in enumerate(cols) if 2*c.bit_count() > m)


def group_mode(rows):
    result = 0
    for j in list(range(0,72,3)) + list(range(72,128,2)):
        mask = (7 if j<72 else 3) << j
        hist = Counter(x & mask for x in rows)
        result |= min(hist, key=lambda x:(-hist[x],x))
    return result


def centered(rows, n):
    return [rows[(2*i+1)*len(rows)//(2*n)] for i in range(n)]


def formula(m, terms, odds, d):
    """Only the existing bias/early implementation. No layout savings."""
    return (1607+14*d if d else 1586) + 13*m + 6*terms - odds


def columns(rows, k):
    return [sum(((x>>j)&1)<<i for i,x in enumerate(rows)) for j in range(k)]

SHAPES = ((3,3,2), (3,2,3), (2,3,3), (2,2,2,2))
FIXED = (0,)*12 + (3,)*4


def shape_plan(cols, active):
    # Each table is a distribution over 2- or 3-bit words. Ties go to the
    # numerically smallest word with the lower-numbered column in bit 0.
    m = active.bit_count()
    @cache
    def group(i,w):
        sets = [active]
        for a in cols[i:i+w]:
            sets = [v & ~a for v in sets] + [v & a for v in sets]
        cost,x = min((m-v.bit_count(),x) for x,v in enumerate(sets))
        return cost,x << i

    options = []
    for start in range(0,K,8):
        choices = []
        for widths in SHAPES:
            i,cost,base = start,0,0
            for w in widths:
                n,b = group(i,w)
                i,cost,base = i+w,cost+n,base | b
            choices.append((cost,base))
        options.append(choices)

    def decide(schedule):
        return (sum(o[t][0] for o,t in zip(options,schedule)),
                sum(o[t][1] for o,t in zip(options,schedule)),tuple(schedule))

    def pick(n):
        chosen = [min(range(n),key=lambda t:(o[t][0],t)) for o in options]
        change = sorted(range(16),
                        key=lambda j:(options[j][3][0]-options[j][chosen[j]][0],-j))
        for j in change[:4]:
            chosen[j] = 3
        return decide(chosen)

    return decide(FIXED),pick(1),pick(3)


def byte_counts(cols,active,b,schedule):
    terms = parity = 0
    i = 0
    for t in schedule:
        for w in SHAPES[t]:
            members = 0
            for j in range(i,i+w):
                members |= cols[j] ^ (active if b >> j & 1 else 0)
            terms += members.bit_count()
            parity ^= members
            i += w
    check(i == K and schedule.count(3) == 4, "layout")
    return terms,parity.bit_count()


def check_codes():
    for t,widths in enumerate(SHAPES):
        # For a group of width w, enumerate all 2**w-1 nonempty subsets.
        ids = [0]
        i = 0
        for w in widths:
            ids += [x << i for x in range(1,1 << w)]
            i += w
        for mask in range(256):
            word = offset = start = count = 0
            for w in widths:
                part = mask >> start & ((1 << w)-1)
                if part:
                    word |= (offset+part) << (8*count)
                    count += 1
                start += w
                offset += (1 << w)-1
            clz = 32-word.bit_length()
            n = 4-clz//8
            check(n == count, "word length")
            for origin in (0,252-offset):
                moved = word + origin*0x01010101
                recon = 0
                for j in range(n):
                    pos = (moved >> (8*j) & 255)-origin
                    check(0 < pos < len(ids) and not ids[pos] & recon, "ID range")
                    recon |= ids[pos]
                check(recon == mask, (t,mask))


@cache
def parts():
    # Each tuple stores 8-bit subsets. The two triples are interchangeable,
    # as are the four pairs, so enumerate each partition only once.
    pairs = [a for a in range(256) if a.bit_count()==2]
    triples = [a for a in range(256) if a.bit_count()==3]
    a = [(u,v,255^u^v) for u in triples for v in triples if u < v and not u&v]
    b = [(u,v,w,255^u^v^w) for u in pairs for v in pairs if u < v and not u&v
         for w in pairs if w > v and not w&(u|v) and 255^u^v^w > w]
    check(len(a)==280 and len(b)==105,"partition count")
    return pairs+triples, a+b


def choose_parts(cols,active):
    """Best 52 groups when the order *within* each byte is unconstrained."""
    masks,layouts = parts()
    m = active.bit_count()
    plans = []
    for i in range(0,K,8):
        weight = [0]*256
        mode = [0]*256
        for key in masks:
            q,options = key,[(0,active)]
            while q:
                bit = q&-q
                q -= bit
                col = cols[i+bit.bit_length()-1]
                options = [(z,y&~col) for z,y in options] + [(z|bit,y&col) for z,y in options]
            weight[key],mode[key] = min((m-y.bit_count(),z) for z,y in options)
        left = min((weight[a]+weight[b]+weight[c],j)
                   for j,(a,b,c) in enumerate(layouts[:280]))
        right = min((weight[a]+weight[b]+weight[c]+weight[d],280+j)
                    for j,(a,b,c,d) in enumerate(layouts[280:]))
        plans.append([(value,sum(mode[q] for q in layouts[j])<<i,j)
                      for value,j in (left,right)])
    subset = sorted(range(16),key=lambda i:(plans[i][1][0]-plans[i][0][0],-i))[:4]
    entry = [pair[int(i in subset)] for i,pair in enumerate(plans)]
    return sum(x[0] for x in entry),sum(x[1] for x in entry),[x[2] for x in entry]


def parts_counts(cols,active,b,schedule):
    masks,layouts = parts()
    terms = parity = 0
    check(len(schedule)==16 and sum(j>=280 for j in schedule)==4,"shape")
    for i,j in enumerate(schedule):
        for q in layouts[j]:
            hit = 0
            while q:
                bit = q&-q
                k = 8*i+bit.bit_length()-1
                q -= bit
                hit |= cols[k] ^ (active if b>>k&1 else 0)
            parity ^= hit
            terms += hit.bit_count()
    return terms,parity.bit_count()


def check_partitions():
    _, layouts = parts()
    for group in layouts:
        table = [0]
        for q in group:
            table += [v for v in range(1,256) if v & q == v]
        check(len(table) == (18 if len(group)==3 else 13),"table of subsets")
        indexes = {v:j for j,v in enumerate(table)}
        for row in range(256):
            codes = [indexes[q & row] for q in group if q & row]
            got = sum(table[h] for h in codes)
            check(got==row and len(table)==len(indexes),"reconstruction")


@cache
def possible(i,j):
    if j-i == 1:
        return (i,)
    return tuple((left,right) for h in range(i+1,j)
                 for left in possible(i,h) for right in possible(h,j))


def flat(t):
    if isinstance(t,int):
        return (1<<t,)
    a,b = flat(t[0]),flat(t[1])
    return a+b+(a[-1] | b[-1],)


def direct(rows,base,t):
    """Independent reconstruction, always take the largest complete nodes."""
    nodes = flat(t)
    counts = []
    for row in rows:
        v = base ^ row
        taken = count = 0
        for block in reversed(nodes):
            if block & v == block:
                check(not (block & taken), "overlap")
                taken |= block
                v ^= block
                count += 1
        check(v == 0 and (taken ^ base) == row, "coefficients")
        counts.append(count)
    return sum(counts), sum(n%2 for n in counts)


def self_test():
    check_codes()
    check_partitions()
    # All margins agree, but the best byte grouping changes on unseen rows.
    train, held = [0]*64+[12]*32+[18]*32, [0]*64+[6]*32+[24]*32
    x, y, all_rows = columns(train,K),columns(held,K),(1<<128)-1
    check([z.bit_count() for z in train] == [z.bit_count() for z in held]
          and [z.bit_count() for z in x] == [z.bit_count() for z in y], "margins")
    plans = shape_plan(x,all_rows)
    check([t for t,_,_ in plans] == [128,96,96], "training counterexample")
    check(all(b == 0 for _,b,_ in plans), "same initial value")
    check([byte_counts(y,all_rows,b,l)[0] for _,b,l in plans] == [64,128,96],
          "test counterexample")
    cases = 0
    for k in range(1,5):
        m = 3
        for kind in (("ordered","dyadic") if k in (1,2,4) else ("ordered",)):
            trees = possible(0,k) if kind == "ordered" else (balanced(0,k),)
            tab = [[direct([x],0,t)[0] for x in range(1<<k)] for t in trees]
            for rows in combinations_with_replacement(range(1<<k),m):
                opt,b,t = choose(rows,k,kind)
                brute = min(sum(costs[x^a] for x in rows)
                            for costs in tab for a in range(1<<k))
                got = measure(columns(rows,k),(1<<m)-1,b,t)
                check(opt == brute == got[0] and got == direct(rows,b,t),
                      (k,kind,rows,got,opt,brute))
                cases += 1
    # Bound 19/18 on the scan: a tie in terms need not be a tie in parity.
    rows = [0,5]
    _,b,t = choose(rows,3,"ordered")
    check(b == 0 and direct(rows,b,t) == (2,0)
          and direct(rows,1,t) == (2,2), "parity gap")
    alternating = ((1<<K)-1)//3
    rows = [alternating]*64 + [alternating*2]*64 + [0]
    cols = columns(rows,K)
    check(majority(cols,len(rows)) == 0, "majority witness")
    opt,b,t = choose(rows,K,"dyadic")
    check(opt == 128 and direct(rows,b,t)[0] == opt
          and direct(rows,0,t)[0] == 8192, "majority gap")
    # A two-bit optimum in each half can lose at their parent.
    for rows, expected in (([0,0,1,14,14],4), ([0,0,3,15,15],3)):
        check(choose(rows,4,"dyadic")[0] == expected, "local decisions")
    def paired(node):
        if isinstance(node,int):
            return 2*node,2*node+1
        return paired(node[0]),paired(node[1])

    # Four adjacent pairs permit exactly five ordered binary trees.
    trees = [paired(t) for t in possible(0,4)]
    check(len(trees)==5,"eight shapes")
    for sample in ([0,7,255], [85,170,12,18,126], [19,31,52,110,240,252]):
        opt,b,t = choose(sample,8,"eight")
        brute = min(direct(sample,x,u)[0] for u in trees for x in range(256))
        check(t in trees and opt == brute == direct(sample,b,t)[0],"eight")
    print("self-test, exhaustive row multisets and tree families", cases)


def read(table):
    with (ROOT/"results/row-order"/table).open() as f:
        return list(DictReader(f))


def compare():
    arms = {(r["case"],r["method"],r["phase"]):int(r["insns"])
            for r in read("bias/arm/counts.csv")}
    plans = {p["case"]:p for p in read("arbor/plans.csv") if p["method"]=="center"}
    for rec in read("bias/cases.csv"):
        name,m = rec["case"],int(rec["m"])
        raw = (ROOT/"build/row-groups-inputs"/(name+".pmm1")).read_bytes()
        end = 64+m*K
        check(sha256(raw[64:end+512]).hexdigest() == rec["inputs"], "input hash")
        data = raw[64:end]
        xs = data.translate(bytes([48,49])+bytes([63])*254)
        check(63 not in xs,"nonbinary")
        rows = [int(xs[i:i+K][::-1],2) for i in range(0,len(xs),K)]
        # Use bit 0 of each byte, so striding the matrix columns is enough.
        cols = [int.from_bytes(data[j::K],"little") for j in range(K)]
        mask = int.from_bytes(bytes([1])*m,"little")
        ref = arms[name,"early","full"]
        t = 2*int(rec["loops"]) + int(rec["tail"])
        check(ref == formula(m,t,int(rec["tail"]),int(plans[name]["pairs"])),
              (name,"bias constants"))
        base = majority(cols,m)
        dyadic = balanced(0,K)
        result = {"early":(t,ref)}
        def add(label, b, tree):
            n,o = measure(cols, mask, b, tree)
            result[label] = n,formula(m,n,o,124 if tree=="groups" else 127)
        for label,shape in [("dy",dyadic),("adj","adjacent"),
                            ("triangle","triangles"),("groups","groups")]:
            add(label+"-0",0,shape)
            add(label+"-major",base,shape)
        for n in (3,16,128):
            sm = centered(rows,n)
            c = columns(sm,K)
            mid = majority(c,n)
            add("groups-mode"+str(n),group_mode(sm),"groups")
            add("dy-major"+str(n),mid,dyadic)
            for kind in (("dyadic","eight") if n == 128 else ("dyadic",)):
                cost,b,tree = choose(sm,K,kind)
                sample = measure(c,(1<<n)-1,b,tree)
                check(sample[0] == cost and sample == direct(sm,b,tree), (name,kind))
                add(kind+str(n),b,tree)
        def test_plan(tag, plan):
            _,b,layout = plan
            n,o = byte_counts(cols,mask,b,layout)
            result[tag] = n,formula(m,n,o,124)
        test_plan("fixed-0",(0,0,FIXED))
        test_plan("fixed-major",(0,base,FIXED))
        for n in (3,16,128,m):
            sample,select = ((columns(centered(rows,n),K),(1<<n)-1)
                             if n != m else (cols,mask))
            methods = shape_plan(sample,select)
            check(methods[0][0] >= methods[1][0] >= methods[2][0],"nested classes")
            for label,method in zip(("fixed","two","four"),methods):
                v,b,layout = method
                check(byte_counts(sample,select,b,layout)[0] == v,"layout count")
                test_plan(label+("-all" if n == m else str(n)),method)
            if n in (128,m):
                val,flip,part = choose_parts(sample,select)
                check(methods[2][0] >= val,"byte optimum")
                check(parts_counts(sample,select,flip,part)[0] == val,"plan")
                v,o = parts_counts(cols,mask,flip,part)
                result["parts"+("-all" if n == m else str(n))] = v,formula(m,v,o,124)
        variation = sum((a^b).bit_count() for a,b in zip(rows,rows[1:]))
        for tag in ("fixed","two","four","parts"):
            regret = result[tag+"128"][0] - result[tag+"-all"][0]
            check(0 <= 128*regret <= m*variation, "midpoint bound")
        # Same first 128 and validation gap as the transfer experiments.
        # Use a separate dictionary for the suffix. No choice uses suffix rows.
        tail = mask & ~((1 << (192*8))-1)
        tc = [col & tail for col in cols]
        held = {}
        for kind in ("dyadic","eight"):
            _,b,tree = choose(rows[:128],K,kind)
            held[kind] = measure(tc,tail,b,tree)[0]
        held["major"] = measure(tc,tail,majority(columns(rows[:128],K),128),dyadic)[0]
        held["groups"] = measure(tc,tail,group_mode(rows[:128]),"groups")[0]
        for label,(_,b,schedule) in zip(("fixed","two","four"),
                                        shape_plan(columns(rows[:128],K),(1<<128)-1)):
            held[label] = byte_counts(tc,tail,b,schedule)[0]
        _,b,schedule = choose_parts(columns(rows[:128],K),(1<<128)-1)
        held["parts"] = parts_counts(tc,tail,b,schedule)[0]
        # This per-input minimum is a retrospective bound. It does not
        # represent an executable choice rule or price the host-side design.
        allowance = {r:min(arms[name,v,"setup"] + r*arms[name,v,"full"]
                           for v in ("dense","index","word4","word-rot","early"))
                     for r in (1,16,128)}
        yield rec["band"], name, m, result, held, allowance

def fixtures():
    samples = list(compare())
    check(len(samples) == 42, "expected 42 inputs")
    for label,bands in (("public",{"public"}),("columns",{"columns"}),
                        ("pieces",{"piece8","piece4","piece2","piece1"}),
                        ("other",{"iid","few","cloud"}),("all",None)):
        part = [x for x in samples if bands is None or x[0] in bands]
        print(label,len(part),"inputs",sum(x[2] for x in part),"rows")
        print("name / terms / estimated instructions / beats early / early/model median")
        for key in part[0][3]:
            t = [x[3][key][0] for x in part]
            v = [x[3][key][1] for x in part]
            old = [x[3]["early"][1] for x in part]
            print(key,sum(t),sum(v),sum(u<w for u,w in zip(v,old)),
                  round(median(y/x for x,y in zip(v,old)),5))
        for tag in ("eight128", "groups-mode128","fixed128","two128","four128","parts128"):
            diffs = [x[3]["early"][1]-x[3][tag][1] for x in part]
            print(tag,"extra left instructions allowed per row (R=1,16,128)",
                  [round(sum(diffs)*r/sum(x[2] for x in part),2) for r in (1,16,128)])
            print(tag, "positive budget count vs best of five",
                  [sum(x[5][r] > r*x[3][tag][1] for x in part) for r in (1,16,128)])
        print("suffix terms", {k:sum(x[4][k] for x in part) for k in part[0][4]})
        for key in ("two128","four128","four-all","parts128","parts-all"):
            v = [x[3][key][1]-x[3]["fixed128"][1] for x in part]
            print(key,"vs fixed128, less/equal/more",
                  sum(x<0 for x in v),v.count(0),sum(x>0 for x in v))
        for key in ("four128","parts128"):
            pairs = [(x[3]["fixed128"][1],x[3][key][1]) for x in part]
            delta = sum(a-b for a,b in pairs)/sum(x[2] for x in part)
            print(key,"vs fixed128, >1.05x / median / allowed extra per row 1,16,128",
                  sum(20*a>21*b for a,b in pairs),round(median(a/b for a,b in pairs),5),
                  [round(delta*n,3) for n in (1,16,128)])
        for key in ("dyadic128","eight128","groups-mode128"):
            v = [x[3][key][1]-x[3]["dy-major128"][1] for x in part]
            print(key,"vs dy-major128, less/equal/more",
                  sum(x<0 for x in v), v.count(0),sum(x>0 for x in v))


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures",action="store_true")
    args = parser.parse_args()
    self_test()
    if args.fixtures:
        fixtures()
