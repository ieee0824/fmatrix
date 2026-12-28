"""Score left-only product choices and a frozen packing rule, separately for each run."""
from argparse import ArgumentParser
from decimal import Decimal
from fractions import Fraction
from statistics import median

from build_probe import ROOT, require
from row_compact import read
from row_order import output
from schedule import BASE
from trit_book_review import NAMES, SCOPES, TILES, named_cap, selections

SUPPORTED = ("book","hold")
PUBLIC = ("difference","multiple","spoken","letters")
LIMIT = Fraction(21,20)


def value(x):
    d = Decimal(str(x))
    require(d.is_finite() and d>0,"missing or nonpositive measurement")
    return Fraction(d)


def fmt(x):
    return f"{Decimal(x.numerator)/x.denominator:.6f}"


def score(ratios):
    require(ratios and min(ratios)>=1,"oracle cannot be slower than a candidate")
    return dict(n=len(ratios),best=ratios.count(1),within=sum(q<=LIMIT for q in ratios),
                median_pct=fmt(100*(median(ratios)-1)),max_pct=fmt(100*(max(ratios)-1)))


def choose(pick,eligible,work):
    """Use the recorded choice unchanged, including ties on ARM prices."""
    require(pick in eligible,"ineligible selection")
    best = min(eligible,key=work.__getitem__)
    return best,work[pick]/work[best]


def pack_method(row,p,tile,plain):
    require(TILES[tile]==plain and p["method"]==plain and p["case"]==row["case"],"packing pair")
    return tile if int(p["updates"]) or int(p["terms"])<=42*int(row["m"]) else plain


def unique(rows,fields):
    index = {tuple(r[k] for k in fields):r for r in rows}
    require(len(index)==len(rows),"duplicate "+",".join(fields))
    return index


def matrix(panels,plans,selected):
    expected = selections(panels,plans)
    require([{k:str(v) for k,v in r.items()} for r in expected]==selected,"changed left-only choices")
    kinds = {r["case"]:"public" if r["band"] in PUBLIC else "synthetic" for r in panels}
    index = unique(plans,("case","method"))
    require(len(kinds)==len(panels) and set(index)=={(c,n) for c in kinds for n in NAMES},"plan keys")
    return index,kinds


def evaluate(panels,plans,selected,measures):
    index,kinds = matrix(panels,plans,selected)
    chosen,detail,summary,pack = [],[],[],[]
    for ident,(product,setup) in measures.items():
        require(product.keys()==setup.keys()==index.keys(),"measurement roster")
        require(all(x>0 for x in (*product.values(),*setup.values())),"nonpositive cost")
        # Each scope has its own admissible set, even when two winners coincide.
        groups = {}
        for r in selected:
            c,n = r["case"],r["method"]
            cap,scope,limit = int(r["cap_B"]),r["scope"],r["limit"]
            legal = [a for a in SCOPES[scope] if int(index[c,a]["work_B"])<=cap
                     and (limit=="actual" or named_cap(a)<=cap)]
            fastest,q = choose(n,legal,{a:product[c,a] for a in legal})
            chosen.append(dict(metric=ident,case=c,cap_B=cap,scope=scope,limit=limit,method=n,
                               candidates=len(legal),first_best=fastest,ratio=fmt(q),optimal=int(q==1),
                               within=int(q<=LIMIT)))
            for band in ("all",kinds[c]):
                groups.setdefault((cap,scope,limit,band),[]).append(q)
        for (cap,scope,limit,band),ratios in groups.items():
            summary.append(dict(metric=ident,cap_B=cap,scope=scope,limit=limit,band=band,**score(ratios)))
        for tile,plain in TILES.items():
            groups = {}
            for r in panels:
                c = r["case"]
                n = pack_method(r,index[c,plain],tile,plain)
                cost = {a:setup[c,a] for a in (tile,plain)}
                fastest,q = choose(n,(tile,plain),cost)
                detail.append(dict(metric=ident,case=c,tile=tile,method=n,first_best=fastest,
                                   ratio=fmt(q),optimal=int(q==1),within=int(q<=LIMIT)))
                for band in ("all",kinds[c]):
                    groups.setdefault(band,[]).append((n,cost[tile],cost[plain],cost[n]))
            for band,batch in groups.items():
                oracle = sum(min(a,b) for _,a,b,x in batch)
                for rule,pos in (("threshold",3),("tile",1),("plain",2)):
                    ratios = [row[pos]/min(row[1:3]) for row in batch]
                    pack.append(dict(metric=ident,tile=tile,band=band,rule=rule,
                                     tiled=sum(row[0]==tile for row in batch) if pos==3 else len(batch)*int(pos==1),
                                     **score(ratios),sum_ratio=fmt(sum(row[pos] for row in batch)/oracle)))
    return dict(picks=chosen,regret=summary,pack_picks=detail,packing=pack)


def counters(raw):
    data = unique(raw,("case","phase","method"))
    require({p for _,p,_ in data}=={"setup","full"},"counter phases")
    def values(phase):
        return {(c,n):value(r["insns"]) for (c,p,n),r in data.items() if p==phase}
    return {"insns":(values("full"),values("setup"))}


def timings(rows,n):
    require(n in (2,4),"series count")
    data = unique(rows,("case","method"))
    def values(field):
        return {key:value(r[field]) for key,r in data.items()}
    return {"series"+str(j):(values("ns"+str(j)),values("setup_us"+str(j))) for j in range(1,n+1)}


def main(family,check,instructions=False):
    require(family in SUPPORTED,"signed table family")
    inputs = ROOT/"results/row-order"/family
    if instructions:
        root = inputs/"arm"
        measures = counters(read(root/"counts.csv"))
    else:
        root = BASE/family
        measures = timings(read(root/"timings.csv"),len(read(root/"clock.csv")))
    src = [read(inputs/(name+".csv")) for name in ("cases","plans","selected")]
    out = evaluate(*src,measures)
    for name,rows in out.items():
        output(root/(name+".csv"),rows,check)
    print(family,len(out["picks"]),"choices",len(out["pack_picks"]),"packing choices")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("family",choices=SUPPORTED)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--instructions",action="store_true")
    main(**vars(cli.parse_args()))
