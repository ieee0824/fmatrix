"""Compare immutable tags and live intervals, including six single-bit interventions."""
from array import array
from collections import defaultdict
from functools import reduce
from hashlib import sha256
from operator import and_,or_
from random import Random

from armprobe.report import require
import row_anchor_arm as ac
from row_compact import read
from row_duo_arm import layout
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_suffixes_arm as sf
from row_tag_projection import solve

ROOT = ac.ROOT.parent/"tags"
NAMES = ("fixed8","dense","tag","live","tag-issue","live-issue","tag-early","live-early","select")
SMOKE = ("corpus-uci-car","corpus-uci-tic","anchor-g18-s86-3060")


def prior():
    for r in read(ac.ROOT/"cases.csv"):
        name,band = r["case"],r["band"]
        if (band in ("public","outside","grid") or
            band in ("triples","mixed") and "-sorted-" in name or
            name.startswith("suffixes-") and not name.endswith("-12289")):
            yield dict(r,band=band if band in ("public","outside") else "prior")


def pair(g,n):
    rng = Random(202612282300+1000*g+n)
    high = [rng.getrandbits(43) for _ in range(g)]
    cols = list(range(8,128))
    rng.shuffle(cols)
    rows = []
    half,r = g//2,n//2
    for i in range(g):
        head = i | ((i==1)<<20) | (high[i]<<21)
        if i<half:
            head |= 1<<(16+(i+1)%4)
        for d in range(r):
            z = i%4+4*((i//4*r+d)%32) if i<half else ((i-half)*r+d)%128
            for y in (z,z^255):
                rows.append(head | (y<<8) | (1<<(16+z%4)))
    require(len(set(rows))==g*n,"distinct inputs")
    order = list(range(g*n))
    rng.shuffle(order)
    rhs = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    j = order.index(half*n)
    require(rows[order[j]]&0xffff==half and rows[order[j]]&(1<<20)==0,"selected row")
    original = [sum(1<<cols[t-8] for t in sf.ref.bits(rows[i]&~255)) | (rows[i]&255)
                for i in order]
    flipped = original.copy()
    flipped[j] |= 1<<cols[20-8]
    require(sum((x^y).bit_count() for x,y in zip(original,flipped,strict=True))==1,"intervention")
    for band,words in (("boundary",original),("flip",flipped)):
        name = f"tags-g{g}-n{n}-{band}"
        yield ac.materialize(name,band,words,rhs),words


def cases(smoke):
    for r in prior():
        c = r["case"]
        if not smoke or c in SMOKE:
            yield r,sf.raw_words(r,(FIXTURES/(c+".pmm1")).read_bytes())
    for g in (64,256):
        for n in (8,32,64):
            if not smoke or (g,n)==(64,8):
                yield from pair(g,n)


def analyze(r,words,partner):
    ref = {x["method"]:x for x in ac.describe(r,words)}
    fixed = ref["fixed8"]
    groups = defaultdict(set)
    for w in words:
        groups[w&255].add(w)
    prefix = sorted(groups)
    classes = [groups[v] for v in prefix]
    p = solve(classes,prefix)
    stationary = {x^v for cl,v in zip(classes,prefix,strict=True) if reduce(and_,cl)==v for x in cl}
    lower = max(p.lower+int(p.count==0),len(stationary))
    upper = int(fixed["tail"])
    widths,sizes,first = fixed["widths"],fixed["sizes"],fixed["first"]
    hit = p.peak==1 and p.status=="exact" and p.tags<=256
    if p.status=="exact":
        upper = len(p.dictionary)
    if hit:
        widths = " ".join(str(reduce(or_,s).bit_count()) for s in (p.prototypes,p.dictionary))
        sizes = f"{len(p.prototypes)} {len(p.dictionary)}"
        first = sha256(b"".join(x.to_bytes(16,"little") for x in p.prototypes)).hexdigest()
    if r["band"] in ("boundary","flip"):
        require(p.tags==256 and p.peak==1 and len(set(words))==len(words),"tag coverage")
        if r["band"]=="boundary":
            require(p.status=="exact" and upper==256 and hit,"boundary solution")
        else:
            require(p.status=="equations" and lower==257 and not hit,"bit contradiction")
            # Prove the upper bound by actually using the unmodified prototypes.
            name,other,proto = partner
            require(name==r["case"].replace("-flip","-boundary") and
                    sum((x^y).bit_count() for x,y in zip(words,other,strict=True))==1,
                    "sibling distance")
            require(all(w&proto[w&255]==proto[w&255] for w in words),"reuse prototypes")
            upper = len({w^proto[w&255] for w in words})
            require(upper==257,"attained one-extra bound")
    require(lower<=upper and (hit or lower>256),"unexpected inconclusive case")
    live_widths = live_sizes = ""
    if r["band"] in ("boundary","flip"):
        require(ref["dense"]["status"]=="unknown" and ref["dense"]["widths"]==fixed["widths"] and
                ref["dense"]["sizes"]==fixed["sizes"],"dense fallback")
        ids = list(sf.ref.bits(reduce(or_,words)))
        live = list(sf.projections(set(words),ids))
        a,b,_ = sf.solve(live,1)
        live_widths,live_sizes = [" ".join(map(str,x)) for x in (a,b)]
    rec = dict(case=r["case"],classes=len(prefix),before=fixed["tail"],tags=p.tags,peak=p.peak,
                projected=p.lower,stationary=len(stationary),status=p.status,lower=lower,upper=upper,
                hit=int(hit),first=first,widths=widths,sizes=sizes,
                fixed_widths=fixed["widths"],fixed_sizes=fixed["sizes"],
                live_widths=live_widths,live_sizes=live_sizes)
    return rec,(r["case"],words,p.prototypes) if r["band"]=="boundary" else None


def fixed_plans(r,rec,old):
    if r["band"] in ("boundary","flip"):
        # Maximum class size 64. Neither of the earlier special cases applies.
        sizes = rec["fixed_sizes"]
        widths = rec["fixed_widths"]
        return {name:ac.grid.describe(r,name,*[list(map(int,x.split())) for x in (widths,sizes)])[1]
                for name in NAMES[:2]}
    return ac.peel.legacy(r,old,NAMES[:2])


def schedule(r,rec,old):
    m = int(r["m"])
    work = fixed_plans(r,rec,old)
    sizes,widths = [list(map(int,rec[k].split())) for k in ("sizes","widths")]
    lower,upper,hit = (int(rec[k]) for k in ("lower","upper","hit"))
    require(int(rec["tags"])<=int(rec["projected"])<=lower<=upper<=int(rec["before"]),"bounds")
    require(lower==max(int(rec["projected"])+int(rec["status"] in ("equations","shape")),
                       int(rec["stationary"])),"lower formula")
    require(hit==int(upper<=256) and sizes[0]==int(rec["classes"]) and len(rec["first"])==64,"decision")
    work["tag"] = ac.grid.describe(r,"tag",widths,sizes)[1]
    if hit:
        require(rec["status"]=="exact" and lower==upper==int(rec["tags"])==sizes[1] and
                len(sizes)==2 and int(rec["peak"])==1,"attained minimum")
    else:
        require(lower>256 and dict(work["tag"],method="fixed8")==work["fixed8"],"decline")
    if r["band"] in ("boundary","flip"):
        widths,sizes = [list(map(int,rec[k].split())) for k in ("live_widths","live_sizes")]
        work["live"] = ac.grid.describe(r,"live",widths,sizes)[1]
        flip = int(r["band"]=="flip")
        require((lower,upper,hit)==(256+flip,256+flip,1-flip),"sharp boundary")
    else:
        work.update(ac.peel.legacy(r,old,("live",)))
    for name in NAMES[:4]:
        work[name]["pad_B"] = 0
    for name in NAMES[4:]:
        ref = ("tag" if hit else "live") if name=="select" else name.split("-")[0]
        row = work[ref]
        n = row["groups"]
        pad = (m*n-row["left_B"])%4 if n in (2,4) and not name.endswith("-issue") else 0
        work[name] = dict(row,method=name,left_B=row["left_B"]+pad,pad_B=pad)
    return work

def records(args):
    if args.offline or args.saved:
        for r,p in zip(read(ROOT/"cases.csv"),read(ROOT/"plans.csv"),strict=True):
            if not args.offline:
                sf.raw_words(r,(FIXTURES/(r["case"]+".pmm1")).read_bytes())
            yield r,p
    else:
        partner = None
        for r,words in cases(args.smoke):
            record,partner = analyze(r,words,partner)
            yield r,record


def main(args):
    old = {(p["case"],p["method"]):p for p in read(ac.ROOT/"arm/work.csv")}
    jobs,plans = {},[]
    for r,rec in records(args):
        c = r["case"]
        require(rec["case"]==c and c not in jobs,"identity")
        work = schedule(r,rec,old)
        jobs[c] = None,r,work
        plans.append(rec)
        if not args.offline:
            print(c,rec["status"],rec["lower"],rec["upper"],
                  *(work[x]["groups"] for x in ("fixed8","tag","live")),flush=True)
    if not args.smoke:
        expected = [r["case"] for r in prior()]
        expected.extend(f"tags-g{g}-n{n}-{band}" for g in (64,256) for n in (8,32,64)
                        for band in ("boundary","flip"))
        require(len(jobs)==37 and list(jobs)==expected,"coverage")
        for r in prior():
            require(jobs[r["case"]][1]==r,"prior input")
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"plans.csv",plans,args.check)
        output(ROOT/"arm/work.csv",(p for _,_,w in jobs.values() for p in w.values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate traces")
    else:
        counts = {}
        for chunk in ac.split(jobs):
            d,_,_ = measure(chunk,methods=NAMES,replay=False,experiment="tags",roster=NAMES,layout=layout)
            counts.update(d)
    sf.wide.verify(jobs,counts,NAMES,layout=layout)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products per direction")


if __name__=="__main__":
    main(ac.peel.options(__doc__,"tags",NAMES))
