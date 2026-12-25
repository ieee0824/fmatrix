"""Check byte-optimal frames, unchanged controls and exact ARMv6 instruction differences."""
import csv

if __package__:
    from . import frames as f, octet_report as base
else:
    import frames as f
    import octet_report as base

require = f.o.require
DEFAULT = base.DEFAULT.parent/"chain-frames"
FIELDS = f.BASE+("method","phase")+f.INFO
HEADER = list(FIELDS)+base.cr.hr.COUNTERS


def optimum(slots):
    # Independent suffix DP counts bytes, not leaders or tags.
    n = len(slots)
    best = [0]*(n+1)
    for i in reversed(range(n)):
        best[i] = min(4+3*(j-i)+best[j+1] for j in range(i,min(n,i+61),4)
                      if slots[j]-slots[i]<=255)
    return best[0]


def references(verify):
    refs = {}
    with (base.DEFAULT/"summary.csv").open() as stream:
        for r in csv.DictReader(stream):
            key = r["suite"],r["case"]
            if r["method"]=="words-8":
                refs[key] = r
            if r["method"]=="index-12":
                refs[key]["narrow_checksum"] = r["checksum"]
    edges = {name:slots for name,_,slots in f.edges()}
    for meta in f.series("frameedge")[1]:
        s = meta["m"]*(meta["k"]//8192)
        slots = edges[meta["case"]]
        e = len(slots)*s
        old = dict(**meta,records=e,retained_B=4*(e+s),work_B=8*meta["k"],
                   dense_pairs=0,dense_segments=0,mixed=0,extra=0,groups8=s*(len(slots)//8),
                   optimal=s*(4+optimum(slots)))
        refs["frameedge",meta["case"]] = {t:str(x) for t,x in old.items()}
    require(len(refs)==sum(f.SUITES.values()),"reference count")
    if verify:
        for suite in f.SUITES:
            for meta in f.series(suite)[1]:
                r = refs[suite,meta["case"]]
                require(all(r[k]==str(v) for k,v in meta.items()),"input verification")
    return refs


def validate(r,old):
    e,g,s,q,h,runs = (r[k] for k in ("records","groups","sections","quartets","doubles","active"))
    method = r["method"]
    require(s<=min(e,r["m"]*((r["k"]+8191)//8192)) and 0<=e-4*q<=3*s,
            "impossible quartet or section count")
    if method in ("words-8","index-12"):
        require(g==int(old["groups8"]) and not (runs or h),"octet control")
        field = "checksum" if method=="words-8" else "narrow_checksum"
        require(field not in old or int(old[field])==r["checksum"],"changed octet checksum")
    else:
        a = e-4*g
        require(0<=g<=q and a>=s and runs<=a and g<=15*runs and
                0<=g-2*h<=runs and runs+h<=g and h<=7*runs,"impossible tag counts")
        require("optimal" not in old or r["retained_B"]==int(old["optimal"]),"frame optimum")
    require(r["retained_B"]==int(old["retained_B"])-(0 if method=="words-8" else 4*g)
            and r["arena_B"]>=r["retained_B"] and r["checksum"]<=0xffffffff,"stream size")


def predict(base4,frame):
    # Count only the changing sparse part. Empty and pure dense sections
    # enter neither loop. The rest of the function is shared literally.
    e,s,q = (base4[k] for k in ("records","sections","quartets"))
    t = e-4*q
    g,r,h = (frame[k] for k in ("groups","active","doubles"))
    a = e-4*g
    old = 6*s+37*q+11*t
    new = s+17*a+2*r+37*g
    old_bcc = 3*s+base4["groups"]+t
    new_bcc = 2*a+g
    if frame["method"]=="frame-8":
        new += 2*r-3*h
        new_bcc += r-h
    return dict(insns=new-old,bcc=new_bcc-old_bcc,read_B=4*(r-g),write_B=0)


def read(stream,verify=False):
    data = base.read_rows(stream,references(verify),f,FIELDS,validate)
    for key,trials in data.items():
        for phase in ("core","fresh"):
            words,narrow,four,eight = (trials[t][phase] for t in f.NAMES)
            require(all(x["sections"]==words["sections"] and x["quartets"]==words["quartets"]
                        for x in (narrow,four,eight)),"changed sections")
            require(all(four[k]==eight[k] for k in f.INFO),"changed frame bytes")
            for x,ds in ((narrow,dict(insns=23*words["groups"],read_B=5*words["groups"],write_B=0,bcc=0)),
                         (four,predict(words,four)),(eight,predict(words,eight))):
                for k,want in ds.items():
                    delta = x[k]-words[k]
                    require(delta==want,f"{key} {phase} {x['method']} {k}: observed {delta}, expected {want}")
    return data


def best_tag_cost(g,a):
    """Lower bound on 4R-3D at fixed bytes, relaxing span and section constraints.

    No matter where the leaders are, r positive tags can encode at most
    15*r groups. For t=1..15, floor(t/2) <= t-1 and floor(t/2) <= 7.
    Before 7*r reaches floor(g/2) this bound decreases; then it increases.
    """
    lo,hi = (g+14)//15,min(a,g)
    require(lo<=hi,"impossible number of leaders")
    k = (g//2)//7
    return min(4*r-3*min(g//2,7*r,g-r) for r in {lo,hi,k,k+1} if lo<=r<=hi)


def bounds(data):
    for (s,name),trials in sorted(data.items()):
        w,_,x,y = (trials[t]["fresh"] for t in f.NAMES)
        e,g,r,h = (x[k] for k in ("records","groups","active","doubles"))
        a = e-4*g
        gap = 4*r-3*h-best_tag_cost(g,a)
        delta = 31*(x["quartets"]-g)+6*(e-4*x["quartets"])+2*r-5*x["sections"]
        require(gap>=0 and delta==x["insns"]-w["insns"] and delta>=x["sections"]+2*r,
                "violated byte or instruction bound")
        yield dict(suite=s,case=name,records=e,groups=g,leaders=a,active=r,doubles=h,
                   delta4=delta,delta8=y["insns"]-w["insns"],read_delta=4*(r-g),
                   max_saved4=2*(r-(g+14)//15),max_saved8=gap,
                   max_saved8_pct=f"{100*gap/y['insns']:.8f}")


def render(stream,verify=False):
    def extra(x):
        framed = x["method"].startswith("frame-")
        return dict(leaders=x["records"]-4*x["groups"] if framed else 0,
                    bytes_saved=0 if x["method"]=="words-8" else 4*x["groups"])
    compare = (("index-12","words-8"),("frame-4","words-8"),("frame-4","index-12"),
               ("frame-8","words-8"),("frame-8","index-12"),("frame-8","frame-4"))
    data = read(stream,verify)
    files = base.summarize(data,f,FIELDS,compare,extra)
    files["bounds.csv"] = base.cr.hr.pr.panel_cost.csv_report(list(bounds(data)))
    return files


if __name__=="__main__":
    base.main(DEFAULT,render)
