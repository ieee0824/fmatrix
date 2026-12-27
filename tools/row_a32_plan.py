"""Independent Counter and endpoint DP for experiments/2026-12-28-zero-a32.md."""
from argparse import ArgumentParser
from array import array
from collections import Counter
from random import Random

from armprobe.columns import public_rows
from armprobe.report import require
from row_compact import read
from row_order import output
import row_hot_plan as hot
import row_a32_price as price


ROOT = hot.ROOT.parent/"a32"
MODES = ("clean","ham-one","ham-all","sign-one","sign-all")
OLD = ("price","once","proof")


def extra(c,band,serial,words):
    r = Random(202612281200+serial)
    rhs = array("b",[-128,127]+[r.randrange(-128,128) for _ in range(510)])
    return hot.ac.materialize(c,band,words,rhs),words


def cases():
    yield from hot.cases()
    digits = public_rows("mnist")
    for block in range(7):
        idx = [28*(j%28)+j//28 for j in range(128*block,min(128*block+128,784))]
        words = [sum((pics[k]>=128)<<i for i,k in enumerate(idx)) for pics in digits]
        yield extra("a32-columns-"+str(block),"columns",block,words)
    for w in (104,112,120):
        rng = Random(202612281100+w)
        words = ([rng.getrandbits(w) for _ in range(4096)] if w!=120
                 else [(i%256)*((1<<120)-1)//255 for i in range(4096)])
        yield extra("a32-coverage-"+str(w),"coverage",w,words)


class Part:
    def __init__(self,i,j,hist):
        self.start,self.end = i,j
        self.support = len(hist)
        self.q = min(256,len(hist))
        self.rare = sum(sorted(hist.values(),reverse=True)[256:])
        self.build = price.table(j-i,self.q)
        self.choices = {}

    def fee(self,kind):
        if kind in self.choices:
            p,n = self.choices[kind]
            return self.build+13*p+17*n
        return self.build+13*self.rare

    def ready(self,kind):
        return not self.rare or kind in self.choices

    def evaluate(self,words,kind):
        require(self.rare and not self.ready(kind),"repeat")
        hist = Counter((x>>self.start)%(1<<(self.end-self.start)) for x in words)
        order = sorted(hist,key=lambda x:(-hist[x],x))
        p = n = 0
        for x in order[256:]:
            # Use the actual two set differences for all 256 candidates.
            # min retains the first rank in ties.
            if kind=="ham":
                y = min(order[:256],key=lambda y:(x^y).bit_count())
            else:
                y = min(order[:256],key=lambda y:13*(x&~y).bit_count()+17*(y&~x).bit_count())
            p += hist[x]*(x&~y).bit_count()
            n += hist[x]*(y&~x).bit_count()
        self.choices[kind] = p,n

    def report(self,kind):
        require(self.ready(kind),"unresolved")
        p,n = self.choices.get(kind,(0,0))
        return dict(start=self.start,end=self.end,q=self.q,support=self.support,
                    rare=self.rare,positive=p,negative=n)


def rank(cost,path):
    return cost,len(path),tuple(p.start for p in reversed(path))


def dp(edges,m,kind):
    n = len(edges)-1
    cur = {0:(0,())}
    best = None
    for g in range(1,min(16,n)+1):
        nxt = {}
        for j in range(g,n+1):
            for part in edges[j]:
                if part.start not in cur or kind=="clean" and part.rare:
                    continue
                cost,path = cur[part.start]
                v = cost+part.fee(kind)
                if j not in nxt or v<nxt[j][0]:
                    nxt[j] = v,path+(part,)
        if n in nxt:
            cost,path = nxt[n]
            cost += (6*g+10)*m+price.dispatch(g)+65*(kind!="clean")
            if best is None or rank(cost,path)<rank(*best):
                best = cost,path
        cur = nxt
    require(best is not None,"no path")
    return best


def report(best,lower,rounds,used,kind):
    cost,path = best
    return dict(fee=cost,lower=lower,rounds=rounds,evaluated=used,
                parts=[p.report(kind) for p in path])


def solve(words):
    n,m = max(1,max(words).bit_length()),len(words)
    edges = [[] for _ in range(n+1)]
    for i in range(n):
        cols = [x>>i for x in words]
        for j in range(i+1,n+1):
            mask = (1<<(j-i))-1
            hist = Counter(x&mask for x in cols)
            if len(hist)>768:
                break
            edges[j].append(Part(i,j,hist))
    clean = dp(edges,m,"clean")
    out = {"clean":report(clean,clean[0],0,0,"clean")}
    for kind in ("ham","sign"):
        best = clean
        rounds = used = 0
        while True:
            cost,path = dp(edges,m,kind)
            if rank(cost,path)>=rank(*best):
                break
            pending = [p for p in path if not p.ready(kind)]
            if not pending:
                best = cost,path
                break
            if rounds==1:
                out[kind+"-one"] = report(best,cost,rounds,used,kind)
            for p in pending:
                cost -= p.fee(kind)
                p.evaluate(words,kind)
                cost += p.fee(kind)
            rounds += 1
            used += len(pending)
            if rank(cost,path)<rank(*best):
                best = cost,path
        out[kind+"-all"] = report(best,best[0],rounds,used,kind)
        out.setdefault(kind+"-one",out[kind+"-all"])
    return out


def actual(r,p):
    parts = hot.fields(p)
    require(p["case"]==r["case"] and int(p["groups"])==len(parts),"shape")
    end = 0
    widths,sizes = [],[]
    add = sub = 0
    for part in parts:
        i,j,q,t = (part[k] for k in ("start","end","q","support"))
        require(i==end and i<j<=128 and 0<t<=768 and q==min(t,256),"part")
        a,b,u = (part[k] for k in ("positive","negative","rare"))
        require(min(a,b,u)>=0 and (u>0)==(t>256) and u<=a+b<=u*(j-i),"tail")
        end = j
        widths.append(j-i)
        sizes.append(q)
        add += a
        sub += b
    return price.predict(int(r["m"]),widths,sizes,add,sub)


def check(r,plans):
    fees = {name:actual(r,p) for name,p in plans.items()}
    for name in MODES:
        p = plans[name]
        cost,lower,rounds,used = (int(p[k]) for k in ("fee","lower","rounds","evaluated"))
        require(cost==fees[name] and lower<=cost<=fees["clean"] and 0<=rounds<=used<=16*rounds,
                "plan bounds")
        if name.endswith("one"):
            require(rounds<=1 and lower<=fees[name[:-3]+"all"]<=cost,"one pass")
        else:
            require(cost==lower,"proof")
        if name=="clean":
            require(used==0 and all(int(x)<=256 for x in p["support"].split()),"clean")
    require(fees["sign-all"]<=fees["ham-all"]<=min(fees[k] for k in OLD),"optimal family")
    require(fees["clean"]<=fees["price"],"clean family")


def main(args):
    rows,records = [],[]
    past = {(x["case"],x["method"]):x for x in read(hot.ROOT/"plans.csv")}
    if args.offline:
        saved = {(x["case"],x["method"]):x for x in read(ROOT/"plans.csv")}
        inputs = [(r,None) for r in read(ROOT/"cases.csv")]
    else:
        inputs = cases()
    for r,words in inputs:
        c = r["case"]
        if words is None:
            plans = {k:saved[c,k] for k in OLD+MODES}
        else:
            words = hot.project(words)
            if (c,"price") in past:
                plans = {k:past[c,k] for k in OLD}
            else:
                old = hot.solve(words)
                plans = {k:hot.pack(c,k,old[k]) for k in OLD}
            plans.update({k:hot.pack(c,k,v) for k,v in solve(words).items()})
        if (c,"price") in past:
            require(all(past[c,k]==plans[k] for k in OLD),"old plan")
        check(r,plans)
        rows.append(r)
        records.extend(plans[k] for k in OLD+MODES)
        print(c,*(f'{p["groups"]}/{p["evaluated"]}' for p in plans.values()),flush=True)
    require(len(rows)==len({r["case"] for r in rows})==36 and len(records)==288,"coverage")
    for name,data in [("cases",rows),("plans",records)]:
        output(ROOT/(name+".csv"),data,args.check or args.offline)


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--offline",action="store_true")
    main(cli.parse_args())
