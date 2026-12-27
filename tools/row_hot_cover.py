"""Fixed-interval dictionary comparison. No timing claims are made by this oracle."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from itertools import product

from armprobe.report import require
from row_compact import read
from row_order import output
import row_hot_plan as hot
from row_hot_gap import prices, bounds
from row_hot_bound import closest_cost


def cover(freq,k,price,neighbours,prefer_degree):
    # Refuse a deletion if it would leave an omitted point without an
    # original nearest neighbour, including the newly omitted point.
    kept = set(freq)
    reverse = defaultdict(set)
    for x,others in neighbours.items():
        for y in others:
            reverse[y].add(x)
    for x in sorted(freq,key=lambda x:(price[x],len(neighbours[x]) if prefer_degree else 0,-x)):
        if not neighbours[x]&kept:
            continue
        if any(len(neighbours[y]&kept)==1 for y in reverse[x] if y not in kept):
            continue
        kept.remove(x)
        if len(kept)==k:
            return kept
    return None


def reverse_greedy(freq,k):
    # Watch any two closest surviving facilities per distinct client.
    # If neither is deleted the loss of the client's current owner
    # cannot change, even when the nearest distance is tied.
    xs = sorted(freq)
    n = len(xs)
    if not 1<=k<n:
        raise ValueError("budget")
    bits = [1<<i for i in range(n)]
    ranks = []
    for x in xs:
        layers = defaultdict(int)
        for y,b in zip(xs,bits,strict=True):
            layers[(x^y).bit_count()] |= b
        ranks.append(sorted(layers.items()))

    alive = (1<<n)-1
    watch = [set() for _ in xs]
    loss = [0]*n
    pair = [None]*n

    def refresh(i):
        if pair[i] is not None:
            a,b,v = pair[i]
            watch[a].remove(i)
            watch[b].remove(i)
            loss[a] -= v
        first = -1
        for d,mask in ranks[i]:
            active = alive&mask
            if not active:
                continue
            if first<0:
                f = active&-active
                first,level = f.bit_length()-1,d
                active ^= f
            if active:
                other = (active&-active).bit_length()-1
                delta = freq[xs[i]]*(d-level)
                pair[i] = first,other,delta
                loss[first] += delta
                watch[first].add(i)
                watch[other].add(i)
                return
        raise ValueError("need two remaining centers")

    for i in range(n):
        refresh(i)
    cost = 0
    for size in range(n,k,-1):
        victim = min((j for j in range(n) if alive&bits[j]),key=lambda j:(loss[j],-j))
        cost += loss[victim]
        alive ^= bits[victim]
        if size>k+1:
            for i in tuple(watch[victim]):
                refresh(i)
    return {x for x,b in zip(xs,bits,strict=True) if alive&b},cost


def relocate(freq,centers,width):
    members = defaultdict(list)
    ordered = sorted(centers,key=lambda x:(-freq[x],x))
    for x in freq:
        members[min(ordered,key=lambda y:(x^y).bit_count())].append(x)
    new = set()
    for c,group in members.items():
        weight = sum(freq[x] for x in group)
        word = c
        for j in range(width):
            ones = sum(freq[x] for x in group if x&(1<<j))
            if 2*ones>weight:
                word |= 1<<j
            elif 2*ones<weight:
                word &= ~(1<<j)
        new.add(word)
    return new


def selftest():
    tested = 0
    for weights in product(range(3),repeat=6):
        f = {x:w for x,w in enumerate(weights) if w}
        if len(f)<2:
            continue
        fee,near = prices(f)
        centers = set(f)
        for k in range(len(f)-1,0,-1):
            y = min(centers,key=lambda x:(closest_cost(f,centers-{x}),-x))
            centers.remove(y)
            kept,cost = reverse_greedy(f,k)
            require(centers==kept and cost==closest_cost(f,kept),"full rescoring")
            for flag in (False,True):
                chosen = cover(f,k,fee,near,flag)
                if chosen is not None:
                    require(closest_cost(f,chosen)==sum(fee[x] for x in f if x not in chosen),"cover")
            require(closest_cost(f,relocate(f,kept,3))<=cost,"majority")
            tested += 1
    return tested


def compare(name,kind,part,words,k=256):
    i,j = part["start"],part["end"]
    freq = Counter((x>>i)&((1<<(j-i))-1) for x in words)
    require(len(freq)==part["support"]>k,"support")
    base = set(sorted(freq,key=lambda x:(-freq[x],x))[:k])
    hotcost = closest_cost(freq,base)
    require(hotcost==part["positive"]+part["negative"],"reference")
    fee,near = prices(freq)
    obs,old,profile,integral,cert,cap,upper = bounds(freq,fee,k)
    data = dict(case=name,method=kind,start=i,end=j,q=len(freq),rare=part["rare"],
                old=old,profile=profile,integral=integral,cap=cap,upper=upper,
                free_lower=max(integral,cert),observed_lower=obs,hot=hotcost)
    best = hotcost
    for flag,label in [(False,"plain"),(True,"degree")]:
        chosen = cover(freq,k,fee,near,flag)
        data[label] = ""
        if chosen is not None:
            cost = closest_cost(freq,chosen)
            require(cost==sum(fee[x] for x in freq if x not in chosen),"covered")
            best = min(best,cost)
            data[label] = cost
    data["covered_best"] = best
    kept,cost = reverse_greedy(freq,k)
    require(cost==closest_cost(freq,kept),"reverse")
    new = relocate(freq,kept,j-i)
    alt = closest_cost(freq,new)
    require(alt<=cost and obs<=min(best,cost) and data["free_lower"]<=alt,"bounds")
    data.update(reverse=cost,observed_best=min(cost,best),majority=alt,unseen=len(new-freq.keys()),
                free_best=min(best,alt))
    return data


def records():
    plans = read(hot.ROOT/"plans.csv")
    for r,w in hot.cases():
        name = r["case"]
        words = hot.project(w)
        used = set()
        for row in plans:
            if row["case"]!=name:
                continue
            for part in hot.fields(row):
                key = part["start"],part["end"]
                if part["support"]<=256 or key in used:
                    continue
                used.add(key)
                yield compare(name,row["method"],part,words)
        print(name,len(used),flush=True)


def check(rows):
    require(len(rows)==len({(r["case"],int(r["start"]),int(r["end"])) for r in rows})==98,"count")
    for r in rows:
        v = {k:int(x) for k,x in r.items() if k not in ("case","method") and x!=""}
        require(v["rare"]<=v["old"]<=v["integral"]<=v["free_lower"]<=v["free_best"]<=v["observed_best"]
                and v["profile"]<=v["integral"]<=v["observed_lower"]<=v["observed_best"],"order")
        require(v["covered_best"]==min(v[k] for k in ("hot","plain","degree") if k in v) and
                v["observed_best"]==min(v["reverse"],v["covered_best"]) and
                v["free_best"]==min(v["majority"],v["covered_best"]),"best")
        require(v["majority"]<=v["reverse"] and v["free_lower"]==
                (v["observed_lower"] if v["upper"]<=v["cap"] else v["integral"]),"free")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--offline",action="store_true")
    args = cli.parse_args()
    print("tiny deletion checks",selftest())
    dest = hot.ROOT/"cover.csv"
    rows = read(dest) if args.offline else list(records())
    check(rows)
    output(dest,rows,args.offline or args.check)
    print("checked",len(rows),"distinct input intervals")
