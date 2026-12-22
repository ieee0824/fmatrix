"""Reproduce and audit exact ordinary products from mixed differences."""
import argparse
from collections import defaultdict
import csv
from pathlib import Path
import random
from statistics import median

from layout_summary import choose, matched
from paired_windows import run
from residual_report import audit, save
from single import collect, ratio_stats


BLAS = ("blas", "blas-at", "blas-64")
FIXED = ("rows", "cols")
SINGLE = ("one-right", "one-left")
PREP = ("first", "plan", "entries","span-first")
SPANS = ("span","span-rows","span-cols")
CONTROLS = ("degree","span") + FIXED + SINGLE + PREP + BLAS
METRICS = ("m", "k", "n", "left_count", "right_count", "left_bound", "right_bound",
           "result_bytes", "dense32_bytes", "exact")
COST = ("row_terms", "col_terms", "visits", "sources")
LAYOUT = ("phase", "input_bytes", "retained_bytes", "scratch_bytes","by_column") + COST


def square(label,q):
    return f"{label}:{q}x{q}x{q}"


def experiment(study):
    if study in ("spans","spans-repeat"):
        cases=[square(f,q) for f in ("blocks","shuffle") for q in (64,256,576,1024)]
        seed, order=(20270126,20287126) if study=="spans" else (20270127,20288127)
        return cases,seed,order
    if study in ("corners","corners-repeat"):
        cases = [square("odd",q) for q in (64,128,256,512,1024,2048,4096)]
        cases += [square(label,q) for label in ("skew","spread") for q in (64,256,1024)]
        cases += [square("one",q) for q in (1024,2048)]
        cases += [f"sharp:{h+1}x{h*h}x{h+1}" for h in (16,32,64,128)]
        cases += [square("levels",q) for q in (64,256,512)]
        cases += [square("random",q) for q in (64,128,256)]
        cases += ["gaps8192:512x300x512","gaps29917:1024x3600x1024",
                  "gaps46000:4096x512x4096","gaps29917:1537x3600x773"]
        seed, order = (20270124,20285124) if study=="corners" else (20270125,20286125)
        return cases,seed,order
    raise ValueError("unknown corner study")


def schedule(study):
    cases,seed,order = experiment(study)
    for w in range(4):
        copy = list(cases)
        random.Random(order+w).shuffle(copy)
        for pos,case in enumerate(copy):
            methods = list(CONTROLS)
            if study.startswith("spans"):
                methods.extend(["span-rows","span-cols"])
            if case.startswith("gaps"):
                methods.append("gaps")
            if case.startswith("random"):
                methods.append("triple")
            yield dict(window=w, position=pos, case=case, seed=seed, order=order+(w+1)*100+pos,
                       methods=",".join(methods))


def validate_counts(family,m,k,n,za,zb,rows,cols,terms):
    single = min(rows, cols)
    if not (0 <= terms <= single and (2*single-terms)**2 <= k*terms**2):
        raise ValueError("degree-direction bound failed")
    if rows > m*zb or cols > n*za:
        raise ValueError("excessive fixed count")
    if family in ("odd","one","skew","spread","levels"):
        if m!=k or n!=k or rows!=m*zb or cols!=n*za:
            raise ValueError("incomplete full-rank inputs")
        if family=="odd" and (za!=3*k-2 or zb!=za or terms!=2*k*k+k-2):
            raise ValueError("wrong odd count")
        if family=="one" and (za!=k or zb!=k or terms!=k*k):
            raise ValueError("wrong singleton count")
        if family in ("skew","spread"):
            h = int(k**0.5)
            expected = 2*k*k-k if family=="skew" else h*k*k+(k-h)**2
            if h*h!=k or za!=k*h+k-h or zb!=za or terms!=expected:
                raise ValueError("wrong skew or spread count")
    if family=="sharp":
        if n!=m or (m-1)**2!=k or za!=k+m-1 or zb!=za or m*terms!=2*single:
            raise ValueError("sharp example missed equality")
    if family.startswith("gaps") and (za>m or zb>n or terms!=za*zb):
        raise ValueError("invalid CDF count")


def check(key,g):
    case=key[0]
    family,shape=case.split(":")
    m,k,n=map(int,shape.split("x"))
    first=g[0,0]
    sample=first["degree"]
    za,zb=int(sample["left_count"]),int(sample["right_count"])
    if not (0<=za<=m*k and 0<=zb<=k*n):
        raise ValueError("impossible corner count")
    if k*int(sample["left_bound"])*int(sample["right_bound"])>2**53:
        raise ValueError("FP64 bound")
    if tuple(map(int,(sample["m"],sample["k"],sample["n"])))!=(m,k,n):
        raise ValueError("wrong dimensions")
    dense=4*k*(m+n)
    if int(sample["result_bytes"])!=8*m*n or int(sample["dense32_bytes"])!=dense:
        raise ValueError("wrong base bytes")
    if sample["exact"]!="true":
        raise ValueError("incorrect answer")
    for methods in g.values():
        for name,r in methods.items():
            if any(r[q]!=sample[q] for q in METRICS) or any(r[q]!=first[name][q] for q in LAYOUT):
                raise ValueError("inconsistent fixture or method")
            if name in PREP and int(r["reps"])!=1:
                raise ValueError("preparations must be timed once")
    for name,r in first.items():
        task=tuple(int(r[q]) for q in COST)
        a,b,v,s=task
        if a+b>v or v and v>=2*(a+b) or s>za+zb:
            raise ValueError("incorrect query bound")
        phase="multiply"
        scratch=0
        keep=int(r["retained_bytes"])
        if name in PREP:
            phase={"first":"dense-first","span-first":"dense-first","entries":"entries-first","plan":"packed-first"}[name]
            match = first["span"] if name=="span-first" else sample
            if task!=tuple(int(match[q]) for q in COST):
                raise ValueError("different first product")
        if name in SPANS or name=="span-first":
            src=dense if name=="span-first" else keep
            # All scheduled inputs have at least one change on each side.
            col=r["by_column"]=="true"
            scratch=16*(m if col else n) if za and zb else 0
            if (col and a) or (not col and b) or v!=a+b:
                raise ValueError("bad interval orientation")
        elif name in ("degree","rows","cols"):
            src=keep
        elif name=="first" or name=="triple":
            src=dense
        elif name=="entries":
            src=16*(za+zb)
        elif name=="plan":
            src=int(r["input_bytes"])
            if src<16*(za+zb):
                raise ValueError("missing packed capacity")
        elif name in BLAS:
            src=2*dense
        elif name=="one-left":
            src=16*za+4*k*n
            scratch=8*(k+m)
        elif name=="one-right":
            src=16*zb+4*m*k
            scratch=8*k
        elif name=="gaps":
            src=4*(m+n)
        else:
            raise ValueError("unexpected method "+name)
        if name not in ("degree","rows","cols")+PREP+SPANS and any(task):
            raise ValueError("unrelated visits")
        if name not in PREP and src!=keep:
            raise ValueError("unexpected retained capacity")
        if (r["phase"],int(r["input_bytes"]),int(r["scratch_bytes"]))!=(phase,src,scratch):
            raise ValueError("incorrect footprint "+name)
    if int(first["rows"]["col_terms"]) or int(first["cols"]["row_terms"]):
        raise ValueError("fixed direction changed")
    validate_counts(family,m,k,n,za,zb,int(first["rows"]["row_terms"]),
                    int(first["cols"]["col_terms"]),int(sample["row_terms"])+int(sample["col_terms"]))
    if family in ("blocks","shuffle"):
        w=int(k**0.5)
        length=w-2 if family=="blocks" else k-w-1
        if (za!=k*w or zb!=za or int(sample["row_terms"])!=w*k*k or int(sample["col_terms"]) or
            any(int(first[m]["visits"])!=k*w*length for m in SPANS)):
            raise ValueError("block span count changed")


def summarize(folder,study):
    with open(folder/"plan.csv",newline="",encoding="utf8") as f:
        plan=list(csv.DictReader(f))
    if plan!=[{k:str(v) for k,v in j.items()} for j in schedule(study)]:
        raise ValueError("changed schedule")
    with open(folder/"raw.csv",newline="",encoding="utf8") as f:
        groups=collect(csv.DictReader(f))
    if len(groups)!=len(plan):
        raise ValueError("missing comparisons")
    cases=defaultdict(list)
    audits,full,choices,folds,methods=[],[],[],[],[]
    for j in plan:
        key=j["case"],j["seed"],j["order"],"",""
        g=groups[key]
        if (len(g)!=12 or set(g[0,0])!=set(j["methods"].split(",")) or
            any(r["window"]!=j["window"] for block in g.values() for r in block.values())):
            raise ValueError("wrong window or incomplete sample")
        if int(j["window"])!=len(cases[key[0]]):
            raise ValueError("expected windows in order")
        check(key,g)
        cases[key[0]].append(g)
        audits.append(audit("window"+j["window"],key,g))
    combined,policies=[],[]
    for case,blocks in cases.items():
        if len(blocks)!=4:
            raise ValueError("need four independent passes")
        key=(case,plan[0]["seed"],"","","")
        allrows={(i+6*w,d):v for w,g in enumerate(blocks) for (i,d),v in g.items()}
        check(key,allrows)
        combined.append(audit(study,key,allrows))
        policies.append(work_rule(case,blocks))
        for name,r in allrows[0,0].items():
            methods.append(dict(case=case,method=name,**{k:r[k] for k in METRICS+LAYOUT}))
        for name in ("degree","span")+PREP:
            for ref in allrows[0,0]:
                if name==ref:
                    continue
                stats=ratio_stats(allrows,name,ref)
                w=[ratio_stats(g,name,ref)["speed"] for g in blocks]
                full.append(dict(case=case,**stats,min_window=min(w),max_window=max(w)))
            for label,control in (("dense",BLAS),("fixed",FIXED),("single",SINGLE)):
                selected=[choose(blocks,control,w) for w in range(4)]
                result=matched(blocks,[name]*4,selected)
                result.update(method=name,reference=label)
                speeds=[]
                for w,g in enumerate(blocks):
                    s=ratio_stats(g,name,selected[w])
                    speeds.append(s["speed"])
                    folds.append(dict(case=case,window=w,control=label,**s))
                choices.append(dict(case=case,**result,controls=" ".join(selected),
                                    min_window=min(speeds),max_window=max(speeds)))
    for filename,rows in (("audit",combined),("window-audit",audits),("paired",full),
                         ("selected",choices),("held-out",folds),("methods",methods),("work-rule",policies)):
        save(folder/(filename+".csv"),rows)


def work_rule(case,blocks):
    """Choose by algebraic counts with no timings. Report the penalty
    against the held-out winner between degree and span, with identical
    choices contributing a ratio of 1 for every pair in their pass."""
    from single import pair_time
    x=blocks[0][0,0]
    terms=sum(int(x["degree"][k]) for k in ("row_terms","col_terms"))
    inside=int(x["span"]["visits"])
    chosen="span" if inside<terms else "degree"
    refs=[choose(blocks,("degree","span"),i) for i in range(len(blocks))]
    ratios=[pair_time(g,i,ref)/pair_time(g,i,chosen) for g,ref in zip(blocks,refs)
            for i in range(len(g)//2)]
    return dict(case=case,degree_terms=terms,interior=inside,chosen=chosen,
                references=" ".join(refs),agree=refs.count(chosen),
                held_ratio=median(ratios),min_ratio=min(ratios),max_ratio=max(ratios))


if __name__=="__main__":
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("directory",type=Path)
    ap.add_argument("--study",default="corners")
    ap.add_argument("--run",type=Path)
    args=ap.parse_args()
    if args.run:
        run(args.directory,args.run,schedule(args.study),lambda j:["-cases",j["case"]],rights=1)
    summarize(args.directory,args.study)
