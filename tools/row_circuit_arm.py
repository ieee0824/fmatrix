"""Check the sign-carry schedule, cyclic four-byte groups and bounded lookahead."""
from collections import Counter

from armprobe.report import require
from row_compact import read
from row_order import output
from row_states_arm import measure
from row_peel_arm import options
from row_paths_arm import contents
import row_overlap_arm as prior

ROOT = prior.ROOT.parent/"circuit"
NAMES = ("dense","direct-or-csr","index","tuned","stagger","last","tail","both","lead4","chain","ring","pipe")
ODD = 0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa


def describe(r):
    groups = tails = words = closed = loops = terms = 0
    for x in contents(r)[0]:
        d = x ^ (x >> 1)
        s = ((d + (d & ~(d << 1) & ~ODD)) ^ ODD) & d
        e = d & ~(s | (s >> 1))
        count = (s | e).bit_count()
        require(count <= 64, "term bound")
        q, t = divmod(count, 4)
        terms += count
        groups += q
        tails += t
        words += q > 0
        closed += max(0, q-2)
        loops += q > 2
    require(terms == int(r["signed"]), "prior decomposition")
    return dict(r, groups=groups, tails=tails, rows_with_words=words,
                closed=closed, rows_with_closed=loops)


def jobs_for(smoke=False,offline=False,saved=False):
    old = read(prior.ROOT/"cases.csv")
    require(Counter(r["band"] for r in old)==prior.turns.BANDS,"bands")
    if smoke:
        old = [r for r in old if r["case"] in prior.SMOKE]
        require(len(old)==len(prior.SMOKE),"smoke cases")
    if offline or saved:
        rows = read(ROOT/"cases.csv")
        for a,b in zip(old,rows,strict=True):
            require(all(b[k]==v for k,v in a.items()),"operand drift")
            if saved:
                contents(b)
    else:
        rows = [describe(r) for r in old]
    jobs = {r["case"]:(None,r,{}) for r in rows}
    require(len(jobs)==len(rows),"duplicate case")
    return jobs


def shape(name,items):
    return prior.shape(name if name in NAMES[:4] else "stagger",items)


def verify(jobs,counts):
    require(len(counts) == len(jobs)*len(NAMES)*2, "trace inventory")
    fixed = {name: set() for name in NAMES[4:]}
    for c,items in jobs.items():
        row = items[1]
        m, terms, g, t, a, b, d = (int(row[k]) for k in
            ("m","signed","groups","tails","rows_with_words","closed","rows_with_closed"))
        scan = 14*m+20*g+8*t
        require(terms == 4*g+t and scan == int(row["scan_window"]), "prior instruction count")
        require(0 <= d <= a <= m and d <= b <= g and a <= g-b <= 2*a and t <= 3*m, "loop counts")
        offsets = {"lead4": a, "ring": -b, "pipe": d-b}
        for name in NAMES:
            left,work = shape(name,items)[:2]
            for phase in ("setup","full"):
                rec = counts[c,phase,name]
                expect = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expect.update(allocated_B=0,dst_write_B=16*m)
                    if name not in ("dense","direct-or-csr"):
                        expect.update(work_write_B=work,work_read_B=0 if name=="index" else 8*terms)
                    if name in fixed:
                        fixed[name].add(int(rec["insns"])-scan-offsets.get(name,0))
                else:
                    require(int(rec["allocated_B"])>=left,"missing plan")
                require(int(rec["insns"])>0,"empty trace")
                for k,v in expect.items():
                    require(int(rec[k])==v,f"{c} {name} {phase} {k} got {rec[k]}, expected {v}")
    # The direct pilots and archived full traces agree on the wrapper
    # and table generation cost. Also reject a uniform shift in all cases.
    for name,values in fixed.items():
        expected = {"ring": 2312, "pipe": 2316}.get(name, 2313)
        require(values == {expected}, f"unexpected {name} overhead: {sorted(values)[:10]}")
    print("fixed overhead",fixed)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if not args.smoke:
        output(ROOT/"cases.csv",[r for _,r,_ in jobs.values()],args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate trace")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="circuit",roster=NAMES,layout=shape)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("verified",len(counts)//2,"products per direction and exact group costs")


if __name__=="__main__":
    main(options(__doc__,"circuit",NAMES))
