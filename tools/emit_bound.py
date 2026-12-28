"""Certify upper bounds on completed row labels by partitioning edge sets."""
from argparse import ArgumentParser
from collections import Counter
from itertools import combinations_with_replacement

from emit_fixed import SAVED, cases, records, require
from row_order import output

OUT = SAVED.parent/"emit"
TARGET = "pairs512-corpus-mnist-5"


def labels(job):
    # Only final uses count. Adding the two source arcs would give a lower
    # bound on releases, which would be unsound for the exclusion below.
    from emit_order import bits
    require(job.initial==job.old.bit_count(),"some old values have no final use")
    support = {v:0 for v in bits(job.all)}
    for j,mask in enumerate(job.F):
        for v in bits(mask):
            support[v] |= 1<<j
    return support


def upper(supports,n,k,goal):
    """Return a covering tree proving f(P)<=goal for |P|<=k, or None for a counterexample.

    A path +j forces edge j (one based), -j forbids it. A label has
    weight 10 even if another label requires exactly the same edges.
    """
    from emit_order import bits, unassigned
    require(0<=k<=n and all(0<=v<1<<n for v in supports),"support shape")
    proof = []
    def visit(left,subset,path):
        subset = [v for v in subset if v.bit_count()<=left]
        empty = subset.count(0)
        if empty>goal:
            return False
        def emit(kind,edge="",price="",spare="",bound=""):
            proof.append(dict(k=k,goal=goal,path=" ".join(map(str,path)),left=left,
                              candidates=len(subset),empty=empty,kind=kind,edge=edge,
                              price=price,spare=spare,bound=bound))
        if len(subset)<=goal:
            emit("count",bound=len(subset))
            return True
        freq = Counter(j for v in subset for j in bits(v))
        # Only a heuristic for choosing a price. Every accepted leaf
        # satisfies a separate integer inequality at its recorded price.
        center = round(10*(len(subset)-empty)/len(freq))
        for offset in (0,1,-1,2,-2,3,-3,5,-5):
            q = center+offset
            if q<=0 or 10*empty+left*q>=10*(goal+1) or 10*len(subset)-q*(len(freq)-left)>=10*(goal+1):
                continue
            spare = unassigned(subset,[10]*len(subset),n,q)
            cap = (spare+left*q)//10
            if cap<=goal:
                emit("flow",price=q,spare=spare,bound=cap)
                return True
        j = max(freq,key=freq.get)
        emit("branch",edge=j+1)
        mask = 1<<j
        return (visit(left-1,[s&~mask for s in subset],path+(j+1,)) and
                visit(left,[s for s in subset if not s&mask],path+(-j-1,)))
    return proof if visit(k,list(supports),()) else None


def certify(data):
    """One pass over each leaf certificate. No reliance on price/pivot selection."""
    from emit_order import unassigned
    supports = tuple(data.values())
    n = 225
    require(len(data)==444 and sum(v<255 for v in data)==219 and min(data)>=0 and
            all(data[j+255]>>j&1 for j in range(n)),"final labels")
    proof = []
    for k,goal in ((36,64),(100,188)):
        nodes = upper(supports,n,k,goal)
        require(nodes is not None,"counterexample to stage bound")
        pending = {"":(0,0)}
        for row in nodes:
            chosen,denied = pending.pop(row["path"])
            left = k-chosen.bit_count()
            rest = [s&~chosen for s in supports if not s&denied and (s&~chosen).bit_count()<=left]
            require((left,len(rest),rest.count(0))==(row["left"],row["candidates"],row["empty"]),"branch")
            if row["kind"]=="branch":
                j = row["edge"]
                bit = 1<<(j-1)
                require(1<=j<=n and left>0 and not bit&(chosen|denied),"branch partition")
                prefix = row["path"]+" " if row["path"] else ""
                pending[prefix+str(j)] = chosen|bit,denied
                pending[prefix+str(-j)] = chosen,denied|bit
            else:
                bound = len(rest)
                if row["kind"]=="flow":
                    price = row["price"]
                    spare = unassigned(rest,[10]*len(rest),n,price)
                    require(price>0 and spare==row["spare"],"allocation")
                    bound = (spare+price*left)//10
                require(bound==row["bound"]<=goal,"leaf cap")
        require(not pending,"incomplete partition")
        proof.extend(nodes)
    return proof


def small():
    n = 3
    count = 0
    for families in combinations_with_replacement(range(1<<n),4):
        for k in range(n+1):
            best = max(sum(not s&~p for s in families) for p in range(1<<n) if p.bit_count()<=k)
            require(upper(families,n,k,best) is not None and upper(families,n,k,best-1) is None,
                    "small search")
            count += 1
    print(count,"small systems checked at both thresholds")


def from_rows():
    from emit_order import Job, bits
    case = next(c for c in cases() if c.name==TARGET)
    job = Job(case.masks,case.edges,case.m)
    support = labels(job)
    # Reconstruct from individual rows, without transposing F.
    check = {}
    for row in case.old:
        old = set(row)
        used = 0
        for j,(a,b) in enumerate(case.edges):
            if a in old and b in old:
                old.remove(a)
                old.remove(b)
                used |= 1<<j
        for v in [i-1 for i in old]+[255+j for j in bits(used)]:
            check[v] = check.get(v,0)|used
    require(check==support,"per-row supports differ")
    return support


def main(args):
    small()
    require(args.fixtures or args.check,"use --fixtures to create the records or --check to replay")
    dest = OUT/"mnist5.csv"
    support = from_rows() if args.fixtures else {int(r["label"])-1:int(r["requires"],16) for r in records(dest)}
    output(dest,(dict(label=i+1,requires=format(v,"x")) for i,v in support.items()),args.check)
    tree = certify(support)
    output(OUT/"bounds.csv",tree,args.check)
    for k in (36,100):
        nodes = [r for r in tree if r["k"]==k]
        print(k,len(nodes),"nodes",dict(Counter(r["kind"] for r in nodes)),
              "upper",max(r["bound"] for r in nodes if r["bound"]!=""))


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--fixtures",action="store_true")
    parser.add_argument("--check",action="store_true")
    main(parser.parse_args())
