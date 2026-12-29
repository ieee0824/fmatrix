"""Count mirrored sign tables and direct controls before measuring the board."""
from argparse import ArgumentParser

import row_bytepasses_arm as plain
import sign_mirror
import sign_bytepasses
import sign_passes
import sign_seams
import trit_signs
from row_signbands_plan import FIXTURES, KINDS, digest, output, panel, read, require, wire
from row_states_arm import measure
from row_trit_arm import shape

ROOT = plain.ROOT.parent/"reflected"
NAMES = tuple("signs44 rawpass lane4 full16 pair16 fit16 mirror16 copy16".split())
SIZES = (32,64,65,96,120,121,127,128,151,152,153,192,256,384,511,512,513,768,1024,2048,4096)
SMOKE = ("independent-32","eight-121","changes-511","independent-512","changes-4096")


def metadata(name,m):
    if name in ("mirror16","copy16"):
        p = sign_mirror.price(m)
        return dict(method=name,mode=0,height=4096,planes=1,blocks=1,
                    left_B=p["left"],work_B=p["table"],kernel=p["total"],
                    read=p["read"],write=p["write"],table_read=p["table_read"],
                    table_write=p["table_write"])
    if name=="fit16":
        return dict(plain.metadata("tail16" if m>=512 else "pair16",m),method=name)
    return plain.metadata(name,m)


def encodings(c):
    a = c.rows
    octets = sign_bytepasses.encode(a)
    half = sign_mirror.encode(a)
    return (trit_signs.encode(a,1),sign_passes.encode(a,1),sign_seams.encode(a),
            octets,octets,octets,half,half)


def jobs_for(smoke=False,offline=False,saved=False,frames=False):
    cached = offline or saved
    prior = iter(read(ROOT/"plans.csv")) if cached else None
    inputs = iter(read(ROOT/"cases.csv")) if cached else None
    jobs = {}
    sizes = [(m,kind) for m in SIZES for kind in KINDS]
    if frames:
        FIXTURES.mkdir(parents=True,exist_ok=True)
    for m,kind in sizes:
        key = f"signbands-{kind}-{m}"
        if cached:
            row = next(inputs)
            payloads = [None]*len(NAMES)
        else:
            c = panel(kind,m)
            data,row = wire(c)
            payloads = encodings(c)
            if frames and not (FIXTURES/(key+".pmm1")).exists():
                with (FIXTURES/(key+".pmm1")).open("xb") as f:
                    f.write(data)
        require(row["case"]==key and row["band"]==kind and int(row["m"])==m
                and int(row["k"])==128 and int(row["nnz"])==128*m and int(row["degree"])==0
                and int(row["frame_B"])==576+128*m+((16*m+31)&~31), "input shape")
        if not offline:
            buf = (FIXTURES/(key+".pmm1")).read_bytes()
            end = 576+128*m
            require(digest(buf)==row["frame"] and digest(buf[64:end])==row["inputs"] and
                    digest(buf[end:end+16*m])==row["answer"], "frame digest "+key)
        plans = {}
        for name, encoded in zip(NAMES,payloads,strict=True):
            prev = next(prior) if cached else None
            if cached:
                sha = prev["left_sha"]
                require(len(bytes.fromhex(sha)) == 32, "digest")
            else:
                require(len(encoded)==16*m, "one bit per sign")
                sha = digest(encoded)
            p = dict(case=key, **metadata(name,m), left_sha=sha)
            plans[name] = {k:str(v) for k,v in p.items()}
            require(not cached or prev==plans[name], "plan "+key+" "+name)
        for names in (("mirror16","copy16"),("full16","pair16","fit16")):
            require(len({plans[n]["left_sha"] for n in names})==1, "different left data")
        if not smoke or key.removeprefix("signbands-") in SMOKE:
            jobs[key] = plans, {k:str(v) for k,v in row.items()}
    require(not cached or (next(inputs,None) is None and next(prior,None) is None), "extra plan")
    require(len(jobs)==(len(SMOKE) if smoke else 63),"roster")
    return jobs


def verify(jobs,counts):
    require(len(counts)==2*len(jobs)*len(NAMES), "trace size")
    for case,items in jobs.items():
        plans,row = items
        m = int(row["m"])
        for name,p in plans.items():
            tag = case+" "+name
            left,work = shape(name,items)[:2]
            a,x = (counts[case,phase,name] for phase in ("setup","full"))
            for y in (a,x):
                require(tuple(int(y[h]) for h in ("m","k","left_B","work_B"))==(m,128,left,work)
                        and int(y["insns"])>0,"shape "+tag)
            require(int(a["allocated_B"])==16*m+(16 if name in ("copy16","mirror16") else 24) and not int(x["allocated_B"])
                    and not int(a["dst_read_B"]) and not int(a["dst_write_B"]), "memory "+tag)
            for h,other in (("dst_read_B","read"),("dst_write_B","write"),
                            ("work_read_B","table_read"),("work_write_B","table_write")):
                require(int(x[h])==int(p[other]), h+" "+tag)
            if name in ("mirror16","copy16"):
                # Go Mul4 shape and alignment checks plus caller.
                wrapper = 110
            elif name in ("full16","pair16","fit16"):
                wrapper = 118+int(name=="full16")+2*int(m==512)
            else:
                wrapper = {"signs44":115,"rawpass":112}.get(name,117)
            require(int(x["insns"])==int(p["kernel"])+wrapper, "instruction count "+tag)
        for a,b in [("copy16","mirror16")]+([("pair16","fit16")] if m<512 else []):
            for key in ("insns","loads","stores","dst_read_B","dst_write_B","work_read_B","work_write_B"):
                require(counts[case,"full",a][key]==counts[case,"full",b][key],"copy "+case)
    return len(jobs)*len(NAMES)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    for opt in ("--check","--offline","--smoke","--saved","--plan","--frames"):
        parser.add_argument(opt,action="store_true")
    args = parser.parse_args()
    require(not args.offline or args.check, "--offline needs --check")
    require(not args.smoke or not (args.check or args.plan or args.saved), "smoke runs the guest")
    require(not args.saved or not (args.offline or args.plan), "--saved uses local fixtures")
    require(not args.frames or not (args.offline or args.saved), "--frames rebuilds inputs")
    jobs = jobs_for(args.smoke,args.offline,args.saved,args.frames)
    if not args.smoke:
        output(ROOT/"cases.csv",[r for _,r in jobs.values()],args.check)
        output(ROOT/"plans.csv",[p for plans,_ in jobs.values() for p in plans.values()],args.check)
    dest = ROOT/"arm/counts.csv"
    if args.plan:
        raise SystemExit
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="reflected",
                             roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)
