"""Cost of preparing the same full-support inputs, one byte or four at once."""
from row_peel_arm import options
from row_states_arm import measure
from row_trit_arm import shape
from row_seams_arm import ROOT as BEFORE, jobs_for as prior_jobs, output, read, require

ROOT = BEFORE.parent/"lanes"
NAMES = tuple("signs44 rawpass turn2 join4 planes4 steppass go1 go2 goturn go4 lane1 lane2 laneturn lane4".split())
READER = dict(zip(NAMES, NAMES[:6]+NAMES[:4]*2, strict=True))


def jobs_for(smoke=False, offline=False, saved=False):
    # The operand digests, exact table sizes and row strides are inherited.
    return {case: ({name: dict(book[reader], method=name) for name, reader in READER.items()}, info)
            for case, (book, info) in prior_jobs(smoke, offline, saved).items()}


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
            # Check product invariance as well as the absolute kernel cost.
            base = READER[n]
            original = counts[c, "full", base]
            for k in ("insns", "loads", "stores", "dst_read_B", "dst_write_B",
                      "work_read_B", "work_write_B", "allocated_B"):
                require(int(x[k]) == int(original[k]), "different product "+tag+" "+k)
            wrapper = dict(signs44=115, rawpass=112, turn2=116, join4=117,
                           steppass=112, planes4=201)[base]
            require(int(x["insns"]) == int(p["kernel"])+wrapper, "kernel cost "+tag)
            require(int(a["allocated_B"]) == ((left+7)&~7)+(32 if base == "planes4" else 24),
                    "plan size "+tag)
        # Same allocations and input count. Subtracting the one-pass
        # plan removes the common setup, including memory clearing.
        m = int(row["m"])
        def setup(name):
            return int(counts[c, "setup", name]["insns"])
        for prefix, pair, quad in (("lane", 26*m+5, 8*m+7), ("go", 64*m+2, 4*m+7)):
            require(setup(prefix+"2")-setup(prefix+"1") == pair, "two passes "+c)
            require(setup(prefix+"4")-setup(prefix+"2") == quad, "four passes "+c)
            require(setup(prefix+"turn") == setup(prefix+"4"), "same plan "+c)
    return len(jobs)*len(NAMES)


if __name__ == "__main__":
    args = options(__doc__, "lanes", NAMES)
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
        counts, _, _ = measure(jobs, methods=NAMES, replay=False, experiment="lanes",
                               roster=NAMES, layout=shape)
    print("verified", verify(jobs, counts), "products per direction")
    if not args.smoke:
        output(dest, counts.values(), args.check)
