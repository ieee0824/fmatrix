"""Check LocalPairs storage, setup and guarded row-major products."""
import argparse
from collections import Counter, defaultdict
import csv
from pathlib import Path
from statistics import median

if __package__:
    from . import local_pairs as lp, cell_report as cr, two_report as tr
else:
    import local_pairs as lp
    import cell_report as cr
    import two_report as tr

require,pr = lp.require,cr.hr.pr
DEFAULT = cr.DEFAULT.parent/"chain-pairs"
INFO = lp.BASE+("method","phase")+lp.INFO
HEADER = list(INFO)+cr.hr.COUNTERS
METRICS = ("retained_B","arena_B","left_insns","fresh_insns","first_insns","fills","read_B","write_B")
STABLE = ("dense_pairs","dense_segments","mixed","second","extra","right_B","table_B","temp_B")


def references(tiny=False):
    refs = defaultdict(dict)
    if tiny:
        for r in lp.series("tiny")[1]:
            refs["tiny",r["case"]]["ragged"] = {k:str(v) for k,v in r.items()}
        return refs,{}
    for folder in ("chain-cover","chain-slots","chain-votes"):
        with (DEFAULT.parent/folder/"summary.csv").open() as f:
            for r in csv.DictReader(f):
                if r["method"] in lp.NAMES:
                    group = refs[r["suite"],r["case"]]
                    require(r["method"] not in group,"repeated control")
                    group[r["method"]] = r
    require(Counter(k[0] for k in refs)==lp.CONTROLS and
            all(set(g)==set(lp.NAMES[:-1]) for g in refs.values()),"incomplete controls")
    options = defaultdict(dict)
    with (cr.DEFAULT/"summary.csv").open() as f:
        for r in csv.DictReader(f):
            options[r["suite"],r["case"]][r["method"]] = r
    require(Counter(k[0] for k in options)==lp.c.SUITES and
            all(set(v)==set(lp.c.NAMES) for v in options.values()),"incomplete choices")
    best = {}
    for key,group in options.items():
        name = min(lp.c.NAMES,key=lambda t:int(group[t]["retained_B"]))
        best[key] = group[name]
    for r in lp.series("ragged")[1]:
        refs[r["suite"],r["case"]]["ragged"] = {k:str(x) for k,x in r.items()}
    return refs,best


def matching(r):
    return next((t for t in lp.c.NAMES if lp.c.tag_size(t,r["k"])==r["tag_B"]),None)


def geometry(r):
    m,k,n,z = (r[t] for t in ("m","k","n","nnz"))
    b,e,d,h = (r[t] for t in ("retained_B","records","dense_pairs","dense_segments"))
    require((r["right_B"],r["temp_B"])==((0,0) if n==4 else (4*k,16*m)), "panel workspace")
    require(r["arena_B"]>0 and (r["method"]=="dense" and k%16==0 or r["arena_B"]>=b),
            "bad preparation allocation")
    require(r["method"]=="local-pairs" or not r["tag_B"],"unexpected matching")
    if r["method"] in ("dense","csr"):
        require(not (r["mixed"] or r["second"] or r["extra"]),"unexpected dense ranges")
        if r["method"]=="dense":
            pad = (k+15)//16*16
            require((b,e,d,h,r["table_B"])==(m*pad,0,m*pad//2,m,8*pad),"dense shape")
        else:
            require((b,e,d,h,r["table_B"])==(4*(z+m*((k+65535)//65536)),z,0,0,0),"csr shape")
        return
    segments = m*((k+8191)//8192)
    require(e<=z<=2*(d+e) and h<=segments and bool(d)==bool(h) and not d%8 and
            r["mixed"]<=min(h,e) and r["second"]<=min(h,r["extra"]) and
            h+r["extra"]<=d//8 and bool(r["second"])==bool(r["extra"]),"range extent")
    require(b==4*(segments+e+r["mixed"]+r["extra"])+2*d+r["tag_B"] and
            r["table_B"]==(128*((k+15)//16) if z else 0),"left/work count")
    require(matching(r) is not None,"wrong matching size")


def read(stream,verify=False,tiny=False):
    reader = csv.DictReader(stream)
    require(reader.fieldnames==HEADER,"wrong raw columns")
    refs,best = references(tiny)
    if verify and not tiny:
        for s in lp.CONTROLS:
            for meta in lp.series(s)[1]:
                base = refs[s,meta["case"]]["dense"]
                require(all(base[t]==str(meta[t]) for t in lp.c.BASE),"changed PMM1 input")
    data = defaultdict(lambda:defaultdict(dict))
    for i,r in enumerate(reader,2):
        try:
            require(None not in r and all(r.values()),"missing field")
            for k in r.keys()-pr.STR:
                require(r[k].isascii() and r[k].isdecimal(),"invalid "+k)
                r[k] = int(r[k])
            key = r["suite"],r["case"]
            name,phase = r["method"],r["phase"]
            require(key in refs and name in lp.NAMES and phase in lp.PHASES,"unexpected condition")
            fields = refs[key]
            if "ragged" in fields:
                require(all(str(r[t])==v for t,v in fields["ragged"].items()),"skewed input changed")
            else:
                require(not r["b_skew"] and all(str(r[t])==fields["dense"][t] for t in lp.c.BASE),
                        "control input changed")
                if name in fields:
                    require(all(str(r[t])==fields[name][t] for t in lp.INFO if t not in ("arena_B","tag_B")),
                            "control geometry changed")
            geometry(r)
            require(r["dst_write_B"]==(0 if phase=="left" else 4*r["m"]*r["n"]) and
                    r["dst_read_B"]==0,"wrong output traffic")
            require(max(r[t] for t in ("taken","flips","model_mispredict"))<=r["bcc"]<=r["insns"]
                    and r["arena_read_B"]+r["stack_read_B"]+r["work_read_B"]<=r["read_B"]
                    and r["arena_rmiss"]+r["work_rmiss"]<=r["l1_rmiss"] and
                    (phase!="left" or not r["work_read_B"]),"counter consistency")
            r.update(lp.c.h.counts(r))
            parts = data[key][name]
            require(phase not in parts,"repeated phase")
            require(not parts or all(next(iter(parts.values()))[k]==r[k] for k in INFO if k!="phase"),
                    "within-plan mismatch")
            parts[phase] = r
        except ValueError as exc:
            raise ValueError(f"line {i}: {exc}") from exc
    require(refs.keys()==data.keys() and all(set(x)==set(lp.NAMES) and
            all(set(v)==set(lp.PHASES) for v in x.values()) for x in data.values()),"incomplete trial")
    for key,g in data.items():
        a,b = (g[t]["fresh"] for t in lp.NAMES[-2:])
        require(all(a[t]==b[t] for t in STABLE),"cuts or workspace changed")
        require(b["retained_B"]<=a["retained_B"] and
                (b["retained_B"]==a["retained_B"])==(b["tag_B"]==0),"unnecessary tag overhead")
        if key in best:
            r = best[key]
            require(r["method"]==matching(b) and all(str(b[t])==r[t] for t in
                    ("inputs","answer","retained_B","records","tag_B")),"missed byte optimum")
        if key[0]=="ragged":
            kind = key[1].split("-")[2]
            expect = dict(ac="natural",ab="vote-one",ad="vote-one",per16="vote-16",per4="vote-4")
            require(matching(b)==expect[kind],"ragged path missed")
        if key[0] in ("ragged","tiny"):
            origin = data[key[0],key[1][:-1]+"0"]
            for name in lp.NAMES:
                require(all(g[name]["fresh"][t]==origin[name]["fresh"][t] for t in lp.INFO),
                        "layout depends on B address")
    return data


def summarize(parts):
    r = parts["fresh"]
    result = {t:r[t] for t in INFO if t!="phase"}
    result["layout"] = matching(r) if r["method"]=="local-pairs" else "-"
    result["work_B"] = sum(r[t] for t in ("right_B","table_B","temp_B"))
    result["left_insns"] = parts["left"]["insns"]
    result["fresh_insns"] = r["insns"]
    result["first_insns"] = result["left_insns"]+r["insns"]
    for t in ("read_B","write_B","fills","cold_B","bcc","model_mispredict"):
        result[t] = r[t]
    return result


def comparison(suite,reference,trials):
    out = dict(suite=suite,reference=reference,cases=len(trials))
    for t in METRICS:
        delta = [1-g["local-pairs"][t]/g[reference][t] for g in trials if g[reference][t]]
        out[t+"_wins"] = sum(x>0 for x in delta)
        out[t+"_losses"] = sum(x<0 for x in delta)
        out[t+"_median_saved_pct"] = f"{100*median(delta):.6f}" if len(delta)==len(trials) else "NA"
    return out


def render(stream,verify=False,tiny=False):
    data = read(stream,verify,tiny)
    summaries,groups,skews = [],defaultdict(list),[]
    for (s,name),methods in sorted(data.items()):
        rows = {k:summarize(methods[k]) for k in lp.NAMES}
        r = rows["local-pairs"]
        lo,hi = tr.strict(r,[rows["local-chain"]])
        first,last = tr.strict(r,[rows[t] for t in lp.NAMES[:-1]])
        for t in lp.NAMES:
            row = rows[t]
            row.update(first_chain=lo if t=="local-pairs" else "-",last_chain=hi if t=="local-pairs" else "-",
                       first_all=first if t=="local-pairs" else "-",last_all=last if t=="local-pairs" else "-")
            summaries.append(row)
        label = s+("-shuffle" if s!="shuffle" and name.endswith("-shuffle") else "")
        if s in ("ragged","tiny"):
            label += f"-n{r['n']}-offset{r['b_skew']}"
            if r["b_skew"]:
                for key,row in rows.items():
                    ref = data[s,name[:-1]+"0"][key]["fresh"]
                    skews.append(dict(case=name,method=key,b_skew=r["b_skew"],n=r["n"],
                                      aligned=ref["insns"],skewed=row["fresh_insns"],
                                      ratio=f"{row['fresh_insns']/ref['insns']:.8f}"))
        groups[label].append(rows)
    aggregate = [comparison(s,t,items) for s,items in groups.items() for t in lp.NAMES[:-1]]
    return {name+".csv":pr.panel_cost.csv_report(rows) for name,rows in
            (("summary",summaries),("groups",aggregate),("skews",skews))}


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dir",type=Path,default=DEFAULT)
    ap.add_argument("--check",action="store_true")
    ap.add_argument("--verify-inputs",action="store_true")
    ap.add_argument("--tiny",action="store_true")
    args = ap.parse_args()
    with (args.dir/"unified.csv").open() as stream:
        files = render(stream,args.verify_inputs,args.tiny)
    for name,text in files.items():
        if args.check:
            require((args.dir/name).read_text()==text,"stale "+name)
        else:
            (args.dir/name).write_text(text)


if __name__=="__main__":
    main()
