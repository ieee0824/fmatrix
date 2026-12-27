"""All 51 Zero-sized shapes, right-table traffic and a matched first-mask control."""
from argparse import ArgumentParser
from functools import lru_cache
from math import comb

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
from zeroprobe.build_probe import method_names
import row_boundary_arm
import row_colex
import row_overlay

ROOT = row_colex.ROOT.parent/"pascal"
SHAPES = [(n,k) for n in range(8,23) for k in range(3,n//2+1) if comb(n,k)<=16384]
NAMES = ("dense","direct","lookup","broom","half","long","over8","over10","over12",
         "p2","p4","p8","p16","mask8","p8-go","half-go")
PRICE = dict(p2=2,p4=4,p8=8,p16=16,mask8=8,**{"p8-go":8})


def cases(write,smoke):
    require(len(SHAPES)==51,"coverage")
    if write:
        FIXTURES.mkdir(exist_ok=True,parents=True)
    for n,k in SHAPES:
        if smoke and (n,k) not in ((8,3),(12,4),(16,8),(22,3)):
            continue
        r,data = row_colex.make(n,k)
        if write:
            path = FIXTURES/(r["case"]+".pmm1")
            if not path.exists():
                path.write_bytes(data)
            require(path.read_bytes()==data,"changed fixture")
        group = "prior" if (n,k) in row_colex.SHAPES else "boundary" if (n,k) in row_boundary_arm.HOLDOUT else "new"
        yield dict(r,group=group)


@lru_cache(None)
def schedule(n,k,gamma):
    # Build the whole binary tree, without the closed-form occurrence
    # formula. Select cells on the basis of counts rather than the Go DP.
    cnt = {}
    def visit(x,y):
        if min(x,y)>0:
            key = min(x,y),max(x,y)
            cnt[key] = cnt.get(key,0)+1
            visit(x-1,y)
            visit(x,y-1)
    visit(k,n-k)
    require(sum(cnt.values())==comb(n,k)-1,"tree size")
    keep = {(i,j) for (i,j),v in cnt.items()
            if gamma*v>(comb(2*i-1,i) if i==j else comb(i+j-2,i-1))}
    z = [0]+[max([j for h,j in keep if i==h] or [0]) for i in range(1,k+1)]
    require(all(a>=b for a,b in zip(z[1:],z[2:])) and z[1]==n-k,"monotone")
    require(keep=={(i,j) for i in range(1,k+1) for j in range(i,z[i]+1)},"complete prefixes")
    leaves = []
    def stop(x,y):
        require(min(x,y)>0,"single row not supported in this tape")
        if (min(x,y),max(x,y)) in keep:
            leaves.append((x+y,x,comb(x+y,x)))
            return
        stop(x,y-1)
        stop(x-1,y)
    stop(k,n-k)
    require(sum(v for _,_,v in leaves)==comb(n,k),"all outputs")
    seeds = 1+z[1]
    sizes = [comb(x,i-1) for i in range(2,k+1) for x in range(i-1,i-1+z[i])]
    layers = sum(j>0 for j in z)
    words = seeds+sum(sizes)
    inverse = {(v,v-x) for v,x,_ in leaves if 2*x>v}
    depth = max(k-x for v,x,w in leaves)
    longest = max(row[2] for row in leaves)
    require(words<=921 and longest<=560 and depth<=7 and len(inverse)<=8 and max(sizes+[0])<=1023,
            "field size")
    return dict(price=gamma,ends=" ".join(map(str,z[1:])),words=words,seeds=seeds,layers=layers,
                ranges=len(sizes),runs=len(leaves),longest=longest,depth=depth,
                reversed=sum(2*x>v for v,x,_ in leaves),classes=len(inverse))


def details(name,r):
    m,n,k = (int(r[t]) for t in ("m","k","degree"))
    s = schedule(n,k,PRICE[name])
    direct = name=="mask8"
    low = s["ranges"]+s["layers"]-1
    runs,words,back = s["runs"],s["words"],s["classes"]
    left = 3+2*low+(8*runs if direct else 4*runs+back)
    work = 8*(words+(0 if direct else 8+back+s["depth"]+1))
    writes = words+(0 if direct else s["layers"]+back+runs)
    reads = words-s["seeds"]+runs+m+(0 if direct else s["layers"]-1+back+runs-1)
    return dict(case=r["case"],method=name,**s,left_B=left,work_B=work,
                work_read_B=8*reads,work_write_B=8*writes)


def shape(name,items):
    r = items[1]
    if name in PRICE:
        d = details(name,r)
        return d["left_B"],d["work_B"],0,0,0
    if name.startswith("over"):
        return *row_overlay.costs(r)[name],0,0,0
    left,work = row_colex.costs(r)[name]
    return left,2*work if name=="dense" else work,0,0,0


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES),"counter coverage")
    for case,items in jobs.items():
        r = items[1]
        m = int(r["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[case,phase,name]
                exp = dict(m=m,k=int(r["k"]),left_B=left,work_B=work,
                           dst_read_B=16*(m-1) if phase=="full" and name=="broom" else 0,
                           dst_write_B=16*m if phase=="full" else 0)
                if phase=="full" and name in PRICE and name!="p8-go":
                    d = details(name,r)
                    exp.update({key:d[key] for key in ("work_read_B","work_write_B")})
                for key,value in exp.items():
                    require(int(x[key])==value,f"{case} {name} {phase} {key}: got {x[key]}, expected {value}")
                alloc = int(x["allocated_B"])
                require(int(x["insns"])>0 and (alloc>=left if phase=="setup" else alloc==0),"arena")


def main(args):
    require(not args.offline or args.check,"--offline requires --check")
    require(not (args.smoke and args.check),"smoke uses guest")
    require(tuple(method_names("pascal"))==NAMES,"guest order")
    jobs = {r["case"]:(None,r) for r in cases(not args.offline,args.smoke)}
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(x["case"],x["phase"],x["method"]):x for x in rows}
        require(len(rows)==len(counts),"duplicate row")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="pascal",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(ROOT/"cases.csv",(r for _,r in jobs.values()),args.check)
        output(ROOT/"plans.csv",(details(name,r) for _,r in jobs.values() for name in PRICE),args.check)
        output(dest,counts.values(),args.check)
    print(len(jobs),"shapes,",len(counts)//2,"products and exact ARM table traffic per boot order")


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    for flag in ("--smoke","--check","--offline"):
        parser.add_argument(flag,action="store_true")
    main(parser.parse_args())
