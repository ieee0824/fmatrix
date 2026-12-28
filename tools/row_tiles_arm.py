"""Validate sampled byte plans and count the complete ARM preparation and scan."""
from hashlib import sha256
from struct import pack

from armprobe.report import require
from row_compact import read
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
import row_arbor_arm as prior
from rival_review_iii import FIXED, SHAPES, shape_plan, byte_counts
from tile_codes import dictionary
from turns_rival_basis import columns,read_fixture

ROOT = prior.ROOT.parent/"tiles"
NAMES = ("dense","index","word4","word-rot","early","fixed","sample","choose","exact",
         "scalar","paired","ahead","offsets")
MODES = NAMES[5:]


def encode(schedule,base,words):
    # No packed 32-bit lookup word here. Each input byte maps directly
    # to a list of absolute IDs and to the reconstruction of that byte.
    books = []
    offset = 1
    mask = base.to_bytes(16,"little")
    for flip,s in zip(mask,schedule,strict=True):
        groups,entries = dictionary(SHAPES[s])
        index = {v:offset+j for j,v in enumerate(entries)}
        codes = []
        for b in range(256):
            ids = bytes(index[g&(b^flip)] for g in groups if g&(b^flip))
            require(sum(entries[x-offset] for x in ids)==b^flip,"residual")
            codes.append(ids)
        books.append(codes)
        offset += len(entries)
    require(offset==253,"table size")
    rows = []
    for x in words:
        ids = b"".join(t[b] for t,b in zip(books,x.to_bytes(16,"little"),strict=True))
        require(len(ids)<=52,"too many terms")
        rows.append(ids)
    return mask+pack("<I",sum(t<<(2*j) for j,t in enumerate(schedule))),rows


def stream(header,rows,name):
    a = bytearray()
    b = bytearray()
    for ids in rows:
        n = len(ids)
        a.append(n)
        if name in ("paired","ahead"):
            if n&1:
                a.append(ids[-1])
            b.extend(reversed(ids[:n&~1]))
        elif name=="offsets":
            for v in ids:
                b.extend(pack(">H",8*v))
        else:
            a.extend(ids)
    if name in ("paired","ahead","offsets") and len(a)&1:
        header += bytes(1)
    b.reverse()
    return header+a+b


def plans(c,r):
    words,_,_ = read_fixture(dict(r,case=r["source"]))
    m = len(words)
    require(m>=128,"sampling interval")
    planes = [w for w,_ in columns(words,128)]
    allrows = (1<<m)-1
    sampled = sum(1<<((2*i+1)*m//256) for i in range(128))
    fixed,_,choice = shape_plan(planes,sampled)
    exact = shape_plan(planes,allrows)[2]
    select = ((0,0,FIXED),fixed,choice,exact)
    result = {}
    for idx,(_,base,layout) in enumerate(select):
        terms,odd = byte_counts(planes,allrows,base,layout)
        header,rows = encode(layout,base,words)
        lengths = list(map(len,rows))
        require(terms==sum(lengths) and sum(t%2 for t in lengths)==odd,"term accounting")
        for name in (("fixed",),("sample",),("choose","scalar","paired","ahead","offsets"),("exact",))[idx]:
            buf = stream(header,rows,name)
            result[name] = dict(case=c,method=name,base=header.hex(),terms=terms,odd=odd,
                              mult=sum(t>=2 for t in lengths),peak=max(lengths),left_B=len(buf),
                              sha256=sha256(buf).hexdigest())
    return {m:result[m] for m in MODES}


def jobs_for(smoke=False,offline=False,saved=False):
    jobs = prior.jobs_for(smoke,offline)
    snapshots = {}
    if offline or saved:
        for r in read(ROOT/"plans.csv"):
            c,name = r["case"],r["method"]
            p = snapshots.setdefault(c,{})
            require(name not in p,"duplicate plan")
            p[name] = r
        require(set(snapshots)==set(jobs),"roster")
    for c,(_,r,old) in jobs.items():
        data = snapshots[c] if snapshots else plans(c,r)
        jobs[c] = (data,r,old)
        require(tuple(data)==MODES,"methods")
        m = int(r["m"])
        for name,p in data.items():
            h = bytes.fromhex(p["base"])
            code = int.from_bytes(h[16:],"little")
            require(len(h)==20 and sum((code>>(2*i))&3==3 for i in range(16))==4,"layout")
            t,o,multi,peak = (int(p[k]) for k in ("terms","odd","mult","peak"))
            require(0<=o<=m and o<=t<=m*peak and 0<=peak<=52 and (t-o)%2==0 and
                    0<=multi<=min(m,t//2),"term constraints")
            v = m+t*(2 if name=="offsets" else 1)
            if name in ("paired","ahead","offsets"):
                v += v%2
            require(int(p["left_B"])==v+20 and len(bytes.fromhex(p["sha256"]))==32,"size")
            if name in ("scalar","paired","ahead","offsets"):
                require(all(data["choose"][k]==p[k] for k in ("base","terms","odd","mult","peak")),
                        "different input to paired scan")
            require(int(data["exact"]["terms"])<=t,"optimizer")
        require(data["scalar"]["sha256"]==data["choose"]["sha256"] and
                data["paired"]["sha256"]==data["ahead"]["sha256"],"different encoding")
    return jobs


def shape(name,items):
    if name in MODES:
        return int(items[0][name]["left_B"]),2024,0,0,0
    return prior.shape("center" if name=="early" else name,items)


def scan(m,plan):
    """Exact linked guest counts for the ARM scan, including table production."""
    name = plan["method"]
    t,o,multi = (int(plan[k]) for k in ("terms","odd","mult"))
    # The table maker skips BGT on the middle-pair layout.
    layout = int.from_bytes(bytes.fromhex(plan["base"])[16:],"little")
    middle = sum((layout>>(2*j))&3==1 for j in range(16))
    fixed = {"paired":2222,"ahead":2224,"offsets":2224}.get(name,2225)
    pair = {"paired":11,"ahead":11,"offsets":10}.get(name,12)
    tail = 4 if name=="offsets" else 5
    return fixed-middle+13*m+pair*((t-o)//2)+tail*o+(multi if name=="ahead" else 0)


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"trace count")
    old = {(r["case"],r["phase"],r["method"]):r for r in read(prior.ROOT.parent/"bias/arm/counts.csv")}
    for c,items in jobs.items():
        plans,r,_ = items
        m = int(r["m"])
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                require(int(x["insns"])>0,"empty measurement")
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name in MODES:
                        expected.update(work_write_B=work,work_read_B=8*(128+m+int(plans[name]["terms"])),
                                        insns=scan(m,plans[name]))
                    else:
                        for k in ("work_write_B","work_read_B"):
                            expected[k] = int(old[c,phase,name][k])
                else:
                    require(int(x["allocated_B"])>=left,"allocation")
                for k,value in expected.items():
                    require(int(x[k])==value,f"{c} {phase} {name} {k} got {x[k]} expected {value}")
        for field in ("insns","loads","stores","read_B","write_B"):
            require(counts[c,"full","scalar"][field]==counts[c,"full","choose"][field],
                    f"{c} scalar/choose {field}")


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"cases.csv",[r for _,r,_ in jobs.values()],args.check)
        output(ROOT/"plans.csv",[p for data,_,_ in jobs.values() for p in data.values()],args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(raw)==len(counts),"duplicate records")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="tiles",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("verified",len(counts)//2,"products per direction, fixed working set, variable streams")


if __name__=="__main__":
    main(options(__doc__,"tiles",NAMES))
