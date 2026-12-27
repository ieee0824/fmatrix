"""Recount the 256 most frequent projected masks for each candidate interval."""
from argparse import ArgumentParser
from array import array
from functools import reduce
from operator import or_
from random import Random

from armprobe.report import require
from row_compact import read
from row_order import output
import row_anchor_arm as ac
from row_paths_arm import contents
import row_votes_arm as votes
from row_hot_oracle import solve


ROOT = votes.ROOT.parent/"hot"
MODES = ("price","once","four","proof")
FIELDS = ("case","m","k","degree","nnz","minimum","maximum","inputs","answer")
DETAIL = ("start","end","q","support","rare","positive","negative")


def extra(m,p):
    rng = Random(202612280900+m)
    words = []
    for _ in range(m):
        u = 0
        for h in range(5):
            x,r,j = rng.randrange(256),rng.randrange(256),rng.randrange(8)
            y = x^((x>>1)|((x&1)<<7))
            if r<p:
                y ^= 1<<j
            for d in range(8):
                u |= ((x>>d&1)|((y>>d&1)<<1))<<(16*h+2*d)
        words.append(u)
    b = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    return ac.materialize(f"hot-interior-{p}-{m}","interior",words,b),words


def cases():
    for r in read(votes.ROOT/"cases.csv"):
        c = r["case"]
        if c.startswith("corpus-") or c.startswith("votes-") and int(r["m"])==12289:
            yield dict({k:r[k] for k in FIELDS},band="public" if c.startswith("corpus-") else "edge"),contents(r)[0]
    for m in (1021,12289):
        for p in (1,8,32):
            yield extra(m,p)


def project(words):
    mask = reduce(or_,words)
    live = [j for j in range(mask.bit_length()) if mask>>j&1] or [0]
    return [sum((x>>j&1)<<i for i,j in enumerate(live)) for x in words]


def pack(name,mode,info):
    parts = info["parts"]
    row = dict(case=name,method=mode,groups=len(parts))
    for k in ("fee","lower","rounds","evaluated"):
        row[k] = info[k]
    for k in DETAIL:
        row[k] = " ".join(str(p[k]) for p in parts)
    return row


def fields(row):
    parts = list(zip(*(map(int,row[k].split()) for k in DETAIL),strict=True))
    return [dict(zip(DETAIL,p,strict=True)) for p in parts]


def check(r,plans):
    m = int(r["m"])
    fee,lo,ev = 1<<30,0,0
    for mode in MODES:
        a = plans[mode]
        parts = fields(a)
        require(1<=len(parts)==int(a["groups"])<=16 and a["case"]==r["case"],"shape")
        cost,end = 0,0
        for rec in parts:
            i,j,q,t,rare,pos,neg = (rec[k] for k in DETAIL)
            require(i==end and i<j<=128 and 1<=t<=768 and q==min(256,t),"support")
            require(0<=rare<=pos+neg and min(pos,neg)>=0 and
                    (rare==0)==(q==t)==(pos+neg==0) and rare>=t-q,"residuals")
            cost += 6*m+(12*((j-i+7)//8)+1)*q+24*(pos+neg)
            end = j
        low,rounds,used = (int(a[k]) for k in ("lower","rounds","evaluated"))
        require(cost==int(a["fee"])<=fee and low<=cost and
                0<=rounds<=used<=16*rounds,"bounds")
        if mode=="price":
            require(cost==low and used==0 and all(p["support"]<=256 for p in parts),"price")
            if r["band"]!="interior":
                old = next(x for x in read(votes.ROOT/"plans.csv") if x["case"]==r["case"] and x["method"]=="price")
                require(int(old["fee"])==cost and old["sizes"]==a["q"] and
                        list(map(int,old["widths"].split()))==[x["end"]-x["start"] for x in parts],"prior fee")
        else:
            require(low>=lo and used>=ev and (mode=="proof" or rounds<=dict(once=1,four=4)[mode]),"budget")
            lo,ev = low,used
        fee = cost
    require(fee==lo,"final proof")


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--offline",action="store_true")
    args = cli.parse_args()
    rows,entries = [],[]
    if args.offline:
        saved = {(r["case"],r["method"]):r for r in read(ROOT/"plans.csv")}
        inputs = [(r,None) for r in read(ROOT/"cases.csv")]
    else:
        inputs = cases()
    for r,words in inputs:
        name = r["case"]
        if words is None:
            plans = {mode:saved[name,mode] for mode in MODES}
        else:
            plans = {md:pack(name,md,a) for md,a in solve(project(words)).items()}
        check(r,plans)
        rows.append(r)
        entries.extend(plans[md] for md in MODES)
        print(name,*(f'{a["groups"]}:{a["fee"]}:{a["evaluated"]}' for a in plans.values()),flush=True)
    require(len(rows)==len({r["case"] for r in rows})==26 and len(entries)==104,"coverage")
    for tag,data in (("cases",rows),("plans",entries)):
        output(ROOT/(tag+".csv"),data,args.check or args.offline)


if __name__=="__main__":
    main()
