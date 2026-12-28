"""Replay saved Ribbon counters. No guest, board, clock or file output."""
from argparse import ArgumentParser
from collections import Counter, deque
from csv import DictReader
from dataclasses import dataclass
from pathlib import Path
from statistics import mean
from ribbon_oracle import FIXTURES, LINES, PLAIN, REPEAT, Decoder, decide, pack, unpack_frame

ROOT = Path(__file__).resolve().parents[1]
ARM = ROOT/"results/row-order/ribbon"
ZERO = ROOT/"results/zero-ram/ribbon"
MODES = "plain single lines repeat together cross expand greedy".split()
PAIRS = ("single/plain lines/single repeat/plain together/lines cross/together "
         "expand/cross greedy/cross cross/plain expand/greedy expand/plain").split()
BANDS = ["public", "columns", "pieces", "held"]


def require(condition,why):
    if not condition:
        raise ValueError(why)


def records(path):
    with path.open() as f:
        return list(DictReader(f))


def band(b):
    return "pieces" if b.startswith("piece") else b if b in ("public","columns") else "held"


def score(kind,n,w):
    """Relative cycles. Per-output and per-matrix constants deliberately omitted."""
    q,r = divmod(w,4)
    if kind=="plain":
        return 24+28*q+12*r
    if kind=="repeat":
        return 30+31*q+12*r
    if kind=="cross":
        require(n*w%4==0,"cross alignment")
        return 30+31*(n*w//4)
    require(kind=="lines","tag")
    return 30+n*(31*q+12*r)


def step_cost(s):
    return score(s.kind,s.n,s.w)


def best_plan(rows,upper,policy):
    """Shortest path under the fixed relative prices, including repeat windows."""
    require(policy in ("same","short","all"),"expansion policy")
    m = len(rows)
    lengths = list(map(len,rows))
    if 128 in lengths:
        return [PLAIN[t] for t in lengths]
    # A single dedicated tag loses to plain: 6+3*(w//4) extra cycles.
    # For 2 or 3 rows only a 3->4 or 7->8 fill can improve the smallest width.
    # For 4 rows the cross-word price increases strictly with width.
    dp,back,window = [0],[],deque()
    for j,t in enumerate(lengths,1):
        widen = (policy=="all" or policy=="short" and t<8)
        width = t+int(widen and t%4==3 and upper[j-1]>t and t<127)
        best = PLAIN[width]
        price = dp[-1]+step_cost(best)
        low,hi = t,min(8,upper[j-1])
        for n in range(2,min(4,j)+1):
            i = j-n
            low,hi = max(low,lengths[i]),min(hi,upper[i])
            if low>hi or not low:
                break
            w = low+int(policy!="same" and n!=4 and low%4==3 and hi>low)
            step = LINES[n,w,True]
            value = dp[i]+step_cost(step)
            if value<price:
                best,price = step,value
        if j<2 or t>8 or rows[j-1]!=rows[j-2]:
            window.clear()
        else:
            while window and window[0]<j-255:
                window.popleft()
            while window and dp[window[-1]]>dp[j-2]:
                window.pop()
            window.append(j-2)
            i = window[0]
            step = REPEAT[j-i,width]
            value = dp[i]+step_cost(step)
            if value<price:
                best,price = step,value
        back.append(best)
        dp.append(price)
    out = []
    while m:
        step = back[m-1]
        out.append(step)
        m -= step.n
    require(sum(map(step_cost,out))==dp[-1],"recovered price")
    return out[::-1]


def exhaustive(rows,upper,policy):
    """Small independent DP with every admissible span, width and repeat length."""
    dp = [0]
    for j,row in enumerate(rows,1):
        t = len(row)
        end = t if policy=="same" or policy=="short" and t>=8 else min(127,upper[j-1])
        price = min(dp[j-1]+step_cost(PLAIN[w]) for w in range(t,end+1))
        for n in range(1,min(j,4)+1):
            low = max(map(len,rows[j-n:j]))
            hi = min(upper[j-n:j])
            if policy=="same":
                hi = min(low,hi)
            for w in range(max(1,low),min(8,hi)+1):
                for cross in (False,True):
                    price = min(price,dp[j-n]+step_cost(LINES[n,w,cross]))
        for n in range(2,min(255,j)+1):
            if rows[j-n]!=row:
                break
            for w in range(t,min(8,end)+1):
                price = min(price,dp[j-n]+step_cost(REPEAT[n,w]))
        dp.append(price)
    return dp[-1]


def small():
    # Synthetic rows here encode lengths and equality only.
    from random import Random
    r = Random(1307)
    for policy in ("same","short","all"):
        for i in range(80):
            t = r.randrange(0,14)
            rows = [bytes(t)]*(258 if i==0 else r.randrange(1,10))
            if i:
                for _ in range(8):
                    rows.extend([bytes(r.randrange(0,14))]*r.randrange(1,5))
            u = [min(10+len(row),128) if row else 0 for row in rows]
            steps = best_plan(rows,u,policy)
            require(sum(map(step_cost,steps))==exhaustive(rows,u,policy),"short exhaustive")
        require(best_plan([bytes(127)],[128],policy)==[PLAIN[127]],"signed boundary")
        require(best_plan([bytes(128)],[128],policy)==[PLAIN[128]],"fallback")


@dataclass(frozen=True)
class Price:
    groups: int
    plain: int
    words: int
    tails: int
    repeats: int
    copies: int
    scan: int
    m: int

    @property
    def pq(self):
        # Exact inversion of the saved dynamic instruction formula.
        v = (self.scan-6*self.m-8*self.groups+self.plain-17*self.words
             -5*self.tails-3*self.repeats+3*self.copies)
        require(v%2==0 and 0<=v//2<=self.words,"ordinary word count")
        return v//2

    @property
    def cost(self):
        return 30*self.groups-6*self.plain-3*self.pq+31*self.words+12*self.tails


@dataclass
class Point:
    key: str
    band: str
    pair: str
    a: Price
    b: Price
    ua: dict
    ub: dict
    result: str

    def delta(self,k):
        return getattr(self.b,k)-getattr(self.a,k)

    def pmu(self,k="cycles",j=1):
        key = k+str(j)
        return float(self.ub[key])-float(self.ua[key])

    def scale(self,j):
        return float(self.ub["cycles"+str(j)])

    def old(self,j):
        return self.scale(j)*self.delta("scan")/int(self.ub["insns"])

    def pred(self,new,j):
        return self.delta("cost") if new else self.old(j)

    def err(self,new,j):
        return 100*abs(self.pmu(j=j)-self.pred(new,j))/self.scale(j)


def points():
    meta = {r["case"]:r for r in records(ARM/"cases.csv")}
    clock = records(ZERO/"clock.csv")
    require(len(meta)==42 and len(clock)==2,"case and series counts")
    for r in clock:
        require(int(r["n"])==10080 and not any(int(r[f]) for f in
                ("short","overflow","drift","bad")),"clock flags")
    status = {(r["case"],r["method"]+"/"+r["reference"]):r["result"]
              for r in records(ZERO/"paired.csv")}
    p,u = {},{}
    for r in records(ARM/"plans.csv"):
        c,k = r["case"],r["method"]
        v = Price(**{x:int(r[x]) for x in Price.__annotations__ if x!="m"},m=int(meta[c]["m"]))
        require(4*v.words+v.tails==int(r["terms"]) and
                v.plain+v.repeats+int(r["lines"])+int(r["crosses"])==v.groups,
                "groups or terms")
        require((c,k) not in p,"duplicate plan")
        p[c,k] = v
    for r in records(ZERO/"timings.csv"):
        c,k = r["case"],r["method"]
        require((c,k) not in u and all(r["valid"+j]=="16" for j in ("1","2")),"counter rows")
        u[c,k] = r
    require(len(p)==42*8 and len(u)==42*15,"coverage")
    for c,info in meta.items():
        require(len({int(u[c,k]["insns"])-p[c,k].scan for k in MODES})==1,c+" fixed cost")
        for pair in PAIRS:
            a,b = pair.split("/")
            yield Point(c,band(info["band"]),pair,p[c,a],p[c,b],u[c,a],u[c,b],
                        status.get((c,pair),"-"))


def report(data,verbose=False):
    for name in PAIRS:
        for group in [*BANDS,"all"]:
            v = [x for x in data if x.pair==name and group in ("all",x.band)]
            loss = [mean(x.err(new,j) for x in v) for j in (1,2) for new in (False,True)]
            diff = [sum(x.pmu(k,1) for x in v) for k in ("cycles","dep","miss")]
            print(name,group,len(v),*(f"{x:.3f}" for x in loss),*(round(x) for x in diff),
                  sum(x.delta("cost") for x in v),dict(Counter(x.result for x in v)))
        if verbose:
            for x in data:
                if x.pair==name:
                    print("item",name,x.key,x.delta("scan"),x.delta("cost"),
                          *(round(x.pmu(k,1)) for k in ("cycles","dep","miss")),
                          *(f"{x.err(a,1):.3f}" for a in (False,True)),x.result)


def calibration(data):
    """Series 1 contrasts that motivated the rounded prices. No fitting at runtime."""
    pub = [x for x in data if x.band=="public"]
    def example(pair,suffix):
        return next(x for x in pub if x.pair==pair and x.key.endswith(suffix))
    z = example("repeat/plain","mnist-6")
    g = example("lines/single","mushroom")
    h = example("single/plain","connect")
    print("anchors",z.pmu()/z.delta("groups"),g.pmu()/g.delta("groups"),
          -h.pmu()/h.delta("plain"))
    for pair in ("cross/together","expand/cross"):
        v = [x for x in pub if x.pair==pair]
        def delta(k):
            return sum(x.delta(k) for x in v)
        amount = sum(x.pmu() for x in v)
        est = (-amount/delta("words") if pair.startswith("cross") else
               (amount-30*delta("groups")+6*delta("plain")+17*delta("words"))/
               (4*delta("words")+delta("tails")))
        print("anchors",pair,est,amount,*(delta(k) for k in ("groups","plain","words","tails")))
        require(all(x.delta("pq")==0 for x in data if x.pair==pair),"ordinary words")
    for pair in ("single/plain","cross/together","expand/cross","greedy/cross"):
        v = [x for x in data if x.pair==pair]
        def d(k):
            return sum(x.delta(k) for x in v)
        branches = 4*d("groups")-d("plain")+d("pq")+d("copies")+d("repeats")
        print("access",pair,d("groups"),branches,d("groups")+d("repeats")+d("tails"),
              d("words"),4*d("words")+d("tails"))
        for j in (1,2):
            print("contrast",pair,j,*(round(sum(x.pmu(k,j) for x in v)) for k in ("cycles","dep","miss")),
                  sum(x.delta("scan") for x in v),sum(x.delta("cost") for x in v),
                  sum(abs(x.pmu("miss",j))<0.05*float(x.ub["miss"+str(j)]) for x in v))


def controls(data):
    """Identical bytes, diagnostic classification and the cost of choosing a plan."""
    sha = {(r["case"],r["method"]):r["sha256"] for r in records(ARM/"plans.csv")}
    p,u = {},{}
    for x in data:
        a,b = x.pair.split("/")
        p[x.key,a],p[x.key,b] = x.a,x.b
        u[x.key,a],u[x.key,b] = x.ua,x.ub
    ident = [x for x in data if x.pair=="repeat/plain" and
             sha[x.key,"repeat"]==sha[x.key,"plain"]]
    for j in (1,2):
        neg = max(ident,key=lambda x:x.err(True,j))
        print("same-bytes",j,len(ident),neg.key,f"{neg.err(True,j):.4f}",
              *(round(neg.pmu(k,j)) for k in ("cycles","dep","miss")))
        for pair in ("single/plain","cross/together","expand/cross","cross/plain"):
            v = [x for x in data if x.pair==pair]
            def correct(x,new):
                # Observed reference cycles are used only for the diagnostic scale.
                change = x.pred(new,j)/x.scale(j)
                label = "faster" if change>1-1/1.05 else "slower" if change<-.05 else "held"
                return x.result==label
            require(all(x.result!="-" for x in v),"missing paired label")
            print("diagnostic",j,pair,*(sum(correct(x,new) for x in v) for new in (False,True)))
        for criterion in ("scan","cost"):
            regret = []
            for c in sorted({x.key for x in data}):
                chosen = min(MODES,key=lambda k:getattr(p[c,k],criterion))
                def duration(k):
                    return float(u[c,k]["stable_ns"+str(j)])
                regret.append((100*(duration(chosen)/min(map(duration,MODES))-1),c,chosen))
            print("regret",j,criterion,round(mean(x[0] for x in regret),4),max(regret))
    for r in records(ZERO/"paired.csv"):
        if r["method"]=="expand" and r["reference"]=="word4" and r["result"]=="slower":
            print("outside",r["case"],r["insn_ratio"],r["speed1"],r["speed2"])


def targets():
    """Logical SUB-PC destinations; neither predictions nor a cache simulation."""
    saved = {(r["case"],r["method"]):r for r in records(ARM/"plans.csv")}
    pairs = ("single/plain","lines/single","cross/together","expand/cross")
    stats = {}
    for info in records(ARM/"cases.csv"):
        key = info["case"]
        panel = unpack_frame((FIXTURES/(key+".pmm1")).read_bytes(),info)
        for method in ("plain","single","lines","together","cross","expand"):
            steps = decide(panel.rows,panel.weights,method)
            record,_ = pack(panel,method,steps)
            require(saved[key,method]["sha256"]==record["sha256"],"target plan")
            # Every nonnegative t falls through the loop with R12=(t%4)-4.
            # The negative entries go directly to tail with R12=h-4.
            dest = [s.h if s.h<0 else s.w%4 for s in steps]
            switches = sum(a!=b for a,b in zip(dest,dest[1:]))
            stats[key,method] = (len(dest),len(set(dest)),switches,
                                 sum(s.h<4 for s in steps),
                                 sum(max(0,s.h//4-1) for s in steps))
    for pair in pairs:
        a,b = pair.split("/")
        rows = [(v,stats[c,b]) for (c,k),v in stats.items() if k==a]
        print("targets",pair,*(sum(y[k]-x[k] for x,y in rows) for k in range(5)),
              "more-switches",sum(x[2]>y[2] for x,y in rows))


def replan(data,verbose):
    """New schedules, verified as actual Ribbon bytes, without predicting setup."""
    small()
    results = []
    cost = {x.key:x.a.cost for x in data if x.pair=="expand/cross"}
    saved = {r["case"]:r for r in records(ARM/"plans.csv") if r["method"]=="expand"}
    for info in records(ARM/"cases.csv"):
        c = info["case"]
        panel = unpack_frame((FIXTURES/(c+".pmm1")).read_bytes(),info)
        decoder = Decoder(panel)
        prev = cost[c]
        r = saved[c]
        results.append(("expand",band(info["band"]),cost[c],int(r["scan"]),int(r["left_B"]),
                        int(r["opened"]),0,0,0))
        for policy in ("same","short","all"):
            steps = best_plan(panel.rows,panel.weights,policy)
            stats,left = pack(panel,policy,steps)
            decoder.check(left,stats)
            counters = Price(**{k:stats[k] for k in Price.__annotations__ if k!="m"},m=len(panel.rows))
            value = sum(map(step_cost,steps))
            require(value==counters.cost and value<=prev,"price accounting")
            at = p3 = p7 = long = 0
            for s in steps:
                if s.kind=="plain" and s.w>len(panel.rows[at]):
                    p3 += s.w==4
                    p7 += s.w==8
                    long += s.w>=12
                at += s.n
            results.append((policy,band(info["band"]),value,stats["scan"],len(left),
                            stats["opened"],p3,p7,long))
            if verbose:
                print("plan",policy,c,cost[c]-value,prev-value,stats["scan"],len(left),
                      stats["opened"],p3,p7,long)
            prev = value
    for group in [*BANDS,"all"]:
        for policy in ("expand","same","short","all"):
            v = [r for r in results if r[0]==policy and group in ("all",r[1])]
            print("plan-total",group,policy,*(sum(x[k] for x in v) for k in range(2,9)))


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--verbose",action="store_true")
    ap.add_argument("--plan",action="store_true",help="verify new schedules using local frames")
    ap.add_argument("--targets",action="store_true",help="replay original SUB-PC destinations")
    args = ap.parse_args()
    data = list(points())
    calibration(data)
    controls(data)
    report(data,args.verbose)
    if args.targets:
        targets()
    if args.plan:
        replan(data,args.verbose)


if __name__=="__main__":
    main()
