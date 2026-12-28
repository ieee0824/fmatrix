"""Measure preparation separately when six packers emit the same jump stream."""
from hashlib import sha256
from struct import pack

from armprobe.report import require
from row_compact import read
from row_order import output
from row_peel_arm import options
from row_states_arm import measure
from row_quads_arm import arbor
import row_quads_arm as quads

ROOT = quads.ROOT.parent/"sprout"
NAMES = ("dense","index","word4","word-rot","early","jump","choose","tile-jump",
         "scalar","stripe","block","sweep","twice","sized")
PACKERS = NAMES[8:]


def jobs_for(smoke=False,offline=False):
    jobs = quads.jobs_for(offline=offline,saved=True)
    old = {r["case"]:bytes.fromhex(r["hex"]) for r in read(arbor.ROOT/"recipes.csv")}
    rows = read(ROOT/"cases.csv")
    require(len(rows)==len(jobs)==42,"case count")
    out = {}
    for row,(c,job) in zip(rows,jobs.items(),strict=True):
        plan,source,book,choice = job
        if smoke and c not in arbor.SMOKE:
            continue
        name = "sprout-"+source["source"]
        require(row["case"]==name and name not in out and all(row[k]==v for k,v in source.items()
                if k not in ("case","recipe_sha")),"changed left, right or answer")
        hint = int(row["hint"])
        m,d = int(row["m"]),int(book["center"]["pairs"])
        require(hint==int(plan["jump"]["terms"]) and 0<=hint<=64*m-11*d and
                0<=int(row["active"])<=d*((m+31)//32),"wrong reservation or active masks")
        z = arbor.host.SIZE
        block = pack("<I",hint)+bytes(2*z-4)+old[c][2*z:3*z]+bytes(z)
        require(sha256(block).hexdigest()==row["recipe_sha"],"invalid hint frame")
        if not offline:
            before = (arbor.FIXTURES/(c+".pmm1")).read_bytes()
            data = (arbor.FIXTURES/(name+".pmm1")).read_bytes()
            at = 64+128*m+512+((16*m+31)&~31)
            require(data==before[:at]+block+before[at+4*z:],"invalid auxiliary block")
        out[name] = (plan,row,book,choice)
    return out


def shape(name,items):
    return quads.shape("jump" if name in PACKERS else name,items)

def arena(name,items):
    # This no-OS allocator rounds every object to eight bytes. The
    # immutable plan (slice, row count, offset, mode) occupies 24 B.
    align = lambda n: (n+7)&~7
    p,row,old,_ = items
    n = int(p["jump"]["left_B"])
    data = align(n)+24
    if name in ("twice","sized"):
        return data
    d,m = int(old["center"]["pairs"]),int(row["m"])
    return data+align(n-int(row["hint"])+64*m-11*d)


def verify(jobs,counts):
    require(len(counts)==len(jobs)*len(NAMES)*2,"incomplete run")
    previous = {(r["case"],r["method"]):r for r in read(quads.ROOT/"arm/counts.csv") if r["phase"]=="full"}
    stats = ("insns","loads","stores","read_B","write_B","bcc","taken","flips",
             "work_read_B","work_write_B","dst_read_B","dst_write_B","allocated_B")
    for c,items in jobs.items():
        row = items[1]
        m = int(row["m"])
        expected = "arbor-"+row["source"]
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                require(int(x["insns"])>0 and (int(x["m"]),int(x["k"]),int(x["left_B"]),
                        int(x["work_B"]))==(m,128,left,work), f"{c} {phase} {name} shape")
                if phase=="setup":
                    require(int(x["allocated_B"])>=left and not int(x["dst_read_B"]) and
                            not int(x["dst_write_B"]),"setup data")
                    if name in PACKERS:
                        require(int(x["allocated_B"])==arena(name,items),
                                f"{c} {name} allocated {x['allocated_B']} != {arena(name,items)}")
                else:
                    base = previous[expected,"jump" if name in PACKERS else name]
                    for f in stats:
                        require(int(x[f])==int(base[f]),f"{c} {name} changed {f}: {x[f]} != {base[f]}")
                    require(int(x["dst_write_B"])==16*m and not int(x["allocated_B"]),"full writes")
    return len(jobs)*len(NAMES)


def main(args):
    jobs = jobs_for(args.smoke,args.offline)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="sprout",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"sprout",NAMES))
