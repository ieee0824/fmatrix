"""Unlimited-width byte dictionaries. Independent Python projection and partition reference."""
from argparse import ArgumentParser
from collections import Counter
from functools import cache
from hashlib import sha256
from itertools import combinations
import os
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

from armprobe.report import require
from row_compact import read
import row_corpus128_arm as corpus
from row_match import FIXTURES
from row_order import output
from row_trios_arm import REVERSE,unpack

ROOT = corpus.ROOT.parent/"widekeys"
LIMITS = (3,4,16)


def bits(mask):
    while mask:
        i = mask&-mask
        yield i.bit_length()-1
        mask ^= i


def packed(r):
    name,m = r["case"],int(r["m"])
    data = (FIXTURES/(name+".pmm1")).read_bytes()[64:64+m*128+512]
    require(sha256(data).hexdigest()==r["inputs"],"wrong input "+name)
    keep = corpus.ids(r)
    return [int.from_bytes(bytes(REVERSE[data[i+8*g:i+8*g+8]] for g in keep),"little")
            for i in range(0,m*128,128)]


def projections(r):
    """Count projected 128-bit words, stopping only at the 257th distinct value."""
    words = packed(r)
    n = len(corpus.ids(r))
    touched = Counter()
    q = {}
    for mask in range(1,1<<n):
        if mask.bit_count()>1 and any(mask^(1<<j) not in q for j in bits(mask)):
            continue
        test = sum(255<<(8*j) for j in bits(mask))
        seen = set()
        count = 0
        for count,x in enumerate(words,1):
            seen.add(x&test)
            if len(seen)>256:
                break
        width = mask.bit_count()
        touched[width,"reads"] += count
        touched[width,"measured"] += 1
        if len(seen)<=256:
            q[mask] = len(seen)
            touched[width,"possible"] += 1
    return q,touched


def charge(m,kind):
    return (6*m,12,1) if kind=="ops" else (m+4,1,8)


def solve(keep,m,q,limit,kind):
    n = len(keep)
    alpha,beta,gamma = charge(m,kind)
    candidates = [[] for _ in range(n)]
    # Remove the largest remaining ID. The low 21*n bits of the cost
    # encode smaller parts and lexicographically sorted IDs at the first
    # differing smallest part member, independently of traversal order.
    for part,v in q.items():
        size = part.bit_count()
        if size>limit:
            continue
        elem = list(bits(part))
        tag = (size<<16)+(65535-sum(1<<(15-i) for i in elem))
        key = ((alpha+(beta*size+gamma)*v)<<(21*n))+(tag<<(21*(n-1-elem[0])))
        candidates[elem[-1]].append((part,key))
    choice = {}
    @cache
    def cost(mask):
        if not mask:
            return 0
        total,x = min((cost(mask^p)+v,p) for p,v in candidates[mask.bit_length()-1] if p&mask==p)
        choice[mask] = x
        return total
    mask = (1<<n)-1
    fee = cost(mask)>>(21*n)
    cover = []
    while mask:
        part = choice[mask]
        cover.append(part)
        mask ^= part
    cost.cache_clear()
    cover.sort(key=lambda u:u&-u)
    groups = [(tuple(keep[i] for i in bits(u)),q[u]) for u in cover]
    require(sorted(i for g,_ in groups for i in g)==keep,"incomplete cover")
    keys = sum(v for _,v in groups)
    masks = sum(len(g)*v for g,v in groups)
    require(fee==alpha*len(groups)+beta*masks+gamma*keys,"score")
    return dict(fee=fee,parts=len(groups),largest=max(len(g) for g,_ in groups),keys=keys,mask_B=masks,
                states=len(choice)+1,cover=" ".join("+".join(map(str,g)) for g,_ in groups),
                sizes=" ".join(str(v) for _,v in groups))


def validate(r,q,touched):
    keep = corpus.ids(r)
    n = len(keep)
    card = unpack(r)
    for k in range(1,4):
        for ids in combinations(range(n),k):
            require(q.get(sum(1<<i for i in ids),257)==card[tuple(keep[i] for i in ids)],"marginals")
    for p,v in q.items():
        require(1<=p<1<<n and 1<=v<=256,"projection out of range")
        for i in bits(p):
            if p!=1<<i:
                sub = q[p^(1<<i)]
                require(sub<=v<=sub*q[1<<i],"projection inequality")
    for k in range(1,n+1):
        require(touched[k,"possible"]==sum(p.bit_count()==k for p in q),"size histogram")
        require(touched[k,"possible"]<=touched[k,"measured"]<=touched[k,"reads"]<=int(r["m"])*touched[k,"measured"],
                "census total")


def main(args):
    require(not args.offline or args.check,"--offline requires --check")
    require(not (args.offline and args.go),"--go needs original panels")
    if args.offline:
        census = read(ROOT/"census.csv")
        keys = read(ROOT/"keys.csv")
    trio = {x["case"]:x for x in read(corpus.ROOT/"plans.csv") if x["method"]=="active3"}
    allkeys,levels,plans = [],[],[]
    for r in read(corpus.ROOT/"cases.csv"):
        case,m = r["case"],int(r["m"])
        keep = corpus.ids(r)
        if args.offline:
            q = {int(x["mask"]):int(x["q"]) for x in keys if x["case"]==case}
            touched = Counter({(int(x["width"]),field):int(x[field]) for x in census if x["case"]==case
                               for field in ("measured","possible","reads")})
        else:
            q,touched = projections(r)
        validate(r,q,touched)
        allkeys.extend(dict(case=case,mask=mask,q=v) for mask,v in sorted(q.items()))
        levels.extend(dict(case=case,width=k,**{key:touched[k,key] for key in ("measured","possible","reads")})
                      for k in range(1,len(keep)+1))
        for kind in ("ops","space"):
            best = []
            for cap in LIMITS:
                p = solve(keep,m,q,cap,kind)
                if kind=="ops" and cap==3:
                    prior = trio[case]
                    require(int(prior["ops"])==p["fee"] and sorted(prior["parts"].split())==sorted(p["cover"].split()),
                            "changed active3 "+case)
                if best:
                    require(p["fee"]<=best[-1]["fee"],"bad tie order")
                best.append(p)
                plans.append(dict(case=case,m=m,n=len(keep),mode=kind,cap=cap,**p))
            if kind=="ops":
                print(case,len(q),[x["parts"] for x in best],[x["fee"] for x in best],flush=True)
    require(len(plans)==84,"panel count")
    for name,rows in (("plans",plans),("census",levels),("keys",allkeys)):
        output(ROOT/(name+".csv"),rows,args.check)
    if args.go:
        with TemporaryDirectory() as directory:
            dest = Path(directory)/"audit.csv"
            subprocess.run(["go","test","./internal/coindex","-run","^TestWidePublic$","-count=1"],
                           env=dict(os.environ,FMATRIX_WIDE_AUDIT=str(dest)),cwd=ROOT.parents[2],check=True)
            output(ROOT/"go.csv",read(dest),args.check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--offline",action="store_true")
    cli.add_argument("--go",action="store_true")
    main(cli.parse_args())
