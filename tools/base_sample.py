"""Choose a reference mask for three fixed positive-sum dictionaries.

Only A is inspected. The C-style instruction model is for comparing policies,
not a timing or a measurement of a specialized guest. Read-only.
"""
from argparse import ArgumentParser
from collections import Counter
from itertools import combinations_with_replacement, product
from math import comb

import arbor_sample as sample
from turns_rival_basis import check, columns

K = 128
BLOCKS = (3,)*24 + (2,)*28
PAIRS = {"adj":127, "tree":127, "groups":124}
COMMON = ("zero","all","head128","mid128","head7","mid7","head3","mid3")
BANDS = ("public","columns","pieces","other")


def blocks(groups):
    start = 0
    for width in groups:
        yield start,width
        start += width


def indices(m, t):
    check(0 < t <= m, "sample size")
    return [(2*i+1)*m//(2*t) for i in range(t)]


def planes(rows, k=K):
    return [a for a,_ in columns(rows,k)]


def majority(col, m):
    return sum(1<<j for j,x in enumerate(col) if 2*x.bit_count()>m)


def patterns(col, m, groups):
    for start,width in blocks(groups):
        hits = [(1<<m)-1]
        for x in col[start:start+width]:
            hits = [v&~x for v in hits]+[v&x for v in hits]
        yield start,width,hits


def modes(col, m, groups=BLOCKS):
    """Most frequent value within each group. Choose the smallest on ties."""
    word = 0
    for start,_,hits in patterns(col,m,groups):
        choice = max(range(len(hits)),key=lambda i:hits[i].bit_count())
        word |= choice<<start
    return word


def adjust_one(col, m, ref, groups=BLOCKS):
    """Best change to exactly one group if it lowers the predicted instruction count."""
    live = (1<<m)-1
    odd = 0
    choices = []
    for start,width,hits in patterns(col,m,groups):
        old = ref>>start & ((1<<width)-1)
        odd ^= live^hits[old]
        freq = hits[old].bit_count()
        for new,rows in enumerate(hits):
            other = rows.bit_count()
            if old!=new and 7*other>5*freq:
                choices.append((freq-other,hits[old]|rows,ref^((old^new)<<start)))
    result = 0,0,ref
    for more,changed,candidate in choices:
        delta = 6*more-(odd^changed).bit_count()+odd.bit_count()
        if delta<0:
            result = min(result,(delta,more,candidate))
    return result[2]


def modes3(rows, groups=BLOCKS):
    """Three draws. On a three-way tie keep the middle draw."""
    a,b,c = rows
    word = 0
    for start,width in blocks(groups):
        mask = ((1<<width)-1)<<start
        word |= (b if (a^c)&mask else a)&mask
    return word


def optimal_adj(col, m):
    """Exact sum of ceil(run/2) on these m rows, tie by Hamming cost and mask."""
    full = (1<<m)-1
    states = {0:(0,0,0)}
    peak = 1
    for j,x in enumerate(col):
        new = {}
        for bit,active in enumerate((x,full^x)):
            weight = active.bit_count()
            for prev,(cost,hamming,mask) in states.items():
                unmatched = active&~prev
                candidate = (cost+unmatched.bit_count(), hamming+weight, mask|(bit<<j))
                if unmatched not in new or candidate < new[unmatched]:
                    new[unmatched] = candidate
        states = new
        peak = max(peak,len(states))
        check(peak<=2*m, "suffix parity bound")
    return min(states.values()),peak


def count(col, m, ref, method, groups=BLOCKS):
    """Sum of references and number of odd rows. All rows fit in bit planes."""
    live = (1<<m)-1
    delta = [x^live if ref>>j&1 else x for j,x in enumerate(col)]
    total = odd = 0
    if method=="adj":
        prev = 0
        for x in delta:
            prev = x&~prev
            total += prev.bit_count()
            odd ^= prev
    elif method=="tree":
        for x in delta:
            total += x.bit_count()
            odd ^= x
        while len(delta)>1:
            delta = [a&b for a,b in zip(delta[::2],delta[1::2],strict=True)]
            for x in delta:
                total -= x.bit_count()
                odd ^= x
    elif method=="groups":
        for start,width in blocks(groups):
            hit = 0
            for x in delta[start:start+width]:
                hit |= x
            total += hit.bit_count()
            odd ^= hit
    else:
        raise ValueError(method)
    return total,odd.bit_count()


def predict(method, m, total, odd):
    return 1713+20+14*PAIRS[method]+13*m+6*total-odd


def cases(rows):
    """Build candidates, then score the whole left operand, including sampled rows."""
    m = len(rows)
    col = planes(rows)
    choices = {"zero":0,"all":majority(col,m)}
    group = {"mode":modes(col,m)}
    group["one"] = adjust_one(col,m,group["mode"])
    adj,peaks = {},{}
    for t in (3,7,128):
        subset = [rows[j] for j in indices(m,t)]
        mid = planes(subset)
        choices[f"head{t}"] = majority(planes(rows[:t]),t)
        choices[f"mid{t}"] = majority(mid,t)
        group[f"mode{t}"] = modes3(subset) if t==3 else modes(mid,t)
        if t==3:
            group["mode3min"] = modes(mid,t)
        (cost,_,word),peaks[t] = optimal_adj(mid,t)
        check(count(mid,t,word,"adj")[0]==cost, "sample optimum")
        adj[f"dp{t}"] = word

    score = {}
    for method,extra in (("adj",adj),("tree",{}),("groups",group)):
        cache = {}
        for name,word in {**choices,**extra}.items():
            if word not in cache:
                total,odd = count(col,m,word,method)
                cache[word] = total,odd,predict(method,m,total,odd)
            score[method,name] = cache[word]
    optimum = score["groups","mode"][0]
    check(all(optimum <= value[0] for (method,_),value in score.items() if method=="groups"),
          "group optimum")
    check(score["groups","all"][0]<=2*optimum, "group majority bound")
    check(168*score["groups","all"][2]<=325*score["groups","mode"][2],
          "group majority instruction bound")
    check(score["groups","one"][2]<=score["groups","mode"][2], "one-group correction")
    return score,peaks


def fixtures():
    for r,rows in sample.inputs():
        label = r["band"]
        if label.startswith("piece"):
            label = "pieces"
        if label in ("cloud","few","iid"):
            label = "other"
        yield r["case"],label,len(rows),*cases(rows)


def mode3_word(a, b, c, width, run):
    """One word split into run groups of width two or three, with no crossing."""
    live = (1<<(width*run))-1
    low = live//((1<<width)-1)
    diff = a^c
    flags = (diff|(diff>>1)|((diff>>2) if width==3 else 0))&low
    select = (flags<<width)-flags
    return a^((a^b)&select)


def scalar(word, k, method):
    bits = [(word>>i)&1 for i in range(k)]
    if method=="adj":
        return sum((len(s)+1)//2 for s in format(word,f"0{k}b").split("0"))
    if method=="groups":
        return sum(bool(word>>j & ((1<<w)-1)) for j,w in blocks(BLOCKS))
    def visit(xs):
        if all(xs):
            return 1
        if len(xs)==1:
            return 0
        h = len(xs)//2
        return visit(xs[:h])+visit(xs[h:])
    return visit(bits)


def check_adj():
    # Small instances have a second exact answer by trying every reference.
    k = 4
    for rows in combinations_with_replacement(range(1<<k),3):
        col = planes(rows,k)
        best,peak = optimal_adj(col,len(rows))
        expected = min((sum(scalar(x^y,k,"adj") for x in rows),
                        sum((x^y).bit_count() for x in rows),y) for y in range(1<<k))
        check(best==expected, ("adjacent DP",rows,best,expected))
        check(peak<=6, "peak")
    # Every branching point is at even depth, every nonempty cluster is reachable.
    for m in (1,2,3,4,7,13,32,63,128):
        r = (m-1).bit_length()
        xs = [sum((a>>i&1)<<(2*i) for i in range(r)) for a in range(m)]
        _,peak = optimal_adj(planes(xs,2*r+1),m)
        check(peak==2*m, ("tight bound",m))


def check_sample():
    # For p in [(i-1)/L,i/L], bound (1-2p)*P(wrong)/p by opposite endpoints.
    # P(wrong)/p increases on [0,1/2] term by term for odd t.
    length = 8192
    for t,limit in ((3,316),(7,174)):
        worst = 0
        for i in range(1,length//2+1):
            v = sum(comb(t,r)*i**(r-1)*(length-i)**(t-r) for r in range(t//2+1,t+1))
            worst = max(worst,(length-2*i+2)*v)
        check(1000*worst < limit*length**t, "majority approximation")

    # The independent three-draw group bound is attained by this distribution.
    weights = [35]+[3]*7
    loss = 0
    for a,b,c in product(range(8),repeat=3):
        ref = modes3((a,b,c),(3,))
        check(ref==(a if a==c else b), "middle tie")
        loss += weights[a]*weights[b]*weights[c]*(56-weights[ref])
    check(49*loss==67*(56-35)*56**3, "mode3 expectation")
    for width,run in ((2,14),(3,8)):
        mask = (1<<(width*run))-1
        groups = (width,)*run
        for a,b,c in product(range(1<<width),repeat=3):
            # Vary neighboring groups as well as the tested group.
            words = tuple((v*0x9277493)&mask for v in (a,b,c))
            check(modes3(words,groups)==mode3_word(*words,width,run), "packed mode3")


def attack():
    # Same deterministic sample rows, same row/column degrees, different best references.
    m = 2560
    selected = set(range(128))
    for t in (3,7,128):
        selected.update(indices(m,t))

    def encode(x):
        return (((1<<61)-1)<<6)|((7-x)<<3)|x

    def make(counts):
        rest = [x for x,n in enumerate(counts)
                for _ in range(256*n-(len(selected) if x==0 else 0))]
        return [encode(0 if i in selected else rest.pop()) for i in range(m)]

    left,right = make((3,4,3,0)),make((6,1,0,3))
    check(all(left[i]==right[i]==encode(0) for i in selected), "common samples")
    check(all(x.bit_count()==64 for x in left+right), "common degree")
    a,b = planes(left),planes(right)
    check(list(map(int.bit_count,a))==list(map(int.bit_count,b)), "common frequencies")
    check(majority(a,m)==majority(b,m)==encode(0), "common majority")
    check(modes(a,m)==encode(1) and modes(b,m)==encode(0), "different mode")
    for col,expected in ((a,[3584,3072]),(b,[2048,4608])):
        got = [count(col,m,encode(i),"groups")[0] for i in (0,1)]
        check(got==expected, "common samples counterexample")
    return len(selected)


def check_scans():
    # Compare the bit-plane recurrences with independent row-at-a-time decoders.
    words = [0,(1<<K)-1]+[((1<<K)-1)//3,1<<(K-1),3,7,511,605]
    col = planes(words)
    for method in PAIRS:
        for ref in words:
            values = [scalar(x^ref,K,method) for x in words]
            check(count(col,len(words),ref,method)==(sum(values),sum(x%2 for x in values)),
                  "scalar check")
    rows = [0]*4+[9]*3
    col = planes(rows)
    check(modes(col,7)==0 and count(col,7,0,"groups")== (6,0), "unique modes")
    changed = adjust_one(col,7,0)
    check(count(col,7,changed,"groups")== (7,7), "one fewer instruction")
    left = right = 0
    for j,(start,_) in enumerate(blocks(BLOCKS)):
        left |= (1 if j<25 else 2)<<start
        right |= (2 if j<25 else 1)<<start
    col = planes([left,right])
    check(count(col,2,majority(col,2),"groups")== (104,0), "column majority")
    check(count(col,2,modes(col,2),"groups")== (52,2), "group mode")


def aggregate(items):
    keys = items[0][3]
    return {key:tuple(map(sum,zip(*(item[3][key] for item in items)))) for key in keys}


def report(label,items):
    total = aggregate(items)
    print(f"\n{label} cases={len(items)} rows={sum(r[2] for r in items)}",
          "max-states",*(max(r[4][t] for r in items) for t in (3,7,128)))
    print("dictionary reference   terms     odd  predicted  fewer/more vs column majority")
    for method in PAIRS:
        extra = [k for d,k in total if d==method and k not in COMMON]
        for name in (*COMMON,*extra):
            terms,odd,ins = total[method,name]
            changes = [r[3][method,name][2]-r[3][method,"all"][2] for r in items]
            print(f"{method:>10} {name:>9} {terms:7} {odd:7} {ins:10}",
                  sum(x<0 for x in changes),sum(x>0 for x in changes))
    return total


def main(args):
    if args.check:
        check_adj()
        check_sample()
        check_scans()
    print("shared positions in the two adversarial inputs",attack())
    if not args.fixtures:
        return
    items = list(fixtures())
    if args.verbose:
        print("case band rows method reference terms odd predicted")
        for key,band,m,score,_ in items:
            for (method,name),value in score.items():
                print(key,band,m,method,name,*value)
    total = report("all inputs",items)
    for band in BANDS:
        report(band,[r for r in items if r[1]==band])
    if args.check:
        check(Counter(r[1] for r in items)==dict(public=14,columns=7,pieces=12,other=9),
              "input inventory")
        check(total["adj","dp128"]==(4250107,93551,29323565), "adjacent totals")
        check(total["tree","all"]==(4120408,79080,28559842), "dyadic totals")
        check(total["groups","all"]==(4351012,105058,29915724), "majority totals")
        check(total["groups","mode"]==(4204227,109689,29030383), "mode totals")
        check(total["groups","mode3"]==(4974607,121917,33640435), "mode3 totals")
        check(total["groups","mode3min"][0]==4815066, "numeric tie control")
        check(total["groups","one"]==(4204246,111386,29028800), "one-group totals")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true",help="run proof controls and check totals")
    cli.add_argument("--fixtures",action="store_true",help="also read the 42 existing inputs")
    cli.add_argument("--verbose",action="store_true",help="include each input")
    main(cli.parse_args())
