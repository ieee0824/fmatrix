"""Audit three right operand layouts on an identical chain of left ranges."""
import argparse
from collections import Counter, defaultdict
import csv
from pathlib import Path
import re
from statistics import median

if __package__:
    from . import half as h, product_report as pr
else:
    import half as h
    import product_report as pr

require = h.require
DEFAULT = pr.DEFAULT.parent/"chain-half"
COUNTERS = pr.ROW[5:] + list(h.probe.DETAIL)
HEADER = list(h.HEADER) + ["shift","method","phase","work_B"] + COUNTERS
TEXT = pr.STR | {"kind"}
METRICS = ("insns","read_B","write_B","fills","cold_B")


def model(k,d,e,fresh):
    """Delta versus full, in instructions, logical reads and logical writes."""
    q = 8*d+e
    t = k if fresh else 0
    # The no-op assembly stub returns before loading the three stack arguments.
    return {"half":(4*q-2*t,-8*q,-4*t),
            "raw":(60*d+9*e-21*t//4-3*fresh,-8*q-4*t-12*fresh,-8*t)}


def first_full_use(k,d,e):
    """First positive reuse count after which full is no worse than raw."""
    extra = 60*d+9*e
    return (21*k//4+3+extra-1)//extra


def check_one(r):
    require(r["suite"] in h.SUITES and r["method"] in h.NAMES and r["phase"] in h.PHASES,
            "unexpected trial")
    m,k,z = r["m"],r["k"],r["nnz"]
    require(m>0 and 0<k<=131071 and k%16==0 and 0<z<=m*k and r["n"]==4, "shape")
    require(r["shift"] in h.shifts(r["suite"],k),"offset")
    require(all(re.fullmatch("[0-9a-f]{64}",r[t]) for t in ("inputs","answer")),"digest")
    e,p,dense,mixed,extra = (r[t] for t in h.LEFT[1:])
    segments = m*((k+8191)//8192)
    require(p%8==0 and mixed<=min(dense,e) and dense<=segments and dense+extra<=p//8
            and z<=2*(p+e)<=m*k and e<=z and (p>0)==(dense>0),"geometry")
    require(r["retained_B"]==4*(segments+mixed+extra+e)+2*p,"left bytes")
    w = 2-h.NAMES.index(r["method"])
    require(r["work_B"]==w*4*k and r["work_read_B"]==w*8*(e+p),"right bytes")
    require(r["dst_write_B"]==16*m and r["dst_read_B"]==0,"output traffic")
    require(max(r[t] for t in ("taken","flips","model_mispredict"))<=r["bcc"]<=r["insns"],
            "branch count")
    require(r["arena_read_B"]+r["stack_read_B"]+r["work_read_B"]<=r["read_B"] and
            r["arena_rmiss"]+r["work_rmiss"]<=r["l1_rmiss"] and
            r["work_rmiss"]<=r["work_read_B"]//4,"read attribution")
    r.update(h.counts(r))


def read(stream):
    reader = csv.DictReader(stream)
    require(reader.fieldnames==HEADER,"unexpected raw header")
    meta, trials = {}, defaultdict(dict)
    for line,r in enumerate(reader,2):
        try:
            require(None not in r and all(r.values()),"missing or extra field")
            for key in r.keys()-TEXT:
                require(r[key].isascii() and r[key].isdecimal(),f"invalid {key}")
                r[key] = int(r[key])
            check_one(r)
            key = (r["suite"],r["case"])
            v = {k:r[k] for k in h.HEADER}
            require(meta.setdefault(key,v)==v,"changed operands or left plan")
            slot = r["shift"],r["phase"],r["method"]
            require(slot not in trials[key],"duplicate measurement")
            trials[key][slot] = r
        except ValueError as exc:
            raise ValueError(f"line {line}: {exc}") from exc
    require(Counter(s for s,_ in trials)==h.SUITES,"missing input")
    require(len({r["inputs"] for r in meta.values()})==len(meta),"duplicate input")
    for key,r in meta.items():
        expected = {(s,p,t) for s in h.shifts(key[0],r["k"]) for p in h.PHASES for t in h.NAMES}
        require(trials[key].keys()==expected,"incomplete measurement")
    return meta,trials


def check_inputs(meta,verify):
    prior = {}
    for folder in ("chain-cover","chain-slots"):
        with (DEFAULT.parent/folder/"summary.csv").open() as stream:
            for r in csv.DictReader(stream):
                if r["method"]=="local-chain" and r["suite"] in h.SUITES and int(r["k"])%16==0:
                    prior[r["suite"],r["case"]] = r
    expected = {}
    for suite in ("rows","width"):
        for kind in (("few",*h.KINDS,"dense") if suite=="rows" else h.KINDS):
            for m in h.HEIGHTS if suite=="rows" else (37,):
                for k in h.WIDTHS if suite=="width" else (3072,):
                    size = {"few":12,"thin":k//16,"bands":k//4,"scatter":k//4,"dense":k}[kind]
                    expected[suite,f"right-{suite}-{kind}-{k:05}-{m:02}"] = (kind,m,k,m*size)
    require(meta.keys()==prior.keys()|expected.keys(),"changed input list")
    for key,r in meta.items():
        if key in prior:
            kind = "permuted" if key[1].endswith("-shuffle") else "original"
            require(r["kind"]==kind and all(str(v)==prior[key][k] for k,v in r.items() if k!="kind"),
                    "changed reference")
        else:
            require(tuple(r[k] for k in ("kind","m","k","nnz"))==expected[key],"wrong synthetic case")
    if verify:
        for suite in h.SUITES:
            _, cases = h.series(suite)
            for r in cases:
                require(r==meta[suite,r["case"]],"independent inputs, reference or geometry")


def contrast(meta,rows,shift,phase):
    d,e,k = meta["dense_pairs"]//8,meta["records"],meta["k"]
    theory = model(k,d,e,phase=="fresh")
    ref = rows[shift,phase,"full"]
    deltas = dict(**meta,shift=shift,phase=phase,Q=8*d+e,first_full_use=first_full_use(k,d,e))
    for method in h.NAMES:
        r = rows[shift,phase,method]
        if shift:
            same = COUNTERS if method=="raw" else [t for t in COUNTERS
                    if not t.startswith("l1_") and not t.endswith("_rmiss")]
            require(all(r[t]==rows[0,phase,method][t] for t in same),"placement affects operation")
        if method!="full":
            actual = tuple(r[t]-ref[t] for t in METRICS[:3])
            require(theory[method]==actual,
                    f"{r['case']} {phase} {method}: measured {actual} vs predicted {theory[method]}")
            require(r["stack_read_B"]-ref["stack_read_B"]==
                    -12*int(method=="raw" and phase=="fresh"),"stack argument traffic")
        for t in METRICS:
            deltas[method+"_"+t] = r[t]
    require(deltas["half_insns"]>min(deltas["full_insns"],deltas["raw_insns"]),
            "half wins despite cheaper alternatives")
    for t in METRICS:
        best = min(deltas[method+"_"+t] for method in h.NAMES)
        deltas[t+"_min"] = "+".join(x for x in h.NAMES if deltas[x+"_"+t]==best)
    return deltas


def group(label,phase,sample,method):
    result = dict(suite=label[0],kind=label[1],phase=phase,method=method,cases=len(sample))
    for t in METRICS:
        pairs = [(r[method+"_"+t],r["full_"+t]) for r in sample]
        result[t+"_wins"] = sum(x<y for x,y in pairs)
        result[t+"_losses"] = sum(x>y for x,y in pairs)
        result[t+"_median_saved_pct"] = f"{100*median(1-x/y for x,y in pairs):.6f}"
        result[t+"_outright"] = sum(r[t+"_min"]==method for r in sample)
    return result


def render(stream,verify=False):
    meta,trials = read(stream)
    check_inputs(meta,verify)
    summaries, groups = [], defaultdict(list)
    for key,r in sorted(meta.items()):
        for shift in h.shifts(key[0],r["k"]):
            for phase in h.PHASES:
                row = contrast(r,trials[key],shift,phase)
                summaries.append(row)
                if not shift:
                    groups[(r["suite"],r["kind"]),phase].append(row)
                    groups[("all","all"),phase].append(row)
    aggregate = [group(label,phase,rows,t) for (label,phase),rows in groups.items()
                 for t in h.NAMES[1:]]
    return {name+".csv":pr.panel_cost.csv_report(data)
            for name,data in (("summary",summaries),("groups",aggregate))}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dir",type=Path,default=DEFAULT)
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--verify-inputs",action="store_true")
    args = ap.parse_args()
    with (args.dir/"unified.csv").open() as f:
        files = render(f,args.verify_inputs)
    for name,data in files.items():
        if args.check:
            require((args.dir/name).read_text()==data,"stale "+name)
        else:
            (args.dir/name).write_text(data)


if __name__=="__main__":
    main()
