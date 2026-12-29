"""Count five A32 byte-table schedules, including all borrowed output traffic."""
from argparse import ArgumentParser

import row_passes_arm
import row_seams_arm
import row_signbands_plan
import sign_bytepasses
import sign_passes
import sign_seams
import trit_signs
from row_signbands_plan import FIXTURES, KINDS, digest, output, panel, read, require, wire
from row_states_arm import measure
from row_trit_arm import shape

ROOT = row_signbands_plan.ROOT.parent/"bytepasses"
NAMES = tuple("signs44 rawpass join4 go4 lane4 full16 tail16 split16 front17 pair16".split())
NEW = NAMES[5:]
SIZES = (512,513,514,515,641,768,1024,1275,1276,1536,1572,1573,2048,4096)
SMOKE = ("independent-512","eight-513","changes-1024","independent-1573","changes-4096")


def metadata(name,m):
    if name=="signs44":
        return row_signbands_plan.metadata(name,m)
    if name=="rawpass":
        return row_passes_arm.metadata(name,m)
    if name in ("join4","go4","lane4"):
        return dict(row_seams_arm.metadata("join4",m), method=name)
    mode = NEW.index(name)
    p = sign_bytepasses.price(m, mode)
    return dict(method=name,mode=mode,height=4096,planes=1,blocks=1,
                left_B=p["left"],work_B=p["table"],kernel=p["total"],
                read=p["read"],write=p["write"],table_read=p["table_read"],
                table_write=p["table_write"])


def encodings(c):
    a = c.rows
    seam = sign_seams.encode(a)
    octets = sign_bytepasses.encode(a)
    joined = sign_bytepasses.encode(a,True)
    require(octets[:12*c.m]==joined[:12*c.m] and joined[12*c.m:]==seam[12*c.m:],
            "joined layout")
    return (trit_signs.encode(a,1), sign_passes.encode(a,1), seam, seam, seam,
            octets, octets, octets, joined, octets)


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
        for names in (("join4","go4","lane4"),("full16","tail16","split16","pair16")):
            require(len({plans[n]["left_sha"] for n in names})==1, "different left data")
        if not smoke or key.removeprefix("signbands-") in SMOKE:
            jobs[key] = plans, {k:str(v) for k,v in row.items()}
    require(not cached or (next(inputs,None) is None and next(prior,None) is None), "extra plan")
    require(len(jobs)==(len(SMOKE) if smoke else 42),"roster")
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
            require(int(a["allocated_B"])==16*m+24 and not int(x["allocated_B"])
                    and not int(a["dst_read_B"]) and not int(a["dst_write_B"]), "memory "+tag)
            for h,other in (("dst_read_B","read"),("dst_write_B","write"),
                            ("work_read_B","table_read"),("work_write_B","table_write")):
                require(int(x[h])==int(p[other]), h+" "+tag)
            if name in NEW:
                wrapper = 118+int(name=="full16")+2*int(m==512)
            else:
                wrapper = {"signs44":115,"rawpass":112}.get(name,117)
            require(int(x["insns"])==int(p["kernel"])+wrapper, "instruction count "+tag)
        def setup(name):
            return int(counts[case,"setup",name]["insns"])
        for n in ("tail16","split16","pair16"):
            require(setup(n)==setup("full16"),"different preparation "+case)
        require(setup("front17")-setup("full16")==22*m,"seam preparation "+case)
        for n in ("go4","lane4"):
            for h in ("insns","loads","stores","dst_read_B","dst_write_B","work_read_B","work_write_B"):
                require(counts[case,"full",n][h]==counts[case,"full","join4"][h],"control "+case)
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
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="bytepasses",
                             roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)
