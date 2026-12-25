"""Match ARMv6 instruction and traffic deltas to cell votes and tail counts."""
import argparse
from collections import Counter,defaultdict
import csv
from pathlib import Path
from statistics import median

if __package__:
    from . import cells as c,half_report as hr
else:
    import cells as c
    import half_report as hr

require = c.require
DEFAULT = hr.DEFAULT.parent/"chain-cells"
INFO = c.BASE+("method","phase")+c.INFO+("codes",)
HEADER = list(INFO)+hr.COUNTERS
METRICS = ("retained_B","records","left_insns","fresh_insns","core_insns","first_insns","fills","read_B")


def previous():
    rows = {}
    for folder in ("chain-cover","chain-slots","chain-votes"):
        with (DEFAULT.parent/folder/"summary.csv").open() as stream:
            for r in csv.DictReader(stream):
                if r["suite"] in c.SUITES and r["method"]=="local-chain":
                    rows[r["suite"],r["case"]] = r
    require(Counter(s for s,_ in rows)==c.SUITES,"missing cell baselines")
    return rows


def read(stream):
    reader = csv.DictReader(stream)
    require(reader.fieldnames==HEADER,"wrong raw columns")
    known = previous()
    data = defaultdict(lambda:defaultdict(dict))
    for i,r in enumerate(reader,2):
        try:
            require(None not in r and all(r.values()),"missing field")
            for key in r.keys()-(hr.pr.STR|{"codes"}):
                require(r[key].isascii() and r[key].isdecimal(),f"invalid {key}")
                r[key] = int(r[key])
            key = r["suite"],r["case"]
            method,phase = r["method"],r["phase"]
            require(key in known and method in c.NAMES and phase in c.PHASES,"unexpected trial")
            base = known[key]
            require(all(str(r[k])==base[k] for k in c.BASE+c.h.LEFT[2:]),"changed inputs or dense plan")
            e,p,k = r["records"],r["dense_pairs"],r["k"]
            tag = c.tag_size(method,k)
            require(tag==r["tag_B"] and (r["codes"]=="-" if not tag else
                    len(r["codes"])==tag and set(r["codes"])<=set("012")),"invalid per-cell codes")
            saved = int(base["records"])-e
            require(saved>=0 and r["retained_B"]==int(base["retained_B"])+tag-4*saved
                    and r["arena_B"]>=r["retained_B"],"storage mismatch")
            require(0<=e-4*r["groups"]<=3*r["m"] and r["nnz"]<=2*(p+e) and
                    r["work_B"]==int(base["work_B"])==8*((k+15)//16*16),"wrong geometry")
            if method=="natural":
                t = 54*(p//8)+11*e-6*r["groups"]+12*r["mixed"]+10*r["extra"]
                require(saved==0 and t==int(base["loop_insns"]),"changed baseline")
            if saved==0:
                require(r["codes"].strip("0-")=="","nondefault code without reduction")
            require(r["dst_write_B"]==(0 if phase=="left" else 16*r["m"]) and r["dst_read_B"]==0,
                    "output mismatch")
            require(r["work_read_B"]==(0 if phase=="left" else 16*(e+p)),"work reads")
            require(max(r[t] for t in ("taken","flips","model_mispredict"))<=r["bcc"]<=r["insns"]
                    and r["arena_read_B"]+r["stack_read_B"]+r["work_read_B"]<=r["read_B"]
                    and r["arena_rmiss"]+r["work_rmiss"]<=r["l1_rmiss"],"counter consistency")
            r.update(c.h.counts(r))
            parts = data[key][method]
            require(phase not in parts,"duplicate interval")
            require(not parts or all(next(iter(parts.values()))[k]==r[k] for k in INFO if k!="phase"),
                    "changed within trial")
            parts[phase] = r
        except ValueError as exc:
            raise ValueError(f"line {i}: {exc}") from exc
    require(known.keys()==data.keys() and all(set(x)==set(c.NAMES) and
            all(set(v)==set(c.PHASES) for v in x.values()) for x in data.values()),"incomplete trial")
    return data


def contrast(r,base):
    de = r["records"]-base["records"]
    dg = r["groups"]-base["groups"]
    cells = r["k"]//4 if r["phase"]=="fresh" else 0
    tag_loads = cells if r["method"] in ("vote-4","vote-16") else 0
    insns = 11*de-6*dg + (6 if r["method"]=="vote-4" else 7)*tag_loads
    expected = dict(insns=insns,read_B=20*de+tag_loads,write_B=0,bcc=de-3*dg,work_read_B=16*de)
    for t,d in expected.items():
        require(r[t]-base[t]==d,f"{r['case']} {r['phase']} {r['method']} {t} delta {r[t]-base[t]} != {d}")


def summarize(parts):
    r = parts["fresh"]
    out = {t:r[t] for t in INFO if t!="phase"}
    out["tails"] = r["records"]-4*r["groups"]
    for phase in c.PHASES:
        out[phase+"_insns"] = parts[phase]["insns"]
    out["first_insns"] = out["left_insns"]+out["fresh_insns"]
    for key in ("read_B","write_B","fills","cold_B","bcc","model_mispredict"):
        out[key] = r[key]
    return out


def compare(suite,method,items):
    result = dict(suite=suite,method=method,cases=len(items))
    for key in METRICS:
        pairs = [(r[method][key],r["natural"][key]) for r in items]
        result[key+"_wins"] = sum(x<y for x,y in pairs)
        result[key+"_losses"] = sum(x>y for x,y in pairs)
        result[key+"_median_saved_pct"] = (f"{100*median(1-x/y for x,y in pairs):.6f}"
                                          if all(y for _,y in pairs) else "NA")
    return result


def render(stream,verify=False):
    data = read(stream)
    if verify:
        for s in c.SUITES:
            _, meta = c.series(s)
            for r in meta:
                base = data[s,r["case"]]["natural"]["left"]
                require(all(base[k]==v for k,v in r.items()),"unreproducible input")
    summaries,groups = [],defaultdict(list)
    for (s,name),trials in sorted(data.items()):
        rows = {}
        for method in c.NAMES:
            for phase in ("fresh","core"):
                contrast(trials[method][phase],trials["natural"][phase])
            r = rows[method] = summarize(trials[method])
            extra = r["left_insns"]-rows["natural"]["left_insns"]
            saving = rows["natural"]["fresh_insns"]-r["fresh_insns"]
            r["first_strict_win"] = max(1,1+extra//saving) if saving>0 else "NA"
            summaries.append(r)
        e = [rows[t]["records"] for t in c.NAMES]
        require(e==sorted(e,reverse=True),"nested sets of cell choices")
        label = s+("-shuffle" if s!="shuffle" and name.endswith("-shuffle") else "")
        groups[label].append(rows)
    aggregate = [compare(s,t,items) for s,items in groups.items() for t in c.NAMES[1:]]
    return {key+".csv":hr.pr.panel_cost.csv_report(rows) for key,rows in
            (("summary",summaries),("groups",aggregate))}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dir",type=Path,default=DEFAULT)
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--verify-inputs",action="store_true")
    args = ap.parse_args()
    with (args.dir/"unified.csv").open() as f:
        files = render(f,args.verify_inputs)
    for name,text in files.items():
        if args.check:
            require((args.dir/name).read_text()==text,"stale "+name)
        else:
            (args.dir/name).write_text(text)


if __name__=="__main__":
    main()
