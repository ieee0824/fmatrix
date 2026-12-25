"""Audit fixed 12- and 16-bit index streams against the same LocalChain matrix."""
import argparse
from collections import defaultdict
import csv
from pathlib import Path
from statistics import median

if __package__:
    from . import octets as o, cell_report as cr
else:
    import octets as o
    import cell_report as cr

require = o.require
DEFAULT = cr.DEFAULT.parent/"chain-octets"
INFO = o.BASE+("method","phase")+o.INFO
HEADER = list(INFO)+cr.hr.COUNTERS


def octet_row(r,ref):
    name = r["method"]
    n = r["groups8"]
    if r["suite"]=="octetedge":
        segments = r["m"]*(r["k"]//8192)
        require(n==segments*(r["records"]//segments//8),"group crosses segment")
    require(0<=r["records"]-8*n<=7*r["m"]*((r["k"]+8191)//8192),"group count")
    require(r["retained_B"]==int(ref["retained_B"])-(4*n if name=="index-12" else 0)
            and r["arena_B"]>=r["retained_B"] and r["checksum"]<=0xffffffff,"storage or checksum")


def read_rows(stream,refs,study,fields,check_row,additional=()):
    data = defaultdict(lambda:defaultdict(dict))
    reader = csv.DictReader(stream)
    require(reader.fieldnames==list(fields)+cr.hr.COUNTERS+list(additional),"columns")
    for i,r in enumerate(reader,2):
        try:
            require(None not in r and all(r.values()),"missing field")
            for t in r.keys()-cr.hr.pr.STR:
                require(r[t].isascii() and r[t].isdecimal(),"invalid "+t)
                r[t] = int(r[t])
            key = r["suite"],r["case"]
            name,phase = r["method"],r["phase"]
            require(key in refs and name in study.NAMES and phase in o.PHASES,"wrong case")
            ref = refs[key]
            require(all(str(r[k])==ref[k] for k in o.BASE+o.h.LEFT[1:]+("work_B",)),"changed plan")
            check_row(r,ref)
            require(not r["dst_read_B"] and r["dst_write_B"]==(0 if phase=="left" else 16*r["m"])
                    and r["work_read_B"]==(0 if phase=="left" else 16*(r["records"]+r["dense_pairs"])),
                    "output or right-table traffic")
            require(max(r[t] for t in ("taken","flips","model_mispredict"))<=r["bcc"]<=r["insns"]
                    and r["arena_read_B"]+r["stack_read_B"]+r["work_read_B"]<=r["read_B"]
                    and r["arena_rmiss"]+r["work_rmiss"]<=r["l1_rmiss"],"counter consistency")
            r.update(o.h.counts(r))
            parts = data[key][name]
            require(phase not in parts,"duplicate phase")
            require(not parts or all(next(iter(parts.values()))[t]==r[t] for t in fields if t!="phase"),
                    "different left array")
            parts[phase] = r
        except ValueError as exc:
            raise ValueError(f"line {i}: {exc}") from exc
    require(refs.keys()==data.keys() and all(set(x)==set(study.NAMES) and
            all(set(v)==set(o.PHASES) for v in x.values()) for x in data.values()),"incomplete")
    return data


def read(stream,verify=False):
    refs = cr.previous()
    for meta in o.series("octetedge")[1]:
        segments = meta["m"]*(meta["k"]//8192)
        e = meta["nnz"]//2
        old = dict(**meta,records=e,retained_B=4*(e+segments),work_B=8*meta["k"],
                   dense_pairs=0,dense_segments=0,mixed=0,extra=0)
        refs["octetedge",meta["case"]] = {t:str(x) for t,x in old.items()}
    if verify:
        for s in o.SUITES:
            for meta in o.series(s)[1]:
                r = refs[s,meta["case"]]
                require(all(r[k]==str(v) for k,v in meta.items()),"input verification")
    data = read_rows(stream,refs,o,INFO,octet_row)
    for key,trials in data.items():
        require(len({g["left"]["groups8"] for g in trials.values()})==1,"different grouping")
        for phase in ("fresh","core"):
            base,wide,separate,packed = (trials[t][phase] for t in o.NAMES)
            require(base["checksum"]==wide["checksum"],"unrolling changed data")
            # For the same number of octets the stream loop, tail and
            # right table are identical. Count loads as executed by ARM.
            for x,ops,reads in ((separate,9,0),(packed,23,5)):
                for k,each in (("insns",ops),("read_B",reads),("write_B",0),("bcc",0)):
                    d = x[k]-wide[k]
                    require(d==x["groups8"]*each,
                            f"{key} {x['method']} {phase} {k} delta {d} expected {x['groups8']*each}")
    return data


def render(stream,verify=False):
    data = read(stream,verify)
    comparisons = (("words-8","words-4"),("index-16","words-8"),("index-12","index-16"),
                   ("index-12","words-8"),("index-12","words-4"))
    return summarize(data,o,INFO,comparisons,lambda x:{"tails":x["records"]-8*x["groups8"]})


def summarize(data,study,fields,comparisons,extra):
    groups,rows = defaultdict(list),[]
    for (suite,name),trials in sorted(data.items()):
        block = {}
        for method in study.NAMES:
            parts = trials[method]
            x = parts["fresh"]
            r = block[method] = {k:x[k] for k in fields if k!="phase"}
            r.update(extra(x))
            for phase in o.PHASES:
                r[phase+"_insns"] = parts[phase]["insns"]
            for t in ("read_B","write_B","fills","cold_B","bcc","model_mispredict"):
                r[t] = x[t]
            rows.append(r)
        label = suite+("-shuffle" if suite!="shuffle" and name.endswith("-shuffle") else "")
        groups[label].append(block)
    summaries = []
    for label,group in groups.items():
        for method,ref in comparisons:
            x = dict(suite=label,method=method,reference=ref,cases=len(group))
            for t in ("retained_B","left_insns","fresh_insns","core_insns","read_B","fills","cold_B"):
                delta = [1-r[method][t]/r[ref][t] for r in group]
                x[t+"_wins"] = sum(d>0 for d in delta)
                x[t+"_median_saved_pct"] = f"{100*median(delta):.6f}"
            summaries.append(x)
    return {name+".csv":cr.hr.pr.panel_cost.csv_report(table)
            for name,table in (("summary",rows),("groups",summaries))}


def main(default=DEFAULT,compile_rows=render):
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dir",type=Path,default=default)
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--verify-inputs",action="store_true")
    args = ap.parse_args()
    with (args.dir/"unified.csv").open() as f:
        files = compile_rows(f,args.verify_inputs)
    for name,text in files.items():
        if args.check:
            require((args.dir/name).read_text()==text,"stale "+name)
        else:
            (args.dir/name).write_text(text)


if __name__=="__main__":
    main()
