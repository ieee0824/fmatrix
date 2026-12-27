"""Test two fixed code streams with a bounded minimum number of exact repairs."""
from array import array
from functools import reduce
from hashlib import sha256
from operator import or_

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_states_arm import measure
import row_anchor_arm as ac
import row_repair_paths as rp
import row_suffixes_arm as sf
import row_tags_arm as tags

ROOT = tags.ROOT.parent/"paths"
NAMES = ("direct-or-csr","tag","tag-early","live-early","select",
         "zero-early","one-early","seven","seven-early","safe")
LEVELS = (2,6,7,8,32)
PAIRS = ((64,32),(256,8))
SMOKE = {"corpus-uci-car","corpus-mnist-2","tags-g64-n8-flip",
         "paths-g64-n32-q8","paths-g256-n8-q7"}


def contents(r):
    body = (FIXTURES/(r["case"]+".pmm1")).read_bytes()
    words = sf.raw_words(r,body)
    start = 64+128*len(words)
    return words,array("b",body[start:start+512])


def prior():
    return {r["case"]:r for r in read(tags.ROOT/"cases.csv")
            if r["band"] in ("public","boundary","flip")}


def cases(smoke):
    old = prior()
    for c,r in old.items():
        if not smoke or c in SMOKE:
            yield r,c,contents(r)[0]
    for g,n in PAIRS:
        base = f"tags-g{g}-n{n}-"
        source = base+"flip"
        changed,b = contents(old[source])
        original,b0 = contents(old[base+"boundary"])
        differences = [x for x,y in zip(changed,original,strict=True) if x!=y]
        require(len(changed)==2048 and b==b0 and len(differences)==1,"changed row")
        for q in LEVELS:
            name = f"paths-g{g}-n{n}-q{q}"
            if smoke and name not in SMOKE:
                continue
            words = changed+differences*(q-1)
            require(words.count(differences[0])==q,"repetitions")
            yield ac.materialize(name,f"copies{g}",words,b),source,words


def analyze(r,source,words):
    l,t = rp.labels(words)
    n,h = max(l)+1,max(t)+1
    record = dict(case=r["case"],source=source,g=n,h=h,minimum=-1,bad_columns="",positive=0,
                  negative=0,widths="",first="",second="")
    if h>256:
        return record
    cost,bad,a,b = rp.packed(words,l,t,check=True)
    plus = sum((x&~(a[i]|b[j])).bit_count() for i,j,x in zip(l,t,words,strict=True))
    digest = lambda terms:sha256(b"".join(x.to_bytes(16,"little") for x in terms)).hexdigest()
    widths = " ".join(str(max(1,reduce(or_,terms).bit_count())) for terms in (a,b))
    record.update(minimum=cost,bad_columns=bad,positive=plus,negative=cost-plus,
                  widths=widths,first=digest(a),second=digest(b))
    return record


def verify_plan(r,rec,old):
    c,source = r["case"],rec["source"]
    q = int(r["m"])-2047 if c.startswith("paths-") else int(r["band"]=="flip")
    n,h,cost,pos,neg = [int(rec[x]) for x in ("g","h","minimum","positive","negative")]
    require((n,h)==(int(old["classes"]),int(old["tags"])) and
            (cost==-1)==(h>256) and (cost==0)==(old["hit"]=="1"),"label sizes")
    if cost<0:
        require(pos==neg==0 and not rec["widths"] and not rec["first"] and not rec["second"],
                "unavailable label")
    else:
        require(pos+neg==cost and 0<=int(rec["bad_columns"])<=cost and
                len(rec["first"])==len(rec["second"])==64,"signed stream")
        if not cost:
            require(rec["first"]==old["first"],"unrepaired prototype")
    if c.startswith("paths-"):
        require(source==f"tags-g{n}-n{2048//n}-flip" and c==f"paths-g{n}-n{2048//n}-q{q}"
                and q in LEVELS and cost==min(q,7) and int(rec["bad_columns"])==1,"predicted minimum")
        subtract = q>7 or (q==7 and n==256)
        require((pos,neg)==((0,7) if subtract else (q,0)),"predicted sign at tie")
    else:
        require(c==source and (r["band"]=="public" or (pos,neg)==(q,0)),"prior input")


def schedule(r,rec,previous):
    source = rec["source"]
    m = int(r["m"])
    minimum = int(rec["minimum"])
    old = ac.peel.legacy(dict(case=source),previous,NAMES[1:5])
    old["fixed8"] = ac.peel.legacy(dict(case=source),previous,("fixed8",))["fixed8"]
    # Copying an input row changes neither the set of words nor the layout
    # of the two original dictionaries; update only the scan lengths.
    extra = m-2048 if r["case"].startswith("paths-") else 0
    for row in old.values():
        length = row["groups"]*extra
        row["case"] = r["case"]
        row["left_B"] += length
        row["work_read_B"] += 8*length
        row["positive"] = row["negative"] = 0
    if 0<=minimum<=7:
        widths = list(map(int,rec["widths"].split()))
        sizes = [int(rec[k]) for k in ("g","h")]
        path = ac.grid.describe(r,"path",widths,sizes)[1]
        path.update(pad_B=0,positive=int(rec["positive"]),negative=int(rec["negative"]))
        if minimum:
            path["left_B"] += 4*(1+minimum)
    work = {k:old[k] for k in NAMES[1:5]}
    for name,limit in zip(NAMES[5:],(0,1,7,7,7),strict=True):
        if 0<=minimum<=limit:
            row = path
        elif name=="safe":
            work[name] = dict(old["live-early"],method=name)
            continue
        else:
            row = old["fixed8"]
        groups = row["groups"]
        pad = (m*groups-row["left_B"])%4 if groups in (2,4) and name!="seven" else 0
        work[name] = dict(row,method=name,pad_B=pad,left_B=row["left_B"]+pad)
    return work


def verify(jobs,counts):
    require(len(counts)==len(jobs)*2*len(NAMES),"coverage")
    for c,items in jobs.items():
        m = int(items[1]["m"])
        for name in NAMES:
            left,work = sf.corpus.signed.shape(name,items)[:2]
            for phase in ("setup","full"):
                x = counts[c,phase,name]
                expected = dict(m=m,k=128,left_B=left,work_B=work,dst_read_B=0,dst_write_B=0)
                if phase=="full":
                    expected.update(allocated_B=0,dst_write_B=16*m)
                    if name in items[2]:
                        detail = items[2][name]
                        extra = 16*(detail["positive"]+detail["negative"])
                        expected.update(dst_read_B=extra,dst_write_B=16*m+extra,
                                        work_read_B=detail["work_read_B"],work_write_B=detail["work_write_B"])
                else:
                    require(int(x["allocated_B"])>=left,"missing plan")
                require(int(x["insns"])>0,"zero instructions")
                for k,v in expected.items():
                    require(int(x[k])==v,f"{c} {phase} {name} {k}: {x[k]} != {v}")


def records(args):
    if args.saved or args.offline:
        for r,p in zip(read(ROOT/"cases.csv"),read(ROOT/"plans.csv"),strict=True):
            if not args.offline:
                contents(r)
            yield r,p
    else:
        for r,source,words in cases(args.smoke):
            yield r,analyze(r,source,words)


def main(args):
    previous = {(p["case"],p["method"]):p for p in read(tags.ROOT/"arm/work.csv")}
    plans = {r["case"]:r for r in read(tags.ROOT/"plans.csv")}
    jobs,rows = {},[]
    for r,p in records(args):
        c = r["case"]
        require(c==p["case"] and c not in jobs,"identity")
        verify_plan(r,p,plans[p["source"]])
        work = schedule(r,p,previous)
        jobs[c] = None,r,work
        rows.append(p)
        if not args.offline:
            print(c,p["minimum"],p["positive"],p["negative"],flush=True)
    if args.smoke:
        require(set(jobs)==SMOKE,"smoke roster")
    else:
        old = prior()
        cases = list(old)+[f"paths-g{g}-n{n}-q{q}" for g,n in PAIRS for q in LEVELS]
        require(len(jobs)==36 and list(jobs)==cases,"cases")
        for c,r in old.items():
            require(jobs[c][1]==r,"changed prior input")
        output(ROOT/"cases.csv",(r for _,r,_ in jobs.values()),args.check)
        output(ROOT/"plans.csv",rows,args.check)
        output(ROOT/"arm/work.csv",(x for _,_,w in jobs.values() for x in w.values()),args.check)
    if args.plan:
        return
    dest = ROOT/"arm/counts.csv"
    if args.offline:
        table = read(dest)
        counts = {(r["case"],r["phase"],r["method"]):r for r in table}
        require(len(counts)==len(table),"duplicate traces")
    else:
        counts,_,_ = measure(jobs,methods=NAMES,replay=False,experiment="paths",roster=NAMES,
                             layout=sf.corpus.signed.shape)
    verify(jobs,counts)
    if not args.smoke:
        output(dest,counts.values(),args.check)
    print("checked",len(counts)//2,"ARM products per direction")


if __name__=="__main__":
    main(ac.peel.options(__doc__,"paths",NAMES))
