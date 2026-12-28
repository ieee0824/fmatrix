"""Replay new operands through the unchanged book ARM image and every frozen cost check."""
from row_book_arm import (NAMES, measure, options, output, read, require, roster, selections,
                          shape, verify)
from trit_hold import ROOT, N


def jobs_for(smoke=False,offline=False,saved=False):
    panels = read(ROOT/"cases.csv")
    subset = ("hold-fac-0","hold-letters-0-0","hold-copies-4096") if smoke else ()
    return roster(panels,iter(read(ROOT/"plans.csv")),read(ROOT/"pilot.csv"),None,N,subset,offline)


def main(args):
    jobs = jobs_for(args.smoke,args.offline,args.saved)
    if args.plan:
        return
    output(ROOT/"selected.csv",selections(read(ROOT/"cases.csv"),read(ROOT/"plans.csv")),True)
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        raw = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in raw}
        require(len(counts)==len(raw),"duplicate count")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="book",roster=NAMES,layout=shape)
    print("verified",verify(jobs,counts),"products per direction")
    if not args.smoke:
        output(dest,counts.values(),args.check)


if __name__=="__main__":
    main(options(__doc__,"book",NAMES))
