"""Two-reference dictionaries versus direct sparse decoding on the same rows."""
from argparse import ArgumentParser
from collections import Counter
from random import Random

from armprobe.report import require
import factor_inputs
from row_compact import read
from row_order import output
import row_recovery
import row_translate as base

ROOT=base.ROOT.parent/"paint"
NAMES=tuple("dense direct-or-csr lut4 lut8 pick24 pick16 plus16 plus12 pocket paint16 paint12 pick24-go pick16-go plus16-go plus12-go pocket-go paint16-go paint12-go".split())
CONTROLS=NAMES[:6]
MODES=NAMES[6:11]
PAIRS=[(b,a) if a==b+"-go" else (a,b) for j,a in enumerate(NAMES) for b in NAMES[:j]]
PRIMARY=" ".join(a+"/"+b for a,b in PAIRS if a in NAMES[4:11])
LENGTHS=(96,257,1024,3840,15360,61440)
KINDS=("sorted","shuffled","plain","rare","half","full","shared","parts")


def universe():
    omit=(0x33,0xc3,0x3c,0xcc,0x55,0xaa)
    left=[x for x in range(256) if x.bit_count()==4 and x not in omit]
    right=[x for x in range(256) if x.bit_count()==3]
    plain=[(i,j,-1) for i in range(64) for j in range(56)]
    colored=[(i,j,(u^v).bit_length()-1) for i,u in enumerate(left) for j,v in enumerate(right) if u&v==v]
    require(len(plain)==3584 and len(colored)==256,"fixed incidence layers")
    return plain,colored


def rows(kind,m):
    plain,colored=universe()
    if kind in ("sorted","shuffled"):
        # Identical row multiset, including the prefix samples.
        pop=plain+colored
        rng=Random(2026122803+37*m)
        seq=(m//len(pop))*pop + rng.sample(pop,m%len(pop))
        if kind=="sorted":
            seq.sort()
        else:
            rng.shuffle(seq)
        return seq
    if kind=="shared":
        # Compatible even though all neighbors of i use the same color.
        colored=[(i,(i+15*t)%56,i%8) for i in range(64) for t in range(4)]
    if kind=="parts":
        # Eight components. The color depends only on the right vertex.
        colored=[(i,7*(i//8)+(i+t)%7,(i+t)%7) for i in range(64) for t in range(4)]
    # The parameter is the exact count; the other rows are uncolored.
    total={"plain":0,"rare":max(1,m//64),"full":m}.get(kind,m//2)
    rng=Random(2026122817+37*m)
    values=rng.choices(colored,k=total)+rng.choices(plain,k=m-total)
    rng.shuffle(values)
    return values


def graph(seq):
    # The number of non-root vertices is the incidence rank.
    parent=list(range(120))

    def root(i):
        while i!=parent[i]:
            i=parent[i]
        return i

    pairs={(i,j,c) for i,j,c in seq if c>=0}
    degree=Counter(i for i,j,c in pairs)
    rank=0
    for i,j,c in pairs:
        x,y=root(i),root(64+j)
        if x!=y:
            parent[x]=y
            rank+=1
    colors=len({(i,c) for i,j,c in pairs})
    first={}
    for j in range(56):
        first.setdefault(root(64+j),j)
    # One root per component, the smallest right index.
    children=sum(j==first[root(i)] for i,j,c in pairs)
    return dict(distinct=len(set(seq)),colored=sum(c>=0 for i,j,c in seq),root_edges=children,
                active=len(degree),max_links=max(degree.values(),default=0),
                edges=len(pairs),rank=rank,terms=colors)


def fixtures():
    base.FIXTURES.mkdir(parents=True,exist_ok=True)
    for m in LENGTHS:
        for kind in KINDS:
            seq=rows(kind,m)
            code=[(1<<i)+(1<<(64+j))+((1<<(120+c)) if c>=0 else 0) for i,j,c in seq]
            r=base.build("paint",f"{kind}-{m}",128,code)
            r.update(suite="order" if kind in ("sorted","shuffled") else
                     "alternative" if kind in ("shared","parts") else "fraction",
                     source=kind,layout="sorted" if kind=="sorted" else "random",**graph(seq))
            yield r


def archive(write=False):
    data=read(ROOT/"cases.csv")
    cases={r["case"]:r for r in data}
    require(len(data)==len(cases)==len({r["inputs"] for r in data})==len(KINDS)*len(LENGTHS),"paint roster")
    if write and any(not (base.FIXTURES/(n+".pmm1")).is_file() for n in cases):
        output(ROOT/"cases.csv",fixtures(),True)
    for n,r in cases.items():
        m,kind=int(r["m"]),r["source"]
        require(m in LENGTHS and kind in KINDS and n==f"tr-paint-{kind}-{m}" and
                int(r["k"])==128 and int(r["n"])==4 and int(r["nnz"])==2*m+int(r["colored"]),"paint shape")
        require(int(r["max_links"])<=4 and int(r["rank"])<=119 and int(r["terms"])<=256,"paint limits")
        if r["suite"]=="order":
            if m>=3840:
                require((int(r["rank"]),int(r["terms"]),int(r["distinct"]))==(119,256,3840),"full instance")
            if kind=="sorted":
                alt=cases[f"tr-paint-shuffled-{m}"]
                require(all(r[f]==alt[f] for f in ("rank","terms","max_links","colored","distinct","active","edges")),
                        "mismatched permutation")
        if write:
            factor_inputs.check((base.FIXTURES/(n+".pmm1")).read_bytes(),r)
    return cases


def costs(r):
    m,z,rank,terms=map(int,(r["m"],r["nnz"],r["rank"],r["terms"]))
    compact=m+(m+1)//2
    side=int(r["max_links"])*int(r["active"])
    out={"dense":(128*m,512),
         "direct-or-csr":(z if r["minimum"]==r["degree"] else 2*z+4*m,0),
         "lut4":(16*m,4096),"lut8":(16*m,32768),
         "pick24":(3*m,0),"pick16":(2*m,0),"pocket":(compact+256,0),
         "plus16":(2*m+2*terms,8*(120+terms)),
         "plus12":(compact+2*terms+(512 if terms else 0),8*(120+terms)),
         "paint16":(2*m+3*rank,8*(120+rank)),
         "paint12":(compact+3*rank+side,8*(120+rank))}
    out.update({v:out[v.removesuffix("-go")] for v in NAMES[11:]})
    return out


def cap(label,r):
    v=label.removeprefix("setup-")
    if v in NAMES[:2]:
        return base.cap(label,r)
    return max(1,min(2048,(24<<20)//(128*int(r["m"])+(128<<10))))


def check_plans(refs,plans,setup=False):
    require(refs.keys()==plans.keys(),"paint plans")
    for n,r in refs.items():
        expected={("setup-" if setup else "")+k:v for k,v in costs(r).items()}
        require(expected==plans[n],f"{n}: {expected} != {plans[n]}")


class Pack:
    NAMES=tuple("setup-"+v for v in NAMES)
    PAIRS=[("setup-"+a,"setup-"+b) for a,b in PAIRS]

    @staticmethod
    def check_plans(refs,plans):
        check_plans(refs,plans,True)


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--prepare",action="store_true")
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--recovery",action="store_true")
    args=ap.parse_args()
    if args.prepare:
        output(ROOT/"cases.csv",fixtures(),args.check)
    refs=archive()
    if args.recovery:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-paint","row-paint-pack",refs,PAIRS),args.check)
    print("validated",len(refs),"incidence cases")
