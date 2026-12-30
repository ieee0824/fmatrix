"""Recheck pairwise and joint INT8 decisions over 36 separated visits."""
import argparse
import csv
import gzip
from collections import defaultdict
from datetime import datetime

from single import collect,probes
from tern_groups import summarize
from tern_load import RULES,combine,compare,eligibility
import tern_payback as pay
from tern_product import CLOCKS,ROOT,flag,patch_profile,require,save
from tern_patch_visits import (BLOCKS,DEST,FIRST,NAMES,PAIRS,PASSES,PHASES,RATES,
                               order,phases,specialist)

CONTRASTS = ("pairfix/all8 pairfix/dense pairfix/spec pairfix/row8 pairfix/look40 "
             "pairfix/look30 pairfix/repair pairfix/nine36 pairfix/nine18 "
             "copypairfix/pairfix fastrepair/repair nine36/all8 look40/all8").split()
META = ("band","m","k","n","seed","phase","per_rep","left_B","work_B","sha256")
SIZES = {"pinned":12,"vec8":42,"tile8":54}


def metadata(phase,book):
    result = {}
    with gzip.open(ROOT/f"patch/{phase}1.csv.gz","rt") as f:
        for r in csv.DictReader(f):
            name,case = r["method"],r["case"]
            if r["band"] not in RATES or name not in NAMES+[specialist(int(r["k"]),int(r["n"]))]:
                continue
            meta = tuple(r[q] for q in META)
            require(r["sha256"]==book[case][1]["sha256"] and
                    result.setdefault((case,name),meta)==meta,"parent metadata")
    require(len(result)==108*11,"missing parent")
    return result


def audit(rows,book,reference,phase,visit):
    require(len(rows)==108*11*2*PAIRS,"wrong interval count")
    groups = collect(rows)
    require(len(groups)==108 and len({key[0] for key in groups})==108,"case count")
    require({(key[0],name) for key,v in groups.items() for name in v[0,0]}==set(reference),
            "changed case or method")
    require(all(len(g)==2*PAIRS for g in groups.values()),"pairs per case")
    ranks = []
    times = []
    for r in rows:
        case,name = r["case"],r["method"]
        idx,p = book[case]
        require(int(r["series"])==visit and phase==r["phase"] and
                int(r["order_seed"])==971*visit+idx and
                all(r[h]==p[h] for h in ("sha256","seed","m","k","n","band")) and
                int(r["per_rep"])==(4 if phase=="mul" else 1) and
                tuple(r[h] for h in META)==reference[case,name],"metadata or draw")
        require(all(int(r[k])>0 for k in CLOCKS),"clock")
        times.append(datetime.fromisoformat(r["start"].replace("Z","+00:00")))
        ranks.append(specialist(int(r["k"]),int(r["n"])))
    require(all(x<y for x,y in zip(times,times[1:])),"clock order")
    require(ranks==[k for k in order(visit) for _ in range(SIZES[k]*11*2*PAIRS)],
            "shape subrun order")
    control = sorted(x for r in rows for x in probes(r))
    ref = control[len(control)//5]
    return groups,dict(phase=phase,visit=visit,count=len(rows),first=times[0].isoformat(),
                       last=times[-1].isoformat(),p20="%.5f"%ref,
                       flagged=sum(any(flag(r,ref)) for r in rows))


def block(ix,phase,book,reference):
    start = FIRST+ix*PASSES
    visits,log,ends = [],[],[]
    for visit in range(start,start+PASSES):
        with gzip.open(DEST/f"{phase}{visit}.csv.gz","rt") as f:
            rows=list(csv.DictReader(f))
        grouped,item=audit(rows,book,reference,phase,visit)
        log.append(item)
        ends.extend(x for r in rows for x in probes(r))
        visits.append(grouped)
    ends.sort()
    ref=ends[len(ends)//5]
    merged=defaultdict(dict)
    for i,(groups,item) in enumerate(zip(visits,log,strict=True)):
        count=bad=slow=0
        for key,group in groups.items():
            for (j,side),methods in group.items():
                merged[key[0]][i*PAIRS+j,side]=methods
                for r in methods.values():
                    r["flags"]=flag(r,ref)
                    r["flag"]=any(r["flags"])
                    count+=1
                    bad+=r["flag"]
                    slow+=r["flags"][2]
        require(count==item["count"],"merged observations")
        item.update(block=ix+1,block_p20="%.5f"%ref,block_flagged=bad,block_probe=slow)
    return merged,log

def contrast(s,special):
    a,b = s.split("/")
    refs = ("dense",special,"row8") if b=="all8" else (special if b=="spec" else b,)
    return a,b,(a,*refs)


def coverage(group,names):
    seen = {k:set() for k in RULES}
    for j in range(PASSES*PAIRS):
        series,local = eligibility([group[j,d][k] for d in (0,1) for k in names])
        for rule,ok in zip(RULES,(series,local,series and local),strict=True):
            if ok:
                seen[rule].add(j//PAIRS)
    return {k:len(v) for k,v in seen.items()}


def scored(group,names):
    entry=compare(group,PASSES*PAIRS,names[0],names[1:])
    seen=coverage(group,names)
    for k in RULES:
        if seen[k]<2:
            entry[k]=()
        require(bool(entry[k])==(seen[k]>=2),"invalid coverage")
    return entry,seen


def medians(group,names,waive_row):
    actual = names[:-1] if waive_row else names
    _,scores=pay.estimates(group,actual,PASSES*PAIRS)
    seen=coverage(group,actual)["series"]
    if seen<2:
        scores={k:v for k,v in scores.items() if k[0]=="all"}
    if waive_row:
        require(names[-1]=="row8","row-major conversion")
        scores={k:(*v,0) for k,v in scores.items()}
    return scores,seen


def inspection(case,n,groups,phase,ix,results,totals,seen):
    special = specialist(int(groups[0,0]["row8"]["k"]),n)
    for s in CONTRASTS:
        a,b,names=contrast(s,special)
        entry,cnt=scored(groups,names)
        results[phase,case,n,a,b].append(entry)
        seen.append(dict(block=ix+1,phase=phase,case=case,method=a,reference=b,
                         **{k+"_visits":v for k,v in cnt.items()},
                         good=entry["series_only"]+entry["both"],common=entry["both"]))
        if a=="pairfix" and b in ("all8","look40","nine36"):
            for free in ((0,2) if b=="all8" else (0,)):
                metrics,visits=medians(groups,names,free==2 and phase=="pack")
                totals[case,n,a,b,free][phase].append((metrics,visits))


def total_cost(totals):
    for (case,n,a,b,free),data in sorted(totals.items()):
        require(all(len(data[p])==BLOCKS for p in PHASES),"missing costs")
        prep,mul = ([x for x,y in data[p]] for p in ("pack","mul"))
        for uses in pay.COUNTS:
            yield dict(case=case,n=n,method=a,reference=b,free=free,uses=uses,
                       min_pack_visits=min(y for x,y in data["pack"]),
                       min_mul_visits=min(y for x,y in data["mul"]),
                       **pay.combine(prep,mul,uses,free))


def independent(rows):
    indexed={(r["phase"],r["case"],r["reference"]):r for r in rows if r["method"]=="pairfix"}
    for (phase,c,b),r in sorted(indexed.items()):
        if b!="all8":
            continue
        def separate(rule):
            states=[indexed[phase,c,ref][rule+"_result"] for ref in ("row8","spec","dense")]
            if "insufficient" in states:
                return "insufficient"
            if "slower" in states:
                return "slower"
            return "faster" if states==["faster"]*3 else "held"
        yield dict(phase=phase,case=c,n=r["n"],
                   **{key+"_joint":r[key+"_result"] for key in RULES},
                   **{key+"_separate":separate(key) for key in RULES})


def analyze(check):
    book=patch_profile()
    reference={p:metadata(p,book) for p in PHASES}
    results=defaultdict(list)
    totals=defaultdict(lambda:defaultdict(list))
    log,seen=[],[]
    for ix in range(BLOCKS):
        for phase in PHASES:
            merged,items=block(ix,phase,book,reference[phase])
            log.extend(items)
            for case,group in sorted(merged.items()):
                inspection(case,int(book[case][1]["n"]),group,phase,ix,results,totals,seen)
            del merged,group
            print("checked",ix+1,phase,flush=True)
    log.sort(key=lambda r:(r["visit"],phases(r["visit"]).index(r["phase"])))
    require(all(datetime.fromisoformat(u["last"])<datetime.fromisoformat(v["first"])
                for u,v in zip(log,log[1:])),"overlap or phase order")
    require(len(results)==108*len(CONTRASTS)*2 and all(len(v)==BLOCKS for v in results.values()),
            "missing contrast")
    detail,filters=combine(results)
    strata=defaultdict(list)
    for d in detail:
        row=book[d["case"]][1]
        for band in ("all",row["band"],"k"+row["k"]):
            for n in (d["n"],0):
                strata[d["phase"],band,n,d["method"],d["reference"]].append(d)
    costs=list(total_cost(totals))
    for name,output in (("audit",log),("coverage",seen),("stability",detail),
                        ("filters",filters),("groups",list(summarize(strata))),
                        ("joint",list(independent(detail))),("reuse",costs),
                        ("totals",list(pay.aggregate(costs)))):
        save(DEST/(name+".csv"),output,check)
    print(sum(r["count"] for r in log),"intervals,",
          sum(r["block_flagged"] for r in log),"flagged",len(detail),"contrasts")


if __name__=="__main__":
    cli=argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    analyze(cli.parse_args().check)
