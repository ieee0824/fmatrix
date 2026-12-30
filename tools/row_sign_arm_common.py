"""Common frame and measurement protocol for 128-sign inputs and four columns."""
from argparse import ArgumentParser

from row_signbands_plan import FIXTURES, KINDS, digest, output, panel, read, require, wire
from row_states_arm import measure
from row_trit_arm import shape


def cases(root,names,sizes,subset,metadata,encodings,equal,smoke,offline,saved,frames):
    cached = offline or saved
    prior = iter(read(root/"plans.csv")) if cached else None
    inputs = iter(read(root/"cases.csv")) if cached else None
    jobs = {}
    schedule = [(m,kind) for m in sizes for kind in KINDS]
    if frames:
        FIXTURES.mkdir(parents=True,exist_ok=True)
    for m,kind in schedule:
        key = f"signbands-{kind}-{m}"
        if smoke and not cached and key.removeprefix("signbands-") not in subset:
            continue
        if cached:
            row = next(inputs)
            payloads = [None]*len(names)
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
        for name, encoded in zip(names,payloads,strict=True):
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
        for group in equal:
            require(len({plans[n]["left_sha"] for n in group})==1, "different left data")
        if not smoke or key.removeprefix("signbands-") in subset:
            jobs[key] = plans, {k:str(v) for k,v in row.items()}
    require(not cached or (next(inputs,None) is None and next(prior,None) is None), "extra plan")
    require(len(jobs)==(len(subset) if smoke else len(schedule)),"roster")
    return jobs


def run(root, names, description, jobs_for, verify):
    parser = ArgumentParser(description=description)
    for opt in ("--check","--offline","--smoke","--saved","--plan","--frames"):
        parser.add_argument(opt,action="store_true")
    args = parser.parse_args()
    require(not args.offline or args.check, "--offline needs --check")
    require(not args.smoke or not (args.check or args.plan or args.saved), "smoke runs the guest")
    require(not args.saved or not (args.offline or args.plan), "--saved uses local fixtures")
    require(not args.frames or not (args.offline or args.saved), "--frames rebuilds inputs")
    jobs = jobs_for(args.smoke,args.offline,args.saved,args.frames)
    if not args.smoke:
        output(root/"cases.csv",[r for _,r in jobs.values()],args.check)
        output(root/"plans.csv",[p for plans,_ in jobs.values() for p in plans.values()],args.check)
    dest = root/"arm/counts.csv"
    if args.plan:
        raise SystemExit
    if args.offline:
        rows = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in rows}
        require(len(counts)==len(rows),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=names,replay=False,experiment=root.name,
                             roster=names,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)
