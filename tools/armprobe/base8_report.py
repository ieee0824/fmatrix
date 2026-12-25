"""Verify byte and execution deltas for fixed-length prefix octets."""
import csv

if __package__:
    from . import base8 as b, frame_report as fr
else:
    import base8 as b
    import frame_report as fr

base,require = fr.base,fr.require
DEFAULT = fr.DEFAULT.parent/"chain-base8"
FIELDS = b.BASE+("method","phase")+b.INFO
HEADER = list(FIELDS)+base.cr.hr.COUNTERS


def optimum(slots):
    best = [0]*(len(slots)+1)
    for i in range(len(slots)-8,-1,-1):
        best[i] = best[i+1]
        if all(slots[i+j]-slots[i] < 1<<w for j,w in enumerate((6,7,7,8,8,8,8),1)):
            best[i] = max(best[i],1+best[i+8])
    return best[0]


def references(verify):
    refs = {}
    with (fr.DEFAULT/"summary.csv").open() as f:
        for r in csv.DictReader(f):
            key = r["suite"],r["case"]
            if r["method"]=="words-8":
                refs[key] = dict(r,octets=r["groups"])
            if r["method"] in b.NAMES:
                refs[key][r["method"]] = r
    edges = {name:slots for name,_,slots in b.edges()}
    for meta in b.series("baseedge")[1]:
        slots = edges[meta["case"]]
        s = meta["m"]*(meta["k"]//8192)
        n = len(slots)
        old = dict(**meta,records=n*s,retained_B=4*(n+1)*s,work_B=8*meta["k"],dense_pairs=0,
                   dense_segments=0,mixed=0,extra=0,sections=s,octets=(n//8)*s,
                   compact=optimum(slots)*s,frame_bytes=fr.optimum(slots)*s+4*s)
        refs["baseedge",meta["case"]] = {k:str(v) for k,v in old.items()}
    require(len(refs)==sum(b.SUITES.values()),"reference count")
    if verify:
        for suite in b.SUITES:
            for meta in b.series(suite)[1]:
                old = refs[suite,meta["case"]]
                require(all(old[k]==str(v) for k,v in meta.items()),"input changed")
    return refs


def validate(r,old):
    name = r["method"]
    n,s,h,c,p,a = (r[k] for k in ("records","sections","octets","groups","prefix","only"))
    require(s==int(old["sections"]) and h==int(old["octets"]) and 0<=n-8*h<=7*s,"changed counts")
    require(0<=a<=p<=min(c,s) and r["arena_B"]>=r["retained_B"] and
            r["checksum"]<=0xffffffff,"invalid prefix")
    if name in old:
        require(all(str(r[k])==old[name][k] for k in ("checksum","groups","retained_B")),
                "control changed")
    if name in ("index-12","frame-8"):
        require(p==a==0,"unexpected split")
    else:
        require(c<=h and p<=c<=512*p and (a<s or c==h and n==8*c),"bad grouping")
        if "compact" in old:
            require(c==int(old["compact"]),"suboptimal prefix")
    if name=="index-12":
        require(c==h,"absolute octets")
    saved = c if name=="frame-8" else h+(c if name=="base-8" else 0)
    require(int(old["retained_B"])-4*saved==r["retained_B"],"storage formula")
    if name=="frame-8" and "frame_bytes" in old:
        require(r["retained_B"]==int(old["frame_bytes"]),"frame size")


def read(stream,verify=False):
    data = base.read_rows(stream,references(verify),b,FIELDS,validate)
    for key,trials in data.items():
        for phase in ("fresh","core"):
            x,f,y,z = (trials[t][phase] for t in b.NAMES)
            s,a,c = (z[k] for k in ("sections","only","groups"))
            require(all(y[k]==z[k] for k in ("groups","prefix","only")),"different split")
            require(z["arena_B"]<=y["arena_B"],"extra allocation")
            if c==0 or s==a:
                require(x["checksum"]==y["checksum"],"order should not change")
            for v,w,ops,jumps,reads in ((y,x,4*s-6*a,2*s-3*a,0),(z,y,-8*c,0,-2*c)):
                for k,d in (("insns",ops),("bcc",jumps),("read_B",reads),("write_B",0)):
                    require(v[k]-w[k]==d,f"{key} {phase} {v['method']} {k}: {v[k]-w[k]} != {d}")
    return data


def render(stream,verify=False):
    data = read(stream,verify)
    def extra(x):
        tight = x["method"] in ("base-8","split-12")
        return dict(tails=x["records"]-8*x["octets"],
                    residual=x["records"]-(8*x["groups"] if tight else 0))
    compare = (("frame-8","index-12"),("split-12","index-12"),("base-8","split-12"),
               ("base-8","index-12"),("base-8","frame-8"))
    return base.summarize(data,b,FIELDS,compare,extra)


if __name__=="__main__":
    base.main(DEFAULT,render)
