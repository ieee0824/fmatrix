"""Exact signed repair counts with two fixed row codes, by a majority graph."""
from argparse import ArgumentParser
from collections import Counter,defaultdict
from functools import reduce
from itertools import product
from operator import and_,or_
from random import Random


def require(condition,reason):
    if not condition:
        raise ValueError(reason)


def flow(g,s,t):
    # Integer capacities, arbitrary multiplicities. The final reachable side
    # is the intersection of all minimum source sides.
    total = 0
    while True:
        via = {s:s}
        queue = [s]
        for i in queue:
            if t in via:
                break
            for j,v in g[i].items():
                if v and j not in via:
                    via[j] = i
                    queue.append(j)
        if t not in via:
            return total,set(via)
        cur = t
        path = []
        while cur!=s:
            prev = via[cur]
            path.append((prev,cur))
            cur = prev
        value = min(g[i][j] for i,j in path)
        for i,j in path:
            g[i][j] -= value
            g[j][i] += value
        total += value


def majority(l,r,ones,disjoint=False,occupied=None):
    # Source side means 1-P=1 for a left vertex, D=1 on the right.
    # Only strictly positive gains are included. Ties are removed here;
    # use the terminal graph below for the canonical full-lattice cut.
    s,t = len(l)+len(r),len(l)+len(r)+1
    a,b = Counter(),Counter()
    for (i,j),w in ones.items():
        a[i] += w
        b[j] += w
    a = {i:2*v-l[i] for i,v in a.items() if 2*v>l[i]}
    b = {j:2*v-r[j] for j,v in b.items() if 2*v>r[j]}
    g = [Counter() for _ in range(t+1)]
    for i,v in a.items():
        g[i][t] = v
    for j,v in b.items():
        g[s][len(l)+j] = v
    base = sum(a.values())+sum(b.values())
    pairs = occupied if disjoint else ones
    for i,j in pairs:
        if i in a and j in b:
            g[len(l)+j][i] = base+1 if disjoint else 2*ones[i,j]
    val,reachable = flow(g,s,t)
    return (sum(ones.values())-base+val,
            {i for i in a if i not in reachable},{j for j in b if len(l)+j in reachable})


def terminals(l,r,ones):
    s,t = len(l)+len(r),len(l)+len(r)+1
    g = [Counter() for _ in range(t+1)]
    for i,n in enumerate(l):
        g[s][i] = n
    for j,n in enumerate(r,len(l)):
        g[j][t] = n
    for (i,j),w in ones.items():
        j += len(l)
        g[s][i] -= w
        g[j][t] -= w
        g[i][j] = g[j][i] = w
    val,reach = flow(g,s,t)
    return val,{i for i in range(len(l)) if i not in reach},{j for j in range(len(r)) if len(l)+j in reach}


def packed(words,left,right,check=False):
    require(words and len(words)==len(left)==len(right) and min(words)>=0,"shape")
    nl,nr = max(left)+1,max(right)+1
    require(set(left)==set(range(nl)) and set(right)==set(range(nr)),"contiguous labels")
    l,r = [0]*nl,[0]*nr
    for i,j in zip(left,right,strict=True):
        l[i] += 1
        r[j] += 1
    peak = reduce(or_,words)
    p,d = [0]*nl,[0]*nr
    total,bad = 0,0
    while peak:
        bit = peak&-peak
        peak ^= bit
        ones = Counter((i,j) for x,i,j in zip(words,left,right,strict=True) if x&bit)
        cost,a,b = terminals(l,r,ones)
        if check:
            require(majority(l,r,ones)[0]==cost,"disagreement with majority graph")
        for i in a:
            p[i] |= bit
        for j in b:
            d[j] |= bit
        total += cost
        bad += int(cost>0)
    delta = 0
    for x,i,j in zip(words,left,right,strict=True):
        u,v = p[i],d[j]
        # x=0 and two predictions at that bit requires two subtractions.
        delta += (x&~(u|v)).bit_count()+(u&~x).bit_count()+(v&~x).bit_count()+(x&u&v).bit_count()
    require(delta==total,"prediction disagreement")
    return total,bad,p,d


def brute(edges,n,m,disjoint):
    answers = []
    for h in range(1<<(n+m)):
        a = {i for i in range(n) if h>>i&1}
        b = {j for j in range(m) if h>>(n+j)&1}
        if disjoint and any(i in a and j in b for i,j,_ in edges):
            continue
        value = sum(w*abs(x-int(i in a)-int(j in b)) for (i,j,x),w in edges.items())
        answers.append((value,a,b))
    best = min(z[0] for z in answers)
    return best,set.union(*(u for v,u,_ in answers if v==best)),set.intersection(*(u for v,_,u in answers if v==best))


def sequential(edges,reverse):
    # One complete pass: conditional median on the first partition,
    # then the median of the residual using the second partition.
    counts = Counter()
    for (i,j,x),w in edges.items():
        counts[(i,j)[reverse]] += w*(2*x-1)
    right = Counter()
    for (i,j,x),w in edges.items():
        a = (i,j)[reverse]
        b = (j,i)[reverse]
        right[b] += w*(1 if x and counts[a]<=0 else -1)
    return sum(w*abs(x-int(counts[(i,j)[reverse]]>0)-int(right[(j,i)[reverse]]>0))
               for (i,j,x),w in edges.items())


def check(edges,n,m):
    l,r = [0]*n,[0]*m
    ones = Counter()
    used = set()
    for (i,j,x),w in edges.items():
        l[i] += w
        r[j] += w
        used.add((i,j))
        if x:
            ones[i,j] += w
    exact = brute(edges,n,m,False)
    require(exact==terminals(l,r,ones),("terminal",edges,exact))
    for restrict in (False,True):
        val,a,b = majority(l,r,ones,restrict,used)
        expected = brute(edges,n,m,True)[0] if restrict else exact[0]
        require(expected==val==sum(w*abs(x-int(i in a)-int(j in b)) for (i,j,x),w in edges.items()),"majority")
        require(not restrict or all(i not in a or j not in b for i,j in used),"overlap")
    return exact[0],val


def labels(words):
    # Same low byte and frozen projection as row_tag_projection.prepare.
    classes = defaultdict(set)
    for x in words:
        classes[x&255].add(x)
    prefix = sorted(classes)
    common = {i:reduce(and_,classes[i]) for i in prefix}
    movable = reduce(or_,common.values())&~255
    tags = [(x^common[x&255])&~movable for x in words]
    ids = {k:i for i,k in enumerate(dict.fromkeys(tags))}
    rows = {k:i for i,k in enumerate(prefix)}
    return [rows[x&255] for x in words],[ids[u] for u in tags]


def check_pairs():
    from row_tags_arm import ROOT,read,FIXTURES,sf
    n = 0
    for r in read(ROOT/"cases.csv"):
        if r["band"] not in ("boundary","flip"):
            continue
        c = r["case"]
        words = sf.raw_words(r,(FIXTURES/(c+".pmm1")).read_bytes())
        left,right = labels(words)
        require(len(set(right))==256,"tag count")
        cost,bad,p,d = packed(words,left,right,True)
        require(cost==bad==int(r["band"]=="flip"),"bit boundary")
        require(all(x&255==i for i,x in enumerate(p)),"canonical first masks")
        print(c,"minimum",cost,"columns",bad)
        n += 1
    require(n==12,"missing pairs")


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--pairs",action="store_true")
    args = cli.parse_args()
    cases = list(product(range(2),repeat=3))
    count = 0
    for row in product(range(3),repeat=8):
        e = {c:w for c,w in zip(cases,row,strict=True) if w}
        check(e,2,2)
        count += 1
    print("2 x 2 multiplicities 0..2:",count)
    rng = Random(202612281517)
    for _ in range(1200):
        n,m = rng.randrange(1,5),rng.randrange(1,5)
        e = Counter((rng.randrange(n),rng.randrange(m),rng.randrange(2)) for _ in range(rng.randrange(1,28)))
        check(e,n,m)
    print("random weighted cases: 1200")
    for q in (3,4,19,255,10000):
        for bit in (0,1):
            e = {(0,0,0):q-1,(0,1,1):q,(1,0,1):q,(1,1,bit):1}
            require(check(e,2,2)==(2-bit,q-bit),"unbounded overlap gap")
            require(sequential(e,False)==sequential(e,True)==q-bit,"sequential majority")
    print("checked two-sided greedy and disjoint gaps up to q=10000")
    if args.pairs:
        check_pairs()


if __name__=="__main__":
    main()
