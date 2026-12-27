"""Center eight-column panels and verify all sixteen line masks on ARM1176."""
from argparse import ArgumentParser
from array import array
from collections import Counter
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_strips_arm as strips
from row_zero_arm import DATA
from zeroprobe.build_probe import method_names

ROOT = DATA/"radii"
NAMES = ("dense","direct-or-csr","lut4","lut8","tight","zero","step","code","fit","vote","box")
CODE = (0,25,42,51,52,45,30,7)
BOX = (0,1,6,7,56,57,62,63)
SIZES = (4093,12289)
PROFILES = tuple(p+str(t) for t in (1,2,3) for p in ("common","cancel","scatter"))+("skew","outlier","full")
SPACE = range(64)


def base_rows(m,radius,skew):
    seed = 202612271600+100*m+10*radius+skew
    rng = Random(seed)
    rhs = array("b",[-128,127,0,1]+[rng.randrange(-128,128) for _ in range(508)])
    support = [v for v in SPACE if v.bit_count()<=radius]
    packed = bytearray(16*m)
    for g in range(16):
        if skew:
            edge = rng.choice([v for v in support if v.bit_count()==radius])
            fill = [edge if rng.randrange(8) else rng.choice(support) for _ in range(m-len(support))]
        else:
            fill = rng.choices(support,k=m-len(support))
        lines = support+fill
        rng.shuffle(lines)
        for j,line in enumerate(lines):
            packed[16*j+g] = (line<<2)+rng.randrange(4)
    return packed,rhs


def estimate(hist):
    # Independent enumeration: lexicographically minimize radius,
    # weighted distance and center. Voting uses the last two criteria.
    costs = []
    for x in SPACE:
        distances = [((key^x).bit_count(),f) for key,f in hist.items()]
        costs.append((max(d for d,_ in distances),sum(d*f for d,f in distances),x))
    return min(costs),min(z[1:] for z in costs)[1]


def numbers(ns):
    return " ".join(map(str,ns))


def predictions(key,hists):
    fits,votes = zip(*(estimate(h) for h in hists))
    for name in NAMES[5:]:
        const,centers = [0]*16,[0]*16
        if name=="step":
            const = [g//2 for g in range(16)]
        elif name in ("code","fit","box","vote"):
            colors = BOX if name=="box" else CODE
            const = [colors[g//2] for g in range(16)]
        if name in ("fit","box"):
            centers = [fit[2] for fit in fits]
        if name=="vote":
            centers = votes
        masks = [x^y for x,y in zip(const,centers)]
        loads = [0]*128
        for g,(h,c) in enumerate(zip(hists,masks)):
            for line in h:
                loads[(g%2)*64+(line^c)] += 1
        sizes = [len(h) for h in hists]
        excess = sum(max(0,n-4) for n in loads)
        lower = sum(max(0,sum(sizes[k::2])-256) for k in (0,1))
        require(sum(loads)==sum(sizes) and excess>=lower,"set accounting")
        if name in ("fit","box") and max(fit[0] for fit in fits)<=2:
            require(max(loads)<=(3 if name=="fit" else 4),"two-bit guarantee")
        yield dict(case=key,method=name,masks=numbers(masks),lines=sum(loads),used=sum(v>0 for v in loads),
                   peak=max(loads),excess=excess,lower=lower,**{"sets"+str(i):loads.count(i) for i in range(9)})


def jobs(write,smoke):
    if write:
        FIXTURES.mkdir(exist_ok=True,parents=True)
    for m in SIZES:
        for profile in PROFILES:
            if smoke and (m!=4093 or profile not in ("common2","cancel1","skew","outlier")):
                continue
            key = f"radii-{profile}-{m}"
            skew = profile in ("skew","outlier")
            radius = 2 if skew else (6 if profile=="full" else int(profile[-1]))
            base,rhs = base_rows(m,radius,skew)
            centers = [0]*16
            if profile.startswith("cancel"):
                centers = [CODE[g//2] for g in range(16)]
            if profile.startswith("scatter") or skew:
                centers = Random(202612272100+100*m+radius).choices(SPACE,k=16)
            if profile=="outlier":
                for g in range(16):
                    for i in SPACE:
                        j = 16*i+g
                        base[j] = (i<<2)|(base[j]&3)
            packed = bytes(v^(centers[j%16]<<2) for j,v in enumerate(base))
            hists = [Counter(v>>2 for v in packed[g::16]) for g in range(16)]
            fits = [estimate(h)[0] for h in hists]
            if profile not in ("outlier","full"):
                require(all((r,x)==(radius,c) for (r,_,x),c in zip(fits,centers)),"center recovery")
            else:
                require(all(len(h)==64 for h in hists),"full supports")
            frame = strips.binary_frame(m,b"".join(strips.MASKS[v] for v in packed),rhs)
            r = strips.inspect(key,"prior",frame,m)
            r.update(profile=profile,centers=numbers(centers),max_radius=max(x[0] for x in fits))
            if write:
                dest = FIXTURES/(key+".pmm1")
                if not dest.exists():
                    dest.write_bytes(frame)
                require(dest.read_bytes()==frame,"fixture changed "+key)
            data = {v["method"]:v for v in predictions(key,hists)}
            if profile.startswith(("common","cancel","scatter")):
                for k in ("fit","box"):
                    require(data[k]["lower"]==data[k]["excess"],"aggregate overflow")
            yield key,(None,r,dict(tight=strips.describe("tight",r)),data)


def shape(name,items):
    if name in NAMES[:5]:
        return strips.shape(name,items)
    flags = sum(int(v)<<(6*i) for i,v in enumerate(items[3][name]["masks"].split()))
    fields = [(flags>>shift)&0xffffffff for shift in (0,32,64)]
    return 16*(1+int(items[1]["m"])),32768,*fields


def verify(inputs,counts):
    require(len(counts)==2*len(inputs)*len(NAMES),"counter coverage")
    for case,items in inputs.items():
        m = int(items[1]["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                r = counts[case,phase,name]
                for k,expected in (("m",m),("k",128),("left_B",left),("work_B",work),
                                   ("dst_read_B",0),("dst_write_B",16*m if phase=="full" else 0)):
                    require(int(r[k])==expected,f"{case} {name} {k} {r[k]} != {expected}")
                space = int(r["allocated_B"])
                require(int(r["insns"])>0 and (space>=left if phase=="setup" else space==0),"arena")
            if name in NAMES[5:]:
                require((int(r["work_read_B"]),int(r["work_write_B"]))==
                        (16*255*8+16*m*8,16*256*8),"full tables")
        for k in ("insns","loads","stores","read_B","write_B","work_read_B","work_write_B"):
            values = [int(counts[case,"full",v][k]) for v in NAMES[5:]]
            require(len(set(values))==1,f"{case} {k} {values}")


def main(args):
    require(not args.offline or args.check,"use --offline with --check")
    require(not args.smoke or not args.check,"smoke uses guest")
    require(tuple(method_names("radii"))==NAMES,"guest order")
    inputs = dict(jobs(not args.offline,args.smoke))
    require(len(inputs)==(4 if args.smoke else 24),"input count")
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate record")
    else:
        counts,_,_ = measure(inputs,methods=NAMES,replay=False,experiment="radii",roster=NAMES,layout=shape)
    verify(inputs,counts)
    if not args.smoke:
        output(ROOT/"cases.csv",(v[1] for v in inputs.values()),args.check)
        output(ROOT/"sets.csv",(r for v in inputs.values() for r in v[3].values()),args.check)
        output(dest,counts.values(),args.check)
    print(len(inputs),"inputs,",len(counts)//2,"verified products per boot order")


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--smoke",action="store_true")
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--offline",action="store_true")
    main(ap.parse_args())
