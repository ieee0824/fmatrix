"""Verify identical multiplication kernels after three memory-bounded 512-slot packers."""
from armprobe.report import require
import ahead512_words as ahead
import row_pairs512_arm as pairs
from row_pairs512_arm import output, read
from row_peel_arm import options
from row_states_arm import measure

ROOT = pairs.ROOT.parent/"compact512"
CONTROLS = pairs.CONTROLS+("serial","half","top","batch")
FAST = {"fast-serial":"serial","fast-half":"half","fast-top":"batch","fast-ahead":"ahead"}
NAMES = CONTROLS+("ahead",)+tuple(FAST)
# The scanner and the method of reading the result are identical.
PRODUCT = ("insns","loads","stores","read_B","write_B","stack_read_B","stack_write_B",
           "work_read_B","work_write_B","bcc","taken","flips","model_mispredict")


def distinct(m,terms):
    # Bound the number of tile-local widths by choosing the cheapest
    # distinct widths first, from either end of 0..128.
    left = min(terms,128*m-terms)
    tiles = (m+255)//256
    last = m-256*(tiles-1)
    n = 0
    for width in range(129):
        count = tiles-(width>=last)
        take = count if width==0 else min(count,left//width)
        n += take
        left -= take*width
        if take<count:
            break
    return n


def plan_for(row,book,final):
    m = int(row["m"])
    p = book["half"]
    t,d = int(p["terms"]),int(p["pairs"])
    bound = distinct(m,t)
    require(int(p["groups"])<=bound and 0<=final<=128,"group bound or final length")
    serial = book["serial"]
    inc = 1+2*int(serial["zeros"])+2*(final>0)
    rows = {}
    for name,old in FAST.items():
        src = book["serial" if old=="ahead" else old]
        n = int(src["left_B"])
        cap = int(src["backing_B"])
        if name=="fast-half":
            cap = 18+2*d+2*t+m+(m+255)//256+2*bound
        require(n<=cap and int(src["pairs"])==d,"reservation")
        rows[name] = dict(case=row["case"],method=name,source=old,last=final,pairs=d,terms=t,
                          groups=int(src["groups"]),left_B=n,backing_B=cap,sha256=src["sha256"],
                          scan=int(src["scan"])+(inc if old=="ahead" else 0))
    return {k:{field:str(x) for field,x in v.items()} for k,v in rows.items()}


def jobs_for(smoke=False,offline=False,saved=False):
    old = pairs.jobs_for(smoke=smoke,offline=offline,saved=True)
    if offline or saved:
        rows = iter(read(ROOT/"plans.csv"))
    else:
        fixtures = pairs.oracle.fixtures(set(old))
    jobs = {}
    for c,items in old.items():
        if offline or saved:
            records = {k:next(rows) for k in FAST}
            final = int(records["fast-ahead"]["last"])
            require(records==plan_for(items[1],items[6],final),"changed plan "+c)
        else:
            case,_,_,expanded = next(fixtures)
            require(case==c,"source order")
            sizes = list(map(len,expanded))
            records = plan_for(items[1],items[6],sizes[-1])
            require(int(records["fast-ahead"]["scan"])==ahead.scan_cost(sizes),"ahead cost")
        jobs[c] = *items,records
    if offline or saved:
        require(next(rows,None) is None,"unused plan")
    return jobs


def shape(name,items):
    src = FAST.get(name,name)
    return pairs.shape("serial" if src=="ahead" else src,items[:7])


def verify(jobs,counts):
    require(len(counts)==2*len(NAMES)*len(jobs),"case count")
    ref = {(x["case"],x["phase"],x["method"]):x for x in read(pairs.ROOT/"arm/counts.csv")}
    for c,items in jobs.items():
        m = int(items[1]["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                require((int(x["m"]),int(x["k"]),int(x["left_B"]),int(x["work_B"]))==(m,128,left,work)
                        and int(x["insns"])>0 and not int(x["dst_read_B"]),"layout "+c+" "+name)
                if phase=="setup":
                    n = int(x["allocated_B"])
                    if name in FAST:
                        backing = int(items[7][name]["backing_B"])
                        expected = 24+((backing+7)&~7)
                    else:
                        src = "serial" if name=="ahead" else name
                        expected = int(ref[c,"setup",src]["allocated_B"])
                    require(n==expected and n>=left and not int(x["dst_write_B"]),
                            f"{c} {name} reservation {n} != {expected}")
                    continue
                require(int(x["allocated_B"])==0 and int(x["dst_write_B"])==16*m,"destination")
                if name=="ahead":
                    p = items[7]["fast-ahead"]
                    d,t = int(p["pairs"]),int(p["terms"])
                    require(int(x["insns"])==1587+24*(d>0)+14*d+int(p["scan"]),"fixed cost "+c)
                    require(int(x["work_read_B"])==8*(m+t+2*d) and int(x["work_write_B"])==work,
                            "ahead table")
                else:
                    y = counts[c,phase,FAST[name]] if name in FAST else ref[c,phase,name]
                    for field in PRODUCT:
                        require(int(x[field])==int(y[field]),f'{c} {name} {field} {x[field]} != {y[field]}')
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"plans.csv",(plan for x in jobs.values() for plan in x[7].values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        data = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in data}
        require(len(counts)==len(data),"duplicate counts")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="compact512",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"compact512",NAMES))
