"""Independent multiple-choice oracle using only the 26 development panels."""
from argparse import ArgumentParser
from csv import DictReader
from dataclasses import dataclass
from itertools import combinations_with_replacement, islice
from json import dumps, loads
from os import environ
from pathlib import Path
from random import Random
from subprocess import run

ROOT = Path(__file__).resolve().parents[1]
DEV = ROOT/"results"/"row-order"/"narrow"
HALF = {"byte2":"tile2","byte4":"tile4","bytedual2":"tdual2","bytedual4":"tdual4"}


@dataclass(frozen=True)
class Panel:
    name: str
    m: int
    items: tuple              # (bytes, cost, method), filtered by work area

    @property
    def local(self):
        return 32*self.m


def source(cap):
    # The fixed 26-by-27 development prefix is the only input. Stop at the
    # exact line counts, including the column-name lines, before parsing.
    with (DEV/"cases.csv").open(encoding="utf8",newline="") as f:
        names = list(DictReader(islice(f,1+26)))
    with (DEV/"plans.csv").open(encoding="utf8",newline="") as f:
        choices = list(DictReader(islice(f,1+26*27)))
    assert len(names)==26 and len(choices)==702 and sum(int(a["m"]) for a in names)==34738
    panels = []
    for i,r in enumerate(names):
        key = r["case"]
        part = choices[i*27:(i+1)*27]
        assert key.startswith("book-") and int(r["k"])==128 and all(a["case"]==key for a in part)
        assert len({a["method"] for a in part})==27
        keep = tuple((int(a["left_B"]),int(a["kernel"]),a["method"]) for a in part
                     if int(a["work_B"])<=cap)
        panels.append(Panel(key[5:],int(r["m"]),keep))
    return panels


def trim(options):
    out = []
    for x in sorted(options):
        if not out or x[1]<out[-1][1]:
            out.append(x)
    return out


def solve(tiles,budget,record=False):
    """Exact integer DP. No convex hull, ratios or rounding."""
    options = [trim(v.items) for v in tiles]
    room = budget-sum(v[0][0] for v in options)
    if room<0:
        return None
    alive = [(0,0,())]
    for row in options:
        room += row[0][0]
        tmp = {}
        for d,c,name in row:
            for b,t,path in alive:
                if d+b>room:
                    break
                if b+d not in tmp or c+t<tmp[b+d][0]:
                    tmp[b+d] = c+t, path+(name,) if record else ()
        alive = trim((b,t,p) for b,(t,p) in tmp.items())
    b,t,p = alive[-1]
    return t,b,p


def local(tiles):
    best = [min((c,b,n) for b,c,n in a.items if b<=a.local) for a in tiles]
    return sum(t for t,_,_ in best),sum(b for _,b,_ in best),tuple(n for _,_,n in best)


def skip(p):
    """Discard a byte plan when its paired halfword plan fits its own tile."""
    names = {name:(b,t) for b,t,name in p.items}
    def drop(v):
        b,t,name = v
        pair = names.get(HALF.get(name))
        return pair and pair[0]<=p.local and pair[1]<t
    return Panel(p.name,p.m,tuple(v for v in p.items if not drop(v)))


def sample(panels):
    pairs = []
    omitted = []
    reduced = list(map(skip,panels))
    for i,j in combinations_with_replacement(range(26),2):
        a,b = panels[i],panels[j]
        cap = a.local+b.local
        x = solve([a,b],cap,True)
        base = local([a,b])
        cut = solve([reduced[i],reduced[j]],cap,True)
        pairs.append((base[0]-x[0],a.name,b.name,base,x))
        omitted.append((cut[0]-x[0],a.name,b.name,cut,x))
    for name,seq in (("pair",pairs),("skip",omitted)):
        print(name,sum(r[0]>0 for r in seq),"of",len(seq),"largest",max(seq))


def cohorts(p):
    return dict(all=list(range(26)), short=list(range(20)), tall=list(range(20,26)),
                difference=list(range(14)), generated=list(range(14,26)))


def direct(p):
    for title,ids in cohorts(p).items():
        rows = [p[i] for i in ids]
        budget = sum(v.local for v in rows)
        x = solve(rows,budget,True)
        base = local(rows)
        free = sum(min(c for _,c,_ in a.items) for a in rows)
        print(title,budget,"local",base[:2],"pooled",x[:2],"without cap",free)
        for a,old,new in zip(rows,base[2],x[2]):
            if old!=new:
                print(" ",a.name,old,"->",new)
    sample(p)


def memory(p):
    # For the single joint call on all panels the fastest options all
    # fit, so no frontier/history/stream workspaces have to be allocated.
    peak = 0
    points = arcs = 0
    for a in p:
        front = trim(a.items)
        peak = max(peak,len(front))
        points += len(front)
        hull = []
        for b,c,_ in front:
            while len(hull)>=2:
                (x,y),(u,v) = hull[-2:]
                if (y-v)*(b-u)>(v-c)*(u-x):
                    break
                hull.pop()
            hull.append((b,c))
        arcs += len(hull)-1
    assert sum(min((t,b) for b,t,_ in a.items)[1] for a in p)<=sum(v.local for v in p)
    n = sum(len(a.items) for a in p)
    leaves = 1<<(max(1,arcs)-1).bit_length()
    size = 24*n+28*(points-len(p))+32*leaves+4*peak+16*len(p)+16
    print("options/Pareto/arcs/r",n,points,arcs,peak,"ARM32 arrays <=",size,"B")

def mixed(p):
    """Horizontal joins share m and have a natural 32 B per row per tile."""
    rng = Random(7315)
    for start,stop,hot in ((0,20,[9,15,17]),(20,26,[21,23])):
        for _ in range(48):
            count = rng.randrange(5,21)
            rows = [rng.choice(hot) if rng.randrange(3) else rng.randrange(start,stop)
                    for j in range(count)]
            yield rows,sum(p[i].local for i in rows)


def tighter(p):
    # A different cap is a sensitivity check, not the nominal 2-bit budget.
    for ids in cohorts(p).values():
        lo = sum(min(b for b,_,_ in p[i].items) for i in ids)
        hi = sum(min((t,b) for b,t,_ in p[i].items)[1] for i in ids)
        for j in range(1,16):
            yield ids,lo+(hi-lo)*j//16


def examples(seed,groups=80):
    rng = Random(seed)
    p,tests = [],[]
    for i in range(groups):
        ids = []
        for j in range(rng.randrange(4,16)):
            ids.append(len(p))
            # Similar slopes and unequal upgrades give fractional ambiguity.
            cost = 128
            options = [(1,cost,"base")]
            for k in range(rng.randrange(1,4)):
                w = rng.randrange(2,100)
                options.append((1+w,cost-w+rng.randrange(-5,6),str(k)))
            p.append(Panel(str(len(p)),1,tuple(options)))
        tests.append((ids,len(ids)+sum(max(b for b,t,_ in p[j].items)-1 for j in ids)//2))
    return p,tests


LIMITS = (0,1,2,4,8,16,32,64)


def driver(p,tests,limits=LIMITS):
    data = dict(Tiles=[[dict(Bytes=b,Cost=t) for b,t,_ in v.items] for v in p],
                Cases=[dict(Rows=ids,Budget=budget) for ids,budget in tests],Limits=limits)
    env = dict(environ, TRIT_BUDGET_CASES=dumps(data,separators=(",",":")))
    proc = run(["go","test","-count=1","-run","^TestBudgetDriver$","-v","./internal/tritbudget"],
               cwd=ROOT,env=env,text=True,capture_output=True)
    if proc.returncode:
        raise RuntimeError(proc.stderr+proc.stdout[-2000:])
    out = {}
    for x in proc.stdout.splitlines():
        if x.startswith("TRIT_PLAN "):
            _,i,limit,result = x.split(" ",3)
            out[int(i),int(limit)] = loads(result)
    assert len(out)==len(tests)*len(limits)
    return out


def check(label,p,tests):
    results = driver(p,tests)
    expected = [solve([p[i] for i in ids],budget)[:2] for ids,budget in tests]
    print(label,len(tests),"bounded / exact certificates / certified cost / optimal cost",
          "/ max lost / max certificate width / worst cost / worst certificate (ppm)")
    for limit in LIMITS:
        exact = certified = correct = gap = width = frac = bound = 0
        for j,(ids,budget) in enumerate(tests):
            q = results[j,limit]
            assert len(q["Choice"])==len(ids)
            pick = [p[i].items[v] for i,v in zip(ids,q["Choice"])]
            t,b,lo = q["Cost"],q["Bytes"],q["LowerBound"]
            assert sum(x[0] for x in pick)==b<=budget and sum(x[1] for x in pick)==t
            opt,size = expected[j]
            assert 0<=lo<=opt<=t
            assert limit or q["Exact"]
            assert not q["Exact"] or (b==size and t==opt==lo)
            exact += q["Exact"]
            certified += t==lo
            correct += t==opt
            gap = max(gap,t-opt)
            width = max(width,t-lo)
            assert lo>0
            frac = max(frac,((t-opt)*1000000+opt-1)//opt)
            bound = max(bound,((t-lo)*1000000+lo-1)//lo)
        print(" ",limit,exact,certified,correct,gap,width,frac,bound)


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--go",action="store_true",help="compare Go traceback and bounds with independent DP")
    args = parser.parse_args()
    for cap in (2048,4096):
        p = source(cap)
        print("work_B",cap)
        direct(p)
        memory(p)
        if args.go:
            pairs = [(ids,sum(p[i].local for i in ids))
                     for ids in combinations_with_replacement(range(26),2)]
            batch = [(ids,sum(p[i].local for i in ids)) for ids in cohorts(p).values()]
            check("nominal",p,pairs+batch+list(mixed(p)))
            check("tighter",p,list(tighter(p)))
    if args.go:
        check("synthetic",*examples(2001))


if __name__=="__main__":
    main()

