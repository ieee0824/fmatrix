"""Single-bit four-pass readers with separate or shared Gray endpoints."""
from row_peel_arm import options
from row_states_arm import measure
from row_trit_arm import shape
from row_passes_arm import jobs_for as prior_jobs
from row_signbands_plan import ROOT as BEFORE, digest, output, panel, read, require
from sign_seams import encode, price

ROOT = BEFORE.parent/"seams"
NAMES = tuple("signs44 planes4 p256 rawpass steppass flat flat2 turn2 join join2 join4".split())
NEW = NAMES[5:]


def metadata(name, m):
    mode = NEW.index(name)
    p = price(m, mode)
    return dict(method=name, mode=mode, height=4096, planes=1, blocks=1,
                left_B=p["left"], work_B=p["table"], kernel=p["total"],
                read=p["read"], write=p["write"], table_read=p["table_read"],
                table_write=p["table_write"])


def jobs_for(smoke=False, offline=False, saved=False):
    before = prior_jobs(smoke, offline)
    cached = iter(read(ROOT/"plans.csv")) if offline or saved else None
    jobs = {}
    for case, (book, info) in before.items():
        m = int(info["m"])
        plans = {}
        common = None
        if not cached:
            c = panel(info["band"], m)
            require(c.name == case and digest(bytes(x & 255 for row in c.rows for x in row)+
                    bytes(x & 255 for row in c.b for x in row)) == info["inputs"], "source")
        for name in NAMES:
            previous = next(cached) if cached else None
            if name in NEW:
                p = metadata(name, m)
                if cached:
                    sha = previous["left_sha"]
                    require(len(bytes.fromhex(sha)) == 32, "digest")
                else:
                    wire = encode(c.rows)
                    require(len(wire) == p["left_B"], "left")
                    sha = digest(wire)
                if common is None:
                    common = sha
                require(common == sha, "different left data")
                plan = {k: str(v) for k, v in dict(case=case, **p, left_sha=sha).items()}
            else:
                plan = book[name]
            require(not cached or previous == plan, "saved plan "+case+" "+name)
            plans[name] = plan
        jobs[case] = plans, info
    require(not cached or next(cached, None) is None, "extra plans")
    return jobs


def verify(jobs, counts):
    require(len(counts) == 2*len(jobs)*len(NAMES), "count")
    for c, items in jobs.items():
        plans, row = items
        for n, p in plans.items():
            tag = c+" "+n
            left, work = shape(n, items)[:2]
            a, x = (counts[c, phase, n] for phase in ("setup", "full"))
            for y in (a, x):
                require((int(y["m"]), int(y["k"]), int(y["left_B"]), int(y["work_B"])) ==
                        (int(row["m"]), 128, left, work) and int(y["insns"]) > 0, "shape "+tag)
            require(int(x["allocated_B"]) == 0 and not int(a["dst_read_B"])
                    and not int(a["dst_write_B"]), "allocation "+tag)
            for k, alt in (("dst_read_B", "read"), ("dst_write_B", "write"),
                           ("work_read_B", "table_read"), ("work_write_B", "table_write")):
                require(int(x[k]) == int(p[alt]), k+" "+tag)
            # Fixed Go wrapper and plan-header sizes from the 5-case pilot.
            if n in NEW:
                wrapper, obj = (117 if n.startswith("join") else 116), 24
            elif n in ("rawpass", "steppass"):
                wrapper, obj = 112, 24
            elif n.startswith("signs"):
                wrapper, obj = 115, 24
            else:
                wrapper, obj = 59+142*int(p["blocks"]), 32
            require(int(x["insns"]) == int(p["kernel"])+wrapper, "kernel cost "+tag)
            require(int(a["allocated_B"]) == ((left+7) & ~7)+obj, "plan size "+tag)
    return len(jobs)*len(NAMES)


if __name__ == "__main__":
    args = options(__doc__, "seams", NAMES)
    jobs = jobs_for(args.smoke, args.offline, args.saved)
    if not args.smoke:
        output(ROOT/"cases.csv", [r for _, r in jobs.values()], args.check)
        output(ROOT/"plans.csv", [p for plans, _ in jobs.values() for p in plans.values()], args.check)
    dest = ROOT/"arm/counts.csv"
    if args.plan:
        raise SystemExit
    if args.offline:
        rows = read(dest)
        counts = {(r["case"], r["phase"], r["method"]): r for r in rows}
        require(len(counts) == len(rows), "duplicate trace")
    else:
        counts, _, _ = measure(jobs, methods=NAMES, replay=False, experiment="seams",
                               roster=NAMES, layout=shape)
    print("verified", verify(jobs, counts), "products per direction")
    if not args.smoke:
        output(dest, counts.values(), args.check)
