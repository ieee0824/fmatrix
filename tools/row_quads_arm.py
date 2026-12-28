"""Compare aligned ID loads with matched schedules and constant-cost suffixes."""
from hashlib import sha256

from armprobe.report import require
from row_compact import read
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
import row_arbor_arm as arbor
import row_tiles_arm as tiles

ROOT = arbor.ROOT.parent/"quads"
NAMES = ("dense","index","word4","word-rot","center","early","pair","plain",
         "hide","jump","prime","choose","tile-jump")
SCANS = NAMES[6:11] + ("tile-jump",)
FORMATS = ("pair","jump","tile-jump")


def packed(c,name,header,rows):
    width = 2 if name=="pair" else 4
    left = bytearray(header+bytes(-len(header)%width))
    tail = bytearray()
    groups = remainders = large = 0
    for ids in rows:
        n = len(ids)
        q,r = divmod(n,width)
        groups += q
        remainders += r
        large += int(q>0)
        left.extend(ids[:q*width])
        tail.append(n)
        tail.extend(ids[q*width:])
    left.extend(tail[::-1])
    return dict(case=c,method=name,terms=sum(map(len,rows)),groups=groups,
                tails=remainders,large=large,left_B=len(left),sha256=sha256(left).hexdigest())


def reconstruct(c,r,old,choice):
    # Start from one row as a single integer, including temporary bits
    # for all pair IDs. The Go implementation instead intersects columns.
    m = int(r["m"])
    data = (arbor.FIXTURES/(c+".pmm1")).read_bytes()
    at = 64+128*m+512+((16*m+31)&~31)+2*arbor.host.SIZE
    rec = data[at:at+arbor.host.SIZE]
    require(rec[0]==int(old["pairs"]) and rec[1]==0,"frozen recipe")
    flip = int.from_bytes(rec[2:18],"little")
    raw = rec[18:18+2*rec[0]]
    pairs,supports = [],[1<<j for j in range(128)]
    for x,y in zip(raw[::2],raw[1::2],strict=True):
        require(x<y<len(supports) and not supports[x]&supports[y],"overlapping children")
        pairs.append(((1<<x)|(1<<y),1<<len(supports)))
        supports.append(supports[x]|supports[y])
    words,_,_ = tiles.read_fixture(dict(r,case=r["source"]))
    rows = []
    for row in words:
        v = row^flip
        for mask,bit in pairs:
            if v&mask==mask:
                v ^= mask|bit
        ids = bytearray()
        seen = 0
        while v:
            bit = v&-v
            i = bit.bit_length()-1
            require(seen&supports[i]==0,"overlapping emitted supports")
            seen |= supports[i]
            ids.append(i)
            v -= bit
        require(seen==row^flip and len(ids)<=128,"coefficient reconstruction")
        rows.append(ids)
    plans = [packed(c,name,rec[:1]+raw+rec[2:18],rows) for name in FORMATS[:2]]
    b = bytes.fromhex(choice["base"])
    shapes = int.from_bytes(b[16:],"little")
    header,ids = tiles.encode(tuple((shapes>>(2*i))&3 for i in range(16)),int.from_bytes(b[:16],"little"),words)
    require(header==b and sha256(tiles.stream(b,ids,"choose")).hexdigest()==choice["sha256"],"tile selectors")
    plans.append(packed(c,FORMATS[-1],b,ids))
    return {x["method"]:x for x in plans}


def jobs_for(smoke=False,offline=False,saved=False):
    jobs = arbor.jobs_for(smoke,offline)
    choices = {r["case"]:r for r in read(tiles.ROOT/"plans.csv") if r["method"]=="choose"}
    disk = {}
    if offline or saved:
        for p in read(ROOT/"plans.csv"):
            plans = disk.setdefault(p["case"],{})
            require(p["method"] not in plans,"duplicate plan")
            plans[p["method"]] = p
        require(set(disk)==set(jobs),"different roster")
    for c,(_,row,old) in jobs.items():
        m = int(row["m"])
        base = old["center"]
        choice = choices[c]
        plans = disk[c] if disk else reconstruct(c,row,base,choice)
        require(tuple(plans)==FORMATS,"format roster")
        for name,plan in plans.items():
            t,q,r,u,n = (int(plan[k]) for k in ("terms","groups","tails","large","left_B"))
            w = 2 if name=="pair" else 4
            src = choice if name=="tile-jump" else base
            head = int(src["left_B"])-t-m
            require(t==int(src["terms"])==w*q+r and 0<=r<=(w-1)*m and 0<=u<=min(q,m)
                    and q<=u*(128//w) and n==head+(-head)%w+m+t and
                    len(bytes.fromhex(plan["sha256"]))==32,"packed size or lengths")
        jobs[c] = plans,row,old,choice
    return jobs


def plan_for(name,items):
    return items[0][name if name in FORMATS else "jump"]


def shape(name,items):
    if name in SCANS:
        tab = 2024 if name=="tile-jump" else int(items[2]["center"]["work_B"])
        return int(plan_for(name,items)["left_B"]),tab,0,0,0
    if name=="choose":
        return int(items[3]["left_B"]),2024,0,0,0
    return arbor.shape("center" if name=="early" else name,items[:3])


def variable(name,items):
    _,row,old,choice = items
    n = int(row["m"])
    p = plan_for(name,items)
    q,r,u = (int(p[k]) for k in ("groups","tails","large"))
    body = (11 if name=="pair" else 19)*q + (7 if name in ("plain","hide") else 5)*r
    if name=="prime":
        body += u
    if name=="tile-jump":
        layout = int.from_bytes(bytes.fromhex(choice["base"])[16:],"little")
        body -= sum((layout>>(2*i))&3==1 for i in range(16))
    else:
        d = int(old["center"]["pairs"])
        body += 14*d
    return 13*n+body


def verify(jobs,counts,diagnose=False):
    require(len(counts)==len(jobs)*len(NAMES)*2,"missing phases")
    controls = {(r["case"],r["method"]):r for r in read(tiles.ROOT/"arm/counts.csv") if r["phase"]=="full"}
    overhead = {}
    for c,items in jobs.items():
        _,row,old,choice = items
        m = int(row["m"])
        pairs = int(old["center"]["pairs"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                require(int(x["insns"])>0,"empty trace")
                if phase=="setup":
                    require(int(x["allocated_B"])>=left,"allocation")
                else:
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name in SCANS:
                        t = int(plan_for(name,items)["terms"])
                        k = 128 if name=="tile-jump" else 2*pairs
                        group = "tile" if name=="tile-jump" else ("pairs" if pairs else "empty")
                        overhead.setdefault(group,set()).add(int(x["insns"])-variable(name,items))
                        expected.update(work_write_B=work,work_read_B=8*(k+m+t))
                    else:
                        ref = controls[c,"early" if name=="center" else name]
                        for field in ("work_write_B","work_read_B"):
                            expected[field] = int(ref[field])
                for k,v in expected.items():
                    require(int(x[k])==v,f"{c} {phase} {name} {k}: {x[k]} != {v}")
        for f in ("insns","loads","stores","read_B","write_B","bcc","taken","flips"):
            require(counts[c,"full","plain"][f]==counts[c,"full","hide"][f],"unequal quad controls")
    fixed = {"pairs":1655,"empty":1636,"tile":2232}
    for group,values in overhead.items():
        require(values=={fixed[group]},
                f"unexpected overhead for {group}: {values}")
    if diagnose:
        print("fixed parts",overhead)
    return overhead


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"cases.csv",[v[1] for v in jobs.values()],args.check)
        output(ROOT/"plans.csv",[p for v in jobs.values() for p in v[0].values()],args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="quads",roster=NAMES,layout=shape)
    verify(jobs,counts,True)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("verified",len(counts)//2,"products per direction")


if __name__=="__main__":
    main(options(__doc__,"quads",NAMES))
