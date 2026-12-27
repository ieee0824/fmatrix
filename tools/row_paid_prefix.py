"""Exact certificates for delayed row preparation, under constant unit prices."""
from argparse import ArgumentParser
from collections import defaultdict
from fractions import Fraction
from itertools import product
from pathlib import Path
from tempfile import TemporaryDirectory
import os
import subprocess

from armprobe.report import require
from row_compact import read
from row_order import output

ROOT = Path(__file__).resolve().parents[1]/"results/row-order/warm"


class Prices:
    """Cost scaled by v: v per visit, u after paying (v-u)*b once."""

    def __init__(self,b,u,v):
        require(0<=u<v and b>0,"parameters")
        self.b,self.u,self.v,self.d = b,u,v,v-u
        self.r = v*(b+1)**b
        self.den = self.r-self.d*b**b
        self.w = v*b*(b+1)**(b-1)
        self.weights = [v*(b+1)**i*b**(b-1-i) for i in range(b)]
        self.offsets = [self.den-self.w+self.d*b*x//v for x in self.weights]
        self.rate = Fraction(self.r,self.den)
        self.margin = Fraction(self.w*self.d,self.den*v)
        self.rounded = []
        prior = total = 0
        for x in self.weights:
            total += x
            y = (total*(1<<32)+self.den-1)//self.den
            self.rounded.append(y-prior)
            prior = y

    def check(self):
        b,u,v,d,den = self.b,self.u,self.v,self.d,self.den
        never = u*b**b
        require(sum(self.weights)+never==den and never>=0,"probability")
        last = 0
        for t,a in enumerate(self.offsets,1):
            require(last<=a<=den and b*a+(t-1)*den-sum(self.offsets[:t-1])==self.w*t,"rounding")
            last = a
        require(v*(den-last)==u*self.w,"tail")
        for n in range(1,2*b+4):
            opt = u*n+d*min(n,b)
            actual = v*n*den+d*sum((t+b-n)*p for t,p in enumerate(self.weights,1) if t<=n)
            require(actual==self.r*opt,"equalized costs")
        # A finite adversary: stop at 1,...,b-1, or at 2b.
        scale = (b+1)**(b-1)
        law = {t:b**(t-1)*(b+1)**(b-1-t) for t in range(1,b)}
        law[2*b] = b**(b-1)
        require(sum(law.values())==scale,"stop probability")
        rent = sum(v*n*p for n,p in law.items())
        opt = sum((u*n+d*min(n,b))*p for n,p in law.items())
        require(rent==self.r and opt==den,"lower bound")
        for t in range(1,2*b+2):
            excess = sum(d*(t+b-n)*p for n,p in law.items() if n>=t)
            require(excess>=0 and (t>b or excess==0),"stop inequality")

    def run(self,ends,minimum):
        """Pay even after the final query. Code can omit that last build."""
        b,u,v,d,den = self.b,self.u,self.v,self.d,self.den
        top = [0]*b
        visits = rent = pos = chosen = 0
        for t,e in enumerate(ends,1):
            require(e>=minimum>0,"short prefix")
            visits += e
            rent += max(e-pos,0)
            if e>top[-1]:
                top[-1] = e
                top.sort(reverse=True)
            if t==len(ends):
                chosen = pos
            avg = sum(a*y for a,y in zip(self.weights,top))
            new = (avg+self.offsets[min(t,b)-1]-1)//den
            require(pos<=new<=top[0],"monotone")
            pos = new
            opt = u*visits+d*sum(top)
            cost = u*visits+d*(rent+b*pos)
            require(cost*den*minimum*v<=opt*(self.r*minimum*v+d*self.w),"integer ratio")
        return (cost,opt,chosen,pos) if ends else (0,0,0,0)

    def code(self,ends,mode,m):
        """Independently reconstruct each build boundary from past endpoints."""
        top = [0]*self.b
        visits = pos = builds = 0
        for e in ends:
            if mode=="top":
                new = top[-1]
            elif mode=="mean":
                new = (sum(a*y for a,y in zip(self.rounded,top))+(1<<32)-1)>>32
            elif mode=="all":
                new = m if visits>=self.b*m else 0
            else:
                raise ValueError(mode)
            require(pos<=new<=m,"prefix order")
            builds += int(new>pos)
            pos = new
            visits += e
            if e>top[-1]:
                top[-1] = e
                top.sort(reverse=True)
        return pos,builds


def tight_integer_case():
    # L equal-length scans. To improve strictly on 453/257 at every
    # finite horizon, the first purchase is bounded by 100 and later
    # ones by 251. The running slope at 251 is exactly the target.
    b,u,v,L = 2,3,101,257
    scheme = Prices(b,u,v)
    target = scheme.rate+scheme.margin/L
    require(target==Fraction(453,257),"tight ratio")
    total = 0
    for t in range(1,257):
        opt = L*(u*t+(v-u)*min(t,b))
        allowance = (target*opt-v*t*L)/(v-u)+total
        require(allowance==(202 if t==1 else 504),"strict purchase limit")
        total += int(allowance-1)//b
    require(v*L-(v-u)*251==target*u*L,"limiting slope")


def verify():
    tight_integer_case()
    for b in (*range(1,13),32,64,127):
        for u,v in ((0,1),(1,8),(1,2),(7,8),(127,128)):
            rule = Prices(b,u,v)
            rule.check()
            if b in (32,64) and u==0:
                print("b",b,"R",float(rule.rate),"integer bound for L=257",float(rule.rate+rule.margin/257))
    trials = 0
    for b in range(1,6):
        for u,v in ((0,1),(1,2),(5,6)):
            rule = Prices(b,u,v)
            for n in range(1,7):
                for ends in product((2,3,7),repeat=n):
                    cost,opt,_,_ = rule.run(ends,2)
                    actual = min((v-u)*b*p+sum(v*x-(v-u)*min(x,p) for x in ends)
                                 for p in range(8))
                    require(opt==actual<=cost,"offline prefix optimum")
                    trials += 1
    print("exhaustive traces checked",trials)


def public(rows):
    warm = {(r["case"],r["method"]):r for r in read(ROOT/"go.csv")}
    plans = {c:r for (c,j),r in warm.items() if j=="plain"}
    keys = {(r["case"],int(r["mask"])): int(r["q"]) for r in read(ROOT.parent/"widekeys/keys.csv")}
    by_case = defaultdict(list)
    seen = set()
    for r in rows:
        c,mask = r["case"],int(r["mask"])
        size,n = (int(plans[c][k]) for k in ("m","n"))
        e,q = int(r["rows"]),int(r["q"])
        require(0<mask<1<<n and mask.bit_count()>=3 and (c,mask) not in seen,"mask")
        require(q==keys.get((c,mask),257) and q<=e<=size and (e==size or q==257),"stop")
        seen.add((c,mask))
        by_case[c].append(e)
        require(int(r["query"])==len(by_case[c]),"query order")
    for c,rec in plans.items():
        m = int(rec["m"])
        ends = by_case[c]
        require(len(ends)==int(rec["queries"]) and sum(ends)==int(rec["raw_rows"]),"visit volume")
        for b in (32,64):
            for u,v in ((0,1),(1,2)):
                prices = Prices(b,u,v)
                if u==0:
                    for mode in ("all","top","mean"):
                        q = warm[c,mode+str(b)]
                        require(prices.code(ends,mode,m)==(int(q["built"]),int(q["extensions"])),
                                (c,mode,b,"actual prefix"))
                cost,opt,before,last = prices.run(ends,min(m,257))
                yield dict(case=c,b=b,c=u/v,queries=len(ends),built_before_last=before,
                           built_after_last=last,cost=cost/v,offline=opt/v,
                           ratio="" if not opt else f"{cost/opt:.8f}")


def audit(args):
    verify()
    path = ROOT/"endpoints.csv"
    if args.go:
        with TemporaryDirectory() as tmp:
            dest = Path(tmp)/"ends.csv"
            subprocess.run(["go","test","./internal/coindex","-run","^TestEndpointsPublic$","-count=1"],
                           cwd=ROOT.parents[2],env=dict(os.environ,FMATRIX_ENDPOINTS_AUDIT=str(dest)),check=True)
            rows = read(dest)
    else:
        require(args.check,"pass --go to generate the scan endpoints")
        rows = read(path)
    values = list(public(rows))
    output(path,rows,args.check)
    output(ROOT/"prices.csv",values,args.check)
    for b in (32,64):
        for c in (0,.5):
            block = [r for r in values if r["b"]==b and r["c"]==c and r["ratio"]]
            peak = max(block,key=lambda x:float(x["ratio"]))
            print(b,c,len(block),"largest price ratio",peak["case"],peak["ratio"])


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--go",action="store_true")
    audit(cli.parse_args())
