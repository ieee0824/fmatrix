"""Stratify paired wins by live writes and measure changes in the 3/4-item tradeoff."""
from argparse import ArgumentParser
from collections import Counter
from decimal import Decimal
from statistics import median

from analyze import FOCUS, fmt
from build_probe import require
from effects import by_name
from row_order import output
from row_reclaim_arm import ROOT, NAMES, read
from schedule import BASE

OUT = BASE/"reclaim"
SCANS = (("plain","old3","four","reuse3","reuse4"),("top","oldtop","old4top","top3","top4"))


def number(r,k):
    v = Decimal(r[k])
    require(v.is_finite() and v>0,"invalid measurement")
    return v


def summarize(cases,pairs,setup,series):
    rows = []
    for phase,records in (("full",pairs),("setup",setup)):
        keyed = by_name([r for r in records if r.get("group","focus")=="focus"],
                        ("case","method","reference"))
        for pair in FOCUS["reclaim"].split():
            a,b = pair.split("/")
            for band,subset in cases.items():
                sample = [keyed[c,a,b] for c in subset]
                decisions = Counter(r["result"] for r in sample)
                require(set(decisions)<={"faster","slower","held"},"unknown decision")
                row = dict(phase=phase,band=band,method=a,reference=b,n=len(sample))
                for i in range(1,series+1):
                    key = "speed"+str(i)
                    row[key] = fmt(median(number(v,key) for v in sample))
                for k in ("faster","slower","held"):
                    row[k] = decisions[k]
                rows.append(row)
        require(len(keyed)==sum(map(len,cases.values()))*len(FOCUS["reclaim"].split()),"paired roster")
    return rows


def evaluate(cases,times,plans,series):
    require(series in (2,4),"series count")
    ts = by_name(times,("case","method"))
    book = by_name(plans,("case","method"))
    groups = {"writes":[],"none":[]}
    labels = by_name(cases,("case",))
    require(set(ts)=={(c,n) for c, in labels for n in NAMES},"timings roster")
    detail,summary = [],[]
    for r in cases:
        c = r["case"]
        w = int(r["writes"])
        group = "writes" if w else "none"
        groups[group].append(c)
        saved = int(r["hint"])-int(r["remainder"])
        require(0<=w<=254 and (saved>=11*w if w else saved==0),"inconsistent substitutions")
        for mode,x,y,u,v in SCANS:
            # Before and after the same table update each pair differs only in the reader.
            before,after = book[c,y],book[c,v]
            require(all(int(book[c,k]["writes"])==count and book[c,k]["terms"]==r[key]
                        for k,count,key in ((x,0,"hint"),(y,0,"hint"),(u,w,"remainder"),(v,w,"remainder"))),
                    "unpaired plans")
            item = dict(case=c,band=group,mode=mode,writes=w,saved=saved,
                        table_insns=int(after["table"])-int(before["table"]),
                        scan3_saved=int(book[c,x]["scan"])-int(book[c,u]["scan"]),
                        scan4_saved=int(before["scan"])-int(after["scan"]))
            for k in (x,y,u,v):
                z = ts[c,k]
                require(int(z["work_B"])==8*(129+int(book[c,k]["base"]))<=2048,"table size")
            for i in range(1,series+1):
                key = "ns"+str(i)
                a,b,h,j = (number(ts[c,k],key) for k in (x,y,u,v))
                item["old3_speed"+str(i)] = fmt(b/a)
                item["new3_speed"+str(i)] = fmt(j/h)
                item["relative"+str(i)] = fmt((j*a)/(h*b))
            detail.append(item)
    for band,codes in groups.items():
        require(codes,"empty control or update group")
        for mode,*_ in SCANS:
            batch = [r for r in detail if (r["band"],r["mode"])==(band,mode)]
            row = dict(band=band,mode=mode,n=len(batch))
            for key in ("writes","saved","table_insns","scan3_saved","scan4_saved"):
                row[key] = sum(r[key] for r in batch)
            for i in range(1,series+1):
                for label in ("old3_speed","new3_speed","relative"):
                    k = label+str(i)
                    row[k] = fmt(median(Decimal(r[k]) for r in batch))
            summary.append(row)
    return groups,detail,summary


def main(check):
    series = len(read(OUT/"clock.csv"))
    groups,rows,bands = evaluate(read(ROOT/"cases.csv"),read(OUT/"timings.csv"),read(ROOT/"plans.csv"),series)
    require(list(map(len,groups.values()))==[27,15],"unexpected partition")
    direct = summarize(groups,read(OUT/"paired.csv"),read(OUT/"setup_pairs.csv"),series)
    for name,data in (("write_bands",direct),("reader_change",rows),("reader_bands",bands)):
        output(OUT/(name+".csv"),data,check)
    print(len(direct),"paired groups",len(rows),"relative comparisons",len(bands),"summaries")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
